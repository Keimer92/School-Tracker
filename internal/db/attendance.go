package db

// Consultas de ASISTENCIA, transcritas del proyecto original en Rust
// (`src-tauri/src/db.rs`, sección "Asistencia").
//
// Reglas heredadas que se respetan acá:
//   - `asistencia` tiene UNIQUE(estudiante_id, fecha): los guardados son
//     UPSERT (ON CONFLICT), nunca INSERT a secas.
//   - TODO borrado deja un "tombstone" en `sync_pending_deletions_asistencia`
//     DENTRO de la MISMA transacción que el DELETE (si no, el borrado nunca
//     viaja a la nube). Es el GOTCHA #1 del proyecto.
//   - La consulta de "grados/secciones sin asistencia" tiene UNA sola
//     implementación (la usan el comando y la alarma nativa del original);
//     acá también: `GradosSeccionesSinAsistencia`.
//
// Los nombres JSON de las respuestas son EXACTAMENTE los que produce Rust:
// `DiaSinClase` NO tiene `rename_all` (va en snake_case) mientras que
// `ColegioDiasAsistencia` y `MonthlyPctItem` sí lo tienen (camelCase).

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Tipos de respuesta (espejo de los `struct` de `db.rs`)
// ---------------------------------------------------------------------------

// AsistenciaEstudiante = `AsistenciaEstudiante` (camelCase, pero todos los
// campos son de una palabra, así que el nombre no cambia).
type AsistenciaEstudiante struct {
	ID          int64   `json:"id"`
	Nombre      string  `json:"nombre"`
	Codigo      string  `json:"codigo"`
	Sexo        string  `json:"sexo"`
	Estado      *string `json:"estado"`
	Observacion string  `json:"observacion"`
}

// AsistenciaEstudianteDia = `AsistenciaEstudianteDia`.
type AsistenciaEstudianteDia struct {
	Fecha       string  `json:"fecha"`
	Estado      *string `json:"estado"`
	Observacion *string `json:"observacion"`
}

// AsistenciaEstudianteMulti = `AsistenciaEstudianteMulti`.
type AsistenciaEstudianteMulti struct {
	ID     int64                     `json:"id"`
	Nombre string                    `json:"nombre"`
	Codigo string                    `json:"codigo"`
	Sexo   string                    `json:"sexo"`
	Dias   []AsistenciaEstudianteDia `json:"dias"`
}

// AsistenciaReporteItem = `AsistenciaReporteItem`.
//
// `fechas`    → "YYYY-MM-DD:ESTADO"
// `observaciones` → "YYYY-MM-DD:OBSERVACION"
type AsistenciaReporteItem struct {
	ID            int64    `json:"id"`
	Nombre        string   `json:"nombre"`
	Sexo          string   `json:"sexo"`
	Fechas        []string `json:"fechas"`
	Observaciones []string `json:"observaciones"`
}

// MonthlyPctItem = `MonthlyPctItem` (camelCase: `estudiante_id` → `estudianteId`).
type MonthlyPctItem struct {
	EstudianteID int64   `json:"estudianteId"`
	Pct          float64 `json:"pct"`
}

// DiaSinClase = `DiaSinClase`.
//
// ⚠️ OJO: en Rust este struct NO tiene `#[serde(rename_all = "camelCase")]`:
// los campos salen en SNAKE_CASE (`colegio_id`, `grado_id`, `seccion_id`).
type DiaSinClase struct {
	ID          int64  `json:"id"`
	ColegioID   int64  `json:"colegio_id"`
	GradoID     *int64 `json:"grado_id"`
	SeccionID   *int64 `json:"seccion_id"`
	Fecha       string `json:"fecha"`
	Descripcion string `json:"descripcion"`
}

// ColegioDiasAsistencia = `ColegioDiasAsistencia` (camelCase:
// `colegio_id` → `colegioId`).
type ColegioDiasAsistencia struct {
	ColegioID int64 `json:"colegioId"`
	Lunes     bool  `json:"lunes"`
	Martes    bool  `json:"martes"`
	Miercoles bool  `json:"miercoles"`
	Jueves    bool  `json:"jueves"`
	Viernes   bool  `json:"viernes"`
	Sabado    bool  `json:"sabado"`
	Domingo   bool  `json:"domingo"`
}

// GradoSeccionSinAsistencia = `GradoSeccionSinAsistencia`.
type GradoSeccionSinAsistencia struct {
	Grado   string `json:"grado"`
	Seccion string `json:"seccion"`
}

type DashboardAttendanceGap struct {
	ColegioID int64  `json:"colegioId"`
	Colegio   string `json:"colegio"`
	Grado     string `json:"grado"`
	Seccion   string `json:"seccion"`
}

type DashboardAttendanceReport struct {
	HasWorkingDay bool `json:"hasWorkingDay"`
	// EnPeriodoLectivo is false when the date falls outside the configured
	// school-year period. The frontend uses it to tell "it is Sunday" apart
	// from "we are outside the school-year period".
	EnPeriodoLectivo bool                     `json:"enPeriodoLectivo"`
	Gaps             []DashboardAttendanceGap `json:"gaps"`
}

// AsistenciaRecord = `AsistenciaRecord` (camelCase: `estudiante_id` →
// `estudianteId`). Es la forma de ENTRADA de `save_asistencia`.
type AsistenciaRecord struct {
	ID           *int64  `json:"id"`
	EstudianteID int64   `json:"estudianteId"`
	Fecha        string  `json:"fecha"`
	Estado       string  `json:"estado"`
	Observacion  *string `json:"observacion"`
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// nullString convierte un NULL de SQLite en un *string (nil) o en puntero al
// valor. `Option<String>` de Rust.
func nullString(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	v := ns.String
	return &v
}

// nullInt64 convierte un NULL de SQLite en un *int64 (nil) o en puntero al valor.
func nullInt64(ni sql.NullInt64) *int64 {
	if !ni.Valid {
		return nil
	}
	v := ni.Int64
	return &v
}

// parseFechaEstricta parsea "YYYY-MM-DD" igual que el `NaiveDate::parse_from_str`
// de chrono del original (que es estricto: "2024-1-2" NO se acepta).
func parseFechaEstricta(fecha string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", fecha)
	if err != nil {
		return time.Time{}, fmt.Errorf("Fecha inválida: %q", fecha)
	}
	if t.Format("2006-01-02") != fecha {
		return time.Time{}, fmt.Errorf("Fecha inválida: %q", fecha)
	}
	return t, nil
}

// weekdayColumn devuelve el nombre de la columna de `colegio_dias_asistencia`
// que corresponde al día de la semana de `fecha`.
//
// Es el helper `weekday_column` del original. Devuelve ("", false) si la fecha
// no se puede parsear.
func weekdayColumn(fecha string) (string, bool) {
	t, err := parseFechaEstricta(fecha)
	if err != nil {
		return "", false
	}
	switch t.Weekday() {
	case time.Monday:
		return "lunes", true
	case time.Tuesday:
		return "martes", true
	case time.Wednesday:
		return "miercoles", true
	case time.Thursday:
		return "jueves", true
	case time.Friday:
		return "viernes", true
	case time.Saturday:
		return "sabado", true
	case time.Sunday:
		return "domingo", true
	}
	return "", false
}

// placeholders devuelve "?,?,?" para n elementos.
func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// ---------------------------------------------------------------------------
// Lecturas
// ---------------------------------------------------------------------------

// GetAsistenciaEstudiantes = `get_asistencia_estudiantes`.
//
// `anoLectivoID` es obligatorio para el grid: cada fila de `estudiante` es una
// MATRÍCULA, así que el mismo grado/sección puede tener matrículas de varios
// años (el alumno promovido conserva la del año anterior). Sin el año, el grid
// mezclaría cursos distintos.
func GetAsistenciaEstudiantes(conn *sql.DB, fecha string, anoLectivoID, gradoID, seccionID int64, sexo *string) ([]AsistenciaEstudiante, error) {
	query := `SELECT e.id, e.nombre, COALESCE(NULLIF(e.codigo_base, ''), e.codigo), e.sexo,
	                 a.estado, COALESCE(a.observacion, '') as observacion
	          FROM estudiante_activo e
	          LEFT JOIN asistencia a ON e.id = a.estudiante_id AND a.fecha = ?
	          WHERE e.grado_id = ? AND e.seccion_id = ?`

	args := []any{fecha, gradoID, seccionID}
	if anoLectivoID > 0 {
		query += " AND e.ano_lectivo_id = ?"
		args = append(args, anoLectivoID)
	}
	if sexo != nil && *sexo != "" {
		query += " AND e.sexo = ?"
		args = append(args, *sexo)
	}
	query += " ORDER BY e.nombre"

	rows, err := conn.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("consultando asistencia de estudiantes: %w", err)
	}
	defer rows.Close()

	out := []AsistenciaEstudiante{}
	for rows.Next() {
		var (
			it  AsistenciaEstudiante
			est sql.NullString
			obs sql.NullString
		)
		if err := rows.Scan(&it.ID, &it.Nombre, &it.Codigo, &it.Sexo, &est, &obs); err != nil {
			return nil, fmt.Errorf("leyendo asistencia de estudiantes: %w", err)
		}
		it.Estado = nullString(est)
		it.Observacion = obs.String
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("leyendo asistencia de estudiantes: %w", err)
	}
	return out, nil
}

// GetAsistenciaEstudiantesRango = `get_asistencia_estudiantes_rango`.
//
// Devuelve cada estudiante con el mapa de días del rango. Igual que el grid
// diario, filtra por año cuando llega: una fila es una matrícula y el mismo
// grado/sección puede repetirse entre años.
func GetAsistenciaEstudiantesRango(conn *sql.DB, fechaInicio, fechaFin string, anoLectivoID, gradoID, seccionID int64, sexo *string) ([]AsistenciaEstudianteMulti, error) {
	sqlText := `SELECT e.id, e.nombre, COALESCE(NULLIF(e.codigo_base, ''), e.codigo), e.sexo FROM estudiante_activo e
	            WHERE e.grado_id = ? AND e.seccion_id = ?`
	args := []any{gradoID, seccionID}
	if anoLectivoID > 0 {
		sqlText += " AND e.ano_lectivo_id = ?"
		args = append(args, anoLectivoID)
	}
	if sexo != nil && *sexo != "" {
		sqlText += " AND e.sexo = ?"
		args = append(args, *sexo)
	}
	sqlText += " ORDER BY e.nombre"

	rows, err := conn.Query(sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("consultando estudiantes para el rango: %w", err)
	}
	defer rows.Close()

	type estRow struct {
		id                   int64
		nombre, codigo, sexo string
	}
	var estudiantes []estRow
	for rows.Next() {
		var e estRow
		if err := rows.Scan(&e.id, &e.nombre, &e.codigo, &e.sexo); err != nil {
			return nil, fmt.Errorf("leyendo estudiantes para el rango: %w", err)
		}
		estudiantes = append(estudiantes, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("leyendo estudiantes para el rango: %w", err)
	}
	if len(estudiantes) == 0 {
		return []AsistenciaEstudianteMulti{}, nil
	}

	ids := make([]any, 0, len(estudiantes))
	for _, e := range estudiantes {
		ids = append(ids, e.id)
	}

	asistenciaSQL := fmt.Sprintf(
		`SELECT estudiante_id, fecha, estado, COALESCE(observacion, '') FROM asistencia
		 WHERE estudiante_id IN (%s) AND fecha >= ? AND fecha <= ?
		 ORDER BY estudiante_id, fecha`, placeholders(len(ids)))

	asistenciaArgs := append(append([]any{}, ids...), fechaInicio, fechaFin)

	arows, err := conn.Query(asistenciaSQL, asistenciaArgs...)
	if err != nil {
		return nil, fmt.Errorf("consultando asistencia del rango: %w", err)
	}
	defer arows.Close()

	mapa := map[int64][]AsistenciaEstudianteDia{}
	for arows.Next() {
		var (
			id     int64
			fecha  string
			estado sql.NullString
			obs    sql.NullString
		)
		if err := arows.Scan(&id, &fecha, &estado, &obs); err != nil {
			return nil, fmt.Errorf("leyendo asistencia del rango: %w", err)
		}
		dia := AsistenciaEstudianteDia{
			Fecha:  fecha,
			Estado: nullString(estado),
		}
		if obs.Valid && obs.String != "" {
			v := obs.String
			dia.Observacion = &v
		}
		mapa[id] = append(mapa[id], dia)
	}
	if err := arows.Err(); err != nil {
		return nil, fmt.Errorf("leyendo asistencia del rango: %w", err)
	}

	out := make([]AsistenciaEstudianteMulti, 0, len(estudiantes))
	for _, e := range estudiantes {
		dias := mapa[e.id]
		if dias == nil {
			dias = []AsistenciaEstudianteDia{}
		}
		out = append(out, AsistenciaEstudianteMulti{
			ID:     e.id,
			Nombre: e.nombre,
			Codigo: e.codigo,
			Sexo:   e.sexo,
			Dias:   dias,
		})
	}
	return out, nil
}

// GetAsistenciaRango = `get_asistencia_rango`.
//
// OJO: la segunda consulta hace JOIN contra `estudiante` (NO contra la vista
// `estudiante_activo`), igual que en Rust.
//
// `anoLectivoID` filtra las matrículas del año: cada fila de `estudiante` es
// una matrícula y el mismo grado/sección se repite entre años.
func GetAsistenciaRango(conn *sql.DB, fechaInicio, fechaFin string, anoLectivoID, gradoID, seccionID int64) ([]AsistenciaReporteItem, error) {
	estSQL := `SELECT id, nombre, sexo FROM estudiante_activo
		 WHERE grado_id = ? AND seccion_id = ?`
	estArgs := []any{gradoID, seccionID}
	if anoLectivoID > 0 {
		estSQL += " AND ano_lectivo_id = ?"
		estArgs = append(estArgs, anoLectivoID)
	}
	estSQL += " ORDER BY nombre"
	rows, err := conn.Query(estSQL, estArgs...)
	if err != nil {
		return nil, fmt.Errorf("consultando estudiantes del reporte: %w", err)
	}
	defer rows.Close()

	type estRow struct {
		id           int64
		nombre, sexo string
	}
	var estudiantes []estRow
	for rows.Next() {
		var e estRow
		if err := rows.Scan(&e.id, &e.nombre, &e.sexo); err != nil {
			return nil, fmt.Errorf("leyendo estudiantes del reporte: %w", err)
		}
		estudiantes = append(estudiantes, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("leyendo estudiantes del reporte: %w", err)
	}

	arows, err := conn.Query(
		`SELECT a.estudiante_id, a.fecha, a.estado, COALESCE(a.observacion, '')
		 FROM asistencia a
		 INNER JOIN estudiante e ON a.estudiante_id = e.id
		 WHERE a.fecha >= ? AND a.fecha <= ?
		   AND e.grado_id = ? AND e.seccion_id = ?`,
		fechaInicio, fechaFin, gradoID, seccionID)
	if err != nil {
		return nil, fmt.Errorf("consultando asistencias del reporte: %w", err)
	}
	defer arows.Close()

	type asignacion struct {
		estID       int64
		fecha       string
		estado      string
		observacion string
	}
	var asignaciones []asignacion
	for arows.Next() {
		var a asignacion
		if err := arows.Scan(&a.estID, &a.fecha, &a.estado, &a.observacion); err != nil {
			return nil, fmt.Errorf("leyendo asistencias del reporte: %w", err)
		}
		asignaciones = append(asignaciones, a)
	}
	if err := arows.Err(); err != nil {
		return nil, fmt.Errorf("leyendo asistencias del reporte: %w", err)
	}

	out := make([]AsistenciaReporteItem, 0, len(estudiantes))
	for _, e := range estudiantes {
		item := AsistenciaReporteItem{
			ID:            e.id,
			Nombre:        e.nombre,
			Sexo:          e.sexo,
			Fechas:        []string{},
			Observaciones: []string{},
		}
		for _, a := range asignaciones {
			if a.estID != e.id {
				continue
			}
			item.Fechas = append(item.Fechas, fmt.Sprintf("%s:%s", a.fecha, a.estado))
			if a.observacion != "" {
				item.Observaciones = append(item.Observaciones, fmt.Sprintf("%s:%s", a.fecha, a.observacion))
			}
		}
		out = append(out, item)
	}
	return out, nil
}

// GetMonthlyAttendancePct = `get_monthly_attendance_pct`.
//
// Calcula el porcentaje de presencia del mes de `fecha` (YYYY-MM…) por
// estudiante de la sección.
func GetMonthlyAttendancePct(conn *sql.DB, gradoID, seccionID int64, fecha string) ([]MonthlyPctItem, error) {
	if len(fecha) < 7 {
		return nil, fmt.Errorf("Fecha inválida")
	}
	mes := fecha[:7]
	mesPattern := mes + "%"

	rows, err := conn.Query(
		`SELECT e.id,
		        CASE WHEN COUNT(a.id) > 0
		          THEN ROUND(CAST(SUM(CASE WHEN a.estado = 'P' THEN 1 ELSE 0 END) AS REAL) / COUNT(a.id) * 100, 1)
		          ELSE 0.0 END as pct
		 FROM estudiante_activo e
		 LEFT JOIN asistencia a ON e.id = a.estudiante_id AND a.fecha LIKE ?
		 WHERE e.grado_id = ? AND e.seccion_id = ?
		 GROUP BY e.id
		 ORDER BY e.nombre`, mesPattern, gradoID, seccionID)
	if err != nil {
		return nil, fmt.Errorf("consultando porcentaje mensual: %w", err)
	}
	defer rows.Close()

	out := []MonthlyPctItem{}
	for rows.Next() {
		var it MonthlyPctItem
		if err := rows.Scan(&it.EstudianteID, &it.Pct); err != nil {
			return nil, fmt.Errorf("leyendo porcentaje mensual: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("leyendo porcentaje mensual: %w", err)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Escrituras
// ---------------------------------------------------------------------------

// SaveAsistencia = `save_asistencia`.
//
// UPSERT sobre `UNIQUE(estudiante_id, fecha)`. El `updated_at` solo se toca si
// el estado o la observación cambiaron (copiado tal cual del original).
func SaveAsistencia(conn *sql.DB, records []AsistenciaRecord) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("iniciando transacción de asistencia: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op si ya se hizo commit

	for _, r := range records {
		if _, err := tx.Exec(
			`INSERT INTO asistencia (estudiante_id, fecha, estado, observacion)
			 VALUES (?, ?, ?, ?)
			 ON CONFLICT(estudiante_id, fecha) DO UPDATE SET
			   estado = excluded.estado,
			   observacion = excluded.observacion,
			   updated_at = CASE WHEN estado IS NOT excluded.estado OR observacion IS NOT excluded.observacion
			     THEN datetime('now') ELSE updated_at END`,
			r.EstudianteID, r.Fecha, r.Estado, r.Observacion,
		); err != nil {
			return fmt.Errorf("guardando asistencia del estudiante %d: %w", r.EstudianteID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("confirmando la asistencia: %w", err)
	}
	return nil
}

// DeleteAsistenciaBatch = `delete_asistencia_batch`.
//
// BORRADO CON TOMBSTONE: por cada registro existente se inserta en
// `sync_pending_deletions_asistencia` (estudiante_id, fecha) ANTES de
// borrarlo, y todo en la MISMA transacción. Sin esto el borrado nunca
// synchronize con la nube.
func DeleteAsistenciaBatch(conn *sql.DB, estudianteIDs []int64, fecha string) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("iniciando transacción de borrado: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op si ya se hizo commit

	for _, id := range estudianteIDs {
		var exists bool
		err := tx.QueryRow(
			"SELECT EXISTS(SELECT 1 FROM asistencia WHERE estudiante_id = ? AND fecha = ?)",
			id, fecha,
		).Scan(&exists)
		if err != nil {
			return fmt.Errorf("verificando la asistencia del estudiante %d: %w", id, err)
		}
		if !exists {
			continue
		}

		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_asistencia (estudiante_id, codigo, fecha) "+
				"SELECT ?, COALESCE((SELECT codigo FROM estudiante WHERE id = ?), ''), ?",
			id, id, fecha,
		); err != nil {
			return fmt.Errorf("registrando el borrado pendiente del estudiante %d: %w", id, err)
		}

		if _, err := tx.Exec(
			"DELETE FROM asistencia WHERE estudiante_id = ? AND fecha = ?",
			id, fecha,
		); err != nil {
			return fmt.Errorf("borrando la asistencia del estudiante %d: %w", id, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("confirmando el borrado: %w", err)
	}
	return nil
}

// DeleteAsistenciaRango = `delete_asistencia_rango`.
//
// Igual que el batch: un tombstone por cada fecha borrada, en la misma
// transacción.
func DeleteAsistenciaRango(conn *sql.DB, estudianteIDs []int64, fechaInicio, fechaFin string) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("iniciando transacción de borrado: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op si ya se hizo commit

	for _, id := range estudianteIDs {
		rows, err := tx.Query(
			"SELECT fecha FROM asistencia WHERE estudiante_id = ? AND fecha >= ? AND fecha <= ?",
			id, fechaInicio, fechaFin,
		)
		if err != nil {
			return fmt.Errorf("leyendo las asistencias del estudiante %d: %w", id, err)
		}
		var fechas []string
		for rows.Next() {
			var f string
			if err := rows.Scan(&f); err != nil {
				rows.Close()
				return fmt.Errorf("leyendo las asistencias del estudiante %d: %w", id, err)
			}
			fechas = append(fechas, f)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("leyendo las asistencias del estudiante %d: %w", id, err)
		}
		rows.Close()

		for _, f := range fechas {
			if _, err := tx.Exec(
				"INSERT INTO sync_pending_deletions_asistencia (estudiante_id, codigo, fecha) "+
					"SELECT ?, COALESCE((SELECT codigo FROM estudiante WHERE id = ?), ''), ?",
				id, id, f,
			); err != nil {
				return fmt.Errorf("registrando el borrado pendiente del estudiante %d: %w", id, err)
			}
		}

		if _, err := tx.Exec(
			"DELETE FROM asistencia WHERE estudiante_id = ? AND fecha >= ? AND fecha <= ?",
			id, fechaInicio, fechaFin,
		); err != nil {
			return fmt.Errorf("borrando la asistencia del estudiante %d: %w", id, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("confirmando el borrado: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Días sin clases
// ---------------------------------------------------------------------------

// GetDiasSinClases = `get_dias_sin_clases`.
//
// Devuelve los días sin clases que aplican a una sección de un grado dentro de
// un rango (incluye las marcas a nivel colegio, con grado_id/seccion_id NULL).
func GetDiasSinClases(conn *sql.DB, colegioID int64, gradoID, seccionID *int64, fechaInicio, fechaFin string) ([]DiaSinClase, error) {
	rows, err := conn.Query(
		`SELECT id, colegio_id, grado_id, seccion_id, fecha, descripcion
		 FROM dia_sin_clases
		 WHERE colegio_id = ?1 AND fecha >= ?2 AND fecha <= ?3
		   AND ((grado_id IS NULL AND seccion_id IS NULL)
		        OR (grado_id IS ?4 AND seccion_id IS ?5))
		 ORDER BY fecha`,
		colegioID, fechaInicio, fechaFin, gradoID, seccionID)
	if err != nil {
		return nil, fmt.Errorf("consultando los días sin clases: %w", err)
	}
	defer rows.Close()

	out := []DiaSinClase{}
	for rows.Next() {
		var (
			it  DiaSinClase
			g   sql.NullInt64
			s   sql.NullInt64
			des sql.NullString
		)
		if err := rows.Scan(&it.ID, &it.ColegioID, &g, &s, &it.Fecha, &des); err != nil {
			return nil, fmt.Errorf("leyendo los días sin clases: %w", err)
		}
		it.GradoID = nullInt64(g)
		it.SeccionID = nullInt64(s)
		it.Descripcion = des.String
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("leyendo los días sin clases: %w", err)
	}
	return out, nil
}

// SetDiasSinClases = `set_dias_sin_clases`.
//
// `gradoID`/`seccionID` = nil → marca a nivel colegio; con valores → solo esa
// sección de ese grado. Al desmarcar elimina las filas del alcance indicado y
// registra los borrados en `sync_pending_deletions` (tabla `dia_sin_clases`).
func SetDiasSinClases(conn *sql.DB, colegioID int64, gradoID, seccionID *int64, fechas []string, descripcion string, activo bool) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("iniciando transacción de días sin clases: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op si ya se hizo commit

	if activo {
		for _, fecha := range fechas {
			if _, err := tx.Exec(
				`INSERT INTO dia_sin_clases (colegio_id, grado_id, seccion_id, fecha, descripcion, updated_at)
				 VALUES (?, ?, ?, ?, ?, datetime('now'))
				 ON CONFLICT(colegio_id, IFNULL(grado_id, 0), IFNULL(seccion_id, 0), fecha) DO UPDATE SET
				   descripcion = excluded.descripcion,
				   updated_at = excluded.updated_at`,
				colegioID, gradoID, seccionID, fecha, descripcion,
			); err != nil {
				return fmt.Errorf("Error marcando %s: %w", fecha, err)
			}
		}
	} else {
		for _, fecha := range fechas {
			rows, err := tx.Query(
				`SELECT id FROM dia_sin_clases
				 WHERE colegio_id = ?1 AND fecha = ?2
				   AND grado_id IS ?3 AND seccion_id IS ?4`,
				colegioID, fecha, gradoID, seccionID)
			if err != nil {
				return fmt.Errorf("buscando el día sin clases %s: %w", fecha, err)
			}
			var ids []int64
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return fmt.Errorf("buscando el día sin clases %s: %w", fecha, err)
				}
				ids = append(ids, id)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return fmt.Errorf("buscando el día sin clases %s: %w", fecha, err)
			}
			rows.Close()

			for _, id := range ids {
				if _, err := tx.Exec(
					"INSERT INTO sync_pending_deletions (tabla, registro_id) VALUES ('dia_sin_clases', ?)",
					id,
				); err != nil {
					return fmt.Errorf("registrando el borrado pendiente del día sin clases %d: %w", id, err)
				}
				if _, err := tx.Exec("DELETE FROM dia_sin_clases WHERE id = ?", id); err != nil {
					return fmt.Errorf("borrando el día sin clases %d: %w", id, err)
				}
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("confirmando los días sin clases: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Días de clase por colegio
// ---------------------------------------------------------------------------

// GetColegioDiasAsistencia = `get_colegio_dias_asistencia`.
//
// Si el colegio no tiene fila guardada, se devuelve el default del asistente
// de Welcome: lunes a viernes.
func GetColegioDiasAsistencia(conn *sql.DB, colegioID int64) (ColegioDiasAsistencia, error) {
	var (
		cfg                                                        ColegioDiasAsistencia
		lunes, martes, miercoles, jueves, viernes, sabado, domingo int
	)
	err := conn.QueryRow(
		`SELECT colegio_id, lunes, martes, miercoles, jueves, viernes, sabado, domingo
		 FROM colegio_dias_asistencia
		 WHERE colegio_id = ?`, colegioID,
	).Scan(&cfg.ColegioID, &lunes, &martes, &miercoles, &jueves, &viernes, &sabado, &domingo)
	if err == nil {
		cfg.Lunes = lunes != 0
		cfg.Martes = martes != 0
		cfg.Miercoles = miercoles != 0
		cfg.Jueves = jueves != 0
		cfg.Viernes = viernes != 0
		cfg.Sabado = sabado != 0
		cfg.Domingo = domingo != 0
		return cfg, nil
	}
	if err != sql.ErrNoRows {
		return cfg, fmt.Errorf("consultando los días de asistencia del colegio: %w", err)
	}

	// Sin fila guardada, el colegio trabaja de lunes a viernes.
	return ColegioDiasAsistencia{
		ColegioID: colegioID,
		Lunes:     true,
		Martes:    true,
		Miercoles: true,
		Jueves:    true,
		Viernes:   true,
		Sabado:    false,
		Domingo:   false,
	}, nil
}

// SaveColegioDiasAsistencia = `save_colegio_dias_asistencia`.
func SaveColegioDiasAsistencia(conn *sql.DB, config ColegioDiasAsistencia) error {
	_, err := conn.Exec(
		`INSERT INTO colegio_dias_asistencia (colegio_id, lunes, martes, miercoles, jueves, viernes, sabado, domingo)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(colegio_id) DO UPDATE SET
		   lunes = excluded.lunes,
		   martes = excluded.martes,
		   miercoles = excluded.miercoles,
		   jueves = excluded.jueves,
		   viernes = excluded.viernes,
		   sabado = excluded.sabado,
		   domingo = excluded.domingo,
		   updated_at = datetime('now')`,
		config.ColegioID, b(config.Lunes), b(config.Martes), b(config.Miercoles),
		b(config.Jueves), b(config.Viernes), b(config.Sabado), b(config.Domingo),
	)
	if err != nil {
		return fmt.Errorf("guardando los días de asistencia del colegio: %w", err)
	}
	return nil
}

// b convierte un bool en 0/1 (SQLite no tiene booleanos).
func b(v bool) int {
	if v {
		return 1
	}
	return 0
}

// ---------------------------------------------------------------------------
// Grados/secciones sin asistencia
// ---------------------------------------------------------------------------

// GradosSeccionesSinAsistencia es la ÚNICA implementación de esta consulta
// (en Rust: `grados_secciones_sin_asistencia`, que comparten el comando
// Tauri y el receiver de alarma vía JNI).
//
// Devuelve los grados/secciones con estudiantes que aún no tienen asistencia
// en la fecha, considerando solo colegios laborables ese día y los filtros
// opcionales (lista vacía = todos).
func GradosSeccionesSinAsistencia(conn *sql.DB, colegios, grados, secciones []int64, fecha string) ([]GradoSeccionSinAsistencia, error) {
	column, ok := weekdayColumn(fecha)
	if !ok {
		return []GradoSeccionSinAsistencia{}, nil
	}

	// Fuera del periodo lectivo (enero, diciembre, vacaciones) NO se pide
	// asistencia de nadie. Es el filtro que evita que la app insista en
	// meses que no son lectivos.
	//
	// `AnioLectivoEnPeriodo` looks up the period of the date's CALENDAR YEAR
	// (not the active one). A year without a configured period restricts
	// nothing.
	enPeriodo, err := AnioLectivoEnPeriodo(conn, fecha)
	if err != nil {
		return nil, err
	}
	if !enPeriodo {
		return []GradoSeccionSinAsistencia{}, nil
	}

	// Colegios laborables el día de la fecha (los demás no se avisan).
	colegiosLaborables, err := colegiosLaborables(conn, colegios, column)
	if err != nil {
		return nil, err
	}
	if len(colegiosLaborables) == 0 {
		return []GradoSeccionSinAsistencia{}, nil
	}

	var (
		whereParts []string
		args       []any
	)

	whereParts = append(whereParts, fmt.Sprintf("e.colegio_id IN (%s)", placeholders(len(colegiosLaborables))))
	for _, c := range colegiosLaborables {
		args = append(args, c)
	}
	if len(grados) > 0 {
		whereParts = append(whereParts, fmt.Sprintf("e.grado_id IN (%s)", placeholders(len(grados))))
		for _, g := range grados {
			args = append(args, g)
		}
	}
	if len(secciones) > 0 {
		whereParts = append(whereParts, fmt.Sprintf("e.seccion_id IN (%s)", placeholders(len(secciones))))
		for _, s := range secciones {
			args = append(args, s)
		}
	}

	whereParts = append(whereParts, "e.ano_lectivo_id = (SELECT id FROM ano_lectivo WHERE activo = 1)")

	// Días sin clases: una marca a nivel colegio cubre todas sus secciones; una
	// marca con grado+sección cubre SOLO esa sección (las secciones son un
	// catálogo compartido, por eso se exige también el grado).
	whereParts = append(whereParts, `NOT EXISTS (
		SELECT 1 FROM dia_sin_clases dsc
		WHERE dsc.colegio_id = e.colegio_id
		  AND dsc.fecha = ?
		  AND (
			(dsc.grado_id IS NULL AND dsc.seccion_id IS NULL)
			OR (dsc.grado_id = e.grado_id AND dsc.seccion_id = e.seccion_id)
		  )
	 )`)

	query := fmt.Sprintf(
		`SELECT g.nombre, s.nombre
		 FROM estudiante_activo e
		 INNER JOIN grado g ON g.id = e.grado_id
		 INNER JOIN seccion s ON s.id = e.seccion_id
		 WHERE %s
		 GROUP BY e.grado_id, e.seccion_id
		 HAVING SUM(CASE WHEN EXISTS (
		     SELECT 1 FROM asistencia a WHERE a.estudiante_id = e.id AND a.fecha = ?
		 ) THEN 1 ELSE 0 END) < COUNT(*)
		 ORDER BY g.nombre, s.nombre`,
		strings.Join(whereParts, " AND "))

	// Dos `?` con la misma fecha: el del NOT EXISTS (WHERE) y el del HAVING.
	args = append(args, fecha, fecha)

	rows, err := conn.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("consultando los grados/secciones sin asistencia: %w", err)
	}
	defer rows.Close()

	out := []GradoSeccionSinAsistencia{}
	for rows.Next() {
		var it GradoSeccionSinAsistencia
		if err := rows.Scan(&it.Grado, &it.Seccion); err != nil {
			return nil, fmt.Errorf("leyendo los grados/secciones sin asistencia: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("leyendo los grados/secciones sin asistencia: %w", err)
	}
	return out, nil
}

// GetDashboardAttendanceReport returns workday status and incomplete groups for a date.
func GetDashboardAttendanceReport(conn *sql.DB, fecha string, colegioID *int64) (DashboardAttendanceReport, error) {
	column, ok := weekdayColumn(fecha)
	if !ok {
		return DashboardAttendanceReport{}, fmt.Errorf("invalid attendance report date: %q", fecha)
	}

	selectedSchools := []int64(nil)
	if colegioID != nil {
		selectedSchools = []int64{*colegioID}
	}
	workingSchools, err := colegiosLaborables(conn, selectedSchools, column)
	if err != nil {
		return DashboardAttendanceReport{}, err
	}

	enPeriodo, err := AnioLectivoEnPeriodo(conn, fecha)
	if err != nil {
		return DashboardAttendanceReport{}, err
	}

	report := DashboardAttendanceReport{
		HasWorkingDay:    len(workingSchools) > 0,
		EnPeriodoLectivo: enPeriodo,
		Gaps:             []DashboardAttendanceGap{},
	}
	for _, schoolID := range workingSchools {
		var schoolName string
		if err := conn.QueryRow("SELECT nombre FROM colegio WHERE id = ?", schoolID).Scan(&schoolName); err != nil {
			return DashboardAttendanceReport{}, fmt.Errorf("loading school %d for attendance report: %w", schoolID, err)
		}
		missing, err := GradosSeccionesSinAsistencia(conn, []int64{schoolID}, nil, nil, fecha)
		if err != nil {
			return DashboardAttendanceReport{}, err
		}
		for _, group := range missing {
			report.Gaps = append(report.Gaps, DashboardAttendanceGap{
				ColegioID: schoolID,
				Colegio:   schoolName,
				Grado:     group.Grado,
				Seccion:   group.Seccion,
			})
		}
	}
	return report, nil
}

// colegiosLaborables devuelve los colegios que dan clases el día de la
// columna indicada.
//
// Si la lista de colegios viene vacía, se toman TODOS los colegios laborables;
// si viene con valores, se filtra uno por uno (y los no laborables se
// descartan).
func colegiosLaborables(conn *sql.DB, colegios []int64, column string) ([]int64, error) {
	if len(colegios) == 0 {
		rows, err := conn.Query(fmt.Sprintf(
			`SELECT c.id FROM colegio c
			 LEFT JOIN colegio_dias_asistencia d ON d.colegio_id = c.id
			 WHERE COALESCE(d.%s, 1) = 1`, column))
		if err != nil {
			return nil, fmt.Errorf("consultando los colegios laborables: %w", err)
		}
		defer rows.Close()

		var out []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return nil, fmt.Errorf("leyendo los colegios laborables: %w", err)
			}
			out = append(out, id)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("leyendo los colegios laborables: %w", err)
		}
		return out, nil
	}

	var out []int64
	for _, cid := range colegios {
		var laborable int
		err := conn.QueryRow(
			fmt.Sprintf("SELECT COALESCE(%s, 1) FROM colegio_dias_asistencia WHERE colegio_id = ?1", column),
			cid,
		).Scan(&laborable)
		if err != nil {
			// Sin fila para ese colegio → laborable (mismo default del original).
			laborable = 1
		}
		if laborable != 0 {
			out = append(out, cid)
		}
	}
	return out, nil
}

// GetGradosSeccionesSinAsistenciaHoy = `get_grados_secciones_sin_asistencia_hoy`.
func GetGradosSeccionesSinAsistenciaHoy(conn *sql.DB, colegioID int64, fecha string) ([]GradoSeccionSinAsistencia, error) {
	return GradosSeccionesSinAsistencia(conn, []int64{colegioID}, nil, nil, fecha)
}

// GetPendientesAsistenciaFiltrados = `get_pendientes_asistencia_filtrados`.
//
// Colegios/grados/secciones vacíos = todos.
func GetPendientesAsistenciaFiltrados(conn *sql.DB, colegios, grados, secciones []int64, fecha string) ([]GradoSeccionSinAsistencia, error) {
	return GradosSeccionesSinAsistencia(conn, colegios, grados, secciones, fecha)
}
