package db

// CRUD de CATÁLOGOS, transcrito del proyecto original en Rust
// (`src-tauri/src/db.rs`).
//
// Cubre:
//   - las macros `create_crud_commands!` y `create_crud_commands_active!`
//     (asignatura, grado, seccion / ano_lectivo, corte_evaluativo);
//   - el CRUD propio de `colegio` (con `orden` y `tipo`);
//   - las relaciones `colegio_grado`, `colegio_asignatura`, `grado_asignatura`;
//   - `check_category_dependencies`, `delete_category_force` y
//     `delete_category_force_batch`.
//
// REGLAS HEREDADAS (GOTCHA #1 del proyecto):
//
//	TODO borrado deja un "tombstone" en la tabla de pendientes que
//	corresponda, DENTRO de la MISMA transacción que el DELETE. Si no, el
//	borrado nunca viaja a la nube.
//
//	Hay 5 tablas de tombstones con PK distinta y equivocarse rompe el sync
//	EN SILENCIO:
//
//		sync_pending_deletions                      (tabla + registro_id)
//		sync_pending_deletions_colegio_grado        (colegio_id + grado_id)
//		sync_pending_deletions_colegio_asignatura   (colegio_id + asignatura_id)
//		sync_pending_deletions_grado_asignatura     (grado_id + asignatura_id)
//		sync_pending_deletions_instrumento_plantilla(nombre)
//
// NOTA SOBRE LAS CLAVES FORÁNEAS: el original en Rust corre con
// `PRAGMA foreign_keys = OFF` (el default de rusqlite), así que sus DELETEs
// NUNCA son bloqueados por un FK ni disparan cascadas. En Go la base se abre
// con `foreign_keys = ON`, así que los borrados de catálogo se envuelven en
// `withFKOff` para reproducir EXACTAMENTE el comportamiento del original
// (sin cascadas y sin errores de FK).

import (
	"database/sql"
	"fmt"
)

// ---------------------------------------------------------------------------
// Tipos de respuesta (espejo de los `struct` de `db.rs`)
// ---------------------------------------------------------------------------

// CatalogItem = `CategoryItem` (`id`, `nombre`, `activo`, `cualitativo`).
//
// `activo` y `cualitativo` son `Option<bool>` en Rust: `null` cuando la
// consulta no trae la columna.
type CatalogItem struct {
	ID          *int64 `json:"id"`
	Nombre      string `json:"nombre"`
	Activo      *bool  `json:"activo"`
	Cualitativo *bool  `json:"cualitativo"`
}

// DeleteCheckResponse = `DeleteCheckResponse` (serde camelCase).
type DeleteCheckResponse struct {
	HasStudents   bool `json:"hasStudents"`
	HasGrades     bool `json:"hasGrades"`
	HasNotes      bool `json:"hasNotes"`
	HasAttendance bool `json:"hasAttendance"`
	// HasLinks marca asignaciones a colegios (colegio_asignatura /
	// colegio_grado). No bloquean el borrado: la cascada las limpia con sus
	// tombstones. Se informan en la confirmación para que el usuario sepa que
	// la asignatura o el grado desaparecerá también de esos colegios.
	HasLinks        bool  `json:"hasLinks"`
	StudentCount    int64 `json:"studentCount"`
	NoteCount       int64 `json:"noteCount"`
	AttendanceCount int64 `json:"attendanceCount"`
	LinkCount       int64 `json:"linkCount"`
	// IndicadorCount and HasConfig are only reported for `ano_lectivo`. They
	// let the UI show exactly what a school-year deletion will remove.
	IndicadorCount int64 `json:"indicadorCount"`
	HasConfig      bool  `json:"hasConfig"`
}

// ---------------------------------------------------------------------------
// Utilidades internas
// ---------------------------------------------------------------------------

// boolInt traduce un bool de Rust (`if x { 1 } else { 0 }`) a INTEGER.
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// catalogTablesSimple: tablas de catálogo SIN columna `activo`.
var catalogTablesSimple = map[string]bool{
	"asignatura": true,
	"grado":      true,
	"seccion":    true,
}

// catalogTablesActive: tablas de catálogo CON columna `activo`.
var catalogTablesActive = map[string]bool{
	"ano_lectivo":      true,
	"corte_evaluativo": true,
}

// catalogTablesAll: todas las tablas que acepta `delete_category_force`.
var catalogTablesAll = map[string]bool{
	"ano_lectivo":      true,
	"corte_evaluativo": true,
	"colegio":          true,
	"asignatura":       true,
	"grado":            true,
	"seccion":          true,
}

// withFKOff ejecuta `fn` en una transacción con el enforcement de claves
// foráneas desactivado, igual que el original en Rust.
//
// El PRAGMA va FUERA de la transacción (dentro es un no-op en SQLite) y la
// base usa una sola conexión (`MaxOpenConns(1)`), así que el cambio aplica a
// la conexión que va a usar la transacción.
func withFKOff(conn *sql.DB, fn func(tx *sql.Tx) error) error {
	if _, err := conn.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		return fmt.Errorf("no se pudo desactivar el enforcement de FK: %w", err)
	}
	defer func() {
		// Se restaura siempre (éxito o error).
		_, _ = conn.Exec("PRAGMA foreign_keys = ON")
	}()

	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// ---------------------------------------------------------------------------
// A. CRUD simple (tablas SIN columna `activo`)
// ---------------------------------------------------------------------------

// AddCatalogSimple = `add` de la macro `create_crud_commands!`.
//
//	INSERT INTO <tabla> (nombre, cualitativo) VALUES (?, 0)
func AddCatalogSimple(conn *sql.DB, tabla, nombre string) (int64, error) {
	if !catalogTablesSimple[tabla] {
		return 0, fmt.Errorf("tabla no reconocida: %s", tabla)
	}
	res, err := conn.Exec(
		"INSERT INTO "+tabla+" (nombre, cualitativo) VALUES (?, 0)",
		nombre,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateCatalogSimple = `update` de la macro `create_crud_commands!`.
//
//	UPDATE <tabla> SET nombre = ?, cualitativo = ?, updated_at = datetime('now') WHERE id = ?
func UpdateCatalogSimple(conn *sql.DB, tabla string, id int64, nombre string, cualitativo bool) error {
	if !catalogTablesSimple[tabla] {
		return fmt.Errorf("tabla no reconocida: %s", tabla)
	}
	_, err := conn.Exec(
		"UPDATE "+tabla+" SET nombre = ?, cualitativo = ?, updated_at = datetime('now') WHERE id = ?",
		nombre, boolInt(cualitativo), id,
	)
	return err
}

// DeleteCatalogSimple = `delete` de la macro `create_crud_commands!`.
//
// En una transacción: DELETE + tombstone en `sync_pending_deletions` con el
// NOMBRE de la tabla.
func DeleteCatalogSimple(conn *sql.DB, tabla string, id int64) error {
	if !catalogTablesSimple[tabla] {
		return fmt.Errorf("tabla no reconocida: %s", tabla)
	}
	return withFKOff(conn, func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM "+tabla+" WHERE id = ?", id); err != nil {
			return err
		}
		_, err := tx.Exec(
			"INSERT INTO sync_pending_deletions (tabla, registro_id) VALUES (?, ?)",
			tabla, id,
		)
		return err
	})
}

// ---------------------------------------------------------------------------
// B. CRUD con columna `activo`
// ---------------------------------------------------------------------------

// AddCatalogActive = `add` de la macro `create_crud_commands_active!`.
//
//	INSERT INTO <tabla> (nombre, activo, cualitativo) VALUES (?, 0, 0)
func AddCatalogActive(conn *sql.DB, tabla, nombre string) (int64, error) {
	if !catalogTablesActive[tabla] {
		return 0, fmt.Errorf("tabla no reconocida: %s", tabla)
	}
	res, err := conn.Exec(
		"INSERT INTO "+tabla+" (nombre, activo, cualitativo) VALUES (?, 0, 0)",
		nombre,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateCatalogActive = `update` de la macro `create_crud_commands_active!`.
//
// Idéntico al simple: NO toca `activo`.
func UpdateCatalogActive(conn *sql.DB, tabla string, id int64, nombre string, cualitativo bool) error {
	if !catalogTablesActive[tabla] {
		return fmt.Errorf("tabla no reconocida: %s", tabla)
	}
	_, err := conn.Exec(
		"UPDATE "+tabla+" SET nombre = ?, cualitativo = ?, updated_at = datetime('now') WHERE id = ?",
		nombre, boolInt(cualitativo), id,
	)
	return err
}

// DeleteCatalogActive = `delete` de la macro `create_crud_commands_active!`.
func DeleteCatalogActive(conn *sql.DB, tabla string, id int64) error {
	if !catalogTablesActive[tabla] {
		return fmt.Errorf("tabla no reconocida: %s", tabla)
	}
	return withFKOff(conn, func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM "+tabla+" WHERE id = ?", id); err != nil {
			return err
		}
		_, err := tx.Exec(
			"INSERT INTO sync_pending_deletions (tabla, registro_id) VALUES (?, ?)",
			tabla, id,
		)
		return err
	})
}

// SetActiveCatalog = `set_active` de la macro `create_crud_commands_active!`.
//
// En una transacción: desactiva TODOS y activa el elegido (solo uno queda).
func SetActiveCatalog(conn *sql.DB, tabla string, id int64) error {
	if !catalogTablesActive[tabla] {
		return fmt.Errorf("tabla no reconocida: %s", tabla)
	}
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}
	if _, err := tx.Exec(
		"UPDATE " + tabla + " SET activo = 0, updated_at = datetime('now')",
	); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec(
		"UPDATE "+tabla+" SET activo = 1, updated_at = datetime('now') WHERE id = ?",
		id,
	); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// ---------------------------------------------------------------------------
// C. `colegio` (CRUD propio, con `orden` y `tipo`)
// ---------------------------------------------------------------------------

// AddColegio = `add_colegio`.
//
// Inserta el colegio con `orden` = MAX(orden)+1 y `tipo` 'Primaria', y después
// hereda TODAS las asignaturas del catálogo y los grados por defecto
// (Primaria → 1..6) en `colegio_grado`.
func AddColegio(conn *sql.DB, nombre string) (int64, error) {
	var maxOrden int64
	if err := conn.QueryRow("SELECT COALESCE(MAX(orden), 0) FROM colegio").Scan(&maxOrden); err != nil {
		return 0, err
	}

	res, err := conn.Exec(
		"INSERT INTO colegio (nombre, activo, cualitativo, orden, tipo) VALUES (?, 0, 0, ?, 'Primaria')",
		nombre, maxOrden+1,
	)
	if err != nil {
		return 0, err
	}
	newID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}

	// Heredar todas las asignaturas existentes para este colegio.
	asignaturas, err := queryInt64Column(conn, "SELECT id FROM asignatura")
	if err != nil {
		return 0, err
	}
	for _, aid := range asignaturas {
		if _, err := conn.Exec(
			"INSERT OR IGNORE INTO colegio_asignatura (colegio_id, asignatura_id, updated_at) VALUES (?, ?, datetime('now'))",
			newID, aid,
		); err != nil {
			return 0, err
		}
	}

	// Heredar los grados por defecto (Primaria) para este colegio.
	if err := seedColegioGradosFor(conn, newID, "Primaria"); err != nil {
		return 0, err
	}

	return newID, nil
}

// UpdateColegio = `update_colegio`.
//
// Si `tipo` viene vacío se conserva el tipo actual (el frontend histórico
// llama a este comando sin `tipo`).
func UpdateColegio(conn *sql.DB, id int64, nombre string, cualitativo bool, tipo string) error {
	oldTipo := "Primaria"
	if err := conn.QueryRow(
		"SELECT COALESCE(tipo, 'Primaria') FROM colegio WHERE id = ?", id,
	).Scan(&oldTipo); err != nil {
		// Si el colegio no existe, se usa el default (como el `unwrap_or_else`
		// del original).
		oldTipo = "Primaria"
	}
	if tipo == "" {
		tipo = oldTipo
	}

	if _, err := conn.Exec(
		"UPDATE colegio SET nombre = ?, cualitativo = ?, tipo = ?, updated_at = datetime('now') WHERE id = ?",
		nombre, boolInt(cualitativo), tipo, id,
	); err != nil {
		return err
	}

	// Si cambió el tipo, re-sembrar grados por defecto del nuevo tipo.
	if oldTipo != tipo {
		if err := seedColegioGradosFor(conn, id, tipo); err != nil {
			return err
		}
	}
	return nil
}

// DeleteColegio = `delete_colegio`.
//
// En una transacción: DELETE + tombstone en `sync_pending_deletions` con la
// tabla `colegio`.
//
// DIFERENCIA CON EL RUST: el `delete_colegio` del original NO dejaba tombstone
// (el borrado nunca llegaba a la nube). Acá sí se deja: es el comportamiento
// correcto y el que exige el sync.
func DeleteColegio(conn *sql.DB, id int64) error {
	return withFKOff(conn, func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM colegio WHERE id = ?", id); err != nil {
			return err
		}
		_, err := tx.Exec(
			"INSERT INTO sync_pending_deletions (tabla, registro_id) VALUES (?, ?)",
			"colegio", id,
		)
		return err
	})
}

// UpdateColegioOrder = `update_colegio_order`.
//
// La lista `items` llega del frontend como un array de ids; el original
// declara `Vec<CategoryItem>` y usa `item.id`. Se acepta cualquiera de las
// dos formas (ver el handler de la API). El `orden` es la posición (0-based).
func UpdateColegioOrder(conn *sql.DB, ids []int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}
	for index, id := range ids {
		if _, err := tx.Exec(
			"UPDATE colegio SET orden = ?, updated_at = datetime('now') WHERE id = ?",
			index, id,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// ---------------------------------------------------------------------------
// D. Relaciones
// ---------------------------------------------------------------------------

// SetColegioGrado = `set_colegio_grado` (UPSERT).
func SetColegioGrado(conn *sql.DB, colegioID, gradoID int64, activo, cualitativo bool) error {
	_, err := conn.Exec(
		"INSERT INTO colegio_grado (colegio_id, grado_id, activo, cualitativo, updated_at) VALUES (?, ?, ?, ?, datetime('now'))"+
			" ON CONFLICT(colegio_id, grado_id) DO UPDATE SET activo = excluded.activo, cualitativo = excluded.cualitativo, updated_at = datetime('now')",
		colegioID, gradoID, boolInt(activo), boolInt(cualitativo),
	)
	return err
}

// DeleteColegioGrado = `delete_colegio_grado`.
//
// Transacción: DELETE + tombstone en `sync_pending_deletions_colegio_grado`
// (NO en `sync_pending_deletions`: es una tabla de tombstones con PK
// compuesta).
func DeleteColegioGrado(conn *sql.DB, colegioID, gradoID int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}

	var exists bool
	if err := tx.QueryRow(
		"SELECT EXISTS(SELECT 1 FROM colegio_grado WHERE colegio_id = ? AND grado_id = ?)",
		colegioID, gradoID,
	).Scan(&exists); err != nil {
		_ = tx.Rollback()
		return err
	}

	if exists {
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_colegio_grado (colegio_id, grado_id) VALUES (?, ?)",
			colegioID, gradoID,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
		if _, err := tx.Exec(
			"DELETE FROM colegio_grado WHERE colegio_id = ? AND grado_id = ?",
			colegioID, gradoID,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

// AssignSubjectToColegio = `assign_subject_to_colegio`.
func AssignSubjectToColegio(conn *sql.DB, colegioID, asignaturaID int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}
	// Limpiar el pending deletion previo: si no, un pull borraría la relación
	// recién asignada.
	if _, err := tx.Exec(
		"DELETE FROM sync_pending_deletions_colegio_asignatura WHERE colegio_id = ? AND asignatura_id = ?",
		colegioID, asignaturaID,
	); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec(
		"INSERT OR IGNORE INTO colegio_asignatura (colegio_id, asignatura_id) VALUES (?, ?)",
		colegioID, asignaturaID,
	); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// UnassignSubjectFromColegio = `unassign_subject_from_colegio`.
func UnassignSubjectFromColegio(conn *sql.DB, colegioID, asignaturaID int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}

	var exists bool
	if err := tx.QueryRow(
		"SELECT EXISTS(SELECT 1 FROM colegio_asignatura WHERE colegio_id = ? AND asignatura_id = ?)",
		colegioID, asignaturaID,
	).Scan(&exists); err != nil {
		_ = tx.Rollback()
		return err
	}

	if exists {
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_colegio_asignatura (colegio_id, asignatura_id) VALUES (?, ?)",
			colegioID, asignaturaID,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
		if _, err := tx.Exec(
			"DELETE FROM colegio_asignatura WHERE colegio_id = ? AND asignatura_id = ?",
			colegioID, asignaturaID,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

// AssignAllSubjectsToColegio = `assign_all_subjects_to_colegio`.
func AssignAllSubjectsToColegio(conn *sql.DB, colegioID int64) error {
	_, err := conn.Exec(
		"INSERT OR IGNORE INTO colegio_asignatura (colegio_id, asignatura_id) SELECT ?, id FROM asignatura",
		colegioID,
	)
	return err
}

// UnassignAllSubjectsFromColegio = `unassign_all_subjects_from_colegio`.
func UnassignAllSubjectsFromColegio(conn *sql.DB, colegioID int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}

	ids, err := queryInt64ColumnTx(tx, "SELECT asignatura_id FROM colegio_asignatura WHERE colegio_id = ?", colegioID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	for _, id := range ids {
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_colegio_asignatura (colegio_id, asignatura_id) VALUES (?, ?)",
			colegioID, id,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	if _, err := tx.Exec("DELETE FROM colegio_asignatura WHERE colegio_id = ?", colegioID); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}

// AssignSubjectToGrade = `assign_subject_to_grade`.
func AssignSubjectToGrade(conn *sql.DB, gradoID, asignaturaID int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}
	// Limpiar el pending deletion previo: si no, un pull borraría la relación
	// recién asignada.
	if _, err := tx.Exec(
		"DELETE FROM sync_pending_deletions_grado_asignatura WHERE grado_id = ? AND asignatura_id = ?",
		gradoID, asignaturaID,
	); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec(
		"INSERT OR IGNORE INTO grado_asignatura (grado_id, asignatura_id) VALUES (?, ?)",
		gradoID, asignaturaID,
	); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// UnassignSubjectFromGrade = `unassign_subject_from_grade`.
func UnassignSubjectFromGrade(conn *sql.DB, gradoID, asignaturaID int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}

	var exists bool
	if err := tx.QueryRow(
		"SELECT EXISTS(SELECT 1 FROM grado_asignatura WHERE grado_id = ? AND asignatura_id = ?)",
		gradoID, asignaturaID,
	).Scan(&exists); err != nil {
		_ = tx.Rollback()
		return err
	}

	if exists {
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_grado_asignatura (grado_id, asignatura_id) VALUES (?, ?)",
			gradoID, asignaturaID,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
		if _, err := tx.Exec(
			"DELETE FROM grado_asignatura WHERE grado_id = ? AND asignatura_id = ?",
			gradoID, asignaturaID,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

// AssignAllSubjectsToGrade = `assign_all_subjects_to_grade`.
func AssignAllSubjectsToGrade(conn *sql.DB, gradoID int64) error {
	_, err := conn.Exec(
		"INSERT OR IGNORE INTO grado_asignatura (grado_id, asignatura_id) SELECT ?, id FROM asignatura",
		gradoID,
	)
	return err
}

// UnassignAllSubjectsFromGrade = `unassign_all_subjects_from_grade`.
func UnassignAllSubjectsFromGrade(conn *sql.DB, gradoID int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}

	ids, err := queryInt64ColumnTx(tx, "SELECT asignatura_id FROM grado_asignatura WHERE grado_id = ?", gradoID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	for _, id := range ids {
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_grado_asignatura (grado_id, asignatura_id) VALUES (?, ?)",
			gradoID, id,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	if _, err := tx.Exec("DELETE FROM grado_asignatura WHERE grado_id = ?", gradoID); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}

// ---------------------------------------------------------------------------
// E. Dependencias y borrado forzado
// ---------------------------------------------------------------------------

// CheckCategoryDependencies = `check_category_dependencies`.
//
// Copia el `match table.as_str()` del original: qué tabla cuenta qué y con
// qué WHERE.
func CheckCategoryDependencies(conn *sql.DB, tabla string, id int64) (DeleteCheckResponse, error) {
	var res DeleteCheckResponse

	switch tabla {
	case "ano_lectivo":
		res.StudentCount = countRows(conn,
			"SELECT COUNT(*) FROM estudiante WHERE ano_lectivo_id = ?", id)
		res.AttendanceCount = countRows(conn,
			"SELECT COUNT(*) FROM asistencia WHERE estudiante_id IN (SELECT id FROM estudiante WHERE ano_lectivo_id = ?)", id)
		res.NoteCount = countRows(conn,
			"SELECT COUNT(*) FROM nota WHERE estudiante_id IN (SELECT id FROM estudiante WHERE ano_lectivo_id = ?)", id)
		res.IndicadorCount = countRows(conn,
			"SELECT COUNT(*) FROM indicador WHERE ano_lectivo_id = ?", id)
		nombre, _ := NombreAnoLectivo(conn, id)
		res.HasConfig = countRows(conn,
			`SELECT COUNT(*) FROM app_settings
			  WHERE key = ? OR key = ? OR key LIKE ?
			     OR key IN (SELECT 'estudiante_cortes:' || codigo
			                FROM estudiante WHERE ano_lectivo_id = ?)`,
			prefijoAnoCorteDefault+nombre,
			prefijoPeriodoAno+nombre,
			prefijoCorteFinalizado+nombre+":%",
			id,
		) > 0

	case "corte_evaluativo":
		res.NoteCount = countRows(conn,
			"SELECT COUNT(*) FROM nota WHERE corte_evaluativo_id = ?", id)

	case "colegio":
		res.StudentCount = countRows(conn,
			"SELECT COUNT(*) FROM estudiante WHERE colegio_id = ?", id)
		res.AttendanceCount = countRows(conn,
			"SELECT COUNT(*) FROM asistencia WHERE estudiante_id IN (SELECT id FROM estudiante WHERE colegio_id = ?)", id)
		res.NoteCount = countRows(conn,
			"SELECT COUNT(*) FROM nota WHERE estudiante_id IN (SELECT id FROM estudiante WHERE colegio_id = ?)", id)

	case "asignatura":
		res.NoteCount = countRows(conn,
			"SELECT COUNT(*) FROM nota WHERE asignatura_id = ?", id)
		res.HasGrades = countRows(conn,
			"SELECT COUNT(*) FROM grado_asignatura WHERE asignatura_id = ?", id) > 0
		res.LinkCount = countRows(conn,
			"SELECT COUNT(*) FROM colegio_asignatura WHERE asignatura_id = ?", id)

	case "grado":
		res.StudentCount = countRows(conn,
			"SELECT COUNT(*) FROM estudiante WHERE grado_id = ?", id)
		res.AttendanceCount = countRows(conn,
			"SELECT COUNT(*) FROM asistencia WHERE estudiante_id IN (SELECT id FROM estudiante WHERE grado_id = ?)", id)
		res.NoteCount = countRows(conn,
			"SELECT COUNT(*) FROM nota WHERE estudiante_id IN (SELECT id FROM estudiante WHERE grado_id = ?)", id)
		res.HasGrades = countRows(conn,
			"SELECT COUNT(*) FROM grado_asignatura WHERE grado_id = ?", id) > 0
		res.LinkCount = countRows(conn,
			"SELECT COUNT(*) FROM colegio_grado WHERE grado_id = ?", id)

	case "seccion":
		res.StudentCount = countRows(conn,
			"SELECT COUNT(*) FROM estudiante WHERE seccion_id = ?", id)
		res.AttendanceCount = countRows(conn,
			"SELECT COUNT(*) FROM asistencia WHERE estudiante_id IN (SELECT id FROM estudiante WHERE seccion_id = ?)", id)
		res.NoteCount = countRows(conn,
			"SELECT COUNT(*) FROM nota WHERE estudiante_id IN (SELECT id FROM estudiante WHERE seccion_id = ?)", id)

	default:
		return res, fmt.Errorf("Tabla no reconocida")
	}

	res.HasStudents = res.StudentCount > 0
	res.HasNotes = res.NoteCount > 0
	res.HasAttendance = res.AttendanceCount > 0
	res.HasLinks = res.LinkCount > 0

	return res, nil
}

// DeleteCategoryForce = `delete_category_force`.
//
// Borra la fila Y sus dependencias (con sus tombstones) en UNA transacción.
func DeleteCategoryForce(conn *sql.DB, tabla string, id int64) error {
	if !catalogTablesAll[tabla] {
		return fmt.Errorf("Tabla no reconocida")
	}
	return withFKOff(conn, func(tx *sql.Tx) error {
		return deleteCategoryForceTx(tx, tabla, id)
	})
}

// DeleteCategoryForceBatch = `delete_category_force_batch`.
//
// Una sola transacción para TODOS los ids (como el original).
func DeleteCategoryForceBatch(conn *sql.DB, tabla string, ids []int64) error {
	if !catalogTablesAll[tabla] {
		return fmt.Errorf("Tabla no reconocida")
	}
	return withFKOff(conn, func(tx *sql.Tx) error {
		for _, id := range ids {
			if err := deleteCategoryForceTx(tx, tabla, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// deleteCategoryForceTx es el cuerpo de `delete_category_force` (un solo id)
// que comparten el comando simple y el por lotes.
//
// Copia el `match table.as_str()` del original: primero se borran (y se
// tombstonean) las dependencias, y al final la entidad principal.
func deleteCategoryForceTx(tx *sql.Tx, tabla string, id int64) error {
	switch tabla {
	case "ano_lectivo":
		// The per-year settings are keyed by NAME, so read it before the row
		// disappears. They are neutralized, never DELETEd: app_settings has no
		// tombstone and a local delete would resurrect on the next pull.
		var nombre string
		if err := tx.QueryRow("SELECT nombre FROM ano_lectivo WHERE id = ?", id).Scan(&nombre); err != nil {
			return err
		}
		if err := neutralizarConfigAno(tx, nombre, id); err != nil {
			return err
		}
		if err := deleteIndicadores(tx, "ano_lectivo_id", id); err != nil {
			return err
		}
		// estudiante_retirado has no tombstone in the protocol: clean it locally
		// BEFORE the students are deleted (foreign keys are OFF here, so there
		// is no cascade to do it for us).
		if _, err := tx.Exec(
			"DELETE FROM estudiante_retirado WHERE estudiante_id IN (SELECT id FROM estudiante WHERE ano_lectivo_id = ?)",
			id,
		); err != nil {
			return err
		}
		if err := deleteNotasDeEstudiantes(tx, "ano_lectivo_id", id); err != nil {
			return err
		}
		if err := deleteAsistenciasDeEstudiantes(tx, "ano_lectivo_id", id); err != nil {
			return err
		}
		if err := deleteEstudiantes(tx, "ano_lectivo_id", id); err != nil {
			return err
		}

	case "corte_evaluativo":
		if err := deleteNotasPorCorte(tx, id); err != nil {
			return err
		}
		if err := deleteIndicadoresPorCorte(tx, id); err != nil {
			return err
		}

	case "colegio":
		if err := deleteNotasDeEstudiantes(tx, "colegio_id", id); err != nil {
			return err
		}
		if err := deleteAsistenciasDeEstudiantes(tx, "colegio_id", id); err != nil {
			return err
		}
		if err := deleteEstudiantes(tx, "colegio_id", id); err != nil {
			return err
		}
		// colegio_dias_asistencia
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions (tabla, registro_id) VALUES (?, ?)",
			"colegio_dias_asistencia", id,
		); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM colegio_dias_asistencia WHERE colegio_id = ?", id); err != nil {
			return err
		}
		// colegio_asignatura
		asigIDs, err := queryInt64ColumnTx(tx, "SELECT asignatura_id FROM colegio_asignatura WHERE colegio_id = ?", id)
		if err != nil {
			return err
		}
		for _, asigID := range asigIDs {
			if _, err := tx.Exec(
				"INSERT INTO sync_pending_deletions_colegio_asignatura (colegio_id, asignatura_id) VALUES (?, ?)",
				id, asigID,
			); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("DELETE FROM colegio_asignatura WHERE colegio_id = ?", id); err != nil {
			return err
		}

	case "asignatura":
		if err := deleteNotasPorAsignatura(tx, id); err != nil {
			return err
		}
		if err := deleteIndicadoresPorAsignatura(tx, id); err != nil {
			return err
		}
		// grado_asignatura
		gradoIDs, err := queryInt64ColumnTx(tx, "SELECT grado_id FROM grado_asignatura WHERE asignatura_id = ?", id)
		if err != nil {
			return err
		}
		for _, gradoID := range gradoIDs {
			if _, err := tx.Exec(
				"INSERT INTO sync_pending_deletions_grado_asignatura (grado_id, asignatura_id) VALUES (?, ?)",
				gradoID, id,
			); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("DELETE FROM grado_asignatura WHERE asignatura_id = ?", id); err != nil {
			return err
		}
		// colegio_asignatura
		colegioIDs, err := queryInt64ColumnTx(tx, "SELECT colegio_id FROM colegio_asignatura WHERE asignatura_id = ?", id)
		if err != nil {
			return err
		}
		for _, colegioID := range colegioIDs {
			if _, err := tx.Exec(
				"INSERT INTO sync_pending_deletions_colegio_asignatura (colegio_id, asignatura_id) VALUES (?, ?)",
				colegioID, id,
			); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("DELETE FROM colegio_asignatura WHERE asignatura_id = ?", id); err != nil {
			return err
		}

	case "grado":
		if err := deleteNotasDeEstudiantes(tx, "grado_id", id); err != nil {
			return err
		}
		if err := deleteAsistenciasDeEstudiantes(tx, "grado_id", id); err != nil {
			return err
		}
		if err := deleteEstudiantes(tx, "grado_id", id); err != nil {
			return err
		}
		if err := deleteIndicadoresPorGrado(tx, id); err != nil {
			return err
		}
		// grado_asignatura
		asigIDs, err := queryInt64ColumnTx(tx, "SELECT asignatura_id FROM grado_asignatura WHERE grado_id = ?", id)
		if err != nil {
			return err
		}
		for _, asigID := range asigIDs {
			if _, err := tx.Exec(
				"INSERT INTO sync_pending_deletions_grado_asignatura (grado_id, asignatura_id) VALUES (?, ?)",
				id, asigID,
			); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("DELETE FROM grado_asignatura WHERE grado_id = ?", id); err != nil {
			return err
		}
		// colegio_grado: sin esto quedarían filas apuntando a un grado que ya no
		// existe (la purga de `cleanupOrphanRelations` solo miraba `colegio_id`).
		colegioIDs, err := queryInt64ColumnTx(tx, "SELECT colegio_id FROM colegio_grado WHERE grado_id = ?", id)
		if err != nil {
			return err
		}
		for _, colegioID := range colegioIDs {
			if _, err := tx.Exec(
				"INSERT INTO sync_pending_deletions_colegio_grado (colegio_id, grado_id) VALUES (?, ?)",
				colegioID, id,
			); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("DELETE FROM colegio_grado WHERE grado_id = ?", id); err != nil {
			return err
		}
		// Sin tombstone en el protocolo: se limpia solo en local.
		if _, err := tx.Exec("DELETE FROM dia_sin_clases WHERE grado_id = ?", id); err != nil {
			return err
		}

	case "seccion":
		if err := deleteNotasDeEstudiantes(tx, "seccion_id", id); err != nil {
			return err
		}
		if err := deleteAsistenciasDeEstudiantes(tx, "seccion_id", id); err != nil {
			return err
		}
		if err := deleteEstudiantes(tx, "seccion_id", id); err != nil {
			return err
		}
		// Configuración que apunta a la sección. Ninguna de las dos tablas
		// tiene tombstone en el protocolo, así que se borran solo en local
		// (igual que la purga de huérfanos de migrate.go): si otra base las
		// vuelve a subir, quedan huérfanas y la purga las quita.
		if _, err := tx.Exec("DELETE FROM dia_sin_clases WHERE seccion_id = ?", id); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM indicador_colegio_seccion_activo WHERE seccion_id = ?", id); err != nil {
			return err
		}
	}

	// Registrar la eliminación de la entidad principal.
	if _, err := tx.Exec(
		"INSERT INTO sync_pending_deletions (tabla, registro_id) VALUES (?, ?)",
		tabla, id,
	); err != nil {
		return err
	}
	_, err := tx.Exec("DELETE FROM "+tabla+" WHERE id = ?", id)
	return err
}

// ---------------------------------------------------------------------------
// Helpers del borrado forzado (uno por bloque del `match` del original)
// ---------------------------------------------------------------------------

// deleteNotasDeEstudiantes borra (y tombstonea) las notas de los estudiantes
// cuya columna `col` vale `id`.
func deleteNotasDeEstudiantes(tx *sql.Tx, col string, id int64) error {
	notas, err := queryNotaRows(tx,
		"SELECT estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id FROM nota"+
			" WHERE estudiante_id IN (SELECT id FROM estudiante WHERE "+col+" = ?)", id)
	if err != nil {
		return err
	}
	for _, n := range notas {
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id) VALUES (?, ?, ?, ?)",
			n.estudianteID, n.criterioID, n.corteID, n.asignaturaID,
		); err != nil {
			return err
		}
	}
	_, err = tx.Exec(
		"DELETE FROM nota WHERE estudiante_id IN (SELECT id FROM estudiante WHERE "+col+" = ?)", id)
	return err
}

// deleteAsistenciasDeEstudiantes borra (y tombstonea) las asistencias de los
// estudiantes cuya columna `col` vale `id`.
func deleteAsistenciasDeEstudiantes(tx *sql.Tx, col string, id int64) error {
	asistencias, err := queryAsistenciaRows(tx,
		"SELECT estudiante_id, fecha FROM asistencia"+
			" WHERE estudiante_id IN (SELECT id FROM estudiante WHERE "+col+" = ?)", id)
	if err != nil {
		return err
	}
	for _, a := range asistencias {
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_asistencia (estudiante_id, codigo, fecha) "+
				"SELECT ?, COALESCE((SELECT codigo FROM estudiante WHERE id = ?), ''), ?",
			a.estudianteID, a.estudianteID, a.fecha,
		); err != nil {
			return err
		}
	}
	_, err = tx.Exec(
		"DELETE FROM asistencia WHERE estudiante_id IN (SELECT id FROM estudiante WHERE "+col+" = ?)", id)
	return err
}

// deleteEstudiantes borra (y tombstonea) los estudiantes cuya columna `col`
// vale `id`.
//
// El tombstone va por el `codigo` del estudiante, no por su id local: los ids
// divergen entre dispositivos (cada base tiene los suyos) y un tombstone por id
// no borraba la fila de la nube, que tenia el id de otro equipo. El `codigo` es
// la clave de negocio y es el mismo en todos los dispositivos.
//
// Por eso va a su propia tabla (`sync_pending_deletions_estudiante`): la
// generica guarda un `registro_id` INTEGER.
func deleteEstudiantes(tx *sql.Tx, col string, id int64) error {
	ids, err := queryInt64ColumnTx(tx, "SELECT id FROM estudiante WHERE "+col+" = ?", id)
	if err != nil {
		return err
	}
	for _, estID := range ids {
		// El `codigo` se lee ANTES de borrar la fila: despues no esta mas.
		var codigo string
		err := tx.QueryRow("SELECT codigo FROM estudiante WHERE id = ?", estID).Scan(&codigo)
		if err != nil {
			return err
		}
		if codigo == "" {
			continue
		}
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_estudiante (codigo) VALUES (?)",
			codigo,
		); err != nil {
			return err
		}
	}
	_, err = tx.Exec("DELETE FROM estudiante WHERE "+col+" = ?", id)
	return err
}

// deleteNotasPorCorte borra (y tombstonea) las notas de un corte evaluativo.
func deleteNotasPorCorte(tx *sql.Tx, id int64) error {
	notas, err := queryNotaRows(tx,
		"SELECT estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id FROM nota WHERE corte_evaluativo_id = ?", id)
	if err != nil {
		return err
	}
	for _, n := range notas {
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id) VALUES (?, ?, ?, ?)",
			n.estudianteID, n.criterioID, n.corteID, n.asignaturaID,
		); err != nil {
			return err
		}
	}
	_, err = tx.Exec("DELETE FROM nota WHERE corte_evaluativo_id = ?", id)
	return err
}

// deleteNotasPorAsignatura borra (y tombstonea) las notas de una asignatura.
func deleteNotasPorAsignatura(tx *sql.Tx, id int64) error {
	notas, err := queryNotaRows(tx,
		"SELECT estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id FROM nota WHERE asignatura_id = ?", id)
	if err != nil {
		return err
	}
	for _, n := range notas {
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id) VALUES (?, ?, ?, ?)",
			n.estudianteID, n.criterioID, n.corteID, n.asignaturaID,
		); err != nil {
			return err
		}
	}
	_, err = tx.Exec("DELETE FROM nota WHERE asignatura_id = ?", id)
	return err
}

// deleteIndicadoresPorCorte borra (y tombstonea) los indicadores de un corte.
func deleteIndicadoresPorCorte(tx *sql.Tx, id int64) error {
	return deleteIndicadores(tx, "corte_evaluativo_id", id)
}

// deleteIndicadoresPorAsignatura borra (y tombstonea) los indicadores de una
// asignatura.
func deleteIndicadoresPorAsignatura(tx *sql.Tx, id int64) error {
	return deleteIndicadores(tx, "asignatura_id", id)
}

// deleteIndicadoresPorGrado borra (y tombstonea) los indicadores de un grado.
func deleteIndicadoresPorGrado(tx *sql.Tx, id int64) error {
	return deleteIndicadores(tx, "grado_id", id)
}

// deleteIndicadores borra los indicadores de la columna `col` con valor `id`
// y deja un tombstone `indicador` por cada uno.
func deleteIndicadores(tx *sql.Tx, col string, id int64) error {
	ids, err := queryInt64ColumnTx(tx, "SELECT id FROM indicador WHERE "+col+" = ?", id)
	if err != nil {
		return err
	}
	for _, indID := range ids {
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions (tabla, registro_id) VALUES (?, ?)",
			"indicador", indID,
		); err != nil {
			return err
		}
	}
	_, err = tx.Exec("DELETE FROM indicador WHERE "+col+" = ?", id)
	return err
}

// neutralizarConfigAno rewrites every `app_settings` row owned by a school year
// with its neutral ("not configured") value. The rows are DELETEd nowhere:
// `app_settings` has no tombstone, so a delete would only be local and the next
// pull would bring the old value back.
const upsertAppSetting = `INSERT INTO app_settings (key, value, updated_at)
	 VALUES (?, ?, datetime('now'))
	 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`

func neutralizarConfigAno(tx *sql.Tx, nombre string, id int64) error {
	for _, n := range []struct{ key, value string }{
		{prefijoAnoCorteDefault + nombre, `{"corte":""}`},
		{prefijoPeriodoAno + nombre, `{"inicio":"","fin":""}`},
	} {
		if _, err := tx.Exec(upsertAppSetting, n.key, n.value); err != nil {
			return err
		}
	}

	// The suffix is a grading-period NAME. Read the actual keys instead of
	// assuming the four catalog names (a period could have been renamed).
	filas, err := tx.Query(
		"SELECT key FROM app_settings WHERE key LIKE ?",
		prefijoCorteFinalizado+nombre+":%",
	)
	if err != nil {
		return err
	}
	var claves []string
	for filas.Next() {
		var clave string
		if err := filas.Scan(&clave); err != nil {
			filas.Close()
			return err
		}
		claves = append(claves, clave)
	}
	if err := filas.Err(); err != nil {
		filas.Close()
		return err
	}
	filas.Close()
	for _, clave := range claves {
		if _, err := tx.Exec(upsertAppSetting, clave, `{"finalizado":false,"fecha":""}`); err != nil {
			return err
		}
	}

	// estudiante_cortes is keyed by the student's `codigo`, not by the year.
	codigos, err := queryStringColumnTx(
		tx, "SELECT codigo FROM estudiante WHERE ano_lectivo_id = ?", id,
	)
	if err != nil {
		return err
	}
	for _, codigo := range codigos {
		if codigo == "" {
			continue
		}
		if _, err := tx.Exec(
			upsertAppSetting, prefijoEstudianteCortes+codigo, `{"cortes":[]}`,
		); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Helpers de consulta
// ---------------------------------------------------------------------------

// notaRow es una fila de `nota` con las 4 columnas que pide el tombstone
// `sync_pending_deletions_nota`.
type notaRow struct {
	estudianteID int64
	criterioID   int64
	corteID      int64
	asignaturaID int64
}

// asistenciaRow es una fila de `asistencia` con las 2 columnas que pide el
// tombstone `sync_pending_deletions_asistencia`.
type asistenciaRow struct {
	estudianteID int64
	fecha        string
}

func queryNotaRows(tx *sql.Tx, query string, args ...any) ([]notaRow, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notaRow
	for rows.Next() {
		var n notaRow
		if err := rows.Scan(&n.estudianteID, &n.criterioID, &n.corteID, &n.asignaturaID); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func queryAsistenciaRows(tx *sql.Tx, query string, args ...any) ([]asistenciaRow, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []asistenciaRow
	for rows.Next() {
		var a asistenciaRow
		if err := rows.Scan(&a.estudianteID, &a.fecha); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// queryInt64ColumnTx devuelve la primera columna de una consulta como []int64.
func queryInt64ColumnTx(tx *sql.Tx, query string, args ...any) ([]int64, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// queryStringColumnTx devuelve la primera columna de una consulta como []string.
func queryStringColumnTx(tx *sql.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// queryInt64Column devuelve la primera columna de una consulta como []int64.
//
// OJO: con `MaxOpenConns(1)` hay que CERRAR las filas antes de escribir, o
// la escritura se queda esperando una conexión libre → deadlock.
func queryInt64Column(conn *sql.DB, query string, args ...any) ([]int64, error) {
	rows, err := conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	var out []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, v)
	}
	rows.Close()
	return out, rows.Err()
}

// countRows cuenta filas; ante error devuelve 0 (como el `unwrap_or(0)` del
// original).
func countRows(conn *sql.DB, query string, args ...any) int64 {
	var n int64
	if err := conn.QueryRow(query, args...).Scan(&n); err != nil {
		return 0
	}
	return n
}

// seedColegioGradosFor puebla `colegio_grado` para UN colegio según su tipo
// (Primaria → grados 1 a 6, Secundaria → 7 a 11).
//
// Es el `seed_colegio_grados` del original (que es privado), reutilizado por
// `add_colegio` y `update_colegio`.
func seedColegioGradosFor(conn *sql.DB, colegioID int64, tipo string) error {
	minGrado, maxGrado := 1, 6
	if tipo == "Secundaria" {
		minGrado, maxGrado = 7, 11
	}

	rows, err := conn.Query("SELECT id, nombre, cualitativo FROM grado")
	if err != nil {
		return err
	}
	type gradoRow struct {
		id          int64
		nombre      string
		cualitativo int64
	}
	var grados []gradoRow
	for rows.Next() {
		var g gradoRow
		if err := rows.Scan(&g.id, &g.nombre, &g.cualitativo); err != nil {
			rows.Close()
			return err
		}
		grados = append(grados, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, g := range grados {
		num, ok := parseGradeNumber(g.nombre)
		if !ok || num < minGrado || num > maxGrado {
			continue
		}
		if _, err := conn.Exec(
			"INSERT OR IGNORE INTO colegio_grado (colegio_id, grado_id, activo, cualitativo, updated_at) "+
				"VALUES (?, ?, 1, ?, datetime('now'))",
			colegioID, g.id, g.cualitativo,
		); err != nil {
			return err
		}
	}
	return nil
}
