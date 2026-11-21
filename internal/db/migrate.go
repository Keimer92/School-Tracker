package db

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
)

// migrate agrega las columnas que falten en bases creadas por versiones
// anteriores del app.
//
// REGLAS (heredadas del original en Rust):
//   - Es IDEMPOTENTE: se consulta `pragma_table_info` antes de cada `ALTER`.
//   - NO se usa `user_version`: el original no lo usa.
//   - SQLite no permite `ADD COLUMN ... NOT NULL DEFAULT <expr>` de forma
//     confiable: la columna se agrega SIN default y después se hace el
//     backfill con `UPDATE ... SET col = <valor> WHERE col IS NULL`.
func migrate(conn *sql.DB) error {
	// ── Tabla de pendientes de borrado de ESTUDIANTES (por `codigo`) ────────
	//
	// Los borrados de estudiantes viajan por su codigo (clave de negocio) y no
	// por su id local: los ids divergen entre dispositivos, asi que un tombstone
	// por id no borraba la fila remota. La tabla generica
	// (`sync_pending_deletions`) guarda un `registro_id` INTEGER y no puede
	// llevar el codigo, asi que los estudiantes tienen la suya.
	if _, err := conn.Exec(`CREATE TABLE IF NOT EXISTS sync_pending_deletions_estudiante (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		codigo TEXT NOT NULL,
		fecha_intento TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		return fmt.Errorf("migrate: no se pudo crear sync_pending_deletions_estudiante: %w", err)
	}

	// ── estudiante: una fila por MATRÍCULA (historial por año) ─────────────
	//
	// `codigo` sigue siendo la identidad de la fila (UNIQUE, clave del sync),
	// pero deja de ser el código que ve el usuario: ese pasa a `codigo_base`,
	// que se repite entre años. Las filas nuevas llevan
	// `codigo = codigo_base + "@" + <año>` para no chocar con la matrícula del
	// año anterior; las filas existentes conservan su `codigo` intacto (así la
	// nube no las ve como alumnos nuevos) y solo se rellena `codigo_base`.
	if err := addColumnIfMissing(conn, "estudiante", "codigo_base", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if _, err := conn.Exec(
		"UPDATE estudiante SET codigo_base = codigo WHERE codigo_base IS NULL OR codigo_base = ''",
	); err != nil {
		return fmt.Errorf("backfill estudiante.codigo_base: %w", err)
	}
	// Índice PARCIAL: las filas con codigo_base vacío (datos de prueba, filas
	// viejas a medio migrar) no participan. Garantiza "un código por año".
	if _, err := conn.Exec(
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_estudiante_codigo_base
		 ON estudiante(codigo_base, ano_lectivo_id) WHERE codigo_base <> ''`,
	); err != nil {
		return fmt.Errorf("creando idx_estudiante_codigo_base: %w", err)
	}

	// ── Tombstones de asistencia: llevan el `codigo` del estudiante ──────
	//
	// La identidad de una asistencia en la nube es (codigo, fecha). El id local
	// solo sirve en el equipo que la escribió, así que los borrados que viajan
	// por id no borraban la fila remota y mataban la fila de OTRO alumno.
	if err := addColumnIfMissing(conn, "sync_pending_deletions_asistencia", "codigo", "TEXT"); err != nil {
		return err
	}
	if err := backfill(conn, "sync_pending_deletions_asistencia", "codigo", "''"); err != nil {
		return err
	}

	// ── d1_config: cursor de push + freno de reintentos ──────────────────
	if err := addColumnIfMissing(conn, "d1_config", "last_push_sync", "TEXT"); err != nil {
		return err
	}
	if err := addColumnIfMissing(conn, "d1_config", "push_fail_count", "INTEGER"); err != nil {
		return err
	}
	if err := backfill(conn, "d1_config", "push_fail_count", "0"); err != nil {
		return err
	}
	if err := addColumnIfMissing(conn, "d1_config", "push_retry_after", "TEXT"); err != nil {
		return err
	}

	// ── instrumento_plantilla: propiedad por usuario ───────────────────────
	// El dueño es el correo de la cuenta activa; '' = plantilla compartida
	// (las que existían antes de este cambio). El tombstone lleva la misma
	// clave porque la nube reconcilia por (propietario, nombre).
	if err := addColumnIfMissing(conn, "instrumento_plantilla", "propietario", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := addColumnIfMissing(conn, "sync_pending_deletions_instrumento_plantilla", "propietario", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}

	// ── indicador: instrumento / plantilla / año lectivo ───────────────────
	if err := addColumnIfMissing(conn, "indicador", "instrumento", "TEXT NOT NULL DEFAULT 'general'"); err != nil {
		return err
	}
	// 'general' retirado como tipo: las filas históricas pasan a escala.
	if _, err := conn.Exec(
		"UPDATE indicador SET instrumento = 'escala' WHERE instrumento = 'general'",
	); err != nil {
		return fmt.Errorf("backfill indicador.instrumento: %w", err)
	}
	if err := addColumnIfMissing(conn, "indicador", "plantilla_id", "INTEGER"); err != nil {
		return err
	}
	if err := addColumnIfMissing(conn, "indicador", "ano_lectivo_id", "INTEGER"); err != nil {
		return err
	}
	if err := backfill(conn, "indicador", "ano_lectivo_id", "0"); err != nil {
		return err
	}
	// Los indicadores con ano_lectivo_id = 0 pertenecen al año activo.
	if _, err := conn.Exec(
		"UPDATE indicador SET ano_lectivo_id = (SELECT id FROM ano_lectivo WHERE activo = 1 LIMIT 1) " +
			"WHERE ano_lectivo_id = 0 AND EXISTS (SELECT 1 FROM ano_lectivo WHERE activo = 1)",
	); err != nil {
		return fmt.Errorf("backfill indicador.ano_lectivo_id: %w", err)
	}

	// unidad_numero: unidad curricular (1..9) a la que pertenece el indicador.
	if err := addColumnIfMissing(conn, "indicador", "unidad_numero", "INTEGER"); err != nil {
		return err
	}

	// ── configuracion_calificacion: minimo / nombre ───────────────────────
	if err := addColumnIfMissing(conn, "configuracion_calificacion", "minimo", "INTEGER"); err != nil {
		return err
	}
	if err := backfill(conn, "configuracion_calificacion", "minimo", "0"); err != nil {
		return err
	}
	if err := addColumnIfMissing(conn, "configuracion_calificacion", "nombre", "TEXT"); err != nil {
		return err
	}
	for id, nombre := range map[string]string{
		"AA":            "Aprendizaje Avanzado",
		"AS":            "Aprendizaje Satisfactorio",
		"AF":            "Aprendizaje Fundamental",
		"AI":            "Aprendizaje Inicial",
		"destacado":     "Aprendizaje Avanzado",
		"satisfactorio": "Aprendizaje Satisfactorio",
		"basico":        "Aprendizaje Fundamental",
		"insuficiente":  "Aprendizaje Inicial",
	} {
		if _, err := conn.Exec(
			"UPDATE configuracion_calificacion SET nombre = ? WHERE id = ? AND (nombre IS NULL OR nombre = '')",
			nombre, id,
		); err != nil {
			return fmt.Errorf("backfill configuracion_calificacion.nombre: %w", err)
		}
	}

	// ── colegio: activo / tipo ────────────────────────────────────────────
	if err := addColumnIfMissing(conn, "colegio", "activo", "INTEGER"); err != nil {
		return err
	}
	if err := backfill(conn, "colegio", "activo", "0"); err != nil {
		return err
	}
	if err := addColumnIfMissing(conn, "colegio", "tipo", "TEXT"); err != nil {
		return err
	}
	if err := backfill(conn, "colegio", "tipo", "'Primaria'"); err != nil {
		return err
	}

	// ── updated_at en todas las tablas que sincronizan ────────────────────
	tablesWithUpdatedAt := []string{
		"ano_lectivo", "corte_evaluativo", "colegio", "asignatura", "grado", "seccion",
		"estudiante", "indicador", "criterio", "asistencia", "colegio_dias_asistencia", "dia_sin_clases",
		"nota", "configuracion_calificacion", "multiplicador_calificacion",
		"grado_asignatura", "colegio_asignatura", "colegio_grado",
	}
	for _, table := range tablesWithUpdatedAt {
		if err := addColumnIfMissing(conn, table, "updated_at", "TEXT"); err != nil {
			return err
		}
		if _, err := conn.Exec(fmt.Sprintf(
			"UPDATE %s SET updated_at = datetime('now') WHERE updated_at IS NULL", table,
		)); err != nil {
			return fmt.Errorf("backfill %s.updated_at: %w", table, err)
		}
	}

	// ── dia_sin_clases: si tiene el shape viejo (sin grado_id), se recrea ──
	if err := recreateDiaSinClasesIfNeeded(conn); err != nil {
		return err
	}

	// ── Multiplicadores por defecto si la tabla está vacía ────────────────
	if err := seedMultiplicadoresIfEmpty(conn); err != nil {
		return err
	}

	// ── Escala cualitativa por defecto si la tabla está vacía ─────────────
	if err := seedGradeConfigsIfEmpty(conn); err != nil {
		return err
	}

	// ── Ids viejos de la escala cualitativa → ids nuevos ──────────────────
	if err := migrateCalificacionIDs(conn); err != nil {
		return err
	}

	// ── colegio_grado: grados por tipo de colegio ─────────────────────────
	if err := seedColegioGrados(conn); err != nil {
		return err
	}

	// ── Limpieza de relaciones huérfanas ───────────────────────────────────
	if err := cleanupOrphanRelations(conn); err != nil {
		return err
	}

	return nil
}

// hasColumn devuelve si la tabla tiene la columna.
func hasColumn(conn *sql.DB, table, column string) (bool, error) {
	var n int
	err := conn.QueryRow(
		"SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?", table, column,
	).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("pragma_table_info(%q): %w", table, err)
	}
	return n > 0, nil
}

// addColumnIfMissing agrega la columna si no existe (idempotente).
func addColumnIfMissing(conn *sql.DB, table, column, decl string) error {
	ok, err := hasColumn(conn, table, column)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	stmt := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, decl)
	if _, err := conn.Exec(stmt); err != nil {
		return fmt.Errorf("agregando %s.%s: %w", table, column, err)
	}
	return nil
}

// backfill rellena los NULL de una columna recién agregada.
func backfill(conn *sql.DB, table, column, value string) error {
	stmt := fmt.Sprintf("UPDATE %s SET %s = %s WHERE %s IS NULL", table, column, value, column)
	if _, err := conn.Exec(stmt); err != nil {
		return fmt.Errorf("backfill %s.%s: %w", table, column, err)
	}
	return nil
}

// recreateDiaSinClasesIfNeeded rehace `dia_sin_clases` si le falta `grado_id`.
func recreateDiaSinClasesIfNeeded(conn *sql.DB) error {
	hasGrado, err := hasColumn(conn, "dia_sin_clases", "grado_id")
	if err != nil {
		return err
	}
	var exists int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='dia_sin_clases'",
	).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 || hasGrado {
		return nil
	}
	if _, err := conn.Exec("DROP TABLE dia_sin_clases"); err != nil {
		return fmt.Errorf("eliminando dia_sin_clases obsoleta: %w", err)
	}
	if _, err := conn.Exec(`
		CREATE TABLE dia_sin_clases (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			colegio_id INTEGER NOT NULL,
			grado_id INTEGER,
			seccion_id INTEGER,
			fecha TEXT NOT NULL,
			descripcion TEXT NOT NULL DEFAULT '',
			updated_at TEXT DEFAULT (datetime('now')),
			FOREIGN KEY(colegio_id) REFERENCES colegio(id) ON DELETE CASCADE,
			FOREIGN KEY(grado_id) REFERENCES grado(id) ON DELETE CASCADE,
			FOREIGN KEY(seccion_id) REFERENCES seccion(id) ON DELETE CASCADE
		);
		CREATE UNIQUE INDEX IF NOT EXISTS idx_dia_sin_clases_unica
			ON dia_sin_clases(colegio_id, IFNULL(grado_id, 0), IFNULL(seccion_id, 0), fecha);
	`); err != nil {
		return fmt.Errorf("recreando dia_sin_clases: %w", err)
	}
	return nil
}

// seedMultiplicadoresIfEmpty siembra los multiplicadores por defecto.
func seedMultiplicadoresIfEmpty(conn *sql.DB) error {
	var n int
	if err := conn.QueryRow("SELECT COUNT(*) FROM multiplicador_calificacion").Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	for _, m := range DefaultMultiplicadores {
		if _, err := conn.Exec(
			"INSERT OR IGNORE INTO multiplicador_calificacion (id, multiplicador) VALUES (?, ?)",
			m.ID, m.Value,
		); err != nil {
			return err
		}
	}
	return nil
}

// seedGradeConfigsIfEmpty siembra la escala cualitativa por defecto.
//
// Es configuración del SISTEMA (no datos del usuario), así que va en las
// MIGRACIONES y no en el seed: el original en Rust la crea en
// `seed_default_data` (que corre después de las migraciones) y también en
// `seed_selected_data`; acá las migraciones la dejan siempre lista, incluso
// si la base ya tiene datos del usuario (en ese caso solo se siembra si la
// tabla está vacía).
func seedGradeConfigsIfEmpty(conn *sql.DB) error {
	var n int
	if err := conn.QueryRow("SELECT COUNT(*) FROM configuracion_calificacion").Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	for _, cfg := range DefaultGradeConfigs {
		if _, err := conn.Exec(
			"INSERT OR IGNORE INTO configuracion_calificacion (id, nombre, color, minimo) VALUES (?, ?, ?, ?)",
			cfg.ID, cfg.Nombre, cfg.Color, cfg.Minimo,
		); err != nil {
			return fmt.Errorf("sembrando la configuración de calificación %q: %w", cfg.ID, err)
		}
	}
	return nil
}

// migrateCalificacionIDs renombra los ids viejos de la escala cualitativa a
// los nuevos (AA/AS/AF/AI).
//
// Original (Rust, `seed_default_data` en `db.rs`):
//
//	UPDATE configuracion_calificacion SET id = 'AA' WHERE id = 'destacado'
//	UPDATE configuracion_calificacion SET id = 'AS' WHERE id = 'satisfactorio'
//	UPDATE configuracion_calificacion SET id = 'AF' WHERE id = 'basico'
//
// El original NO renombra 'insuficiente' → 'AI' en ese punto (solo le pone
// el nombre), pero el nombre de la fila queda igual, así que acá se migra
// también: es el mismo cambio de clave que el original aplica a las otras
// tres y deja la tabla consistente.
//
// OJO: `configuracion_calificacion.id` NO tiene filas dependientes (ninguna
// FK lo referencia) y los `multiplicador_calificacion` viven en otra tabla
// con su propia clave: renombrar la escala NO migra los multiplicadores
// (igual que en el original).
func migrateCalificacionIDs(conn *sql.DB) error {
	pairs := [][2]string{
		{"destacado", "AA"},
		{"satisfactorio", "AS"},
		{"basico", "AF"},
		{"insuficiente", "AI"},
	}
	for _, p := range pairs {
		oldID, newID := p[0], p[1]

		var n int
		if err := conn.QueryRow(
			"SELECT COUNT(*) FROM configuracion_calificacion WHERE id = ?", oldID,
		).Scan(&n); err != nil {
			return fmt.Errorf("contando %q en configuracion_calificacion: %w", oldID, err)
		}
		if n == 0 {
			continue
		}

		// El original hace un UPDATE plano y se traga el error si la clave
		// destino ya existe. Acá, si el destino ya existe, la fila vieja es un
		// duplicado: se borra para no devolver una escala con ids fantasma.
		if _, err := conn.Exec(
			"UPDATE configuracion_calificacion SET id = ?, updated_at = datetime('now') WHERE id = ?",
			newID, oldID,
		); err != nil {
			if _, err2 := conn.Exec(
				"DELETE FROM configuracion_calificacion WHERE id = ?", oldID,
			); err2 != nil {
				return fmt.Errorf("borrando el id viejo %q: %w", oldID, err2)
			}
		}
	}
	return nil
}

// seedColegioGrados puebla `colegio_grado` según el tipo del colegio
// (Primaria → grados 1 a 6, Secundaria → 7 a 11).
func seedColegioGrados(conn *sql.DB) error {
	rows, err := conn.Query("SELECT id, COALESCE(tipo, 'Primaria') FROM colegio")
	if err != nil {
		return err
	}
	type colegio struct {
		id   int64
		tipo string
	}
	var colegios []colegio
	for rows.Next() {
		var c colegio
		if err := rows.Scan(&c.id, &c.tipo); err != nil {
			rows.Close()
			return err
		}
		colegios = append(colegios, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, c := range colegios {
		minGrado, maxGrado := 1, 6
		if c.tipo == "Secundaria" {
			minGrado, maxGrado = 7, 11
		}

		// OJO: se leen TODOS los grados primero y se cierran las filas antes
		// de insertar. Con `MaxOpenConns(1)` (una sola conexión), hacer un
		// INSERT con un `rows` abierto sobre la misma conexión se bloquea
		// esperando una conexión libre → deadlock.
		type gradoRow struct {
			id          int64
			nombre      string
			cualitativo int64
		}
		gradoRows, err := conn.Query("SELECT id, nombre, cualitativo FROM grado")
		if err != nil {
			return err
		}
		var grados []gradoRow
		for gradoRows.Next() {
			var g gradoRow
			if err := gradoRows.Scan(&g.id, &g.nombre, &g.cualitativo); err != nil {
				gradoRows.Close()
				return err
			}
			grados = append(grados, g)
		}
		gradoRows.Close()
		if err := gradoRows.Err(); err != nil {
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
				c.id, g.id, g.cualitativo,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

// parseGradeNumber saca el número inicial del nombre del grado
// ("1er grado" → 1, "11mo" → 11).
func parseGradeNumber(nombre string) (int, bool) {
	cleaned := strings.ReplaceAll(nombre, " grado", "")
	cleaned = strings.ReplaceAll(cleaned, "Grado", "")
	digits := ""
	for _, r := range cleaned {
		if r >= '0' && r <= '9' {
			digits += string(r)
			continue
		}
		break
	}
	if digits == "" {
		return 0, false
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return 0, false
	}
	return n, true
}

// cleanupOrphanRelations borra relaciones que apuntan a catálogos borrados.
func cleanupOrphanRelations(conn *sql.DB) error {
	stmts := []string{
		"DELETE FROM colegio_grado WHERE colegio_id NOT IN (SELECT id FROM colegio) OR grado_id NOT IN (SELECT id FROM grado)",
		"DELETE FROM colegio_asignatura WHERE colegio_id NOT IN (SELECT id FROM colegio) OR asignatura_id NOT IN (SELECT id FROM asignatura)",
		"DELETE FROM grado_asignatura WHERE grado_id NOT IN (SELECT id FROM grado) OR asignatura_id NOT IN (SELECT id FROM asignatura)",
		"DELETE FROM indicador_colegio_seccion_activo WHERE indicador_id NOT IN (SELECT id FROM indicador) OR seccion_id NOT IN (SELECT id FROM seccion) OR colegio_id NOT IN (SELECT id FROM colegio)",
	}
	for _, s := range stmts {
		if _, err := conn.Exec(s); err != nil {
			return fmt.Errorf("limpiando relaciones huérfanas: %w", err)
		}
	}
	return nil
}
