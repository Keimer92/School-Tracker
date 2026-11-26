package api

// Handlers del CRUD de CATÁLOGOS.
//
// Los nombres de los comandos y de los argumentos son EXACTAMENTE los que el
// frontend ya usaba contra Tauri: no se tocan.
//
// La lógica (SQL, transacciones y tombstones) vive en `internal/db/catalog.go`;
// acá solo se traduce el `map[string]any` a los tipos que espera la BD.

import (
	"context"
	"encoding/json"
	"fmt"

	"schooltracker/internal/db"
)

// ---------------------------------------------------------------------------
// Registro
// ---------------------------------------------------------------------------

// registerCatalog registra los comandos de catálogos.
func registerCatalog(s *Service) {
	registerCatalogSimple(s)
	registerCatalogActive(s)
	registerCatalogColegio(s)
	registerCatalogRelaciones(s)
	registerCatalogDependencias(s)
}

// registerCatalogSimple registra el CRUD de las tablas SIN columna `activo`:
// `asignatura`, `grado` y `seccion`.
func registerCatalogSimple(s *Service) {
	// Tabla <-> prefijo del comando: asignatura -> add_asignatura, etc.
	tablas := []struct {
		tabla   string
		prefijo string
	}{
		{"asignatura", "asignatura"},
		{"grado", "grado"},
		{"seccion", "seccion"},
	}

	for _, t := range tablas {
		tabla, prefijo := t.tabla, t.prefijo

		s.Register("add_"+prefijo, func(_ context.Context, args map[string]any) (any, error) {
			var a struct {
				Nombre string `json:"nombre"`
			}
			if err := Decode(args, &a); err != nil {
				return nil, err
			}
			conn, err := db.Default()
			if err != nil {
				return nil, err
			}
			return db.AddCatalogSimple(conn, tabla, a.Nombre)
		})

		s.Register("update_"+prefijo, func(_ context.Context, args map[string]any) (any, error) {
			var a struct {
				ID          int64  `json:"id"`
				Nombre      string `json:"nombre"`
				Cualitativo bool   `json:"cualitativo"`
			}
			if err := Decode(args, &a); err != nil {
				return nil, err
			}
			conn, err := db.Default()
			if err != nil {
				return nil, err
			}
			if err := db.UpdateCatalogSimple(conn, tabla, a.ID, a.Nombre, a.Cualitativo); err != nil {
				return nil, err
			}
			return nil, nil
		})

		s.Register("delete_"+prefijo, func(_ context.Context, args map[string]any) (any, error) {
			var a struct {
				ID int64 `json:"id"`
			}
			if err := Decode(args, &a); err != nil {
				return nil, err
			}
			conn, err := db.Default()
			if err != nil {
				return nil, err
			}
			if err := db.DeleteCatalogSimple(conn, tabla, a.ID); err != nil {
				return nil, err
			}
			return nil, nil
		})
	}
}

// registerCatalogActive registra el CRUD de las tablas CON columna `activo`:
// `ano_lectivo` (comandos `*_ano`) y `corte_evaluativo` (comandos `*_corte`).
func registerCatalogActive(s *Service) {
	tablas := []struct {
		tabla   string
		prefijo string
	}{
		{"ano_lectivo", "ano"},
		{"corte_evaluativo", "corte"},
	}

	for _, t := range tablas {
		tabla, prefijo := t.tabla, t.prefijo

		s.Register("add_"+prefijo, func(_ context.Context, args map[string]any) (any, error) {
			var a struct {
				Nombre string `json:"nombre"`
			}
			if err := Decode(args, &a); err != nil {
				return nil, err
			}
			conn, err := db.Default()
			if err != nil {
				return nil, err
			}
			// School years must be appended above the current maximum. The
			// check does not apply to grading periods, which share this handler.
			if tabla == "ano_lectivo" {
				if err := db.ValidarAltaAnoLectivo(conn, a.Nombre); err != nil {
					return nil, err
				}
			}
			return db.AddCatalogActive(conn, tabla, a.Nombre)
		})

		s.Register("update_"+prefijo, func(_ context.Context, args map[string]any) (any, error) {
			var a struct {
				ID          int64  `json:"id"`
				Nombre      string `json:"nombre"`
				Cualitativo bool   `json:"cualitativo"`
			}
			if err := Decode(args, &a); err != nil {
				return nil, err
			}
			conn, err := db.Default()
			if err != nil {
				return nil, err
			}
			// A year with data cannot be renamed, and an empty one only upward.
			if tabla == "ano_lectivo" {
				if err := db.ValidarRenombradoAnoLectivo(conn, a.ID, a.Nombre); err != nil {
					return nil, err
				}
			}
			if err := db.UpdateCatalogActive(conn, tabla, a.ID, a.Nombre, a.Cualitativo); err != nil {
				return nil, err
			}
			return nil, nil
		})

		s.Register("delete_"+prefijo, func(_ context.Context, args map[string]any) (any, error) {
			var a struct {
				ID int64 `json:"id"`
			}
			if err := Decode(args, &a); err != nil {
				return nil, err
			}
			conn, err := db.Default()
			if err != nil {
				return nil, err
			}
			if err := db.DeleteCatalogActive(conn, tabla, a.ID); err != nil {
				return nil, err
			}
			return nil, nil
		})

		s.Register("set_active_"+prefijo, func(_ context.Context, args map[string]any) (any, error) {
			var a struct {
				ID int64 `json:"id"`
			}
			if err := Decode(args, &a); err != nil {
				return nil, err
			}
			conn, err := db.Default()
			if err != nil {
				return nil, err
			}
			if err := db.SetActiveCatalog(conn, tabla, a.ID); err != nil {
				return nil, err
			}
			return nil, nil
		})
	}
}

// registerCatalogColegio registra el CRUD propio de `colegio`.
func registerCatalogColegio(s *Service) {
	s.Register("add_colegio", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Nombre string `json:"nombre"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.AddColegio(conn, a.Nombre)
	})

	s.Register("update_colegio", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ID          int64  `json:"id"`
			Nombre      string `json:"nombre"`
			Cualitativo bool   `json:"cualitativo"`
			Tipo        string `json:"tipo"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.UpdateColegio(conn, a.ID, a.Nombre, a.Cualitativo, a.Tipo); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("delete_colegio", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ID int64 `json:"id"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.DeleteColegio(conn, a.ID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("update_colegio_order", func(_ context.Context, args map[string]any) (any, error) {
		ids, err := decodeOrderItems(args)
		if err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.UpdateColegioOrder(conn, ids); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

// decodeOrderItems acepta las DOS formas que puede mandar el frontend:
//
//   - un array de ids sueltos: `[1, 2, 3]` (lo que manda hoy el frontend);
//   - un array de objetos `CategoryItem`: `[{ "id": 1 }, …]` (lo que declara
//     el original en Rust, que usa `item.id`).
func decodeOrderItems(args map[string]any) ([]int64, error) {
	raw, ok := args["items"]
	if !ok || raw == nil {
		return nil, nil
	}

	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("el argumento %q debe ser una lista", "items")
	}

	ids := make([]int64, 0, len(items))
	for _, item := range items {
		switch v := item.(type) {
		case float64:
			ids = append(ids, int64(v))
		case int64:
			ids = append(ids, v)
		case int:
			ids = append(ids, int64(v))
		case json.Number:
			n, err := v.Int64()
			if err != nil {
				return nil, fmt.Errorf("id inválido en la lista de orden: %w", err)
			}
			ids = append(ids, n)
		case map[string]any:
			rawID, ok := v["id"]
			if !ok || rawID == nil {
				// `CategoryItem.id` es `Option<i64>`: sin id no hay nada que
				// ordenar (el original simplemente lo salteaba).
				continue
			}
			id, err := toInt64(rawID)
			if err != nil {
				return nil, fmt.Errorf("id inválido en la lista de orden: %w", err)
			}
			ids = append(ids, id)
		default:
			return nil, fmt.Errorf("elemento inválido en la lista de orden")
		}
	}
	return ids, nil
}

// toInt64 convierte un número JSON (float64, int, int64 o json.Number) a int64.
func toInt64(v any) (int64, error) {
	switch n := v.(type) {
	case float64:
		return int64(n), nil
	case int64:
		return n, nil
	case int:
		return int64(n), nil
	case json.Number:
		return n.Int64()
	default:
		return 0, fmt.Errorf("no es un número")
	}
}

// registerCatalogRelaciones registra los comandos de relaciones.
func registerCatalogRelaciones(s *Service) {
	s.Register("set_colegio_grado", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID   int64 `json:"colegioId"`
			GradoID     int64 `json:"gradoId"`
			Activo      bool  `json:"activo"`
			Cualitativo bool  `json:"cualitativo"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.SetColegioGrado(conn, a.ColegioID, a.GradoID, a.Activo, a.Cualitativo); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("delete_colegio_grado", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID int64 `json:"colegioId"`
			GradoID   int64 `json:"gradoId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.DeleteColegioGrado(conn, a.ColegioID, a.GradoID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// Asignatura <-> colegio
	s.Register("assign_subject_to_colegio", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID    int64 `json:"colegioId"`
			AsignaturaID int64 `json:"asignaturaId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.AssignSubjectToColegio(conn, a.ColegioID, a.AsignaturaID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("unassign_subject_from_colegio", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID    int64 `json:"colegioId"`
			AsignaturaID int64 `json:"asignaturaId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.UnassignSubjectFromColegio(conn, a.ColegioID, a.AsignaturaID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("assign_all_subjects_to_colegio", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID int64 `json:"colegioId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.AssignAllSubjectsToColegio(conn, a.ColegioID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("unassign_all_subjects_from_colegio", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID int64 `json:"colegioId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.UnassignAllSubjectsFromColegio(conn, a.ColegioID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// Asignatura <-> grado
	s.Register("assign_subject_to_grade", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			GradoID      int64 `json:"gradoId"`
			AsignaturaID int64 `json:"asignaturaId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.AssignSubjectToGrade(conn, a.GradoID, a.AsignaturaID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("unassign_subject_from_grade", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			GradoID      int64 `json:"gradoId"`
			AsignaturaID int64 `json:"asignaturaId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.UnassignSubjectFromGrade(conn, a.GradoID, a.AsignaturaID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("assign_all_subjects_to_grade", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			GradoID int64 `json:"gradoId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.AssignAllSubjectsToGrade(conn, a.GradoID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("unassign_all_subjects_from_grade", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			GradoID int64 `json:"gradoId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.UnassignAllSubjectsFromGrade(conn, a.GradoID); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

// registerCatalogDependencias registra los comandos de dependencias y borrado
// forzado.
func registerCatalogDependencias(s *Service) {
	s.Register("check_category_dependencies", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Table string `json:"table"`
			ID    int64  `json:"id"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.CheckCategoryDependencies(conn, a.Table, a.ID)
	})

	// Used by the frontend to decide whether a year may be renamed and whether
	// its deletion needs the typed confirmation.
	s.Register("ano_lectivo_tiene_datos", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ID int64 `json:"id"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.AnoLectivoTieneDatos(conn, a.ID)
	})

	s.Register("delete_category_force", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Table string `json:"table"`
			ID    int64  `json:"id"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.DeleteCategoryForce(conn, a.Table, a.ID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("delete_category_force_batch", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Table string  `json:"table"`
			IDs   []int64 `json:"ids"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.DeleteCategoryForceBatch(conn, a.Table, a.IDs); err != nil {
			return nil, err
		}
		return nil, nil
	})
}
