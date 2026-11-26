package db

// Consultas de EVALUACIÓN (indicadores, criterios y notas), transcritas del
// proyecto original en Rust (`src-tauri/src/db.rs` y `src-tauri/src/lib.rs`).
//
// Reglas heredadas que se respetan acá:
//
//   - La configuración de evaluación es AUTO-SIEMBRA: si no hay indicadores para
//     (grado, asignatura, corte, año) se siembran 8 indicadores con solo los 5
//     primeros activos y 3 criterios por indicador (puntajes 7+7+6 = 20 pts).
//     Si hay indicadores pero ninguno activo, se activan todos.
//   - Los criterios se AUTOREPARAN: la secuencia canónica es 1,2,3. Se
//     deduplican por `orden` (conservando la fila con más notas), se borran los
//     órdenes fuera de 1..=3 y se rellenan los huecos con [7,7,6]. Cada fila
//     borrada deja un tombstone en `sync_pending_deletions`.
//   - TODO borrado de notas deja un tombstone en `sync_pending_deletions_nota`
//     con la PK completa DENTRO de la MISMA transacción del DELETE (si no, el
//     borrado nunca viaja a la nube). Es el GOTCHA #1 del proyecto.
//
// Los nombres JSON de las respuestas son EXACTAMENTE los que produce Rust
// (todos estos structs tienen `#[serde(rename_all = "camelCase")]`).

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// Tipos de respuesta (espejo de los `struct` de `db.rs`)
// ---------------------------------------------------------------------------

// Criterio = `Criterio` (camelCase: `indicador_id` → `indicadorId`,
// `puntaje_maximo` → `puntajeMaximo`).
type Criterio struct {
	ID            *int64 `json:"id"`
	IndicadorID   *int64 `json:"indicadorId"`
	Orden         int64  `json:"orden"`
	Descripcion   string `json:"descripcion"`
	PuntajeMaximo int64  `json:"puntajeMaximo"`
}

// Indicador = `Indicador` (camelCase).
type Indicador struct {
	ID                *int64     `json:"id"`
	GradoID           int64      `json:"gradoId"`
	AsignaturaID      int64      `json:"asignaturaId"`
	CorteEvaluativoID int64      `json:"corteEvaluativoId"`
	AnoLectivoID      int64      `json:"anoLectivoId"`
	Orden             int64      `json:"orden"`
	Descripcion       string     `json:"descripcion"`
	Activo            bool       `json:"activo"`
	Instrumento       string     `json:"instrumento"`
	PlantillaID       *int64     `json:"plantillaId"`
	UnidadNumero      *int64     `json:"unidadNumero,omitempty"`
	Criterios         []Criterio `json:"criterios"`
}

// NotaResponse = `NotaResponse` (camelCase).
type NotaResponse struct {
	EstudianteID      int64   `json:"estudianteId"`
	CriterioID        int64   `json:"criterioId"`
	Valor             float64 `json:"valor"`
	CorteEvaluativoID *int64  `json:"corteEvaluativoId"`
	AsignaturaID      *int64  `json:"asignaturaId"`
}

// CortePctRow = `CortePctRow` (camelCase).
type CortePctRow struct {
	CorteID      int64   `json:"corteId"`
	EstudianteID int64   `json:"estudianteId"`
	Total        float64 `json:"total"`
	Maximo       float64 `json:"maximo"`
	Pct          int64   `json:"pct"`
}

// NotaRequest = `NotaRequest` (camelCase).
type NotaRequest struct {
	CriterioID int64   `json:"criterioId"`
	Valor      float64 `json:"valor"`
}

// NotaEstudianteRequest = `NotaEstudianteRequest`.
//
// Es la forma de ENTRADA de `save_notas_estudiantes`. El frontend original
// manda `[{estudianteId, notas: [{criterioId, valor}], borrados: [criterioId]}]`.
//
// Por comodidad también se acepta la forma PLANA
// `[{estudianteId, criterioId, valor}]`: en ese caso la nota se trata como
// si viniera en el array `notas` (y no hay `borrados`).
type NotaEstudianteRequest struct {
	EstudianteID int64         `json:"estudianteId"`
	Notas        []NotaRequest `json:"notas"`
	Borrados     []int64       `json:"borrados"`
}

// UnmarshalJSON acepta las dos formas (anidada y plana) del original.
func (r *NotaEstudianteRequest) UnmarshalJSON(b []byte) error {
	var aux struct {
		EstudianteID int64           `json:"estudianteId"`
		Notas        json.RawMessage `json:"notas"`
		Borrados     []int64         `json:"borrados"`
		CriterioID   *int64          `json:"criterioId"`
		Valor        *float64        `json:"valor"`
	}
	if err := json.Unmarshal(b, &aux); err != nil {
		return err
	}
	r.EstudianteID = aux.EstudianteID
	r.Borrados = aux.Borrados
	r.Notas = nil

	// Forma anidada: `notas: [{criterioId, valor}]`.
	if len(aux.Notas) > 0 && string(aux.Notas) != "null" {
		var notas []NotaRequest
		if err := json.Unmarshal(aux.Notas, &notas); err != nil {
			return err
		}
		r.Notas = notas
		return nil
	}

	// Forma plana: `{estudianteId, criterioId, valor}`.
	if aux.CriterioID != nil {
		valor := 0.0
		if aux.Valor != nil {
			valor = *aux.Valor
		}
		r.Notas = []NotaRequest{{CriterioID: *aux.CriterioID, Valor: valor}}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Configuración de evaluación (auto-siembra + self-heal)
// ---------------------------------------------------------------------------

// defaultCriterioScores son los puntajes por defecto de los 3 criterios de un
// indicador: 7 + 7 + 6 = 20 pts.
var defaultCriterioScores = []int64{7, 7, 6}

// GetEvaluationConfig devuelve el árbol de indicadores + criterios de
// (grado, asignatura, corte, año), auto-sembrándolo si hace falta.
//
// Réplica exacta de `get_evaluation_config` del original.
func GetEvaluationConfig(conn *sql.DB, gradoID, asignaturaID, corteID, anoID int64) ([]Indicador, error) {
	// Safety: si anoLectivoId es 0 (catálogos sin cargar) no se siembra nada.
	if anoID == 0 {
		return []Indicador{}, nil
	}

	// Camino rápido de SOLO LECTURA.
	//
	// Esta función se llama en cada carga del panel —una vez por corte en el
	// reporte— y casi siempre no hay nada que sembrar ni reparar. Antes abría
	// SIEMPRE una transacción de escritura y hacía COMMIT; con
	// `synchronous = FULL` cada COMMIT es un fsync y, como la conexión es única
	// (`SetMaxOpenConns(1)`), esos cuatro fsync por carga del reporte se
	// serializaban detrás de las escrituras del motor de sync. El panel se
	// quedaba "cargando" aunque las lecturas tarden menos de 2 ms.
	needWrite, err := evaluationConfigNeedsWrite(conn, gradoID, asignaturaID, corteID, anoID)
	if err != nil {
		return nil, err
	}
	if needWrite {
		if err := ensureEvaluationConfig(conn, gradoID, asignaturaID, corteID, anoID); err != nil {
			return nil, err
		}
	}

	// ── Cargar el árbol completo ──
	indicadores, err := queryIndicadores(conn,
		"SELECT id, orden, descripcion, activo, COALESCE(instrumento,'general'), COALESCE(plantilla_id, -1), unidad_numero FROM indicador "+
			"WHERE grado_id = ? AND asignatura_id = ? AND corte_evaluativo_id = ? AND ano_lectivo_id = ? ORDER BY orden",
		gradoID, asignaturaID, corteID, anoID)
	if err != nil {
		return nil, err
	}
	for i := range indicadores {
		indicadores[i].GradoID = gradoID
		indicadores[i].AsignaturaID = asignaturaID
		indicadores[i].CorteEvaluativoID = corteID
		indicadores[i].AnoLectivoID = anoID

		criterios, err := queryCriterios(conn, indicadores[i].ID)
		if err != nil {
			return nil, err
		}
		// Self-heal de criterios: usar la MISMA reparación que al arrancar.
		// La versión vieja (sort + split_at(3)) borraba el orden=3 legítimo
		// cuando había un duplicado de orden=1 (4 filas → se quedaba 1,1,2).
		if indicadores[i].ID != nil {
			need, err := criteriaNeedRepair(conn, *indicadores[i].ID)
			if err != nil {
				return nil, err
			}
			if need {
				if err := repairOneIndicatorCriteria(conn, *indicadores[i].ID); err != nil {
					return nil, err
				}
				criterios, err = queryCriterios(conn, indicadores[i].ID)
				if err != nil {
					return nil, err
				}
			}
		}
		indicadores[i].Criterios = criterios
	}

	return indicadores, nil
}

// evaluationConfigNeedsWrite informa si GetEvaluationConfig tiene algo que
// escribir para (grado, asignatura, corte, año): sembrar los 8 indicadores
// iniciales, migrar los huérfanos (`ano_lectivo_id = 0`) o reactivar un árbol
// que quedó con todo inactivo. Es una lectura pura, para no abrir una
// transacción de escritura cuando no hace falta.
func evaluationConfigNeedsWrite(conn *sql.DB, gradoID, asignaturaID, corteID, anoID int64) (bool, error) {
	var count int64
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM indicador WHERE grado_id = ? AND asignatura_id = ? AND corte_evaluativo_id = ? AND ano_lectivo_id = ?",
		gradoID, asignaturaID, corteID, anoID,
	).Scan(&count); err != nil {
		return false, err
	}
	// Sin filas: hay que sembrar o migrar huérfanos (se decide dentro de la
	// transacción, que vuelve a comprobar).
	if count == 0 {
		return true, nil
	}

	var activeCount int64
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM indicador WHERE grado_id = ? AND asignatura_id = ? AND corte_evaluativo_id = ? AND ano_lectivo_id = ? AND activo = 1",
		gradoID, asignaturaID, corteID, anoID,
	).Scan(&activeCount); err != nil {
		return false, err
	}
	return activeCount == 0, nil
}

// ensureEvaluationConfig hace la escritura de GetEvaluationConfig (siembra,
// migración de huérfanos o reactivación). Vuelve a comprobar dentro de la
// transacción, así que llamarla de más no duplica filas.
func ensureEvaluationConfig(conn *sql.DB, gradoID, asignaturaID, corteID, anoID int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var count int64
	if err := tx.QueryRow(
		"SELECT COUNT(*) FROM indicador WHERE grado_id = ? AND asignatura_id = ? AND corte_evaluativo_id = ? AND ano_lectivo_id = ?",
		gradoID, asignaturaID, corteID, anoID,
	).Scan(&count); err != nil {
		return err
	}

	if count == 0 {
		// Antes de sembrar: si hay indicadores huérfanos (ano_lectivo_id = 0)
		// para la misma combinación, se los migra al año pedido en vez de crear
		// duplicados.
		var orphans int64
		if err := tx.QueryRow(
			"SELECT COUNT(*) FROM indicador WHERE grado_id = ? AND asignatura_id = ? AND corte_evaluativo_id = ? AND ano_lectivo_id = 0",
			gradoID, asignaturaID, corteID,
		).Scan(&orphans); err != nil {
			return err
		}

		if orphans > 0 {
			if _, err := tx.Exec(
				"UPDATE indicador SET ano_lectivo_id = ? WHERE grado_id = ? AND asignatura_id = ? AND corte_evaluativo_id = ? AND ano_lectivo_id = 0",
				anoID, gradoID, asignaturaID, corteID,
			); err != nil {
				return err
			}
		} else {
			// Siembra 8 indicadores: solo los 5 primeros quedan ACTIVOS, porque
			// la evaluación usa 100 pts y cada indicador activo vale 20
			// (8 x 20 = 160 pts no cabe). Los 3 últimos nacen inactivos y el
			// usuario decide el intercambio desde NotasPage.
			for i := 1; i <= 8; i++ {
				activo := 0
				if i <= 5 {
					activo = 1
				}
				res, err := tx.Exec(
					"INSERT INTO indicador (grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden, descripcion, activo) VALUES (?, ?, ?, ?, ?, ?, ?)",
					gradoID, asignaturaID, corteID, anoID, i, "", activo,
				)
				if err != nil {
					return err
				}
				indicadorID, err := res.LastInsertId()
				if err != nil {
					return err
				}
				for j, score := range defaultCriterioScores {
					if _, err := tx.Exec(
						"INSERT INTO criterio (indicador_id, orden, descripcion, puntaje_maximo) VALUES (?, ?, ?, ?)",
						indicadorID, j+1, "", score,
					); err != nil {
						return err
					}
				}
			}
		}
	} else {
		// Si hay indicadores pero NINGUNO está activo, se activan todos.
		var activeCount int64
		if err := tx.QueryRow(
			"SELECT COUNT(*) FROM indicador WHERE grado_id = ? AND asignatura_id = ? AND corte_evaluativo_id = ? AND ano_lectivo_id = ? AND activo = 1",
			gradoID, asignaturaID, corteID, anoID,
		).Scan(&activeCount); err != nil {
			return err
		}
		if activeCount == 0 {
			if _, err := tx.Exec(
				"UPDATE indicador SET activo = 1 WHERE grado_id = ? AND asignatura_id = ? AND corte_evaluativo_id = ? AND ano_lectivo_id = ?",
				gradoID, asignaturaID, corteID, anoID,
			); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// EnsureEvaluationIndicatorCount adds missing evaluation indicators without
// removing or modifying existing indicators.
func EnsureEvaluationIndicatorCount(conn *sql.DB, gradoID, asignaturaID, corteID, anoID int64, desiredCount int) (bool, error) {
	if desiredCount < 0 || desiredCount > 100 {
		return false, fmt.Errorf("invalid evaluation indicator count: %d", desiredCount)
	}
	if anoID == 0 {
		return false, fmt.Errorf("academic year is required to add evaluation indicators")
	}

	tx, err := conn.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var count int
	var maxOrder sql.NullInt64
	err = tx.QueryRow(
		"SELECT COUNT(*), MAX(orden) FROM indicador WHERE grado_id = ? AND asignatura_id = ? AND corte_evaluativo_id = ? AND ano_lectivo_id = ?",
		gradoID, asignaturaID, corteID, anoID,
	).Scan(&count, &maxOrder)
	if err != nil {
		return false, err
	}
	if count >= desiredCount {
		return false, nil
	}

	nextOrder := int64(1)
	if maxOrder.Valid {
		nextOrder = maxOrder.Int64 + 1
	}
	for count < desiredCount {
		result, err := tx.Exec(
			"INSERT INTO indicador (grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden, descripcion, activo) VALUES (?, ?, ?, ?, ?, '', 0)",
			gradoID, asignaturaID, corteID, anoID, nextOrder,
		)
		if err != nil {
			return false, err
		}
		indicatorID, err := result.LastInsertId()
		if err != nil {
			return false, err
		}
		for order, score := range defaultCriterioScores {
			if _, err := tx.Exec(
				"INSERT INTO criterio (indicador_id, orden, descripcion, puntaje_maximo) VALUES (?, ?, '', ?)",
				indicatorID, order+1, score,
			); err != nil {
				return false, err
			}
		}
		count++
		nextOrder++
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// GetIndicadoresAll devuelve TODOS los indicadores (sin filtros).
func GetIndicadoresAll(conn *sql.DB) ([]Indicador, error) {
	indicadores, err := queryIndicadores(conn,
		"SELECT id, orden, descripcion, activo, COALESCE(instrumento,'general'), COALESCE(plantilla_id, -1), unidad_numero FROM indicador")
	if err != nil {
		return nil, err
	}
	// En Rust los indicadores devueltos acá vienen con `criterios: vec![]`.
	for i := range indicadores {
		indicadores[i].Criterios = []Criterio{}
	}
	return indicadores, nil
}

// GetCriteriosAll devuelve TODOS los criterios.
func GetCriteriosAll(conn *sql.DB) ([]Criterio, error) {
	rows, err := conn.Query("SELECT id, indicador_id, orden, descripcion, puntaje_maximo FROM criterio")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	criterios := []Criterio{}
	for rows.Next() {
		var (
			id, indicadorID, orden, puntaje int64
			descripcion                     string
		)
		if err := rows.Scan(&id, &indicadorID, &orden, &descripcion, &puntaje); err != nil {
			return nil, err
		}
		criterios = append(criterios, Criterio{
			ID:            &id,
			IndicadorID:   &indicadorID,
			Orden:         orden,
			Descripcion:   descripcion,
			PuntajeMaximo: puntaje,
		})
	}
	return criterios, rows.Err()
}

// queryIndicadores corre la consulta de indicadores y arma los structs.
//
// Los campos de la consulta son: id, orden, descripcion, activo, instrumento,
// plantilla_id (con COALESCE a -1 cuando es NULL).
func queryIndicadores(conn *sql.DB, sql string, args ...any) ([]Indicador, error) {
	rows, err := conn.Query(sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	indicadores := []Indicador{}
	for rows.Next() {
		var (
			id, orden, activo, plantillaRaw int64
			descripcion, instrumento        string
			unidadRaw                       *int64
		)
		if err := rows.Scan(&id, &orden, &descripcion, &activo, &instrumento, &plantillaRaw, &unidadRaw); err != nil {
			return nil, err
		}
		ind := Indicador{
			ID:          &id,
			Orden:       orden,
			Descripcion: descripcion,
			Activo:      activo == 1,
			Instrumento: instrumento,
			Criterios:   []Criterio{},
		}
		if plantillaRaw >= 0 {
			p := plantillaRaw
			ind.PlantillaID = &p
		}
		if unidadRaw != nil {
			u := *unidadRaw
			ind.UnidadNumero = &u
		}
		indicadores = append(indicadores, ind)
	}
	return indicadores, rows.Err()
}

// queryCriterios carga los criterios de un indicador ordenados por `orden`.
func queryCriterios(conn *sql.DB, indicadorID *int64) ([]Criterio, error) {
	if indicadorID == nil {
		return []Criterio{}, nil
	}
	rows, err := conn.Query(
		"SELECT id, orden, descripcion, puntaje_maximo FROM criterio WHERE indicador_id = ? ORDER BY orden",
		*indicadorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	criterios := []Criterio{}
	for rows.Next() {
		var (
			id, orden, puntaje int64
			descripcion        string
		)
		if err := rows.Scan(&id, &orden, &descripcion, &puntaje); err != nil {
			return nil, err
		}
		criterios = append(criterios, Criterio{
			ID:            &id,
			IndicadorID:   indicadorID,
			Orden:         orden,
			Descripcion:   descripcion,
			PuntajeMaximo: puntaje,
		})
	}
	return criterios, rows.Err()
}

// ---------------------------------------------------------------------------
// Reparación de criterios (self-heal)
// ---------------------------------------------------------------------------

// criteriaNeedRepair indica si un indicador tiene criterios anómalos
// (cantidad != 3, órdenes duplicados o huecos).
func criteriaNeedRepair(conn *sql.DB, indicadorID int64) (bool, error) {
	var cnt, distinctOrden, inRange, distinctInRange, dupGroups int64
	err := conn.QueryRow(
		"SELECT "+
			"(SELECT COUNT(*) FROM criterio WHERE indicador_id = ?1), "+
			"(SELECT COUNT(DISTINCT orden) FROM criterio WHERE indicador_id = ?1), "+
			"(SELECT COUNT(*) FROM criterio WHERE indicador_id = ?1 AND orden BETWEEN 1 AND 3), "+
			"(SELECT COUNT(DISTINCT orden) FROM criterio WHERE indicador_id = ?1 AND orden BETWEEN 1 AND 3), "+
			"(SELECT COUNT(*) FROM (SELECT orden FROM criterio WHERE indicador_id = ?1 GROUP BY orden HAVING COUNT(*) > 1))",
		indicadorID,
	).Scan(&cnt, &distinctOrden, &inRange, &distinctInRange, &dupGroups)
	if err != nil {
		return false, err
	}
	return cnt != 3 || dupGroups > 0 || inRange != distinctInRange || distinctOrden != cnt, nil
}

// repairOneIndicatorCriteria repara UN indicador a la secuencia canónica 1,2,3.
//
// Cada criterio borrado deja un tombstone en `sync_pending_deletions` para que
// la nube reciba el borrado.
func repairOneIndicatorCriteria(conn *sql.DB, indicadorID int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// ── 1. Deduplicar por orden: conservar la fila preferente ──
	rows, err := tx.Query(
		"SELECT c.id, c.orden, COALESCE((SELECT COUNT(*) FROM nota n WHERE n.criterio_id = c.id), 0) "+
			"FROM criterio c WHERE c.indicador_id = ?1 ORDER BY c.orden, c.id",
		indicadorID)
	if err != nil {
		return err
	}
	var lista []criterioRow
	for rows.Next() {
		var r criterioRow
		if err := rows.Scan(&r.id, &r.orden, &r.notas); err != nil {
			rows.Close()
			return err
		}
		lista = append(lista, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	// Agrupar por orden conservando el orden de aparición.
	var ordenes []int64
	grupos := map[int64][]criterioRow{}
	for _, r := range lista {
		if _, ok := grupos[r.orden]; !ok {
			ordenes = append(ordenes, r.orden)
		}
		grupos[r.orden] = append(grupos[r.orden], r)
	}

	for _, orden := range ordenes {
		group := grupos[orden]
		if len(group) <= 1 {
			continue
		}
		// Preferir la fila con más notas; empate → id más bajo (la original).
		sortCriterios(group)
		for _, dup := range group[1:] {
			if err := tombstoneCriterio(tx, dup.id); err != nil {
				return err
			}
			if _, err := tx.Exec("DELETE FROM criterio WHERE id = ?", dup.id); err != nil {
				return err
			}
		}
	}

	// ── 2. Borrar órdenes fuera de 1..=3 (con tombstone) ──
	garbage := []int64{}
	rows, err = tx.Query(
		"SELECT id FROM criterio WHERE indicador_id = ? AND orden NOT BETWEEN 1 AND 3",
		indicadorID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		garbage = append(garbage, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range garbage {
		if err := tombstoneCriterio(tx, id); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM criterio WHERE id = ?", id); err != nil {
			return err
		}
	}

	// ── 3. Rellenar huecos 1..=3 ──
	present := map[int64]bool{}
	rows, err = tx.Query("SELECT orden FROM criterio WHERE indicador_id = ?", indicadorID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var orden int64
		if err := rows.Scan(&orden); err != nil {
			rows.Close()
			return err
		}
		present[orden] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for i := 1; i <= 3; i++ {
		if !present[int64(i)] {
			if _, err := tx.Exec(
				"INSERT INTO criterio (indicador_id, orden, descripcion, puntaje_maximo, updated_at) "+
					"VALUES (?, ?, '', ?, datetime('now'))",
				indicadorID, i, defaultCriterioScores[i-1],
			); err != nil {
				return err
			}
		}
	}

	// ── 4. Si quedaron más de 3 filas, borrar extras (con tombstone) ──
	var count int64
	if err := tx.QueryRow(
		"SELECT COUNT(*) FROM criterio WHERE indicador_id = ?", indicadorID).Scan(&count); err != nil {
		return err
	}
	if count > 3 {
		extras := []int64{}
		rows, err = tx.Query(
			"SELECT id FROM criterio WHERE indicador_id = ?1 ORDER BY orden DESC, id DESC LIMIT ?2",
			indicadorID, count-3)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			extras = append(extras, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range extras {
			if err := tombstoneCriterio(tx, id); err != nil {
				return err
			}
			if _, err := tx.Exec("DELETE FROM criterio WHERE id = ?", id); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// tombstoneCriterio registra el borrado de un criterio para el sync con D1.
func tombstoneCriterio(tx *sql.Tx, id int64) error {
	_, err := tx.Exec(
		"INSERT INTO sync_pending_deletions (tabla, registro_id) VALUES ('criterio', ?)",
		id)
	return err
}

// criterioRow es una fila de `criterio` con su conteo de notas (para decidir
// qué duplicado se conserva).
type criterioRow struct {
	id    int64
	orden int64
	notas int64
}

// sortCriterios ordena por cantidad de notas (desc) y luego por id (asc):
// es la preferencia del original al deduplicar ("más notas gana; empate →
// id más bajo").
func sortCriterios(group []criterioRow) {
	sort.SliceStable(group, func(i, j int) bool {
		if group[i].notas != group[j].notas {
			return group[i].notas > group[j].notas
		}
		return group[i].id < group[j].id
	})
}

// RepairCriteria repara los criterios de todos los indicadores anómalos.
//
// Es el `deduplicate_criteria` del original: se ejecuta al arrancar la app y
// también como self-heal dentro de `get_evaluation_config`.
func RepairCriteria(conn *sql.DB) (int, error) {
	rows, err := conn.Query(
		"SELECT DISTINCT i.id FROM indicador i " +
			"LEFT JOIN criterio c ON c.indicador_id = i.id " +
			"GROUP BY i.id " +
			"HAVING COUNT(c.id) <> 3 " +
			"OR COUNT(c.id) <> COUNT(DISTINCT c.orden) " +
			"OR SUM(CASE WHEN c.orden BETWEEN 1 AND 3 THEN 1 ELSE 0 END) <> " +
			"COUNT(DISTINCT CASE WHEN c.orden BETWEEN 1 AND 3 THEN c.orden END)")
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	for _, id := range ids {
		if err := repairOneIndicatorCriteria(conn, id); err != nil {
			return 0, err
		}
	}

	// UNIQUE(indicador_id, orden) para bases existentes.
	if _, err := conn.Exec(
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_criterio_indicador_orden ON criterio(indicador_id, orden)"); err != nil {
		return 0, fmt.Errorf("Error creando índice UNIQUE de criterio: %w", err)
	}

	return len(ids), nil
}

// ---------------------------------------------------------------------------
// Indicadores: edición
// ---------------------------------------------------------------------------

// UpdateIndicador actualiza descripción, activo y (opcionalmente) el
// instrumento de un indicador.
//
// `instrumento` en nil = no se toca (retrocompatibilidad con
// EvaluacionesPage, que no manda el campo).
func UpdateIndicador(conn *sql.DB, id int64, descripcion string, activo bool, instrumento *string, unidadNumero *int64) error {
	setClauses := []string{"descripcion = ?", "activo = ?", "updated_at = datetime('now')"}
	args := []any{descripcion, boolToInt(activo)}

	if instrumento != nil {
		instr := strings.ToLower(strings.TrimSpace(*instrumento))
		if instr == "" {
			instr = "general"
		}
		setClauses = append(setClauses, "instrumento = ?")
		args = append(args, instr)
	}
	if unidadNumero != nil {
		setClauses = append(setClauses, "unidad_numero = ?")
		args = append(args, *unidadNumero)
	}

	// Reordenar: updated_at al final es cosmético; dejamos el orden actual.
	// (descripcion, activo ya están; los opcionales se agregan antes de updated_at).
	// Reconstruimos el SET poniendo updated_at al final explícitamente.
	finalClauses := []string{}
	for _, c := range setClauses {
		if c != "updated_at = datetime('now')" {
			finalClauses = append(finalClauses, c)
		}
	}
	finalClauses = append(finalClauses, "updated_at = datetime('now')")
	args = append(args, id)

	stmt := "UPDATE indicador SET " + strings.Join(finalClauses, ", ") + " WHERE id = ?"
	n, err := execCount(conn, stmt, args...)
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("Indicador %d no encontrado", id)
	}
	return nil
}

// SetIndicadorPlantilla fija (o quita) la plantilla del constructor de un
// indicador. `plantillaID` en nil vuelve a AUTO.
func SetIndicadorPlantilla(conn *sql.DB, id int64, plantillaID *int64) error {
	var v any
	if plantillaID != nil {
		v = *plantillaID
	}
	n, err := execCount(conn,
		"UPDATE indicador SET plantilla_id = ?, updated_at = datetime('now') WHERE id = ?",
		v, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("Indicador %d no encontrado", id)
	}
	return nil
}

// UpdateCriterio actualiza la descripción y el puntaje máximo de un criterio.
func UpdateCriterio(conn *sql.DB, id int64, descripcion string, puntajeMaximo int64) error {
	_, err := conn.Exec(
		"UPDATE criterio SET descripcion = ?, puntaje_maximo = ?, updated_at = datetime('now') WHERE id = ?",
		descripcion, puntajeMaximo, id)
	return err
}

// DeleteCriterio elimina un criterio (una columna de la tabla) y todas sus
// notas, y renumera los `orden` restantes de su indicador para que no queden
// huecos en C1, C2, C3.
func DeleteCriterio(conn *sql.DB, id int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var indicadorID sql.NullInt64
	if err := tx.QueryRow("SELECT indicador_id FROM criterio WHERE id = ?", id).Scan(&indicadorID); err != nil &&
		err != sql.ErrNoRows {
		return err
	}

	// Las notas del criterio se borran con tombstone (para que el sync las
	// propague al resto de dispositivos).
	notas := [][]any{}
	rows, err := tx.Query(
		"SELECT estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id FROM nota WHERE criterio_id = ?",
		id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var est, crit, corte, asig int64
		if err := rows.Scan(&est, &crit, &corte, &asig); err != nil {
			rows.Close()
			return err
		}
		notas = append(notas, []any{est, crit, corte, asig})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, n := range notas {
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id) "+
				"VALUES (?, ?, ?, ?)",
			n...); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("DELETE FROM nota WHERE criterio_id = ?", id); err != nil {
		return err
	}

	res, err := tx.Exec("DELETE FROM criterio WHERE id = ?", id)
	if err != nil {
		return err
	}
	borrados, _ := res.RowsAffected()
	if borrados == 0 {
		return fmt.Errorf("Criterio %d no encontrado", id)
	}
	if _, err := tx.Exec(
		"INSERT INTO sync_pending_deletions (tabla, registro_id) VALUES ('criterio', ?)",
		id); err != nil {
		return err
	}

	// Renumerar el orden de los criterios restantes del indicador (primero en
	// negativo para no chocar con el UNIQUE(indicador_id, orden)).
	if indicadorID.Valid {
		restantes := []int64{}
		rows, err = tx.Query("SELECT id FROM criterio WHERE indicador_id = ? ORDER BY orden, id", indicadorID.Int64)
		if err != nil {
			return err
		}
		for rows.Next() {
			var cid int64
			if err := rows.Scan(&cid); err != nil {
				rows.Close()
				return err
			}
			restantes = append(restantes, cid)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for i, critID := range restantes {
			if _, err := tx.Exec("UPDATE criterio SET orden = ? WHERE id = ?", -(i + 1), critID); err != nil {
				return err
			}
		}
		for i, critID := range restantes {
			if _, err := tx.Exec("UPDATE criterio SET orden = ? WHERE id = ?", i+1, critID); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// ---------------------------------------------------------------------------
// Indicadores por colegio + sección
// ---------------------------------------------------------------------------

// GetIndicadoresActivosColegioSeccion devuelve los indicadores que suman al
// total para un colegio + sección concretos.
//
// Hereda del global (`indicador.activo`) y aplica encima las excepciones de
// `indicador_colegio_seccion_activo`.
func GetIndicadoresActivosColegioSeccion(conn *sql.DB, colegioID, seccionID, gradoID, asignaturaID, corteID int64) ([]int64, error) {
	if colegioID <= 0 || seccionID <= 0 || gradoID <= 0 || asignaturaID <= 0 || corteID <= 0 {
		return []int64{}, nil
	}
	rows, err := conn.Query(
		"SELECT i.id "+
			"FROM indicador i "+
			"LEFT JOIN indicador_colegio_seccion_activo s "+
			"ON s.indicador_id = i.id AND s.seccion_id = ?2 AND s.colegio_id = ?1 "+
			"WHERE i.grado_id = ?3 AND i.asignatura_id = ?4 AND i.corte_evaluativo_id = ?5 "+
			"AND COALESCE(s.activo, i.activo) = 1 "+
			"ORDER BY i.orden",
		colegioID, seccionID, gradoID, asignaturaID, corteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// SetIndicadorColegioSeccionActivo fija si un indicador suma al total para un
// colegio + sección (no toca el global).
func SetIndicadorColegioSeccionActivo(conn *sql.DB, colegioID, seccionID, indicadorID int64, activo bool) error {
	if colegioID <= 0 || seccionID <= 0 {
		return fmt.Errorf("Falta seleccionar colegio o sección")
	}
	var existe int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM indicador WHERE id = ?", indicadorID).Scan(&existe); err != nil {
		return err
	}
	if existe == 0 {
		return fmt.Errorf("Indicador %d no encontrado", indicadorID)
	}
	_, err := conn.Exec(
		"INSERT INTO indicador_colegio_seccion_activo (colegio_id, seccion_id, indicador_id, activo, updated_at) "+
			"VALUES (?, ?, ?, ?, datetime('now')) "+
			"ON CONFLICT(colegio_id, seccion_id, indicador_id) "+
			"DO UPDATE SET activo = excluded.activo, updated_at = datetime('now')",
		colegioID, seccionID, indicadorID, boolToInt(activo))
	return err
}

// ResetIndicadoresColegioSeccion devuelve colegio + sección a los globales
// (borra sus excepciones). Solo borra las de la combinación
// grado/asignatura/corte indicada.
func ResetIndicadoresColegioSeccion(conn *sql.DB, colegioID, seccionID, gradoID, asignaturaID, corteID int64) (int64, error) {
	if colegioID <= 0 || seccionID <= 0 || gradoID <= 0 || asignaturaID <= 0 || corteID <= 0 {
		return 0, nil
	}
	return execCount(conn,
		"DELETE FROM indicador_colegio_seccion_activo "+
			"WHERE colegio_id = ?1 AND seccion_id = ?2 "+
			"AND indicador_id IN (SELECT id FROM indicador WHERE grado_id = ?3 AND asignatura_id = ?4 AND corte_evaluativo_id = ?5)",
		colegioID, seccionID, gradoID, asignaturaID, corteID)
}

// ---------------------------------------------------------------------------
// Notas
// ---------------------------------------------------------------------------

// VaciarNotasIndicador vacía las notas de los criterios de un indicador de un
// solo corte y asignatura, sin borrar el indicador ni sus criterios.
//
// Registra tombstones para que el vaciado llegue al resto de dispositivos por
// el sync de D1. Devuelve cuántas notas borró.
func VaciarNotasIndicador(conn *sql.DB, id, corteID, asignaturaID int64) (int64, error) {
	tx, err := conn.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var existe int64
	if err := tx.QueryRow("SELECT COUNT(*) FROM indicador WHERE id = ?", id).Scan(&existe); err != nil {
		return 0, err
	}
	if existe == 0 {
		return 0, fmt.Errorf("Indicador %d no encontrado", id)
	}
	if corteID <= 0 {
		return 0, fmt.Errorf("No hay corte evaluativo seleccionado")
	}

	criterios := []int64{}
	rows, err := tx.Query("SELECT id FROM criterio WHERE indicador_id = ?", id)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var cid int64
		if err := rows.Scan(&cid); err != nil {
			rows.Close()
			return 0, err
		}
		criterios = append(criterios, cid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	// Solo las notas de ESTE corte y asignatura: los demás cortes no se tocan.
	var total int64
	for _, critID := range criterios {
		filas := [][]any{}
		rows, err = tx.Query(
			"SELECT estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id "+
				"FROM nota WHERE criterio_id = ?1 AND corte_evaluativo_id = ?2 AND asignatura_id = ?3",
			critID, corteID, asignaturaID)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var est, c, corte, asig int64
			if err := rows.Scan(&est, &c, &corte, &asig); err != nil {
				rows.Close()
				return 0, err
			}
			filas = append(filas, []any{est, c, corte, asig})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return 0, err
		}
		for _, f := range filas {
			if _, err := tx.Exec(
				"INSERT INTO sync_pending_deletions_nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id) "+
					"VALUES (?, ?, ?, ?)",
				f...); err != nil {
				return 0, err
			}
		}
		n, err := execCountTx(tx,
			"DELETE FROM nota WHERE criterio_id = ?1 AND corte_evaluativo_id = ?2 AND asignatura_id = ?3",
			critID, corteID, asignaturaID)
		if err != nil {
			return 0, err
		}
		total += n
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return total, nil
}

// GetNotasByFilters devuelve las notas de un grado + sección + corte +
// asignatura.
//
// `anoLectivoID` en nil NO filtra por año (mismo guardia que el original:
// sin año entran las notas de años anteriores).
func GetNotasByFilters(conn *sql.DB, gradoID, seccionID, corteID, asignaturaID int64, anoLectivoID *int64) ([]NotaResponse, error) {
	sqlBase := "SELECT n.estudiante_id, n.criterio_id, n.valor " +
		"FROM nota n " +
		"INNER JOIN estudiante e ON n.estudiante_id = e.id " +
		"WHERE e.grado_id = ? AND e.seccion_id = ? " +
		"AND n.corte_evaluativo_id = ? AND n.asignatura_id = ?"

	var rows *sql.Rows
	var err error
	if anoLectivoID != nil {
		rows, err = conn.Query(sqlBase+" AND e.ano_lectivo_id = ?",
			gradoID, seccionID, corteID, asignaturaID, *anoLectivoID)
	} else {
		rows, err = conn.Query(sqlBase,
			gradoID, seccionID, corteID, asignaturaID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notas := []NotaResponse{}
	for rows.Next() {
		var est, crit int64
		var valor float64
		if err := rows.Scan(&est, &crit, &valor); err != nil {
			return nil, err
		}
		c := corteID
		a := asignaturaID
		notas = append(notas, NotaResponse{
			EstudianteID:      est,
			CriterioID:        crit,
			Valor:             valor,
			CorteEvaluativoID: &c,
			AsignaturaID:      &a,
		})
	}
	return notas, rows.Err()
}

// SaveNotasEstudiantes guarda (UPSERT) las notas de los estudiantes.
//
// Los criterios que el usuario dejó vacíos vienen en `borrados`: la fila se
// borra de verdad y se registra el tombstone en la MISMA transacción.
func SaveNotasEstudiantes(conn *sql.DB, notas []NotaEstudianteRequest, corteID, asignaturaID int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, notaEst := range notas {
		for _, nota := range notaEst.Notas {
			if _, err := tx.Exec(
				"INSERT INTO nota (estudiante_id, criterio_id, valor, corte_evaluativo_id, asignatura_id) "+
					"VALUES (?, ?, ?, ?, ?) "+
					"ON CONFLICT(estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id) "+
					"DO UPDATE SET "+
					"valor = excluded.valor, "+
					"updated_at = CASE WHEN valor IS NOT excluded.valor "+
					"THEN datetime('now') ELSE updated_at END",
				notaEst.EstudianteID, nota.CriterioID, nota.Valor, corteID, asignaturaID,
			); err != nil {
				return err
			}
		}

		// Criterios que el usuario dejó vacíos: la fila se borra de verdad.
		for _, criterioID := range notaEst.Borrados {
			res, err := tx.Exec(
				"DELETE FROM nota "+
					"WHERE estudiante_id = ?1 AND criterio_id = ?2 "+
					"AND corte_evaluativo_id = ?3 AND asignatura_id = ?4",
				notaEst.EstudianteID, criterioID, corteID, asignaturaID)
			if err != nil {
				return err
			}
			filas, _ := res.RowsAffected()
			if filas > 0 {
				if _, err := tx.Exec(
					"INSERT INTO sync_pending_deletions_nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id) "+
						"VALUES (?, ?, ?, ?)",
					notaEst.EstudianteID, criterioID, corteID, asignaturaID,
				); err != nil {
					return err
				}
			}
		}
	}

	return tx.Commit()
}

// DeleteNotas borra notas y deja los tombstones correspondientes.
//
// `estudianteID` y `criterioID` en 0 (o negativos) no filtran. Si vienen
// `gradoID` y `seccionID`, el borrado alcanza a todos los estudiantes de esa
// sección.
func DeleteNotas(conn *sql.DB, corteID, asignaturaID, estudianteID, criterioID int64, gradoID, seccionID *int64) (int64, error) {
	tx, err := conn.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	conditions := []string{
		"corte_evaluativo_id = ?",
		"asignatura_id = ?",
	}
	args := []any{corteID, asignaturaID}

	if estudianteID > 0 {
		conditions = append(conditions, "estudiante_id = ?")
		args = append(args, estudianteID)
	}
	if criterioID > 0 {
		conditions = append(conditions, "criterio_id = ?")
		args = append(args, criterioID)
	}
	if gradoID != nil && seccionID != nil && *gradoID > 0 && *seccionID > 0 {
		conditions = append(conditions,
			"estudiante_id IN (SELECT id FROM estudiante WHERE grado_id = ? AND seccion_id = ?)")
		args = append(args, *gradoID, *seccionID)
	}
	where := strings.Join(conditions, " AND ")

	// Primero se recogen las filas para dejar los tombstones.
	rows, err := tx.Query(
		"SELECT estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id FROM nota WHERE "+where,
		args...)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var est, crit, corte, asig int64
		if err := rows.Scan(&est, &crit, &corte, &asig); err != nil {
			rows.Close()
			return 0, err
		}
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO sync_pending_deletions_nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id) "+
				"VALUES (?, ?, ?, ?)",
			est, crit, corte, asig); err != nil {
			rows.Close()
			return 0, err
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	deleted, err := execCountTx(tx, "DELETE FROM nota WHERE "+where, args...)
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return deleted, nil
}

// GetPctsPorCorte devuelve el porcentaje final (nota final del corte) por
// estudiante para varios cortes.
//
// SOLO LECTURA: no siembra indicadores ni configuración.
func GetPctsPorCorte(conn *sql.DB, gradoID, seccionID, asignaturaID int64, cortesIDs []int64) ([]CortePctRow, error) {
	if len(cortesIDs) == 0 {
		return []CortePctRow{}, nil
	}
	ids := make([]string, 0, len(cortesIDs))
	for _, id := range cortesIDs {
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	sql := fmt.Sprintf(
		"SELECT n.corte_evaluativo_id, n.estudiante_id, SUM(n.valor), SUM(c.puntaje_maximo) "+
			"FROM nota n "+
			"INNER JOIN criterio c ON c.id = n.criterio_id "+
			"INNER JOIN indicador i ON i.id = c.indicador_id "+
			"INNER JOIN estudiante e ON e.id = n.estudiante_id "+
			"WHERE i.activo = 1 "+
			"AND i.asignatura_id = n.asignatura_id "+
			"AND i.grado_id = e.grado_id "+
			"AND e.grado_id = %d "+
			"AND e.seccion_id = %d "+
			"AND n.asignatura_id = %d "+
			"AND n.corte_evaluativo_id IN (%s) "+
			"GROUP BY n.corte_evaluativo_id, n.estudiante_id",
		gradoID, seccionID, asignaturaID, strings.Join(ids, ","))

	rows, err := conn.Query(sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []CortePctRow{}
	for rows.Next() {
		var corteID, estudianteID int64
		var total, maximo float64
		if err := rows.Scan(&corteID, &estudianteID, &total, &maximo); err != nil {
			return nil, err
		}
		pct := int64(0)
		if maximo > 0.0 {
			pct = int64(roundHalfAwayFromZero((total / maximo) * 100.0))
		}
		out = append(out, CortePctRow{
			CorteID:      corteID,
			EstudianteID: estudianteID,
			Total:        total,
			Maximo:       maximo,
			Pct:          pct,
		})
	}
	return out, rows.Err()
}

// GetNotasCount cuenta las notas de un grado + sección + corte + asignatura.
func GetNotasCount(conn *sql.DB, gradoID, seccionID, corteID, asignaturaID int64) (int64, error) {
	var count int64
	err := conn.QueryRow(
		"SELECT COUNT(*) FROM nota n INNER JOIN estudiante e ON n.estudiante_id = e.id "+
			"WHERE e.grado_id = ? AND e.seccion_id = ? AND n.corte_evaluativo_id = ? AND n.asignatura_id = ?",
		gradoID, seccionID, corteID, asignaturaID).Scan(&count)
	return count, err
}

// GetNotasCountAll cuenta TODAS las notas.
func GetNotasCountAll(conn *sql.DB) (int64, error) {
	var count int64
	err := conn.QueryRow("SELECT COUNT(*) FROM nota").Scan(&count)
	return count, err
}

// GetNotasAll devuelve TODAS las notas.
func GetNotasAll(conn *sql.DB) ([]NotaResponse, error) {
	rows, err := conn.Query(
		"SELECT estudiante_id, criterio_id, valor, corte_evaluativo_id, asignatura_id FROM nota")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notas := []NotaResponse{}
	for rows.Next() {
		var est, crit, corte, asig int64
		var valor float64
		if err := rows.Scan(&est, &crit, &valor, &corte, &asig); err != nil {
			return nil, err
		}
		c := corte
		a := asig
		notas = append(notas, NotaResponse{
			EstudianteID:      est,
			CriterioID:        crit,
			Valor:             valor,
			CorteEvaluativoID: &c,
			AsignaturaID:      &a,
		})
	}
	return notas, rows.Err()
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// boolToInt traduce un bool de Go al 0/1 de SQLite.
func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// execCount ejecuta una sentencia y devuelve la cantidad de filas afectadas.
func execCount(conn *sql.DB, query string, args ...any) (int64, error) {
	res, err := conn.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// execCountTx idem, pero dentro de una transacción.
func execCountTx(tx *sql.Tx, query string, args ...any) (int64, error) {
	res, err := tx.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// roundHalfAwayFromZero redondea como el `f64::round` de Rust (media hacia
// arriba en los empates, simétrico).
func roundHalfAwayFromZero(v float64) float64 {
	return math.Round(v)
}
