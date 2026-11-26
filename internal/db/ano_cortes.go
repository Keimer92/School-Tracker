package db

// Enabled grading periods of one school year.
//
// The four `corte_evaluativo` rows are system configuration shared by every
// year; what changes here is which of them a given year actually uses. The
// choice lives in `app_settings` (part of the sync manifest), keyed by the
// school-year NAME, never by id: local ids diverge between devices and the
// protocol reconciles `ano_lectivo` by nombre.
//
//	key   = "ano_lectivo_cortes:" + <nombre>   e.g. ...:2026
//	value = {"cortes":["1er corte evaluativo", ...]}
//
// SEMANTICS: a missing, empty or corrupt row means "every term" (the
// historical behavior), so existing years keep working without a backfill.
// The UI always stores at least one term, so an empty list is never written.
//
// The row is never deleted: `app_settings` has no tombstone, so a local DELETE
// would not travel and the next pull would bring it back.

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

const prefijoAnoCortes = "ano_lectivo_cortes:"

type anoCortesPayload struct {
	Cortes []string `json:"cortes"`
}

// GetCortesAno returns the term names enabled for one school year. An empty
// slice means "every term".
func GetCortesAno(conn *sql.DB, nombre string) ([]string, error) {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return []string{}, nil
	}
	var raw string
	err := conn.QueryRow(
		"SELECT value FROM app_settings WHERE key = ?",
		prefijoAnoCortes+nombre,
	).Scan(&raw)
	if err == sql.ErrNoRows {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the enabled terms of school year %q: %w", nombre, err)
	}
	var p anoCortesPayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		// A corrupt row must not hide every term from the year.
		return []string{}, nil
	}
	return normalizarCortes(p.Cortes), nil
}

// SetCortesAno stores the term names enabled for one school year. An empty
// list is rejected because it would be indistinguishable from "every term".
func SetCortesAno(conn *sql.DB, nombre string, cortes []string) error {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return fmt.Errorf("the school year name is required")
	}
	limpios := normalizarCortes(cortes)
	if len(limpios) == 0 {
		return fmt.Errorf("at least one grading period is required for school year %q", nombre)
	}
	validos, err := filtrarCortesConocidos(conn, limpios)
	if err != nil {
		return err
	}
	if len(validos) == 0 {
		return fmt.Errorf("none of the grading periods of school year %q exists", nombre)
	}
	payload, err := json.Marshal(anoCortesPayload{Cortes: validos})
	if err != nil {
		return fmt.Errorf("encoding the enabled terms of school year %q: %w", nombre, err)
	}
	_, err = conn.Exec(
		`INSERT INTO app_settings (key, value, updated_at)
		 VALUES (?, ?, datetime('now'))
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		prefijoAnoCortes+nombre, string(payload),
	)
	if err != nil {
		return fmt.Errorf("saving the enabled terms of school year %q: %w", nombre, err)
	}
	return nil
}

// ListarCortesAno returns every configured year keyed by name. Years with no
// row are absent from the map, which also means "every term".
func ListarCortesAno(conn *sql.DB) (map[string][]string, error) {
	out := map[string][]string{}
	rows, err := conn.Query(
		"SELECT key, value FROM app_settings WHERE key LIKE ?",
		prefijoAnoCortes+"%",
	)
	if err != nil {
		return nil, fmt.Errorf("reading the enabled terms per school year: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, fmt.Errorf("reading an enabled-terms row: %w", err)
		}
		var p anoCortesPayload
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			continue
		}
		out[strings.TrimPrefix(key, prefijoAnoCortes)] = normalizarCortes(p.Cortes)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the enabled terms per school year: %w", err)
	}
	return out, nil
}

// filtrarCortesConocidos drops names that are no longer in the system catalog,
// preserving the caller's order.
func filtrarCortesConocidos(conn *sql.DB, cortes []string) ([]string, error) {
	filas, err := conn.Query("SELECT nombre FROM corte_evaluativo")
	if err != nil {
		return nil, fmt.Errorf("listing grading periods: %w", err)
	}
	defer filas.Close()
	conocidos := map[string]struct{}{}
	for filas.Next() {
		var nombre string
		if err := filas.Scan(&nombre); err != nil {
			return nil, fmt.Errorf("reading a grading period: %w", err)
		}
		conocidos[strings.TrimSpace(nombre)] = struct{}{}
	}
	if err := filas.Err(); err != nil {
		return nil, fmt.Errorf("listing grading periods: %w", err)
	}
	out := make([]string, 0, len(cortes))
	for _, c := range cortes {
		if _, ok := conocidos[c]; ok {
			out = append(out, c)
		}
	}
	return out, nil
}
