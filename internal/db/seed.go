package db

import (
	"database/sql"
	"fmt"
)

// Multiplicador es un par (id, valor) de `multiplicador_calificacion`.
type Multiplicador struct {
	ID    string
	Value float64
}

// DefaultMultiplicadores son los multiplicadores de criterios por defecto.
var DefaultMultiplicadores = []Multiplicador{
	{"AA", 1.0},
	{"AS", 0.85},
	{"AF", 0.65},
	{"AI", 0.40},
}

// GradeConfigSeed es una fila de `configuracion_calificacion`.
type GradeConfigSeed struct {
	ID     string
	Nombre string
	Color  string
	Minimo int
}

// DefaultGradeConfigs son las escalas cualitativas por defecto.
var DefaultGradeConfigs = []GradeConfigSeed{
	{"AA", "Aprendizaje Avanzado", "#22c55e", 90},
	{"AS", "Aprendizaje Satisfactorio", "#3b82f6", 70},
	{"AF", "Aprendizaje Fundamental", "#eab308", 50},
	{"AI", "Aprendizaje Inicial", "#ef4444", 0},
}

// CatalogSeed es una fila de catálogo con su bandera `cualitativo`.
//
// El nombre y la bandera son EXACTAMENTE los del catálogo por defecto del
// proyecto original en Rust (`get_seed_options` en `db.rs`).
type CatalogSeed struct {
	Nombre      string
	Cualitativo bool
}

// DefaultAnos son los años lectivos sembrados.
//
// Original (`get_seed_options`): "2026", "2027", "2028".
var DefaultAnos = []string{"2026", "2027", "2028"}

// DefaultGrados son los grados sembrados, con su flag `cualitativo`.
//
// Original (`get_seed_options`): "1er grado" … "11mo grado", con 1er y 2do
// grado cualitativos (los de 3er en adelante son cuantitativos).
var DefaultGrados = []CatalogSeed{
	{"1er grado", true},
	{"2do grado", true},
	{"3er grado", false},
	{"4to grado", false},
	{"5to grado", false},
	{"6to grado", false},
	{"7mo grado", false},
	{"8vo grado", false},
	{"9no grado", false},
	{"10mo grado", false},
	{"11mo grado", false},
}

// DefaultSecciones son las secciones sembradas.
//
// Original (`get_seed_options`): "A", "B", "C", "D".
var DefaultSecciones = []string{"A", "B", "C", "D"}

// DefaultAsignaturas son las asignaturas sembradas, con su flag `cualitativo`.
//
// Original (`get_seed_options`): 6 cuantitativas + 6 cualitativas.
var DefaultAsignaturas = []CatalogSeed{
	{"Ingles", false},
	{"Matematicas", false},
	{"Fisica", false},
	{"Biologia", false},
	{"Ciencias Naturales", false},
	{"Ciencias Sociales", false},
	{"TAC", true},
	{"AEP", true},
	{"Convivencia & Civismo", true},
	{"Creciendo en Valores", true},
	{"Derecho & Dignidad de la Mujer", true},
	{"Educación Física", true},
}

// DefaultCortes son los cortes evaluativos sembrados.
var DefaultCortes = []string{
	"1er corte evaluativo",
	"2do corte evaluativo",
	"3er corte evaluativo",
	"4to corte evaluativo",
}

// DefaultColegio es el colegio de ejemplo que se siembra.
//
// DIVERGENCIA CONSCIENTE con el original: el original NO siembra ningún
// colegio (los crea el asistente con los datos del usuario) y tampoco
// estudiantes. Acá se siembran como demostración. Lo que SÍ coincide con el
// original es el `tipo` por defecto: 'Primaria' (y `cualitativo` = 0).
const DefaultColegio = "Colegio Ejemplo"

// boolToIntCualitativo convierte un bool al 0/1 que guardan las columnas
// `cualitativo`.
func boolToIntCualitativo(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Seed siembra los datos mínimos para que la app arranque y muestre datos.
//
// Es IDEMPOTENTE: todo es `INSERT OR IGNORE`, así que se puede correr
// cuantas veces se quiera sin duplicar nada.
//
// Contenido (idéntico a los catálogos por defecto del original en Rust,
// `get_seed_options` + `seed_selected_data` en `db.rs`):
//   - años lectivos 2026, 2027 y 2028;
//   - grados "1er grado" … "11mo grado" (1er y 2do cualitativos);
//   - secciones A a D;
//   - 12 asignaturas (6 cuantitativas + 6 cualitativas);
//   - un colegio tipo Primaria con sus días de clase;
//   - `configuracion_calificacion` (AA/AS/AF/AI) y `multiplicador_calificacion`.
//
// TODO(fase 3): el original NO siembra colegio ni estudiantes; los crea el
// asistente "Configurar manualmente" (WelcomePage → `seed_selected_data`).
// Acá se siembran como datos de demostración para que la app arranque con
// contenido. Los NOMBRES de los catálogos sí son los del original.
func Seed(conn *sql.DB) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("iniciando transacción de siembra: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op si ya se hizo commit

	// ── Años lectivos ─────────────────────────────────────────────────────
	for _, ano := range DefaultAnos {
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO ano_lectivo (nombre, activo, cualitativo) VALUES (?, 0, 0)", ano,
		); err != nil {
			return fmt.Errorf("sembrando año lectivo %q: %w", ano, err)
		}
	}
	// Si no hay ningún año activo, se activa el primero.
	if _, err := tx.Exec(
		"UPDATE ano_lectivo SET activo = 1 " +
			"WHERE id = (SELECT MIN(id) FROM ano_lectivo) " +
			"AND NOT EXISTS (SELECT 1 FROM ano_lectivo WHERE activo = 1)",
	); err != nil {
		return fmt.Errorf("activando año lectivo: %w", err)
	}

	// ── Cortes evaluativos ────────────────────────────────────────────────
	for _, corte := range DefaultCortes {
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO corte_evaluativo (nombre, activo, cualitativo) VALUES (?, 0, 0)", corte,
		); err != nil {
			return fmt.Errorf("sembrando corte %q: %w", corte, err)
		}
	}

	// ── Grados (1er y 2do son cualitativos, como en el asistente original) ─
	for _, g := range DefaultGrados {
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO grado (nombre, cualitativo) VALUES (?, ?)", g.Nombre, boolToIntCualitativo(g.Cualitativo),
		); err != nil {
			return fmt.Errorf("sembrando grado %q: %w", g.Nombre, err)
		}
	}

	// ── Secciones ─────────────────────────────────────────────────────────
	for _, seccion := range DefaultSecciones {
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO seccion (nombre, cualitativo) VALUES (?, 0)", seccion,
		); err != nil {
			return fmt.Errorf("sembrando sección %q: %w", seccion, err)
		}
	}

	// ── Asignaturas (las cualitativas vienen marcadas así en el original) ──
	for _, a := range DefaultAsignaturas {
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO asignatura (nombre, cualitativo) VALUES (?, ?)", a.Nombre, boolToIntCualitativo(a.Cualitativo),
		); err != nil {
			return fmt.Errorf("sembrando asignatura %q: %w", a.Nombre, err)
		}
	}

	// ── Colegio ───────────────────────────────────────────────────────────
	if _, err := tx.Exec(
		"INSERT OR IGNORE INTO colegio (nombre, activo, cualitativo, orden, tipo) VALUES (?, 1, 0, 1, 'Primaria')",
		DefaultColegio,
	); err != nil {
		return fmt.Errorf("sembrando colegio: %w", err)
	}

	var colegioID int64
	if err := tx.QueryRow("SELECT id FROM colegio WHERE nombre = ?", DefaultColegio).Scan(&colegioID); err != nil {
		return fmt.Errorf("leyendo el colegio sembrado: %w", err)
	}

	// Días de asistencia por defecto: lunes a viernes.
	if _, err := tx.Exec(
		"INSERT OR IGNORE INTO colegio_dias_asistencia "+
			"(colegio_id, lunes, martes, miercoles, jueves, viernes, sabado, domingo) "+
			"VALUES (?, 1, 1, 1, 1, 1, 0, 0)",
		colegioID,
	); err != nil {
		return fmt.Errorf("sembrando días de asistencia: %w", err)
	}

	// ── Relaciones colegio ↔ grado / asignatura ───────────────────────────
	// Primaria → grados 1 a 6 (regla del original: `seed_colegio_grados`).
	for _, g := range DefaultGrados {
		num, ok := parseGradeNumber(g.Nombre)
		if !ok || num < 1 || num > 6 {
			continue
		}
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO colegio_grado (colegio_id, grado_id, activo, cualitativo, updated_at) "+
				"SELECT ?, id, 1, cualitativo, datetime('now') FROM grado WHERE nombre = ?",
			colegioID, g.Nombre,
		); err != nil {
			return fmt.Errorf("sembrando colegio_grado para %q: %w", g.Nombre, err)
		}
	}

	for _, a := range DefaultAsignaturas {
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO colegio_asignatura (colegio_id, asignatura_id) "+
				"SELECT ?, id FROM asignatura WHERE nombre = ?",
			colegioID, a.Nombre,
		); err != nil {
			return fmt.Errorf("sembrando colegio_asignatura para %q: %w", a.Nombre, err)
		}
	}

	// Producto cartesiano grado × asignatura (todos los grados contra todas
	// las asignaturas), igual que el paso 7 de `seed_selected_data` en Rust.
	for _, g := range DefaultGrados {
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO grado_asignatura (grado_id, asignatura_id) "+
				"SELECT g.id, a.id FROM grado g, asignatura a WHERE g.nombre = ?",
			g.Nombre,
		); err != nil {
			return fmt.Errorf("sembrando grado_asignatura para %q: %w", g.Nombre, err)
		}
	}

	// ── Configuración de calificaciones ───────────────────────────────────
	for _, cfg := range DefaultGradeConfigs {
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO configuracion_calificacion (id, nombre, color, minimo) VALUES (?, ?, ?, ?)",
			cfg.ID, cfg.Nombre, cfg.Color, cfg.Minimo,
		); err != nil {
			return fmt.Errorf("sembrando configuración de calificación %q: %w", cfg.ID, err)
		}
	}

	for _, m := range DefaultMultiplicadores {
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO multiplicador_calificacion (id, multiplicador) VALUES (?, ?)",
			m.ID, m.Value,
		); err != nil {
			return fmt.Errorf("sembrando multiplicador %q: %w", m.ID, err)
		}
	}

	// ── Estudiantes de demostración ───────────────────────────────────────
	// Tres alumnos en 1ro "A" para que la app muestre datos de entrada.
	// `INSERT OR IGNORE` sobre `codigo` (UNIQUE) los hace idempotentes.
	if err := seedDemoStudents(tx); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("confirmando la siembra: %w", err)
	}
	return nil
}

// seedDemoStudents siembra tres estudiantes de ejemplo.
func seedDemoStudents(tx *sql.Tx) error {
	var (
		anoID     int64
		gradoID   int64
		seccionID int64
		colegioID int64
	)
	if err := tx.QueryRow(
		"SELECT id FROM ano_lectivo WHERE nombre = '2026'",
	).Scan(&anoID); err != nil {
		return fmt.Errorf("leyendo el año lectivo sembrado: %w", err)
	}
	if err := tx.QueryRow(
		"SELECT id FROM grado WHERE nombre = '1er grado'",
	).Scan(&gradoID); err != nil {
		return fmt.Errorf("leyendo el grado sembrado: %w", err)
	}
	if err := tx.QueryRow(
		"SELECT id FROM seccion WHERE nombre = 'A'",
	).Scan(&seccionID); err != nil {
		return fmt.Errorf("leyendo la sección sembrada: %w", err)
	}
	if err := tx.QueryRow(
		"SELECT id FROM colegio WHERE nombre = ?", DefaultColegio,
	).Scan(&colegioID); err != nil {
		return fmt.Errorf("leyendo el colegio sembrado: %w", err)
	}

	demos := []struct {
		codigo string
		nombre string
		sexo   string
	}{
		{"DEMO-001", "Estudiante Demo Uno", "M"},
		{"DEMO-002", "Estudiante Demo Dos", "F"},
		{"DEMO-003", "Estudiante Demo Tres", "M"},
	}
	for _, d := range demos {
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO estudiante "+
				"(nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id, foto, updated_at) "+
				"VALUES (?, ?, ?, ?, ?, ?, ?, NULL, datetime('now'))",
			d.nombre, d.codigo, d.sexo, anoID, gradoID, seccionID, colegioID,
		); err != nil {
			return fmt.Errorf("sembrando estudiante %q: %w", d.codigo, err)
		}
	}
	return nil
}
