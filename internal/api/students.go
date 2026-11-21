package api

// Handlers de ALUMNOS: alta, edición, retiro (baja lógica), reactivación y
// promoción.
//
// Los nombres de los comandos y de los argumentos son EXACTAMENTE los que el
// frontend ya usaba contra Tauri: no se tocan.
//
// La lógica (SQL, transacciones y tombstones) vive en `internal/db/students.go`;
// acá solo se traduce el `map[string]any` a los tipos que espera la BD.
//
// OJO con el casing de los argumentos:
//
//   - `add_student` / `update_student` reciben el alumno dentro de `student`.
//   - `get_student_impact` recibe `studentId` (NO `estudianteId`).
//   - `delete_student` recibe `id` y, opcionalmente, `motivo`.
//   - `reactivar_estudiantes_batch` / `delete_student_batch` reciben `ids`.

import (
	"context"
	"fmt"

	"schooltracker/internal/db"
)

// ---------------------------------------------------------------------------
// Registro
// ---------------------------------------------------------------------------

// registerStudents registra los comandos de alumnos.
func registerStudents(s *Service) {
	// --- Alta / edición ----------------------------------------------------

	s.Register("add_student", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Student db.StudentInput `json:"student"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.AddStudent(conn, a.Student)
	})

	s.Register("update_student", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Student db.StudentInput `json:"student"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		if a.Student.ID == nil {
			return nil, fmt.Errorf("falta el id del estudiante")
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.UpdateStudent(conn, a.Student); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// --- Retiro (baja LÓGICA) ---------------------------------------------

	s.Register("delete_student", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ID     int64   `json:"id"`
			Motivo *string `json:"motivo"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		motivo := ""
		if a.Motivo != nil {
			motivo = *a.Motivo
		}
		if err := db.DeleteStudent(conn, a.ID, motivo); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("delete_student_batch", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			IDs []int64 `json:"ids"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if err := db.DeleteStudentBatch(conn, a.IDs); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// --- Reactivación ------------------------------------------------------

	s.Register("reactivar_estudiante", func(_ context.Context, args map[string]any) (any, error) {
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
		if err := db.ReactivarEstudiante(conn, a.ID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("reactivar_estudiantes_batch", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			IDs []int64 `json:"ids"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.ReactivarEstudiantesBatch(conn, a.IDs)
	})

	// --- Consultas ---------------------------------------------------------

	// El frontend manda `studentId` (no `estudianteId`).
	s.Register("get_student_impact", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			StudentID    *int64 `json:"studentId"`
			EstudianteID *int64 `json:"estudianteId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		id := a.StudentID
		if id == nil {
			id = a.EstudianteID
		}
		if id == nil {
			return nil, fmt.Errorf("falta el argumento %q", "studentId")
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetStudentImpact(conn, *id)
	})

	s.Register("get_estudiantes_retirados", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			AnoLectivoID *int64  `json:"anoLectivoId"`
			ColegioID    *int64  `json:"colegioId"`
			GradoID      *int64  `json:"gradoId"`
			SeccionID    *int64  `json:"seccionId"`
			Sexo         *string `json:"sexo"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetEstudiantesRetirados(conn, a.AnoLectivoID, a.ColegioID, a.GradoID, a.SeccionID, a.Sexo)
	})

	s.Register("get_secundaria_colegios", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetSecundariaColegios(conn)
	})

	// --- Promoción ---------------------------------------------------------

	// Cuántas matrículas del año origen todavía no existen en el año destino.
	// Lo usa el aviso de promoción: con historial por año el cálculo no se
	// puede hacer en el frontend (la lista de estudiantes excluye retirados y
	// el backend sí cuenta sus matrículas).
	s.Register("get_promotion_pending", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			FromAnoID int64 `json:"fromAnoId"`
			ToAnoID   int64 `json:"toAnoId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.CountPromotionPending(conn, a.FromAnoID, a.ToAnoID)
	})

	s.Register("promote_students", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			FromAnoID int64 `json:"fromAnoId"`
			ToAnoID   int64 `json:"toAnoId"`
			// El frontend manda un Record<number, number> (colegio origen →
			// colegio destino) cuando el usuario elige dónde mandar a los 6to
			// grados de Primaria.
			ColegioDestinoMap map[string]int64 `json:"colegioDestinoMap"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}

		// OJO: si el frontend NO manda el mapa, tiene que quedar `nil` (y no un
		// mapa vacío): en Rust es `Option<HashMap>` y con `None` la promoción
		// de un 6to grado usa el colegio Secundaria único; con un mapa vacío
		// (Some) no encuentra destino y lo cuenta como graduado.
		var destino map[int64]int64
		if a.ColegioDestinoMap != nil {
			destino = map[int64]int64{}
			for k, v := range a.ColegioDestinoMap {
				var from int64
				if _, err := fmt.Sscanf(k, "%d", &from); err != nil {
					return nil, fmt.Errorf("colegioDestinoMap inválido: %q", k)
				}
				destino[from] = v
			}
		}

		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.PromoteStudents(conn, a.FromAnoID, a.ToAnoID, destino)
	})
}
