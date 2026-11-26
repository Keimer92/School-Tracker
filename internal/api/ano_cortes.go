package api

// Commands for the default grading period of each school year.
//
// The four system terms stay in `corte_evaluativo` and are always available in
// the selectors; only the per-year default changes, stored in `app_settings`
// (see internal/db/ano_cortes.go). The choice travels through the existing sync
// protocol with no worker change.

import (
	"context"
	"fmt"

	"schooltracker/internal/db"
)

type anoCorteDefaultYear struct {
	Nombre string `json:"nombre"`
	Corte  string `json:"corte"`
}

func registerAnoCortes(s *Service) {
	// One row per school year; an empty `corte` means "no default configured".
	s.Register("get_corte_default_ano", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		configurados, err := db.ListarCortesDefaultAno(conn)
		if err != nil {
			return nil, err
		}
		filas, err := conn.Query("SELECT nombre FROM ano_lectivo ORDER BY nombre")
		if err != nil {
			return nil, fmt.Errorf("listing school years: %w", err)
		}
		defer filas.Close()

		out := []anoCorteDefaultYear{}
		for filas.Next() {
			var nombre string
			if err := filas.Scan(&nombre); err != nil {
				return nil, fmt.Errorf("reading a school year: %w", err)
			}
			out = append(out, anoCorteDefaultYear{Nombre: nombre, Corte: configurados[nombre]})
		}
		if err := filas.Err(); err != nil {
			return nil, fmt.Errorf("listing school years: %w", err)
		}
		return out, nil
	})

	s.Register("set_corte_default_ano", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Nombre string `json:"nombre"`
			Corte  string `json:"corte"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.SetCorteDefaultAno(conn, a.Nombre, a.Corte); err != nil {
			return nil, err
		}
		return nil, nil
	})
}
