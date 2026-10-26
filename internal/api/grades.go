package api

// Handlers de EVALUACIÓN: indicadores, criterios y notas.
//
// Los nombres de los comandos y de los argumentos son EXACTAMENTE los que el
// frontend ya usaba contra Tauri: no se tocan.

import (
	"context"

	"schooltracker/internal/db"
)

// ---------------------------------------------------------------------------
// Registro
// ---------------------------------------------------------------------------

// registerGrades registra los comandos de indicadores, criterios y notas.
func registerGrades(s *Service) {
	// ── Configuración de evaluación ──────────────────────────────────────────

	s.Register("get_evaluation_config", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			GradoID           int64 `json:"gradoId"`
			AsignaturaID      int64 `json:"asignaturaId"`
			CorteEvaluativoID int64 `json:"corteEvaluativoId"`
			AnoLectivoID      int64 `json:"anoLectivoId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetEvaluationConfig(conn, a.GradoID, a.AsignaturaID, a.CorteEvaluativoID, a.AnoLectivoID)
	})

	s.Register("ensure_evaluation_indicator_count", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			GradoID           int64 `json:"gradoId"`
			AsignaturaID      int64 `json:"asignaturaId"`
			CorteEvaluativoID int64 `json:"corteEvaluativoId"`
			AnoLectivoID      int64 `json:"anoLectivoId"`
			DesiredCount      int   `json:"desiredCount"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.EnsureEvaluationIndicatorCount(
			conn, a.GradoID, a.AsignaturaID, a.CorteEvaluativoID, a.AnoLectivoID, a.DesiredCount,
		)
	})

	s.Register("get_indicadores_all", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetIndicadoresAll(conn)
	})

	s.Register("get_criterios_all", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetCriteriosAll(conn)
	})

	// ── Indicadores ─────────────────────────────────────────────────────────

	s.Register("update_indicador", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ID           int64   `json:"id"`
			Descripcion  string  `json:"descripcion"`
			Activo       bool    `json:"activo"`
			Instrumento  *string `json:"instrumento"`
			UnidadNumero *int64  `json:"unidadNumero"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.UpdateIndicador(conn, a.ID, a.Descripcion, a.Activo, a.Instrumento, a.UnidadNumero); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("set_indicador_plantilla", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ID          int64  `json:"id"`
			PlantillaID *int64 `json:"plantillaId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.SetIndicadorPlantilla(conn, a.ID, a.PlantillaID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// ── Criterios ───────────────────────────────────────────────────────────

	s.Register("update_criterio", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ID            int64  `json:"id"`
			Descripcion   string `json:"descripcion"`
			PuntajeMaximo int64  `json:"puntajeMaximo"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.UpdateCriterio(conn, a.ID, a.Descripcion, a.PuntajeMaximo); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("delete_criterio", func(_ context.Context, args map[string]any) (any, error) {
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
		if err := db.DeleteCriterio(conn, a.ID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// ── Indicadores por colegio + sección ──────────────────────────────────

	s.Register("get_indicadores_activos_colegio_seccion", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID         int64 `json:"colegioId"`
			SeccionID         int64 `json:"seccionId"`
			GradoID           int64 `json:"gradoId"`
			AsignaturaID      int64 `json:"asignaturaId"`
			CorteEvaluativoID int64 `json:"corteEvaluativoId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetIndicadoresActivosColegioSeccion(conn,
			a.ColegioID, a.SeccionID, a.GradoID, a.AsignaturaID, a.CorteEvaluativoID)
	})

	s.Register("set_indicador_colegio_seccion_activo", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID   int64 `json:"colegioId"`
			SeccionID   int64 `json:"seccionId"`
			IndicadorID int64 `json:"indicadorId"`
			Activo      bool  `json:"activo"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.SetIndicadorColegioSeccionActivo(conn,
			a.ColegioID, a.SeccionID, a.IndicadorID, a.Activo); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("reset_indicadores_colegio_seccion", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID         int64 `json:"colegioId"`
			SeccionID         int64 `json:"seccionId"`
			GradoID           int64 `json:"gradoId"`
			AsignaturaID      int64 `json:"asignaturaId"`
			CorteEvaluativoID int64 `json:"corteEvaluativoId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.ResetIndicadoresColegioSeccion(conn,
			a.ColegioID, a.SeccionID, a.GradoID, a.AsignaturaID, a.CorteEvaluativoID)
	})

	// ── Notas ───────────────────────────────────────────────────────────────

	s.Register("vaciar_notas_indicador", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ID           int64 `json:"id"`
			CorteID      int64 `json:"corteId"`
			AsignaturaID int64 `json:"asignaturaId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.VaciarNotasIndicador(conn, a.ID, a.CorteID, a.AsignaturaID)
	})

	s.Register("get_notas_by_filters", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			GradoID      int64  `json:"gradoId"`
			SeccionID    int64  `json:"seccionId"`
			CorteID      int64  `json:"corteId"`
			AsignaturaID int64  `json:"asignaturaId"`
			AnoLectivoID *int64 `json:"anoLectivoId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetNotasByFilters(conn,
			a.GradoID, a.SeccionID, a.CorteID, a.AsignaturaID, a.AnoLectivoID)
	})

	s.Register("save_notas_estudiantes", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Notas        []db.NotaEstudianteRequest `json:"notas"`
			CorteID      int64                      `json:"corteId"`
			AsignaturaID int64                      `json:"asignaturaId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.SaveNotasEstudiantes(conn, a.Notas, a.CorteID, a.AsignaturaID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("delete_notas", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			CorteEvaluativoID int64  `json:"corteEvaluativoId"`
			AsignaturaID      int64  `json:"asignaturaId"`
			EstudianteID      int64  `json:"estudianteId"`
			CriterioID        int64  `json:"criterioId"`
			GradoID           *int64 `json:"gradoId"`
			SeccionID         *int64 `json:"seccionId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.DeleteNotas(conn,
			a.CorteEvaluativoID, a.AsignaturaID, a.EstudianteID, a.CriterioID,
			a.GradoID, a.SeccionID)
	})

	s.Register("get_pcts_por_corte", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			GradoID      int64   `json:"gradoId"`
			SeccionID    int64   `json:"seccionId"`
			AsignaturaID int64   `json:"asignaturaId"`
			CortesIDs    []int64 `json:"cortesIds"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetPctsPorCorte(conn, a.GradoID, a.SeccionID, a.AsignaturaID, a.CortesIDs)
	})

	s.Register("get_notas_count", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			GradoID      int64 `json:"gradoId"`
			SeccionID    int64 `json:"seccionId"`
			CorteID      int64 `json:"corteId"`
			AsignaturaID int64 `json:"asignaturaId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetNotasCount(conn, a.GradoID, a.SeccionID, a.CorteID, a.AsignaturaID)
	})

	s.Register("get_notas_count_all", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetNotasCountAll(conn)
	})

	s.Register("get_notas_all", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetNotasAll(conn)
	})
}
