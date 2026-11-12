package db

// School-year period: the months in which the school actually has classes.
//
// The problem it solves: the Colombian school calendar does NOT cover the whole
// calendar year (January and December are holidays). Without a period the app
// asked for attendance on days that were not school days.
//
// STORAGE: `app_settings`, never new columns on `ano_lectivo`.
//
// `ano_lectivo` is a synchronized table whose wire columns are fixed by the sync
// manifest (`id,nombre,activo,cualitativo,updated_at`). A local-only column is
// wiped on every pull, so the period must travel through a table that is part of
// the protocol. `app_settings` is (`key,value,updated_at`, `Restored: true`).
//
// One row per school year, keyed by NAME (never by id: local ids diverge
// between devices and the protocol reconciles `ano_lectivo` by `nombre`):
//
//	key   = "ano_lectivo_periodo:" + <nombre>   e.g. ...:2026
//	value = {"inicio":"2026-02-01","fin":"2026-12-18"}
//
// The row is NEVER deleted: `app_settings` has no tombstone, so a local DELETE
// would not travel and the next pull would resurrect it. Clearing writes
// `{"inicio":"","fin":""}`, which means "not configured".
//
// RULE (repeated by every consumer, Go and Java):
//
//   - both dates empty        -> that year does NOT restrict anything.
//   - only `inicio`           -> from that date on.
//   - only `fin`              -> until that date.
//   - both dates              -> INCLUSIVE interval [inicio, fin].
//
// Dates are compared as TEXT: 'YYYY-MM-DD' sorts lexicographically exactly like
// it sorts chronologically, so there is no need to parse them (or convert time
// zones, which is where these filters usually break).

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// prefijoPeriodoAno is the `app_settings` key prefix for one school year.
const prefijoPeriodoAno = "ano_lectivo_periodo:"

// PeriodoAnoLectivo holds the dates that delimit one school year.
type PeriodoAnoLectivo struct {
	// Inicio: first school day ('YYYY-MM-DD'). Empty = no lower bound.
	Inicio string `json:"inicio"`
	// Fin: last school day ('YYYY-MM-DD'). Empty = no upper bound.
	Fin string `json:"fin"`
}

// Vacio reports that the period restricts nothing.
func (p PeriodoAnoLectivo) Vacio() bool {
	return p.Inicio == "" && p.Fin == ""
}

// Contiene reports whether the date falls inside the period.
//
// The comparison is lexicographic over 'YYYY-MM-DD', equivalent to the
// chronological one. An empty or malformed date is considered OUTSIDE the
// period: the conservative side (do not ask for attendance if unsure).
func (p PeriodoAnoLectivo) Contiene(fecha string) bool {
	if p.Vacio() {
		return true
	}
	if fecha == "" {
		return false
	}
	if p.Inicio != "" && fecha < p.Inicio {
		return false
	}
	if p.Fin != "" && fecha > p.Fin {
		return false
	}
	return true
}

// ObtenerPeriodoAnoLectivo reads the period of one school year.
//
// The second return value is "configured": false when the row is missing or
// when both dates are empty. A missing row is not an error.
func ObtenerPeriodoAnoLectivo(conn *sql.DB, nombre string) (PeriodoAnoLectivo, bool, error) {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return PeriodoAnoLectivo{}, false, nil
	}
	var raw string
	err := conn.QueryRow(
		"SELECT value FROM app_settings WHERE key = ?",
		prefijoPeriodoAno+nombre,
	).Scan(&raw)
	if err == sql.ErrNoRows {
		return PeriodoAnoLectivo{}, false, nil
	}
	if err != nil {
		return PeriodoAnoLectivo{}, false, fmt.Errorf("reading the school-year period of %q: %w", nombre, err)
	}
	var p PeriodoAnoLectivo
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return PeriodoAnoLectivo{}, false, fmt.Errorf("parsing the school-year period of %q: %w", nombre, err)
	}
	p.Inicio = strings.TrimSpace(p.Inicio)
	p.Fin = strings.TrimSpace(p.Fin)
	return p, !p.Vacio(), nil
}

// AnioLectivoEnPeriodo reports whether the date is a school day for its
// calendar year.
//
// The year is taken from the date itself (F[0:4]) and looked up by name, so the
// rule is INDEPENDENT of the active school year: the active year decides which
// students are queried, the period decides which dates are school days.
//
// Fail-open by design: a year that does not exist in `ano_lectivo`, or that has
// no period configured, never blocks the app. This is the filter applied to
// every "who owes me attendance" query.
func AnioLectivoEnPeriodo(conn *sql.DB, fecha string) (bool, error) {
	if len(fecha) < 4 {
		return true, nil
	}
	anio := fecha[:4]

	var raw string
	err := conn.QueryRow(
		`SELECT s.value
		   FROM ano_lectivo a
		   JOIN app_settings s ON s.key = 'ano_lectivo_periodo:' || a.nombre
		  WHERE a.nombre = ?`,
		anio,
	).Scan(&raw)
	if err == sql.ErrNoRows {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading the school-year period of %q: %w", anio, err)
	}

	var p PeriodoAnoLectivo
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		// Fail-open, exactly like the Java mirror: a corrupt row must not stop
		// attendance from being requested. The settings page surfaces the
		// problem when it tries to read the same row.
		return true, nil
	}
	return p.Contiene(fecha), nil
}

// GuardarPeriodoAnoLectivo validates and upserts the period of one year.
//
// Empty dates mean "no bound". Both empty clears the period but KEEPS the row
// (see the note at the top of the file about missing tombstones). It rejects
// inverted pairs (inicio > fin): an impossible period would leave the teacher
// unable to register attendance for the whole year.
func GuardarPeriodoAnoLectivo(conn *sql.DB, nombre, inicio, fin string) error {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return fmt.Errorf("the school-year name is required")
	}
	inicio = strings.TrimSpace(inicio)
	fin = strings.TrimSpace(fin)
	if err := validarFechaISO(inicio); err != nil {
		return err
	}
	if err := validarFechaISO(fin); err != nil {
		return err
	}
	if inicio != "" && fin != "" && inicio > fin {
		return fmt.Errorf("the start date (%s) is after the end date (%s)", inicio, fin)
	}

	payload, err := json.Marshal(PeriodoAnoLectivo{Inicio: inicio, Fin: fin})
	if err != nil {
		return fmt.Errorf("encoding the school-year period of %q: %w", nombre, err)
	}
	_, err = conn.Exec(
		`INSERT INTO app_settings (key, value, updated_at)
		 VALUES (?, ?, datetime('now'))
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		prefijoPeriodoAno+nombre, string(payload),
	)
	if err != nil {
		return fmt.Errorf("saving the school-year period of %q: %w", nombre, err)
	}
	return nil
}

// ListarPeriodosAnoLectivo returns every CONFIGURED period, keyed by year name.
// Cleared rows (`{"inicio":"","fin":""}`) are left out: they restrict nothing.
func ListarPeriodosAnoLectivo(conn *sql.DB) (map[string]PeriodoAnoLectivo, error) {
	rows, err := conn.Query(
		"SELECT key, value FROM app_settings WHERE key LIKE ?",
		prefijoPeriodoAno+"%",
	)
	if err != nil {
		return nil, fmt.Errorf("listing the school-year periods: %w", err)
	}
	defer rows.Close()

	out := map[string]PeriodoAnoLectivo{}
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, fmt.Errorf("reading a school-year period: %w", err)
		}
		var p PeriodoAnoLectivo
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			// A corrupt row must not break the whole settings page.
			continue
		}
		p.Inicio = strings.TrimSpace(p.Inicio)
		p.Fin = strings.TrimSpace(p.Fin)
		if p.Vacio() {
			continue
		}
		out[strings.TrimPrefix(key, prefijoPeriodoAno)] = p
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing the school-year periods: %w", err)
	}
	return out, nil
}

// validarFechaISO accepts "" or a strict 'YYYY-MM-DD' date.
//
// `time.Parse` alone accepts "2026-2-1"; the re-format check rejects it, exactly
// like the strict chrono parse of the Rust original.
func validarFechaISO(s string) error {
	if s == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Format("2006-01-02") != s {
		return fmt.Errorf("invalid date %q: expected YYYY-MM-DD", s)
	}
	return nil
}
