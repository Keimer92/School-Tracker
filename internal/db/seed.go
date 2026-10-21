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
//
// Se siembran en las MIGRACIONES (`seedMultiplicadoresIfEmpty`), igual que en
// el original en Rust (`run_migrations`), NO en el seed.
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
//
// Se siembran en las MIGRACIONES (`seedGradeConfigsIfEmpty`): son
// configuración del sistema, no datos del usuario.
var DefaultGradeConfigs = []GradeConfigSeed{
	{"AA", "Aprendizaje Avanzado", "#22c55e", 90},
	{"AS", "Aprendizaje Satisfactorio", "#3b82f6", 70},
	{"AF", "Aprendizaje Fundamental", "#eab308", 50},
	{"AI", "Aprendizaje Inicial", "#ef4444", 0},
}

// Seed siembra los datos por defecto del SISTEMA.
//
// Es la réplica exacta del `seed_default_data` del original en Rust
// (`src-tauri/src/db.rs`):
//
//  1. Guarda principal: si hay filas en `ano_lectivo` → NO se siembra NADA.
//     La base del usuario ya tiene datos: agregar catálogos de ejemplo
//     ("Colegio Ejemplo", 11 grados, 12 asignaturas, años lectivos…) sería
//     meter basura en la base de alguien.
//  2. Guarda anti-cruce de catálogos: si la nube D1 está configurada
//     (`d1_config.school_key` no vacío) → NO se siembra NADA, porque los
//     catálogos los trae la nube.
//  3. Solo entonces se siembran los CORTES EVALUATIVOS (configuración de
//     sistema: 1er/2do/3er/4to corte evaluativo).
//
// Lo que el seed NO hace (como en el original):
//
//   - No siembra los catálogos de usuario (año lectivo, colegio, asignatura,
//     grado, sección): los crea el asistente "Configurar manualmente"
//     (`WelcomePage` → `seed_selected_data`, ver `seed_options.go`).
//   - No siembra colegio ni estudiantes (tampoco de demostración).
//
// La escala cualitativa (`configuracion_calificacion`) y los multiplicadores
// (`multiplicador_calificacion`) se crean en las MIGRACIONES, si la tabla
// está vacía (ver `migrate.go`).
//
// Es IDEMPOTENTE: todo es `INSERT OR IGNORE` y las guardas cortan antes de
// tocar nada, así que se puede correr cuantas veces se quiera.
func Seed(conn *sql.DB) error {
	// ── Guarda 1: la base ya tiene datos → no se siembra nada ─────────────
	var count int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM ano_lectivo").Scan(&count); err != nil {
		return fmt.Errorf("contando los años lectivos: %w", err)
	}
	if count > 0 {
		return nil
	}

	// ── Guarda 2: nube D1 configurada → los catálogos vienen de la nube ───
	var cloud int64
	if err := conn.QueryRow(
		"SELECT COALESCE((SELECT school_key FROM d1_config WHERE id = 1), '') != ''",
	).Scan(&cloud); err != nil {
		return fmt.Errorf("leyendo la configuración de la nube: %w", err)
	}
	if cloud != 0 {
		return nil
	}

	// ── Cortes evaluativos (configuración del sistema) ─────────────────────
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("iniciando transacción de siembra: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op si ya se hizo commit

	for _, corte := range DefaultCortes {
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO corte_evaluativo (nombre, activo, cualitativo) VALUES (?, 0, 0)",
			corte,
		); err != nil {
			return fmt.Errorf("sembrando corte %q: %w", corte, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("confirmando la siembra: %w", err)
	}
	return nil
}
