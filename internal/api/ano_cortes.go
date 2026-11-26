package api

// Commands for the grading periods enabled in each school year.
//
// The four system terms stay in `corte_evaluativo`; only the per-year subset
// changes, stored in `app_settings` (see internal/db/ano_cortes.go). The
// settings travel through the existing sync protocol with no worker change.

import (
	"context"
	"fmt"

	"schooltracker/internal/db"
)

type anoCortesYear struct {
	Nombre string   `json:"nombre"`
	Cortes []string `json:"cortes"`
}

func registerAnoCortes(s *Service) {
	// One row per school year, with an empty list meaning "every term".
	s.Register("get_cortes_ano_lectivo", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		configurados, err := db.ListarCortesAno(conn)
		if err != nil {
			return nil, err
		}
		filas, err := conn.Query("SELECT nombre FROM ano_lectivo ORDER BY nombre")
		if err != nil {
			return nil, fmt.Errorf("listing school years: %w", err)
		}
		defer filas.Close()

		out := []anoCortesYear{}
		for filas.Next() {
			var nombre string
			if err := filas.Scan(&nombre); err != nil {
				return nil, fmt.Errorf("reading a school year: %w", err)
			}
			out = append(out, anoCortesYear{Nombre: nombre, Cortes: configurados[nombre]})
		}
		if err := filas.Err(); err != nil {
			return nil, fmt.Errorf("listing school years: %w", err)
		}
		return out, nil
	})

	s.Register("set_cortes_ano_lectivo", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Nombre string   `json:"nombre"`
			Cortes []string `json:"cortes"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.SetCortesAno(conn, a.Nombre, a.Cortes); err != nil {
			return nil, err
		}
		return nil, nil
	})
}
