package db

// Per-student term visibility.
//
// WHY IT EXISTS: a student who transfers in mid-year only takes the terms that
// are still open. Without this, they appear in every term's grade grid and
// teachers see empty rows for terms the child never attended.
//
// STORAGE: `app_settings`, one row per student, keyed by the student's
// `codigo` (the row identity that the sync protocol already reconciles by):
//
//	key   = "estudiante_cortes:" + <codigo>
//	value = {"cortes":["1er corte evaluativo", ...]}
//
// Term NAMES, never ids: local ids diverge between devices and the protocol
// reconciles catalogs by `nombre`.
//
// SEMANTICS: a missing row, an empty list or a corrupt row means "visible in
// every term". That is the historical behavior, so existing students keep
// working and no migration/backfill is needed.
//
// `app_settings` is part of the sync manifest (`key,value,updated_at`), so
// these rows travel with no protocol or worker change. They are never deleted
// (app_settings has no tombstones); clearing writes an empty list.

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

const prefijoEstudianteCortes = "estudiante_cortes:"
const prefijoCorteFinalizado = "notas_corte_finalizado:"

type estudianteCortesPayload struct {
	Cortes []string `json:"cortes"`
}

// GetEstudianteCortes returns the term names in which one student is visible.
// An empty slice means "every term".
func GetEstudianteCortes(conn *sql.DB, codigo string) ([]string, error) {
	codigo = strings.TrimSpace(codigo)
	if codigo == "" {
		return []string{}, nil
	}
	var raw string
	err := conn.QueryRow(
		"SELECT value FROM app_settings WHERE key = ?",
		prefijoEstudianteCortes+codigo,
	).Scan(&raw)
	if err == sql.ErrNoRows {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the visible terms of student %q: %w", codigo, err)
	}
	var p estudianteCortesPayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		// A corrupt row must not hide a student from every term.
		return []string{}, nil
	}
	return normalizarCortes(p.Cortes), nil
}

// SetEstudianteCortes stores the term names in which one student is visible.
// An empty list means "every term" (the row is kept, never deleted).
func SetEstudianteCortes(conn *sql.DB, codigo string, cortes []string) error {
	codigo = strings.TrimSpace(codigo)
	if codigo == "" {
		return fmt.Errorf("the student code is required")
	}
	payload, err := json.Marshal(estudianteCortesPayload{Cortes: normalizarCortes(cortes)})
	if err != nil {
		return fmt.Errorf("encoding the visible terms of student %q: %w", codigo, err)
	}
	_, err = conn.Exec(
		`INSERT INTO app_settings (key, value, updated_at)
		 VALUES (?, ?, datetime('now'))
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		prefijoEstudianteCortes+codigo, string(payload),
	)
	if err != nil {
		return fmt.Errorf("saving the visible terms of student %q: %w", codigo, err)
	}
	return nil
}

// GetEstudiantesCortes returns the configured terms for many students at once,
// keyed by `codigo`. Students with no row are absent from the map (meaning
// "every term"). Used by the grade grid to hide students per term in one call.
func GetEstudiantesCortes(conn *sql.DB, codigos []string) (map[string][]string, error) {
	out := map[string][]string{}
	limpios := make([]string, 0, len(codigos))
	vistos := map[string]struct{}{}
	for _, c := range codigos {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if _, ok := vistos[c]; ok {
			continue
		}
		vistos[c] = struct{}{}
		limpios = append(limpios, c)
	}
	if len(limpios) == 0 {
		return out, nil
	}

	// SQLite limits the number of bound variables; chunk the IN list.
	const lote = 400
	for inicio := 0; inicio < len(limpios); inicio += lote {
		fin := inicio + lote
		if fin > len(limpios) {
			fin = len(limpios)
		}
		parte := limpios[inicio:fin]
		args := make([]any, 0, len(parte))
		marcas := make([]string, 0, len(parte))
		for _, c := range parte {
			args = append(args, prefijoEstudianteCortes+c)
			marcas = append(marcas, "?")
		}
		rows, err := conn.Query(
			"SELECT key, value FROM app_settings WHERE key IN ("+strings.Join(marcas, ",")+")",
			args...,
		)
		if err != nil {
			return nil, fmt.Errorf("reading visible terms: %w", err)
		}
		for rows.Next() {
			var key, raw string
			if err := rows.Scan(&key, &raw); err != nil {
				rows.Close()
				return nil, fmt.Errorf("reading a visible-terms row: %w", err)
			}
			var p estudianteCortesPayload
			if err := json.Unmarshal([]byte(raw), &p); err != nil {
				continue
			}
			out[strings.TrimPrefix(key, prefijoEstudianteCortes)] = normalizarCortes(p.Cortes)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, fmt.Errorf("reading visible terms: %w", err)
		}
		rows.Close()
	}
	return out, nil
}

// CortesFinalizados returns the term names of one school year that are locked
// ("Finalizar corte"). The year is matched by NAME because the settings key is
// built from names, never from ids.
func CortesFinalizados(conn *sql.DB, anoNombre string) ([]string, error) {
	anoNombre = strings.TrimSpace(anoNombre)
	out := []string{}
	if anoNombre == "" {
		return out, nil
	}
	prefijoAno := prefijoCorteFinalizado + anoNombre + ":"
	rows, err := conn.Query(
		"SELECT key, value FROM app_settings WHERE key LIKE 'notas_corte_finalizado:%'",
	)
	if err != nil {
		return nil, fmt.Errorf("reading the finalized terms: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, fmt.Errorf("reading a finalized-term row: %w", err)
		}
		if !strings.HasPrefix(key, prefijoAno) {
			continue
		}
		var info struct {
			Finalizado bool `json:"finalizado"`
		}
		if err := json.Unmarshal([]byte(raw), &info); err != nil || !info.Finalizado {
			continue
		}
		out = append(out, strings.TrimPrefix(key, prefijoAno))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the finalized terms: %w", err)
	}
	return out, nil
}

// normalizarCortes trims, drops empties and removes duplicates while keeping
// the caller's order. It never returns nil, so the JSON is always an array.
func normalizarCortes(cortes []string) []string {
	out := make([]string, 0, len(cortes))
	vistos := map[string]struct{}{}
	for _, c := range cortes {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if _, ok := vistos[c]; ok {
			continue
		}
		vistos[c] = struct{}{}
		out = append(out, c)
	}
	return out
}
