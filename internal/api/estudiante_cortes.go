package api

// Commands for per-student term visibility.
//
// A student who transfers in mid-year is only visible in the terms the user
// marks. The data lives in `app_settings` (see internal/db/estudiante_cortes.go)
// keyed by the student's `codigo`, so it travels through the existing sync
// protocol with no worker change.

import (
	"context"
	"database/sql"

	"schooltracker/internal/db"
)

func registerEstudianteCortes(s *Service) {
	// Finalized ("locked") terms of one school year. The year may come as an id
	// (what the UI has) or as a name (already resolved).
	s.Register("get_cortes_finalizados", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			AnoLectivoID int64  `json:"anoLectivoId"`
			AnoNombre    string `json:"anoNombre"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		nombre := a.AnoNombre
		if nombre == "" && a.AnoLectivoID > 0 {
			err := conn.QueryRow("SELECT nombre FROM ano_lectivo WHERE id = ?", a.AnoLectivoID).Scan(&nombre)
			if err == sql.ErrNoRows {
				return []string{}, nil
			}
			if err != nil {
				return nil, err
			}
		}
		return db.CortesFinalizados(conn, nombre)
	})

	// Terms of ONE student. Empty = every term.
	s.Register("get_estudiante_cortes", func(_ context.Context, args map[string]any) (any, error) {
		codigo, err := StringArg(args, "codigo")
		if err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetEstudianteCortes(conn, codigo)
	})

	// Terms of MANY students at once, keyed by `codigo`. Absent key = every term.
	s.Register("get_estudiantes_cortes", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Codigos []string `json:"codigos"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetEstudiantesCortes(conn, a.Codigos)
	})

	// Replaces the visible terms of one student. Empty list = every term.
	s.Register("set_estudiante_cortes", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Codigo string   `json:"codigo"`
			Cortes []string `json:"cortes"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.SetEstudianteCortes(conn, a.Codigo, a.Cortes); err != nil {
			return nil, err
		}
		return nil, nil
	})
}
