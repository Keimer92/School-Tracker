package api

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"schooltracker/internal/db"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// ---------------------------------------------------------------------------
// Tipos de respuesta (espejo de los `struct` de `db.rs` del proyecto original)
//
// Los nombres JSON son EXACTAMENTE los que produce Rust con
// `#[serde(rename_all = "camelCase")]`, porque el frontend no se toca.
// ---------------------------------------------------------------------------

// CategoryItem = `CategoryItem` (id, nombre, activo, cualitativo).
// `activo` y `cualitativo` son `Option<bool>` en Rust: `null` cuando la
// consulta no trae la columna, por eso acá son punteros.
type CategoryItem struct {
	ID          *int64 `json:"id"`
	Nombre      string `json:"nombre"`
	Activo      *bool  `json:"activo"`
	Cualitativo *bool  `json:"cualitativo"`
}

// Student = `Student`.
type Student struct {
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

// EstudianteNota = `EstudianteNota` (resultado de get_estudiantes_by_filters).
type EstudianteNota struct {
	ID          int64  `json:"id"`
	Nombre      string `json:"nombre"`
	// Codigo is the row identity the sync protocol reconciles by; the grade grid
	// needs it to look up which terms the student is visible in.
	Codigo      string `json:"codigo"`
	Sexo        string `json:"sexo"`
	GradoID     int64  `json:"gradoId"`
	SeccionID   int64  `json:"seccionId"`
	Grado       string `json:"grado"`
	Seccion     string `json:"seccion"`
	Cualitativo bool   `json:"cualitativo"`
}

// GradeConfig = `GradeConfig`.
type GradeConfig struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	Color  string `json:"color"`
	Minimo int32  `json:"minimo"`
}

// MultiplicadorItem = `MultiplicadorItem`.
type MultiplicadorItem struct {
	ID            string  `json:"id"`
	Multiplicador float64 `json:"multiplicador"`
}

// ---------------------------------------------------------------------------
// Registro
// ---------------------------------------------------------------------------

// registerDomain registra los comandos de dominio (catálogos, estudiantes,
// configuración) sobre la base SQLite local.
//
// Los NOMBRES de los comandos son los que el frontend ya invocaba contra
// Tauri: no se tocan.
func registerDomain(s *Service) {
	// --- Arranque / configuración -----------------------------------------

	s.Register("is_app_initialized", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		var value string
		err = conn.QueryRow("SELECT value FROM app_meta WHERE key = 'initialized'").Scan(&value)
		if err == nil && value == "true" {
			return true, nil
		}
		// Fallback (como en Rust): si hay años lectivos, la app está
		// inicializada y se auto-marca.
		var count int
		if err := conn.QueryRow("SELECT COUNT(*) FROM ano_lectivo").Scan(&count); err != nil {
			return nil, err
		}
		if count > 0 {
			if _, err := conn.Exec(
				"INSERT OR REPLACE INTO app_meta (key, value) VALUES ('initialized', 'true')",
			); err != nil {
				return nil, err
			}
			return true, nil
		}
		return false, nil
	})

	s.Register("set_app_initialized", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if _, err := conn.Exec(
			"INSERT OR REPLACE INTO app_meta (key, value) VALUES ('initialized', 'true')",
		); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("clear_app_initialized", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if _, err := conn.Exec("DELETE FROM app_meta WHERE key = 'initialized'"); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// `set_window_background` sincroniza el color de fondo NATIVO de la
	// ventana con el tema de la app.
	//
	// El fondo nativo es lo que se ve antes de que la WebView pinte la
	// primera vez. Si no coincide con el tema, al arrancar se ve un destello
	// del color contrario (blanco sobre tema oscuro). El frontend lo llama al
	// aplicar el tema.
	//
	// En Android no hace nada: ahí el fondo nativo lo define el tema de la
	// Activity (`res/values/themes.xml`), que ya tiene la variante
	// `values-night/`.
	s.Register("set_window_background", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			R uint8 `json:"r"`
			G uint8 `json:"g"`
			B uint8 `json:"b"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		app := CurrentApp()
		if app == nil {
			return nil, nil
		}
		w := mainWindow(app)
		if w == nil {
			return nil, nil
		}
		w.SetBackgroundColour(application.NewRGB(a.R, a.G, a.B))
		return nil, nil
	})

	s.Register("get_app_settings", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return readAppSetting(conn, "main")
	})

	s.Register("set_app_settings", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			SettingsJSON string `json:"settingsJson"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if _, err := conn.Exec(
			"INSERT INTO app_settings (key, value, updated_at) VALUES ('main', ?, datetime('now')) "+
				"ON CONFLICT(key) DO UPDATE SET value = ?, updated_at = datetime('now')",
			a.SettingsJSON, a.SettingsJSON,
		); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("get_app_setting", func(_ context.Context, args map[string]any) (any, error) {
		key, err := StringArg(args, "key")
		if err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return readAppSetting(conn, key)
	})

	s.Register("set_app_setting", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if _, err := conn.Exec(
			"INSERT INTO app_settings (key, value, updated_at) VALUES (?, ?, datetime('now')) "+
				"ON CONFLICT(key) DO UPDATE SET value = ?, updated_at = datetime('now')",
			a.Key, a.Value, a.Value,
		); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// --- Catálogos --------------------------------------------------------

	s.Register("get_anos", func(_ context.Context, _ map[string]any) (any, error) {
		return queryCategories("SELECT id, nombre, activo, cualitativo FROM ano_lectivo ORDER BY id")
	})

	s.Register("get_cortes", func(_ context.Context, _ map[string]any) (any, error) {
		return queryCategories("SELECT id, nombre, activo, cualitativo FROM corte_evaluativo ORDER BY id")
	})

	s.Register("get_colegios", func(_ context.Context, _ map[string]any) (any, error) {
		return queryCategories("SELECT id, nombre, activo, cualitativo FROM colegio ORDER BY orden ASC, nombre ASC")
	})

	s.Register("get_grados", func(_ context.Context, _ map[string]any) (any, error) {
		return queryCategories("SELECT id, nombre, cualitativo FROM grado ORDER BY id")
	})

	s.Register("get_secciones", func(_ context.Context, _ map[string]any) (any, error) {
		return queryCategories("SELECT id, nombre, cualitativo FROM seccion ORDER BY id")
	})

	s.Register("get_grados_by_colegio", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID    int64 `json:"colegioId"`
			AnoLectivoID int64 `json:"anoLectivoId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		// Paridad con el Rust: solo los grados con estudiantes matriculados
		// en ese colegio. La configuración de grados por colegio vive en
		// `get_grados_config_by_colegio` (que sí usa `colegio_grado`).
		//
		// El año filtra cuando llega: cada fila de `estudiante` es una
		// MATRÍCULA, así que sin él aparecerían los grados del año anterior
		// (el alumno promovido conserva su matrícula vieja).
		if a.AnoLectivoID > 0 {
			return queryCategoriesConn(conn,
				"SELECT DISTINCT g.id, g.nombre, g.cualitativo "+
					"FROM grado g INNER JOIN estudiante e ON g.id = e.grado_id "+
					"WHERE e.colegio_id = ? AND e.ano_lectivo_id = ? ORDER BY g.nombre",
				a.ColegioID, a.AnoLectivoID)
		}
		return queryCategoriesConn(conn,
			"SELECT DISTINCT g.id, g.nombre, g.cualitativo "+
				"FROM grado g INNER JOIN estudiante e ON g.id = e.grado_id "+
				"WHERE e.colegio_id = ? ORDER BY g.nombre", a.ColegioID)
	})

	s.Register("get_secciones_by_grado_colegio", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			GradoID      int64 `json:"gradoId"`
			ColegioID    int64 `json:"colegioId"`
			AnoLectivoID int64 `json:"anoLectivoId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		// Paridad con el Rust: solo las secciones con estudiantes matriculados
		// en ese grado, colegio y año lectivo. Sin fallback al catálogo global.
		return queryCategoriesConn(conn,
			"SELECT DISTINCT s.id, s.nombre "+
				"FROM seccion s INNER JOIN estudiante e ON s.id = e.seccion_id "+
				"WHERE e.grado_id = ? AND e.colegio_id = ? AND e.ano_lectivo_id = ? "+
				"ORDER BY s.nombre",
			a.GradoID, a.ColegioID, a.AnoLectivoID)
	})

	s.Register("get_all_subjects", func(_ context.Context, _ map[string]any) (any, error) {
		return queryCategories("SELECT id, nombre, cualitativo FROM asignatura ORDER BY nombre")
	})

	// Alias: en Rust, `get_asignaturas` (macro CRUD) y `get_all_subjects`
	// devolvían lo mismo. El frontend usa `get_asignaturas` en las pantallas
	// de configuración y `get_all_subjects` en otros lados.
	s.Register("get_asignaturas", func(ctx context.Context, args map[string]any) (any, error) {
		return queryCategories("SELECT id, nombre, cualitativo FROM asignatura ORDER BY nombre")
	})

	s.Register("get_subjects_by_colegio", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID int64 `json:"colegioId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return queryCategories(
			"SELECT a.id, a.nombre, a.cualitativo FROM asignatura a "+
				"INNER JOIN colegio_asignatura ca ON a.id = ca.asignatura_id "+
				"WHERE ca.colegio_id = ? ORDER BY a.nombre", a.ColegioID)
	})

	s.Register("get_subjects_by_grade", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			GradoID int64 `json:"gradoId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return queryCategories(
			"SELECT a.id, a.nombre, a.cualitativo FROM asignatura a "+
				"LEFT JOIN grado_asignatura ga ON a.id = ga.asignatura_id AND ga.grado_id = ? "+
				"WHERE ga.grado_id = ? OR ga.grado_id IS NULL", a.GradoID, a.GradoID)
	})

	s.Register("get_grade_configs", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		rows, err := conn.Query("SELECT id, nombre, color, minimo FROM configuracion_calificacion")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []GradeConfig{}
		for rows.Next() {
			var c GradeConfig
			if err := rows.Scan(&c.ID, &c.Nombre, &c.Color, &c.Minimo); err != nil {
				return nil, err
			}
			out = append(out, c)
		}
		return out, rows.Err()
	})

	s.Register("get_multiplicadores", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		rows, err := conn.Query("SELECT id, multiplicador FROM multiplicador_calificacion")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []MultiplicadorItem{}
		for rows.Next() {
			var m MultiplicadorItem
			if err := rows.Scan(&m.ID, &m.Multiplicador); err != nil {
				return nil, err
			}
			out = append(out, m)
		}
		return out, rows.Err()
	})

	s.Register("update_grade_config", func(_ context.Context, args map[string]any) (any, error) {
		// Espejo de `update_grade_config` en Rust (`db.rs`).
		//
		// `old_id` es la clave que se renombra: el original hace
		//   UPDATE configuracion_calificacion SET id = ?, ... WHERE id = ?
		// Es decir, la ESCALA se renombra (la clave primaria de texto).
		// NO se migran los multiplicadores (viven en otra tabla con su propia
		// clave) y NO hay filas dependientes: ninguna FK referencia
		// `configuracion_calificacion.id`.
		//
		// El frontend Go manda `{id, nombre, color, minimo}` sin `oldId`
		// (igual que el original): si no viene, `oldId = id` (edición simple).
		var a struct {
			ID     string `json:"id"`
			Nombre string `json:"nombre"`
			Color  string `json:"color"`
			Minimo int32  `json:"minimo"`
			OldID  string `json:"oldId"`
			OldID2 string `json:"old_id"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		oldID := a.OldID
		if oldID == "" {
			oldID = a.OldID2
		}
		if oldID == "" {
			oldID = a.ID
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if _, err := conn.Exec(
			"UPDATE configuracion_calificacion SET id = ?, nombre = ?, color = ?, minimo = ?, "+
				"updated_at = datetime('now') WHERE id = ?",
			a.ID, a.Nombre, a.Color, a.Minimo, oldID,
		); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("update_multiplicador", func(_ context.Context, args map[string]any) (any, error) {
		// Espejo de `update_multiplicador` en Rust (`db.rs`): UPSERT que solo
		// toca `updated_at` cuando el valor REALmente cambió.
		var a struct {
			ID            string  `json:"id"`
			Multiplicador float64 `json:"multiplicador"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if _, err := conn.Exec(
			"INSERT INTO multiplicador_calificacion (id, multiplicador) VALUES (?, ?) "+
				"ON CONFLICT(id) DO UPDATE SET "+
				"multiplicador = excluded.multiplicador, "+
				"updated_at = CASE WHEN multiplicador IS NOT excluded.multiplicador "+
				"THEN datetime('now') ELSE updated_at END",
			a.ID, a.Multiplicador,
		); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("get_recommended_colegio", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Fecha string `json:"fecha"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		day := time.Now()
		if a.Fecha != "" {
			if t, err := time.Parse("2006-01-02", a.Fecha); err == nil {
				day = t
			}
		}
		column := weekdayColumn(day.Weekday())
		var id int64
		err = conn.QueryRow(
			"SELECT c.id FROM colegio c " +
				"INNER JOIN colegio_dias_asistencia cda ON c.id = cda.colegio_id " +
				"WHERE cda." + column + " = 1 ORDER BY c.nombre ASC LIMIT 1",
		).Scan(&id)
		if err != nil {
			if err == sql.ErrNoRows {
				return int64(0), nil
			}
			return nil, err
		}
		return id, nil
	})

	// --- Estudiantes -------------------------------------------------------

	s.Register("get_students", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		rows, err := conn.Query(
			// `codigo_base` es el código visible: se repite entre años porque
			// cada año es una matrícula distinta del mismo alumno.
			"SELECT id, nombre, COALESCE(NULLIF(codigo_base, ''), codigo), sexo, " +
				"ano_lectivo_id, grado_id, seccion_id, colegio_id, foto " +
				"FROM estudiante_activo")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []Student{}
		for rows.Next() {
			var (
				s   Student
				fot sql.NullString
			)
			if err := rows.Scan(
				&s.ID, &s.Nombre, &s.Codigo, &s.Sexo, &s.AnoLectivoID,
				&s.GradoID, &s.SeccionID, &s.ColegioID, &fot,
			); err != nil {
				return nil, err
			}
			if fot.Valid {
				v := fot.String
				s.Foto = &v
			}
			out = append(out, s)
		}
		return out, rows.Err()
	})

	s.Register("get_estudiantes_by_filters", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			GradoID      int64  `json:"gradoId"`
			SeccionID    int64  `json:"seccionId"`
			AnoLectivoID *int64 `json:"anoLectivoId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		base := "SELECT e.id, e.nombre, e.codigo, e.sexo, e.grado_id, e.seccion_id, g.nombre, s.nombre, g.cualitativo " +
			"FROM estudiante_activo e " +
			"INNER JOIN grado g ON e.grado_id = g.id " +
			"INNER JOIN seccion s ON e.seccion_id = s.id " +
			"WHERE e.grado_id = ? AND e.seccion_id = ?"
		var (
			rows *sql.Rows
			err2 error
		)
		if a.AnoLectivoID != nil {
			rows, err2 = conn.Query(base+" AND e.ano_lectivo_id = ? ORDER BY e.nombre",
				a.GradoID, a.SeccionID, *a.AnoLectivoID)
		} else {
			rows, err2 = conn.Query(base+" ORDER BY e.nombre", a.GradoID, a.SeccionID)
		}
		if err2 != nil {
			return nil, err2
		}
		defer rows.Close()
		out := []EstudianteNota{}
		for rows.Next() {
			var e EstudianteNota
			var cualitativo int64
			if err := rows.Scan(
				&e.ID, &e.Nombre, &e.Codigo, &e.Sexo, &e.GradoID, &e.SeccionID,
				&e.Grado, &e.Seccion, &cualitativo,
			); err != nil {
				return nil, err
			}
			e.Cualitativo = cualitativo == 1
			out = append(out, e)
		}
		return out, rows.Err()
	})

	// --- Misc --------------------------------------------------------------

	s.Register("get_db_path", func(_ context.Context, _ map[string]any) (any, error) {
		return db.Path(), nil
	})

	s.Register("seed_defaults_now", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.Seed(conn); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// readAppSetting lee un valor de `app_settings`; si no existe, "{}".
func readAppSetting(conn *sql.DB, key string) (string, error) {
	var value string
	err := conn.QueryRow("SELECT value FROM app_settings WHERE key = ?", key).Scan(&value)
	if err != nil {
		return "{}", nil
	}
	return value, nil
}

// queryCategories corre una consulta de catálogo y devuelve []CategoryItem.
func queryCategories(query string, args ...any) ([]CategoryItem, error) {
	conn, err := db.Default()
	if err != nil {
		return nil, err
	}
	return queryCategoriesConn(conn, query, args...)
}

// queryCategoriesConn corre una consulta de catálogo sobre una conexión dada.
//
// La consulta trae 2 columnas (id, nombre) o 4 (id, nombre, activo, cualitativo).
// `activo` y `cualitativo` quedan en `null` cuando la consulta no los trae
// (igual que `Option<bool>` = None en Rust).
func queryCategoriesConn(conn *sql.DB, query string, args ...any) ([]CategoryItem, error) {
	rows, err := conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	out := []CategoryItem{}
	for rows.Next() {
		item := CategoryItem{}
		switch len(cols) {
		case 2:
			var id int64
			if err := rows.Scan(&id, &item.Nombre); err != nil {
				return nil, err
			}
			item.ID = &id
		case 3:
			var (
				id          int64
				cualitativo int64
			)
			if err := rows.Scan(&id, &item.Nombre, &cualitativo); err != nil {
				return nil, err
			}
			c := cualitativo == 1
			item.ID = &id
			item.Cualitativo = &c
		case 4:
			var (
				id          int64
				activo      int64
				cualitativo int64
			)
			if err := rows.Scan(&id, &item.Nombre, &activo, &cualitativo); err != nil {
				return nil, err
			}
			a := activo == 1
			c := cualitativo == 1
			item.ID = &id
			item.Activo = &a
			item.Cualitativo = &c
		default:
			return nil, fmt.Errorf("consulta de catálogo con %d columnas (se esperaban 2, 3 o 4)", len(cols))
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// weekdayColumn traduce el día de la semana a la columna de
// `colegio_dias_asistencia`.
func weekdayColumn(weekday time.Weekday) string {
	switch weekday {
	case time.Monday:
		return "lunes"
	case time.Tuesday:
		return "martes"
	case time.Wednesday:
		return "miercoles"
	case time.Thursday:
		return "jueves"
	case time.Friday:
		return "viernes"
	case time.Saturday:
		return "sabado"
	case time.Sunday:
		return "domingo"
	}
	return "lunes"
}
