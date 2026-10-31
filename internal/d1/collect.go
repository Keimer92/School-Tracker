package d1

// Payload del push: datos locales modificados desde `since` + borrados
// pendientes.
//
// Transcripción de `collect_local_data_since`, `collect_pending_deletions`,
// `pk_part`, `row_recent_key` y `clear_all_pending_deletions` de `d1.rs`.

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Row es una fila de una tabla, como mapa columna → valor JSON.
type Row map[string]any

// Deletion es un tombstone: `{"tabla": ..., "pk": [...]}`.
//
// El `pk` lleva los valores EN ORDEN (el de `PKCols`), que es como el worker
// los usa para armar el `DELETE` y el `sync_tombstone`.
type Deletion struct {
	Tabla string `json:"tabla"`
	PK    []any  `json:"pk"`
}

// Tablas de tombstones pendientes (las 7 del Rust).
var tablasPendingDeletions = []string{
	"sync_pending_deletions",
	"sync_pending_deletions_asistencia",
	"sync_pending_deletions_nota",
	"sync_pending_deletions_grado_asignatura",
	"sync_pending_deletions_colegio_asignatura",
	"sync_pending_deletions_colegio_grado",
	"sync_pending_deletions_instrumento_plantilla",
	"sync_pending_deletions_estudiante",
}

// CollectLocalDataSince arma el `data` del push: todas las filas de las tablas
// sincronizables con `updated_at > since`, EXCLUYENDO las recién bajadas por
// un pull anterior (anti-rebote).
//
// `recent` es el conjunto de claves "tabla|pk|updated_at" que ya vinieron de
// la nube: esas filas no se re-msuben hasta que se modifiquen localmente.
func CollectLocalDataSince(conn *sql.DB, since string, recent map[string]bool) (map[string][]Row, error) {
	out := map[string][]Row{}
	for _, table := range Tablas {
		// NOTA: sin filtro por device_id (no todas las tablas locales lo
		// tienen). El bucle de re-relevo ya está cortado aguas arriba: el worker
		// re-sella updated_at con su reloj y los cursores (pull=servidor,
		// push=local) garantizan que una fila aplicada por pull quede fuera del
		// siguiente push.
		//
		// `table` viene de `Tablas` (lista fija), nunca de entrada del usuario.
		var (
			rows *sql.Rows
			err  error
		)
		if table == "asistencia" {
			// `estudiante_codigo` no es una columna de la tabla: es la identidad
			// de la fila EN LA NUBE (ver `PKCols`). El worker la usa para
			// re-escribir `estudiante_id` con su id canónico, y el anti-rebote la
			// usa para que una fila bajada no se re-envíe desde otro dispositivo.
			rows, err = conn.Query(
				"SELECT a.*, e.codigo AS estudiante_codigo FROM asistencia a "+
					"LEFT JOIN estudiante e ON e.id = a.estudiante_id "+
					"WHERE a.updated_at > ?", since)
		} else {
			rows, err = conn.Query("SELECT * FROM "+table+" WHERE updated_at > ?", since)
		}
		if err != nil {
			return nil, fmt.Errorf("Error query %s: %w", table, err)
		}
		list, err := scanRows(rows)
		if err != nil {
			return nil, fmt.Errorf("Error query %s: %w", table, err)
		}
		filtradas := make([]Row, 0, len(list))
		for _, r := range list {
			// Excluir filas recién pulladas y aún sin modificación local:
			// evita re-relevar datos ajenos (bucle de sincronización).
			if recent[RowRecentKey(table, r)] {
				continue
			}
			filtradas = append(filtradas, r)
		}
		out[table] = filtradas
	}
	return out, nil
}

// scanRows convierte un *sql.Rows en filas `Row` (con valores JSON).
func scanRows(rows *sql.Rows) ([]Row, error) {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []Row{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := Row{}
		for i, c := range cols {
			m[c] = sqlValueToJSON(vals[i])
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// CollectPendingDeletions arma la lista `deletions` del push con los
// tombstones pendientes locales.
//
// Cada familia de tombstones vive en SU tabla (5 con PK distintas): las
// compuestas no pueden ir en `sync_pending_deletions` (que es `(tabla, id)`).
func CollectPendingDeletions(conn *sql.DB) ([]Deletion, error) {
	deletions := []Deletion{}

	// Genérica: (tabla, registro_id) → pk [id].
	rows, err := conn.Query("SELECT tabla, registro_id FROM sync_pending_deletions")
	if err != nil {
		return nil, err
	}
	genericas, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	for _, r := range genericas {
		tabla, _ := r["tabla"].(string)
		// `instrumento_plantilla` migró a su propia tabla (borrado por nombre);
		// una fila legada acá enviaría un tombstone por id (incorrecto).
		if tabla == "instrumento_plantilla" {
			continue
		}
		// `estudiante` también: su borrado viaja por `codigo` (ver la tabla
		// `sync_pending_deletions_estudiante`). Una fila legada acá mandaría un
		// tombstone por id local, que en la nube no borraba nada (la fila
		// remota tenía el id de otro dispositivo).
		if tabla == "estudiante" {
			continue
		}
		deletions = append(deletions, Deletion{Tabla: tabla, PK: []any{r["registro_id"]}})
	}

	// Estudiante: pk [codigo]. La clave de negocio del estudiante (el mismo en
	// todos los dispositivos), no su id local.
	rows, err = conn.Query("SELECT codigo FROM sync_pending_deletions_estudiante")
	if err != nil {
		return nil, err
	}
	estudiantes, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	for _, r := range estudiantes {
		codigo, _ := r["codigo"].(string)
		if codigo == "" {
			continue
		}
		deletions = append(deletions, Deletion{Tabla: "estudiante", PK: []any{codigo}})
	}

	// Asistencia: (codigo del estudiante, fecha). El `estudiante_id` local solo
	// vale en este dispositivo; en la nube y en los demás equipos el alumno se
	// identifica por su `codigo` (igual que `estudiante`). Las filas registradas
	// por versiones anteriores no traen codigo: se manda el id, que es exacto
	// para borrar lo que ESTE equipo escribió.
	rows, err = conn.Query(
		"SELECT estudiante_id, fecha, codigo FROM sync_pending_deletions_asistencia")
	if err != nil {
		return nil, err
	}
	asis, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	for _, r := range asis {
		pk := []any{r["estudiante_id"], r["fecha"]}
		if codigo, _ := r["codigo"].(string); codigo != "" {
			pk = []any{codigo, r["fecha"]}
		}
		deletions = append(deletions, Deletion{Tabla: "asistencia", PK: pk})
	}

	// Nota: (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id).
	rows, err = conn.Query(
		"SELECT estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id " +
			"FROM sync_pending_deletions_nota")
	if err != nil {
		return nil, err
	}
	notas, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	for _, r := range notas {
		deletions = append(deletions, Deletion{
			Tabla: "nota",
			PK: []any{
				r["estudiante_id"], r["criterio_id"],
				r["corte_evaluativo_id"], r["asignatura_id"],
			},
		})
	}

	// grado_asignatura: (grado_id, asignatura_id).
	rows, err = conn.Query("SELECT grado_id, asignatura_id FROM sync_pending_deletions_grado_asignatura")
	if err != nil {
		return nil, err
	}
	gas, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	for _, r := range gas {
		deletions = append(deletions, Deletion{
			Tabla: "grado_asignatura",
			PK:    []any{r["grado_id"], r["asignatura_id"]},
		})
	}

	// colegio_asignatura: (colegio_id, asignatura_id).
	rows, err = conn.Query("SELECT colegio_id, asignatura_id FROM sync_pending_deletions_colegio_asignatura")
	if err != nil {
		return nil, err
	}
	cas, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	for _, r := range cas {
		deletions = append(deletions, Deletion{
			Tabla: "colegio_asignatura",
			PK:    []any{r["colegio_id"], r["asignatura_id"]},
		})
	}

	// colegio_grado: (colegio_id, grado_id).
	rows, err = conn.Query("SELECT colegio_id, grado_id FROM sync_pending_deletions_colegio_grado")
	if err != nil {
		return nil, err
	}
	cgs, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	for _, r := range cgs {
		deletions = append(deletions, Deletion{
			Tabla: "colegio_grado",
			PK:    []any{r["colegio_id"], r["grado_id"]},
		})
	}

	// Plantillas: el borrado viaja por `nombre`.
	rows, err = conn.Query("SELECT nombre FROM sync_pending_deletions_instrumento_plantilla")
	if err != nil {
		return nil, err
	}
	plantillas, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	for _, r := range plantillas {
		deletions = append(deletions, Deletion{
			Tabla: "instrumento_plantilla",
			PK:    []any{r["nombre"]},
		})
	}

	return deletions, nil
}

// ClearAllPendingDeletions borra los tombstones pendientes.
//
// ⚠️ SOLO se llama si el push NO fue omitido: si el push se saltó (freno de
// reintentos), esas bajas no llegaron a la nube y borrarlas de la lista local
// las perdería para siempre.
func ClearAllPendingDeletions(exec execer) error {
	for _, t := range tablasPendingDeletions {
		if _, err := exec.Exec("DELETE FROM " + t); err != nil {
			return err
		}
	}
	return nil
}

// execer es lo mínimo que necesitan las funciones que escriben (permite
// trabajar con la conexión o con una transacción).
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// ---------------------------------------------------------------------------
// Anti-rebote: claves
// ---------------------------------------------------------------------------

// PKPart arma la parte de PK canónica: "v1|v2|" (con `|` al final).
//
// Es el espejo de `pk_part` del Rust: los strings se representationan como
// JSON (con comillas) y los nulos como "null".
func PKPart(table string, row Row) string {
	var b strings.Builder
	for _, c := range PKCols(table) {
		b.WriteString(jsonValueString(row[c]))
		b.WriteByte('|')
	}
	return b.String()
}

// RowRecentKey es la clave completa del anti-rebote: "tabla|pk|updated_at".
func RowRecentKey(table string, row Row) string {
	ua, _ := row["updated_at"].(string)
	return table + "|" + PKPart(table, row) + "|" + ua
}

// ---------------------------------------------------------------------------
// Conversión de valores
// ---------------------------------------------------------------------------

// sqlValueToJSON convierte un valor de SQLite a su equivalente JSON.
func sqlValueToJSON(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case int64:
		return json.Number(strconv.FormatInt(x, 10))
	case float64:
		return json.Number(strconv.FormatFloat(x, 'g', -1, 64))
	case bool:
		if x {
			return int64(1)
		}
		return int64(0)
	case []byte:
		// El Rust convertía los blobs en null.
		return nil
	case string:
		return x
	case time.Time:
		return x.UTC().Format("2006-01-02 15:04:05")
	default:
		return nil
	}
}

// jsonValueString representa un valor JSON como texto (para armar las claves
// del anti-rebote). Espejo de `Value::to_string()` del Rust.
func jsonValueString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		raw, err := json.Marshal(x)
		if err != nil {
			return x
		}
		return string(raw)
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		raw, err := json.Marshal(x)
		if err != nil {
			return fmt.Sprintf("%v", x)
		}
		return string(raw)
	}
}

// sqliteValue convierte un valor JSON a un valor aceptable por SQLite.
//
// Espejo de `sqlite_value_to_json` del Rust (que hacía el camino inverso):
// null → NULL, bool → 0/1, número entero → INTEGER, número real → REAL,
// texto → TEXT, y cualquier otra cosa → NULL.
func sqliteValue(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case bool:
		if x {
			return int64(1)
		}
		return int64(0)
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		if f, err := x.Float64(); err == nil {
			return f
		}
		return nil
	case float64:
		if i := int64(x); float64(i) == x {
			return i
		}
		return x
	case int64:
		return x
	case int:
		return int64(x)
	case string:
		return x
	default:
		return nil
	}
}
