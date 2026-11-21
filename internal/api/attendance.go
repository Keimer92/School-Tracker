package api

// Handlers de ASISTENCIA.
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

// registerAttendance registra los comandos de asistencia.
func registerAttendance(s *Service) {
	s.Register("get_asistencia_estudiantes", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Fecha        string  `json:"fecha"`
			AnoLectivoID int64   `json:"anoLectivoId"`
			ColegioID    int64   `json:"colegioId"`
			GradoID      int64   `json:"gradoId"`
			SeccionID    int64   `json:"seccionId"`
			Sexo         *string `json:"sexo"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		// `colegioId` se acepta pero no filtra (igual que en el original, donde
		// es `_colegioId`). `anoLectivoId` SÍ filtra: cada fila de estudiante es
		// una matrícula y el mismo grado/sección se repite entre años.
		return db.GetAsistenciaEstudiantes(conn, a.Fecha, a.AnoLectivoID, a.GradoID, a.SeccionID, a.Sexo)
	})

	s.Register("get_asistencia_estudiantes_rango", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			FechaInicio  string  `json:"fechaInicio"`
			FechaFin     string  `json:"fechaFin"`
			AnoLectivoID int64   `json:"anoLectivoId"`
			GradoID      int64   `json:"gradoId"`
			SeccionID    int64   `json:"seccionId"`
			Sexo         *string `json:"sexo"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetAsistenciaEstudiantesRango(conn, a.FechaInicio, a.FechaFin, a.AnoLectivoID, a.GradoID, a.SeccionID, a.Sexo)
	})

	s.Register("get_asistencia_rango", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			FechaInicio  string `json:"fechaInicio"`
			FechaFin     string `json:"fechaFin"`
			AnoLectivoID int64  `json:"anoLectivoId"`
			ColegioID    int64  `json:"colegioId"`
			GradoID      int64  `json:"gradoId"`
			SeccionID    int64  `json:"seccionId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetAsistenciaRango(conn, a.FechaInicio, a.FechaFin, a.AnoLectivoID, a.GradoID, a.SeccionID)
	})

	s.Register("get_monthly_attendance_pct", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			GradoID   int64  `json:"gradoId"`
			SeccionID int64  `json:"seccionId"`
			Fecha     string `json:"fecha"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetMonthlyAttendancePct(conn, a.GradoID, a.SeccionID, a.Fecha)
	})

	s.Register("save_asistencia", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Records []db.AsistenciaRecord `json:"records"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.SaveAsistencia(conn, a.Records); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("delete_asistencia_batch", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			EstudianteIDs []int64 `json:"estudianteIds"`
			Fecha         string  `json:"fecha"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.DeleteAsistenciaBatch(conn, a.EstudianteIDs, a.Fecha); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("delete_asistencia_rango", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			EstudianteIDs []int64 `json:"estudianteIds"`
			FechaInicio   string  `json:"fechaInicio"`
			FechaFin      string  `json:"fechaFin"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.DeleteAsistenciaRango(conn, a.EstudianteIDs, a.FechaInicio, a.FechaFin); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("get_dias_sin_clases", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID   int64  `json:"colegioId"`
			GradoID     *int64 `json:"gradoId"`
			SeccionID   *int64 `json:"seccionId"`
			FechaInicio string `json:"fechaInicio"`
			FechaFin    string `json:"fechaFin"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetDiasSinClases(conn, a.ColegioID, a.GradoID, a.SeccionID, a.FechaInicio, a.FechaFin)
	})

	s.Register("set_dias_sin_clases", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID   int64    `json:"colegioId"`
			GradoID     *int64   `json:"gradoId"`
			SeccionID   *int64   `json:"seccionId"`
			Fechas      []string `json:"fechas"`
			Descripcion string   `json:"descripcion"`
			Activo      bool     `json:"activo"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.SetDiasSinClases(conn, a.ColegioID, a.GradoID, a.SeccionID, a.Fechas, a.Descripcion, a.Activo); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("get_colegio_dias_asistencia", func(_ context.Context, args map[string]any) (any, error) {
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
		return db.GetColegioDiasAsistencia(conn, a.ColegioID)
	})

	s.Register("save_colegio_dias_asistencia", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Config db.ColegioDiasAsistencia `json:"config"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.SaveColegioDiasAsistencia(conn, a.Config); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("get_grados_secciones_sin_asistencia_hoy", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID int64  `json:"colegioId"`
			Fecha     string `json:"fecha"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetGradosSeccionesSinAsistenciaHoy(conn, a.ColegioID, a.Fecha)
	})

	s.Register("get_pendientes_asistencia_filtrados", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Colegios  []int64 `json:"colegios"`
			Grados    []int64 `json:"grados"`
			Secciones []int64 `json:"secciones"`
			Fecha     string  `json:"fecha"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetPendientesAsistenciaFiltrados(conn, a.Colegios, a.Grados, a.Secciones, a.Fecha)
	})
}
