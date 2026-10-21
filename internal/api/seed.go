package api

import (
	"context"
	"fmt"

	"schooltracker/internal/db"
)

// registerSeed registra los comandos del asistente de bienvenida.
//
// Original en Rust (`db.rs`):
//   - `get_seed_options`  → las opciones por defecto que ofrece el asistente.
//   - `seed_selected_data` → siembra lo que el usuario eligió.
func registerSeed(s *Service) {
	// get_seed_options: las opciones por defecto del asistente.
	s.Register("get_seed_options", func(_ context.Context, _ map[string]any) (any, error) {
		return db.GetSeedOptions(), nil
	})

	// seed_selected_data: siembra lo que el usuario eligió en el asistente.
	//
	// El frontend lo invoca así (WelcomePage.svelte):
	//
	//	bridge.invoke('seed_selected_data', {
	//	  selections: {
	//	    anos: [...],
	//	    colegios: [{ nombre, tipo, dias: {...}, asignaturas: [...] }],
	//	    grados: [{ nombre, cualitativo }],
	//	    secciones: [...],
	//	    asignaturas: [{ nombre, cualitativo }],
	//	  }
	//	})
	s.Register("seed_selected_data", func(_ context.Context, args map[string]any) (any, error) {
		var payload struct {
			Selections db.SeedSelections `json:"selections"`
		}
		if err := Decode(args, &payload); err != nil {
			return nil, fmt.Errorf("argumentos inválidos para seed_selected_data: %w", err)
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.SeedSelectedData(conn, payload.Selections); err != nil {
			return nil, err
		}
		return nil, nil
	})
}
