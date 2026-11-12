package api

// School-year period commands.
//
// The period lives in `app_settings` (see internal/db/periodo_lectivo.go): it
// is global for every school and keyed by the school-year NAME, never by id.
// `app_settings` is part of the sync manifest, so these rows travel and are
// restored from the cloud with no protocol change.

import (
	"context"
	"fmt"

	"schooltracker/internal/db"
)

// periodoSchoolYear is one row of `get_periodos_ano_lectivo`: every existing
// school year, with empty dates when it has no period configured.
type periodoSchoolYear struct {
	Nombre string `json:"nombre"`
	Inicio string `json:"inicio"`
	Fin    string `json:"fin"`
}

func registerPeriodoAnoLectivo(s *Service) {
	s.Register("get_periodos_ano_lectivo", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		periodos, err := db.ListarPeriodosAnoLectivo(conn)
		if err != nil {
			return nil, err
		}

		rows, err := conn.Query("SELECT nombre FROM ano_lectivo ORDER BY nombre")
		if err != nil {
			return nil, fmt.Errorf("listing school years: %w", err)
		}
		defer rows.Close()

		out := []periodoSchoolYear{}
		for rows.Next() {
			var nombre string
			if err := rows.Scan(&nombre); err != nil {
				return nil, fmt.Errorf("reading a school year: %w", err)
			}
			p := periodos[nombre]
			out = append(out, periodoSchoolYear{Nombre: nombre, Inicio: p.Inicio, Fin: p.Fin})
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("listing school years: %w", err)
		}
		return out, nil
	})

	s.Register("set_periodo_ano_lectivo", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Nombre string `json:"nombre"`
			Inicio string `json:"inicio"`
			Fin    string `json:"fin"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.GuardarPeriodoAnoLectivo(conn, a.Nombre, a.Inicio, a.Fin); err != nil {
			return nil, err
		}
		return nil, nil
	})
}
