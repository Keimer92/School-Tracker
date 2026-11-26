package db

// Default grading period of one school year.
//
// The four `corte_evaluativo` rows are system configuration shared by every
// year and are ALWAYS available in the selectors; a year never enables or
// disables them. What each year stores is only WHICH ONE is preselected by
// default in Notas and Evaluaciones. The choice lives in `app_settings` (part
// of the sync manifest), keyed by the school-year NAME, never by id: local ids
// diverge between devices and the protocol reconciles `ano_lectivo` by nombre.
//
//	key   = "ano_lectivo_corte_default:" + <nombre>   e.g. ...:2026
//	value = {"corte":"2do corte evaluativo"}
//
// SEMANTICS: a missing, empty or corrupt row means "no default", and the
// caller falls back to the first grading period (so a newly created year
// starts on the first corte).
// The row is never deleted: `app_settings` has no tombstone, so a local DELETE
// would not travel and the next pull would bring it back.

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

const prefijoAnoCorteDefault = "ano_lectivo_corte_default:"

type anoCorteDefaultPayload struct {
	Corte string `json:"corte"`
}

// GetCorteDefaultAno returns the default grading period name for one school
// year, or "" when none is configured.
func GetCorteDefaultAno(conn *sql.DB, nombre string) (string, error) {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return "", nil
	}
	var raw string
	err := conn.QueryRow(
		"SELECT value FROM app_settings WHERE key = ?",
		prefijoAnoCorteDefault+nombre,
	).Scan(&raw)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading the default grading period of school year %q: %w", nombre, err)
	}
	var p anoCorteDefaultPayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		// A corrupt row must not break the year; it just means "no default".
		return "", nil
	}
	return strings.TrimSpace(p.Corte), nil
}

// SetCorteDefaultAno stores the default grading period name for one school
// year. The name must exist in the system catalog; empty values are rejected
// because the selectors always need a concrete default.
func SetCorteDefaultAno(conn *sql.DB, nombre, corte string) error {
	nombre = strings.TrimSpace(nombre)
	corte = strings.TrimSpace(corte)
	if nombre == "" {
		return fmt.Errorf("the school year name is required")
	}
	if corte == "" {
		return fmt.Errorf("a grading period is required for school year %q", nombre)
	}
	ok, err := corteExiste(conn, corte)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("grading period %q of school year %q does not exist", corte, nombre)
	}
	payload, err := json.Marshal(anoCorteDefaultPayload{Corte: corte})
	if err != nil {
		return fmt.Errorf("encoding the default grading period of school year %q: %w", nombre, err)
	}
	_, err = conn.Exec(
		`INSERT INTO app_settings (key, value, updated_at)
		 VALUES (?, ?, datetime('now'))
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		prefijoAnoCorteDefault+nombre, string(payload),
	)
	if err != nil {
		return fmt.Errorf("saving the default grading period of school year %q: %w", nombre, err)
	}
	return nil
}

// ListarCortesDefaultAno returns every configured year keyed by name. Years
// with no row are absent from the map, which also means "no default".
func ListarCortesDefaultAno(conn *sql.DB) (map[string]string, error) {
	out := map[string]string{}
	rows, err := conn.Query(
		"SELECT key, value FROM app_settings WHERE key LIKE ?",
		prefijoAnoCorteDefault+"%",
	)
	if err != nil {
		return nil, fmt.Errorf("reading the default grading period per school year: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, fmt.Errorf("reading a default-grading-period row: %w", err)
		}
		var p anoCorteDefaultPayload
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			continue
		}
		corte := strings.TrimSpace(p.Corte)
		if corte == "" {
			continue
		}
		out[strings.TrimPrefix(key, prefijoAnoCorteDefault)] = corte
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the default grading period per school year: %w", err)
	}
	return out, nil
}

// corteExiste reports whether a grading period name is in the system catalog.
func corteExiste(conn *sql.DB, corte string) (bool, error) {
	var uno int
	err := conn.QueryRow(
		"SELECT 1 FROM corte_evaluativo WHERE TRIM(nombre) = ? LIMIT 1",
		strings.TrimSpace(corte),
	).Scan(&uno)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking grading period %q: %w", corte, err)
	}
	return true, nil
}
