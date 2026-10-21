package db

// ALUMNOS: alta, edición, baja lógica (retiro), reactivación y promoción.
//
// Transcrito del proyecto original en Rust (`src-tauri/src/db.rs`):
//
//   - add_student / update_student
//   - delete_student / delete_student_batch  (BAJA LÓGICA, no física)
//   - get_student_impact
//   - reactivar_estudiante / reactivar_estudiantes_batch
//   - get_estudiantes_retirados
//   - promote_students / get_secundaria_colegios
//
// ─────────────────────────────────────────────────────────────────────────────
// GOTCHA #1 — LA BAJA ES LÓGICA, NO FÍSICA
//
// `delete_student` NO borra la fila de `estudiante`: inserta en
// `estudiante_retirado` (estudiante_id, fecha_retiro, motivo). La fila y TODO
// su historial (notas y asistencias) se conservan.
//
// Por eso todas las lecturas usan la VISTA `estudiante_activo`, que excluye a
// los retirados, y la lista de retirados se arma con un JOIN contra
// `estudiante_retirado`.
//
// Reactivar borra SOLO la fila de `estudiante_retirado`: el estudiante y su
// historial siguen donde estaban, así que vuelve intacto.
//
// No hay tombstone: el original NO registra ninguno para el retiro (el
// marcado para el sync lo hace el frontend con `onDataChange`), y el schema
// no tiene `sync_pending_deletions_estudiante_retirado`.
//
// ─────────────────────────────────────────────────────────────────────────────
// GOTCHA #2 — `promote_students` NO puede clonar dejando el original
//
// El Rust clona el estudiante al año destino (`INSERT … SELECT` de notas y
// asistencias) y deja el original. Eso es imposible acá: `estudiante.codigo`
// es `NOT NULL UNIQUE`, así que el clon no puede llevar el mismo código.
//
// Y el flujo del frontend lo confirma: cuando hay varios colegios
// Secundaria, `promote_students` se vuelve a llamar con `colegioDestinoMap`
// para promover a los pendientes. Si la primera llamada dejaba a los ya
// promovidos en el año origen, la segunda los volvería a promover (duplicados).
//
// Por eso el port hace lo que el flujo exige: el alumno PASA de año. Se
// clona (copiando notas y asistencias con SQL, no a mano), se borra el
// original (que arrastra sus notas/asistencias por `ON DELETE CASCADE`) y el
// clon recupera el `codigo` original, que es la clave de negocio que usa el
// sync con D1 (`BUSINESS_KEY_TABLES` del original).
//
// El resto de la lógica (siguiente grado, graduados, 6to de Primaria,
// `pendingSixthGraders`) es una transcripción exacta del Rust.

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
)

// ---------------------------------------------------------------------------
// Tipos (espejo de los `struct` de `db.rs`)
// ---------------------------------------------------------------------------

// StudentInput = `Student` de Rust (entrada de add_student / update_student).
//
// `id` es opcional: en el alta lo ignora el backend (es autoincremental) y
// en la edición es la clave del UPDATE.
type StudentInput struct {
	ID           *int64  `json:"id"`
	Nombre       string  `json:"nombre"`
	Codigo       string  `json:"codigo"`
	Sexo         string  `json:"sexo"`
	AnoLectivoID int64   `json:"anoLectivoId"`
	GradoID      int64   `json:"gradoId"`
	SeccionID    int64   `json:"seccionId"`
	ColegioID    int64   `json:"colegioId"`
	Foto         *string `json:"foto"`
}

// EstudianteRetirado es la fila que devuelve `get_estudiantes_retirados`.
//
// OJO con el casing: es el `serde_json::json!` del Rust, con las claves de
// la tabla en camelCase (`anoLectivoId`, `colegioId`, …) pero las dos del
// retiro en snake_case (`fecha_retiro`, `motivo_retiro`).
type EstudianteRetirado struct {
	ID           int64   `json:"id"`
	Nombre       string  `json:"nombre"`
	Codigo       string  `json:"codigo"`
	Sexo         string  `json:"sexo"`
	AnoLectivoID int64   `json:"anoLectivoId"`
	GradoID      int64   `json:"gradoId"`
	SeccionID    int64   `json:"seccionId"`
	ColegioID    int64   `json:"colegioId"`
	Foto         *string `json:"foto"`
	FechaRetiro  string  `json:"fecha_retiro"`
	MotivoRetiro string  `json:"motivo_retiro"`
}

// StudentImpact = `StudentImpact` (serde camelCase).
type StudentImpact struct {
	TotalNotas       int64 `json:"totalNotas"`
	TotalAsistencias int64 `json:"totalAsistencias"`
}

// PromoteResult = `PromoteResult` (serde camelCase).
type PromoteResult struct {
	Promoted            int64                `json:"promoted"`
	Graduated           int64                `json:"graduated"`
	PendingSixthGraders []PendingSixthGrader `json:"pendingSixthGraders"`
}

// PendingSixthGrader = `PendingSixthGrader` (serde camelCase).
//
// Son los alumnos de 6to grado de un colegio de Primaria que NO se pueden
// promover todavía porque hay más de un colegio de tipo Secundaria: el
// frontend elige el destino y reintenta con `colegioDestinoMap`.
type PendingSixthGrader struct {
	EstudianteID        int64  `json:"estudianteId"`
	Nombre              string `json:"nombre"`
	ColegioOrigenID     int64  `json:"colegioOrigenId"`
	ColegioOrigenNombre string `json:"colegioOrigenNombre"`
}

// ColegioInfo = `ColegioInfo` (serde camelCase).
type ColegioInfo struct {
	ID     int64  `json:"id"`
	Nombre string `json:"nombre"`
	Tipo   string `json:"tipo"`
}

// ---------------------------------------------------------------------------
// Alta / edición
// ---------------------------------------------------------------------------

// AddStudent inserta un alumno y devuelve el id nuevo.
//
// El `updated_at` se sella con `datetime('now')` (como en el original): si
// quedara NULL, el sync con D1 no podría comparar la fila contra los cursores
// y el alumno nunca se subiría.
func AddStudent(conn *sql.DB, s StudentInput) (int64, error) {
	res, err := conn.Exec(
		"INSERT INTO estudiante (nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id, foto, updated_at) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, ?, datetime('now'))",
		s.Nombre, s.Codigo, s.Sexo, s.AnoLectivoID, s.GradoID, s.SeccionID, s.ColegioID, s.Foto,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateStudent actualiza un alumno.
//
// OJO: actualiza la tabla `estudiante`, NO la vista `estudiante_activo`
// (una vista no se puede actualizar). Como el Rust, no toca
// `estudiante_retirado`: un alumno retirado que se edita sigue retirado.
func UpdateStudent(conn *sql.DB, s StudentInput) error {
	if s.ID == nil {
		return errors.New("falta el id del estudiante")
	}
	_, err := conn.Exec(
		"UPDATE estudiante SET nombre = ?, codigo = ?, sexo = ?, ano_lectivo_id = ?, grado_id = ?, "+
			"seccion_id = ?, colegio_id = ?, foto = ?, updated_at = datetime('now') WHERE id = ?",
		s.Nombre, s.Codigo, s.Sexo, s.AnoLectivoID, s.GradoID, s.SeccionID, s.ColegioID, s.Foto, *s.ID,
	)
	return err
}

// ---------------------------------------------------------------------------
// Baja lógica (retiro)
// ---------------------------------------------------------------------------

// DeleteStudent retira a un alumno (baja LÓGICA).
//
// NO borra la fila de `estudiante`: inserta en `estudiante_retirado` para
// conservar el historial de notas y asistencias. El `ON CONFLICT` hace que
// retirar dos veces al mismo alumno solo refresque la fecha y el motivo.
//
// Va con `withFKOff` porque el original corre con `foreign_keys = OFF`: un
// id que no existe se marca igual (la fila huérfana nunca aparece en las
// listas, porque el JOIN con `estudiante` la descarta).
func DeleteStudent(conn *sql.DB, id int64, motivo string) error {
	err := withFKOff(conn, func(tx *sql.Tx) error {
		_, err := tx.Exec(
			"INSERT INTO estudiante_retirado (estudiante_id, fecha_retiro, motivo) "+
				"VALUES (?1, datetime('now'), ?2) "+
				"ON CONFLICT(estudiante_id) DO UPDATE SET "+
				"  fecha_retiro = datetime('now'), "+
				"  motivo = excluded.motivo, "+
				"  updated_at = datetime('now')",
			id, motivo,
		)
		return err
	})
	if err != nil {
		return fmt.Errorf("No se pudo retirar al estudiante: %w", err)
	}
	return nil
}

// DeleteStudentBatch retira a varios alumnos (baja lógica, sin borrar nada).
func DeleteStudentBatch(conn *sql.DB, ids []int64) error {
	err := withFKOff(conn, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.Exec(
				"INSERT INTO estudiante_retirado (estudiante_id, fecha_retiro, motivo) "+
					"VALUES (?1, datetime('now'), '') "+
					"ON CONFLICT(estudiante_id) DO UPDATE SET "+
					"  fecha_retiro = datetime('now'), updated_at = datetime('now')",
				id,
			); err != nil {
				return fmt.Errorf("No se pudo retirar al estudiante %d: %w", id, err)
			}
		}
		return nil
	})
	return err
}

// ReactivarEstudiante borra SOLO la fila de `estudiante_retirado`.
//
// El estudiante y todo su historial nunca se movieron, así que vuelve
// intacto. Si no estaba retirado, es un error (mensaje del original).
func ReactivarEstudiante(conn *sql.DB, id int64) error {
	res, err := conn.Exec("DELETE FROM estudiante_retirado WHERE estudiante_id = ?", id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("Ese estudiante no está retirado")
	}
	return nil
}

// ReactivarEstudiantesBatch reactiva varios retirados en una transacción y
// devuelve cuántos quedaron realmente activos (los que ya lo estaban no
// cuentan, para que el toast no prometa más de lo que hizo).
func ReactivarEstudiantesBatch(conn *sql.DB, ids []int64) (int64, error) {
	tx, err := conn.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var n int64
	for _, id := range ids {
		res, err := tx.Exec("DELETE FROM estudiante_retirado WHERE estudiante_id = ?", id)
		if err != nil {
			return 0, err
		}
		aff, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		n += aff
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

// ---------------------------------------------------------------------------
// Consultas
// ---------------------------------------------------------------------------

// GetEstudiantesRetirados devuelve los alumnos RETIRADOS con los mismos
// filtros que la lista de activos.
//
// Los filtros se aplican EN SQL (como en el original): los numéricos solo
// cuentan si son > 0 y el sexo solo si no viene vacío.
func GetEstudiantesRetirados(conn *sql.DB, anoLectivoID, colegioID, gradoID, seccionID *int64, sexo *string) ([]EstudianteRetirado, error) {
	var (
		sqlText = "SELECT e.id, e.nombre, e.codigo, e.sexo, e.ano_lectivo_id, e.grado_id, e.seccion_id, " +
			"e.colegio_id, e.foto, r.fecha_retiro, r.motivo " +
			"FROM estudiante e " +
			"JOIN estudiante_retirado r ON r.estudiante_id = e.id " +
			"WHERE 1 = 1"
		args []any
	)
	if anoLectivoID != nil && *anoLectivoID > 0 {
		sqlText += " AND e.ano_lectivo_id = ?"
		args = append(args, *anoLectivoID)
	}
	if colegioID != nil && *colegioID > 0 {
		sqlText += " AND e.colegio_id = ?"
		args = append(args, *colegioID)
	}
	if gradoID != nil && *gradoID > 0 {
		sqlText += " AND e.grado_id = ?"
		args = append(args, *gradoID)
	}
	if seccionID != nil && *seccionID > 0 {
		sqlText += " AND e.seccion_id = ?"
		args = append(args, *seccionID)
	}
	if sexo != nil && *sexo != "" {
		sqlText += " AND e.sexo = ?"
		args = append(args, *sexo)
	}
	sqlText += " ORDER BY r.fecha_retiro DESC, e.nombre"

	rows, err := conn.Query(sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []EstudianteRetirado{}
	for rows.Next() {
		var (
			e   EstudianteRetirado
			fot sql.NullString
		)
		if err := rows.Scan(
			&e.ID, &e.Nombre, &e.Codigo, &e.Sexo, &e.AnoLectivoID,
			&e.GradoID, &e.SeccionID, &e.ColegioID, &fot,
			&e.FechaRetiro, &e.MotivoRetiro,
		); err != nil {
			return nil, err
		}
		if fot.Valid {
			v := fot.String
			e.Foto = &v
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetStudentImpact cuenta las notas y las asistencias de un alumno.
//
// Es lo que se le muestra al usuario antes de retirarlo ("se va a eliminar
// X notas y Y asistencias"), aunque en realidad la baja es lógica y no borra
// nada.
func GetStudentImpact(conn *sql.DB, studentID int64) (StudentImpact, error) {
	var res StudentImpact

	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM nota WHERE estudiante_id = ?", studentID,
	).Scan(&res.TotalNotas); err != nil {
		return res, err
	}
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM asistencia WHERE estudiante_id = ?", studentID,
	).Scan(&res.TotalAsistencias); err != nil {
		return res, err
	}
	return res, nil
}

// GetSecundariaColegios lista los colegios de tipo 'Secundaria'.
func GetSecundariaColegios(conn *sql.DB) ([]ColegioInfo, error) {
	rows, err := conn.Query("SELECT id, nombre, tipo FROM colegio WHERE tipo = 'Secundaria' ORDER BY nombre")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ColegioInfo{}
	for rows.Next() {
		var c ColegioInfo
		if err := rows.Scan(&c.ID, &c.Nombre, &c.Tipo); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Promoción
// ---------------------------------------------------------------------------

// promoStudent es la fila mínima de un alumno que se va a promover.
type promoStudent struct {
	ID        int64
	Nombre    string
	Codigo    string
	Sexo      string
	GradoID   int64
	SeccionID int64
	ColegioID int64
	Foto      *string
}

// PromoteStudents promueve los alumnos de un año lectivo al siguiente.
//
// Devuelve cuántos fueron promovidos, cuántos quedaron graduados (los que no
// tienen grado siguiente: los de 11mo grado) y los que quedaron pendientes
// de destino (6to grado de Primaria cuando hay más de un colegio
// Secundaria).
//
// `colegioDestinoMap` es el mapa colegio origen → colegio destino que manda
// el frontend cuando el usuario elige el colegio de los 6to grados.
func PromoteStudents(conn *sql.DB, fromAnoID, toAnoID int64, colegioDestinoMap map[int64]int64) (*PromoteResult, error) {
	if fromAnoID == toAnoID {
		return nil, errors.New("Los años deben ser diferentes")
	}

	gradeMap, err := getGradeOrderMap(conn)
	if err != nil {
		return nil, err
	}
	if len(gradeMap) == 0 {
		return nil, errors.New("No hay grados definidos")
	}

	// Colegios de tipo Secundaria (destino de los 6to de Primaria).
	secundariaColegios, err := GetSecundariaColegios(conn)
	if err != nil {
		return nil, err
	}

	// Grado 7mo: destino de los 6to que migran a Secundaria.
	grado7moID, err := getGrado7moID(conn)
	if err != nil {
		return nil, err
	}

	// Alumnos del año origen (solo los activos: los retirados no se promovem).
	students, err := getPromoStudents(conn, fromAnoID)
	if err != nil {
		return nil, err
	}

	tx, err := conn.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res := &PromoteResult{PendingSixthGraders: []PendingSixthGrader{}}

	for _, st := range students {
		gradoNum, err := getGradeNumber(tx, st.GradoID)
		if err != nil {
			return nil, err
		}
		colegioTipo, err := getColegioTipo(tx, st.ColegioID)
		if err != nil {
			return nil, err
		}

		// ── Caso especial: 6to grado en colegio Primaria → Secundaria ─────
		if gradoNum != nil && *gradoNum == 6 && colegioTipo == "Primaria" {
			if len(secundariaColegios) == 0 {
				// No hay colegio Secundaria: se queda en el año origen.
				res.Graduated++
				continue
			}

			// Determinar el colegio destino.
			var destinoID *int64
			if colegioDestinoMap != nil {
				if v, ok := colegioDestinoMap[st.ColegioID]; ok {
					destinoID = &v
				}
			} else if len(secundariaColegios) == 1 {
				// Solo 1 colegio Secundaria: se migra automáticamente.
				id := secundariaColegios[0].ID
				destinoID = &id
			} else {
				// Varios colegios Secundaria: el frontend tiene que elegir.
				origen, err := getColegioNombre(tx, st.ColegioID)
				if err != nil {
					return nil, err
				}
				res.PendingSixthGraders = append(res.PendingSixthGraders, PendingSixthGrader{
					EstudianteID:        st.ID,
					Nombre:              st.Nombre,
					ColegioOrigenID:     st.ColegioID,
					ColegioOrigenNombre: origen,
				})
				continue
			}

			if destinoID == nil {
				res.Graduated++
				continue
			}

			// El destino es el 7mo grado; si no existe, el siguiente del mapa.
			var nextGradeID int64
			if grado7moID != nil {
				nextGradeID = *grado7moID
			} else {
				v, ok := gradeMap[st.GradoID]
				if !ok {
					res.Graduated++
					continue
				}
				nextGradeID = v
			}

			if err := promoteStudentTx(tx, st, toAnoID, nextGradeID, *destinoID); err != nil {
				return nil, err
			}
			res.Promoted++
			continue
		}

		// ── Caso normal: siguiente grado en el mismo colegio ───────────────
		if nextGradeID, ok := gradeMap[st.GradoID]; ok {
			if err := promoteStudentTx(tx, st, toAnoID, nextGradeID, st.ColegioID); err != nil {
				return nil, err
			}
			res.Promoted++
		} else {
			// No hay grado siguiente (11mo grado): queda graduado.
			res.Graduated++
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return res, nil
}

// promoteStudentTx clona un alumno al año destino con su grado y colegio
// destino, copiando notas y asistencias con SQL, y libera el `codigo`
// (UNIQUE) del original.
//
// Secuencia (dentro de la transacción del caller):
//
//  1. INSERT del clon con un código temporal (el original todavía existe y
//     `codigo` es UNIQUE).
//  2. INSERT … SELECT de las notas y las asistencias del original al clon.
//  3. DELETE del original: sus notas y asistencias se van por
//     `ON DELETE CASCADE` (las copias ya están a salvo con el id nuevo).
//  4. UPDATE del clon para que recupere el código de negocio original.
func promoteStudentTx(tx *sql.Tx, st promoStudent, toAnoID, gradeID, colegioID int64) error {
	tempCodigo := fmt.Sprintf("__promo_%d_%d__", st.ID, toAnoID)

	res, err := tx.Exec(
		"INSERT INTO estudiante (nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id, foto, updated_at) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, ?, datetime('now'))",
		st.Nombre, tempCodigo, st.Sexo, toAnoID, gradeID, st.SeccionID, colegioID, st.Foto,
	)
	if err != nil {
		return err
	}
	newID, err := res.LastInsertId()
	if err != nil {
		return err
	}

	// Notas: se copian tal cual (el `updated_at` se sella de nuevo).
	if _, err := tx.Exec(
		"INSERT INTO nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id, valor, updated_at) "+
			"SELECT ?, criterio_id, corte_evaluativo_id, asignatura_id, valor, datetime('now') FROM nota WHERE estudiante_id = ?",
		newID, st.ID,
	); err != nil {
		return err
	}

	// Asistencias: idem.
	if _, err := tx.Exec(
		"INSERT INTO asistencia (estudiante_id, fecha, estado, observacion, updated_at) "+
			"SELECT ?, fecha, estado, observacion, datetime('now') FROM asistencia WHERE estudiante_id = ?",
		newID, st.ID,
	); err != nil {
		return err
	}

	// El original sale de la base (arrastra sus notas/asistencias por CASCADE).
	if _, err := tx.Exec("DELETE FROM estudiante WHERE id = ?", st.ID); err != nil {
		return err
	}

	// El clon recupera el código de negocio original (la clave que usa el sync).
	if _, err := tx.Exec(
		"UPDATE estudiante SET codigo = ?, updated_at = datetime('now') WHERE id = ?",
		st.Codigo, newID,
	); err != nil {
		return err
	}
	return nil
}

// ---------------------------------------------------------------------------
// Helpers de la promoción (espejo de las funciones privadas del Rust)
// ---------------------------------------------------------------------------

// querier abstracts a `*sql.DB` y a `*sql.Tx` para los helpers que se usan
// dentro y fuera de la transacción.
type querier interface {
	QueryRow(query string, args ...any) *sql.Row
}

// getGradeNumber saca el número del nombre del grado.
//
// "1er grado" → 1, "11mo grado" → 11, "7º grado" → 7.
// Es el mismo parseo del Rust: se saca " grado" y "Grado" del nombre y se
// toman los dígitos iniciales.
func getGradeNumber(q querier, gradoID int64) (*int64, error) {
	var nombre sql.NullString
	err := q.QueryRow("SELECT nombre FROM grado WHERE id = ?", gradoID).Scan(&nombre)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !nombre.Valid {
		return nil, nil
	}
	n, ok := parseGradeNumber(nombre.String)
	if !ok {
		return nil, nil
	}
	num := int64(n)
	return &num, nil
}

// NOTA: el parseo del nombre del grado ("1er grado" → 1, "11mo grado" → 11)
// vive en `parseGradeNumber` (internal/db/migrate.go): es el mismo que usa
// el original en Rust.

// getColegioTipo devuelve el tipo del colegio ("Primaria", "Secundaria", …).
// Si el colegio no existe, el Rust devuelve "Primaria" (unwrap_or_else).
func getColegioTipo(q querier, colegioID int64) (string, error) {
	var tipo sql.NullString
	err := q.QueryRow("SELECT tipo FROM colegio WHERE id = ?", colegioID).Scan(&tipo)
	if errors.Is(err, sql.ErrNoRows) {
		return "Primaria", nil
	}
	if err != nil {
		return "", err
	}
	if !tipo.Valid {
		return "Primaria", nil
	}
	return tipo.String, nil
}

// getColegioNombre devuelve el nombre del colegio ("" si no existe).
func getColegioNombre(q querier, colegioID int64) (string, error) {
	var nombre string
	err := q.QueryRow("SELECT nombre FROM colegio WHERE id = ?", colegioID).Scan(&nombre)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return nombre, nil
}

// getGradeOrderMap arma el mapa grado → grado siguiente.
//
// Se toman TODOS los grados, se les saca el número del nombre, se ordenan por
// número y cada grado apunta al siguiente de la lista. El último (11mo) no
// tiene siguiente: por eso sus alumnos quedan "graduados".
func getGradeOrderMap(conn *sql.DB) (map[int64]int64, error) {
	rows, err := conn.Query("SELECT id, nombre FROM grado ORDER BY nombre")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type numbered struct {
		id int64
		n  int64
	}
	list := []numbered{}
	for rows.Next() {
		var id int64
		var nombre string
		if err := rows.Scan(&id, &nombre); err != nil {
			return nil, err
		}
		if n, ok := parseGradeNumber(nombre); ok {
			list = append(list, numbered{id: id, n: int64(n)})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sort.SliceStable(list, func(i, j int) bool { return list[i].n < list[j].n })

	m := map[int64]int64{}
	for i := 0; i+1 < len(list); i++ {
		m[list[i].id] = list[i+1].id
	}
	return m, nil
}

// getGrado7moID busca el grado 7mo (destino de los 6to que migran a
// Secundaria). Acepta "7mo grado" y "7º grado".
func getGrado7moID(conn *sql.DB) (*int64, error) {
	var id int64
	err := conn.QueryRow(
		"SELECT id FROM grado WHERE nombre LIKE '7mo%' OR nombre LIKE '7º%' LIMIT 1",
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// getPromoStudents lista los alumnos activos del año origen.
func getPromoStudents(conn *sql.DB, fromAnoID int64) ([]promoStudent, error) {
	rows, err := conn.Query(
		"SELECT e.id, e.nombre, e.codigo, e.sexo, e.grado_id, e.seccion_id, e.colegio_id, e.foto "+
			"FROM estudiante_activo e "+
			"JOIN grado g ON e.grado_id = g.id "+
			"WHERE e.ano_lectivo_id = ?",
		fromAnoID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []promoStudent{}
	for rows.Next() {
		var (
			st  promoStudent
			fot sql.NullString
		)
		if err := rows.Scan(
			&st.ID, &st.Nombre, &st.Codigo, &st.Sexo,
			&st.GradoID, &st.SeccionID, &st.ColegioID, &fot,
		); err != nil {
			return nil, err
		}
		if fot.Valid {
			v := fot.String
			st.Foto = &v
		}
		out = append(out, st)
	}
	return out, rows.Err()
}
