package api

import (
	"context"
	"database/sql"
	"fmt"
	"sort"

	"schooltracker/internal/db"
)

// ---------------------------------------------------------------------------
// Dashboard
// ---------------------------------------------------------------------------

// gradoCount es el total de estudiantes de un grado.
type gradoCount struct {
	Grado string `json:"grado"`
	Count int64  `json:"count"`
}

// gradoSeccionCount es el total de estudiantes de una combinación real
// (colegio, grado, sección).
type gradoSeccionCount struct {
	Grado   string `json:"grado"`
	Seccion string `json:"seccion"`
	Colegio string `json:"colegio"`
	Count   int64  `json:"count"`
}

// dashboardStats es la respuesta de `get_dashboard_stats`.
//
// Los nombres replican el struct `DashboardStats` de Rust, que serializa con
// `rename_all = "camelCase"`.
type dashboardStats struct {
	TotalEstudiantes           int64               `json:"totalEstudiantes"`
	TotalNotas                 int64               `json:"totalNotas"`
	TotalAsistencias           int64               `json:"totalAsistencias"`
	TotalGrados                int64               `json:"totalGrados"`
	TotalColegios              int64               `json:"totalColegios"`
	TotalSecciones             int64               `json:"totalSecciones"`
	TotalAsignaturas           int64               `json:"totalAsignaturas"`
	AnoActivo                  string              `json:"anoActivo"`
	ColegioActivo              string              `json:"colegioActivo"`
	EstudiantesHoy             int64               `json:"estudiantesHoy"`
	PresentesHoy               int64               `json:"presentesHoy"`
	AusentesHoy                int64               `json:"ausentesHoy"`
	JustificadosHoy            int64               `json:"justificadosHoy"`
	EstudiantesPorGrado        []gradoCount        `json:"estudiantesPorGrado"`
	EstudiantesPorGradoSeccion []gradoSeccionCount `json:"estudiantesPorGradoSeccion"`
}

// detalleItem es un ítem de las cards del dashboard.
type detalleItem struct {
	Nombre      string  `json:"nombre"`
	Colegio     *string `json:"colegio"`
	Actualizado string  `json:"actualizado"`
}

// dashboardActivityCard summarizes the changes of one category inside the
// activity window. `Total` counts every row touched in the window, `Hoy` only
// today's rows, `Semana` the last seven days and `Ultima` the newest
// `updated_at` found.
type dashboardActivityCard struct {
	Tipo   string `json:"tipo"`
	Total  int64  `json:"total"`
	Hoy    int64  `json:"hoy"`
	Semana int64  `json:"semana"`
	Ultima string `json:"ultima"`
}

// dashboardActivityItem is one detailed change shown in the activity feed.
//
// `Categoria` is a stable key (never a translated label): the frontend maps it
// through i18n. `Estado` only carries the attendance code (P/A/J); empty for
// the other categories.
type dashboardActivityItem struct {
	Categoria string  `json:"categoria"`
	Titulo    string  `json:"titulo"`
	Detalle   string  `json:"detalle"`
	Colegio   *string `json:"colegio"`
	Estado    string  `json:"estado,omitempty"`
	Fecha     string  `json:"fecha"`
}

// dashboardActivity is the response of `get_dashboard_recent_activity`.
type dashboardActivity struct {
	Desde string                             `json:"desde"`
	Dias  int                                `json:"dias"`
	Cards []dashboardActivityCard            `json:"cards"`
	Items map[string][]dashboardActivityItem `json:"items"`
}

func registerDashboard(s *Service) {
	s.Register("get_dashboard_stats", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			FechaHoy  string `json:"fechaHoy"`
			ColegioID *int64 `json:"colegioId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return dashboardStatsOf(a.FechaHoy, a.ColegioID)
	})

	s.Register("get_dashboard_detalle", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Tipo      string `json:"tipo"`
			ColegioID *int64 `json:"colegioId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return dashboardDetalle(a.Tipo, a.ColegioID)
	})

	s.Register("get_dashboard_recent_activity", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID *int64 `json:"colegioId"`
			Dias      int    `json:"dias"`
			Limite    int    `json:"limite"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return dashboardRecentActivity(a.ColegioID, a.Dias, a.Limite)
	})

	s.Register("get_dashboard_student_stats", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			StudentID int64 `json:"studentId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		if a.StudentID <= 0 {
			return nil, fmt.Errorf("studentId must be positive")
		}
		return dashboardStudentStatsOf(a.StudentID)
	})

	s.Register("get_dashboard_trends", func(_ context.Context, args map[string]any) (any, error) {
		return dashboardTrends()
	})

	s.Register("get_top_performers", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Limite int `json:"limite"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		if a.Limite < 3 {
			a.Limite = 3
		}
		return dashboardTopPerformers(a.Limite)
	})

	s.Register("get_recent_notifications", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			FechaHoy  string `json:"fechaHoy"`
			ColegioID *int64 `json:"colegioId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return dashboardRecentNotifications(a.FechaHoy, a.ColegioID)
	})

	s.Register("get_dashboard_attendance_report", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			FechaHoy  string `json:"fechaHoy"`
			ColegioID *int64 `json:"colegioId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return db.GetDashboardAttendanceReport(conn, a.FechaHoy, a.ColegioID)
	})
}

type dashboardStudentSubjectStats struct {
	Asignatura string  `json:"asignatura"`
	Promedio   float64 `json:"promedio"`
	TotalNotas int64   `json:"totalNotas"`
}

type dashboardStudentAttendance struct {
	Fecha  string `json:"fecha"`
	Estado string `json:"estado"`
}

type dashboardStudentFinalGrade struct {
	Nombre     string  `json:"nombre"`
	Nota       float64 `json:"nota"`
	Maximo     float64 `json:"maximo"`
	TotalNotas int64   `json:"totalNotas"`
	Disponible bool    `json:"disponible"`
}

type dashboardStudentStats struct {
	EstudianteID           int64                          `json:"estudianteId"`
	Nombre                 string                         `json:"nombre"`
	Codigo                 string                         `json:"codigo"`
	Sexo                   string                         `json:"sexo"`
	Colegio                string                         `json:"colegio"`
	Grado                  string                         `json:"grado"`
	Seccion                string                         `json:"seccion"`
	AnoLectivo             string                         `json:"anoLectivo"`
	TotalNotas             int64                          `json:"totalNotas"`
	Promedio               float64                        `json:"promedio"`
	TotalAsistencias       int64                          `json:"totalAsistencias"`
	Presentes              int64                          `json:"presentes"`
	Ausentes               int64                          `json:"ausentes"`
	Justificados           int64                          `json:"justificados"`
	PorcentajeAsistencia   float64                        `json:"porcentajeAsistencia"`
	NotasPorAsignatura     []dashboardStudentSubjectStats `json:"notasPorAsignatura"`
	AsistenciasRecientes   []dashboardStudentAttendance   `json:"asistenciasRecientes"`
	NotasFinalesPorCorte   []dashboardStudentFinalGrade   `json:"notasFinalesPorCorte"`
	NotasFinalesPorPeriodo []dashboardStudentFinalGrade   `json:"notasFinalesPorPeriodo"`
}

func dashboardStudentStatsOf(studentID int64) (dashboardStudentStats, error) {
	conn, err := db.Default()
	if err != nil {
		return dashboardStudentStats{}, err
	}
	var stats dashboardStudentStats
	err = conn.QueryRow(`
		SELECT e.id, e.nombre, COALESCE(NULLIF(e.codigo_base, ''), e.codigo), e.sexo,
			COALESCE(c.nombre, ''), COALESCE(g.nombre, ''),
			COALESCE(s.nombre, ''), COALESCE(a.nombre, ''),
			COUNT(n.valor), COALESCE(AVG(n.valor), 0)
		FROM estudiante e
		LEFT JOIN colegio c ON c.id = e.colegio_id
		LEFT JOIN grado g ON g.id = e.grado_id
		LEFT JOIN seccion s ON s.id = e.seccion_id
		LEFT JOIN ano_lectivo a ON a.id = e.ano_lectivo_id
		LEFT JOIN nota n ON n.estudiante_id = e.id
		WHERE e.id = ?
		GROUP BY e.id`, studentID,
	).Scan(
		&stats.EstudianteID, &stats.Nombre, &stats.Codigo, &stats.Sexo,
		&stats.Colegio, &stats.Grado, &stats.Seccion, &stats.AnoLectivo,
		&stats.TotalNotas, &stats.Promedio,
	)
	if err != nil {
		return dashboardStudentStats{}, err
	}

	if err := conn.QueryRow(`
		SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN estado = 'P' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN estado = 'A' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN estado = 'J' THEN 1 ELSE 0 END), 0)
		FROM asistencia WHERE estudiante_id = ?`, studentID,
	).Scan(&stats.TotalAsistencias, &stats.Presentes, &stats.Ausentes, &stats.Justificados); err != nil {
		return dashboardStudentStats{}, err
	}
	if stats.TotalAsistencias > 0 {
		stats.PorcentajeAsistencia = float64(stats.Presentes) / float64(stats.TotalAsistencias) * 100
	}

	subjectRows, err := conn.Query(`
		SELECT a.nombre, AVG(n.valor), COUNT(n.valor)
		FROM nota n
		JOIN asignatura a ON a.id = n.asignatura_id
		WHERE n.estudiante_id = ?
		GROUP BY a.id
		ORDER BY a.nombre COLLATE NOCASE`, studentID)
	if err != nil {
		return dashboardStudentStats{}, err
	}
	stats.NotasPorAsignatura = []dashboardStudentSubjectStats{}
	for subjectRows.Next() {
		var subject dashboardStudentSubjectStats
		if err := subjectRows.Scan(&subject.Asignatura, &subject.Promedio, &subject.TotalNotas); err != nil {
			subjectRows.Close()
			return dashboardStudentStats{}, err
		}
		stats.NotasPorAsignatura = append(stats.NotasPorAsignatura, subject)
	}
	if err := subjectRows.Err(); err != nil {
		subjectRows.Close()
		return dashboardStudentStats{}, err
	}
	if err := subjectRows.Close(); err != nil {
		return dashboardStudentStats{}, err
	}

	cutRows, err := conn.Query(`
		SELECT ce.id, ce.nombre, i.asignatura_id,
			COALESCE(SUM(n.valor), 0),
			COALESCE(SUM(CASE WHEN n.valor IS NOT NULL THEN cr.puntaje_maximo ELSE 0 END), 0),
			COUNT(n.valor)
		FROM estudiante e
		JOIN corte_evaluativo ce ON 1 = 1
		LEFT JOIN indicador i
			ON i.grado_id = e.grado_id
			AND i.ano_lectivo_id = e.ano_lectivo_id
			AND i.corte_evaluativo_id = ce.id
		LEFT JOIN indicador_colegio_seccion_activo section_config
			ON section_config.colegio_id = e.colegio_id
			AND section_config.seccion_id = e.seccion_id
			AND section_config.indicador_id = i.id
		LEFT JOIN criterio cr
			ON cr.indicador_id = i.id
			AND COALESCE(section_config.activo, i.activo) = 1
		LEFT JOIN nota n
			ON n.estudiante_id = e.id
			AND n.criterio_id = cr.id
			AND n.corte_evaluativo_id = ce.id
			AND n.asignatura_id = i.asignatura_id
		WHERE e.id = ?
		GROUP BY ce.id, ce.nombre, i.asignatura_id
		ORDER BY ce.id`, studentID)
	if err != nil {
		return dashboardStudentStats{}, err
	}
	type subjectCutScore struct {
		score       float64
		maximum     float64
		totalGrades int64
	}
	type cutScore struct {
		grade    dashboardStudentFinalGrade
		subjects map[int64]subjectCutScore
	}
	cuts := make([]cutScore, 0, 4)
	cutIndexes := make(map[int64]int)
	for cutRows.Next() {
		var cutID int64
		var cutName string
		var subjectID sql.NullInt64
		var subject subjectCutScore
		if err := cutRows.Scan(&cutID, &cutName, &subjectID, &subject.score, &subject.maximum, &subject.totalGrades); err != nil {
			cutRows.Close()
			return dashboardStudentStats{}, err
		}
		cutIndex, ok := cutIndexes[cutID]
		if !ok {
			cutIndex = len(cuts)
			cutIndexes[cutID] = cutIndex
			cuts = append(cuts, cutScore{
				grade:    dashboardStudentFinalGrade{Nombre: cutName},
				subjects: make(map[int64]subjectCutScore),
			})
		}
		if subjectID.Valid && subject.totalGrades > 0 {
			cuts[cutIndex].subjects[subjectID.Int64] = subject
		}
	}
	if err := cutRows.Err(); err != nil {
		cutRows.Close()
		return dashboardStudentStats{}, err
	}
	if err := cutRows.Close(); err != nil {
		return dashboardStudentStats{}, err
	}
	for i := range cuts {
		for _, subject := range cuts[i].subjects {
			cuts[i].grade.Nota += subject.score
			cuts[i].grade.Maximo += subject.maximum
			cuts[i].grade.TotalNotas += subject.totalGrades
		}
		if subjectCount := len(cuts[i].subjects); subjectCount > 0 {
			cuts[i].grade.Disponible = true
			cuts[i].grade.Nota /= float64(subjectCount)
			cuts[i].grade.Maximo /= float64(subjectCount)
		}
	}
	stats.NotasFinalesPorCorte = make([]dashboardStudentFinalGrade, 0, len(cuts))
	for _, cut := range cuts {
		stats.NotasFinalesPorCorte = append(stats.NotasFinalesPorCorte, cut.grade)
	}
	averageCuts := func(label string, start, end int) dashboardStudentFinalGrade {
		grade := dashboardStudentFinalGrade{Nombre: label}
		type subjectPeriodScore struct {
			score       float64
			maximum     float64
			cutCount    int
			totalGrades int64
		}
		subjects := make(map[int64]subjectPeriodScore)
		for i := start; i < end && i < len(cuts); i++ {
			for subjectID, cut := range cuts[i].subjects {
				subjectPeriod := subjects[subjectID]
				subjectPeriod.score += cut.score
				subjectPeriod.maximum += cut.maximum
				subjectPeriod.cutCount++
				subjectPeriod.totalGrades += cut.totalGrades
				subjects[subjectID] = subjectPeriod
			}
		}
		for _, subject := range subjects {
			if subject.cutCount == 0 {
				continue
			}
			grade.Nota += subject.score / float64(subject.cutCount)
			grade.Maximo += subject.maximum / float64(subject.cutCount)
			grade.TotalNotas += subject.totalGrades
		}
		if subjectCount := len(subjects); subjectCount > 0 {
			grade.Disponible = true
			grade.Nota /= float64(subjectCount)
			grade.Maximo /= float64(subjectCount)
		}
		return grade
	}
	if len(cuts) > 0 {
		stats.NotasFinalesPorPeriodo = append(stats.NotasFinalesPorPeriodo, averageCuts("semester1", 0, 2))
		if len(cuts) > 2 {
			stats.NotasFinalesPorPeriodo = append(stats.NotasFinalesPorPeriodo, averageCuts("semester2", 2, 4))
		}
		stats.NotasFinalesPorPeriodo = append(stats.NotasFinalesPorPeriodo, averageCuts("yearFinal", 0, len(cuts)))
	}

	attendanceRows, err := conn.Query(`
		SELECT fecha, estado FROM asistencia
		WHERE estudiante_id = ?
		ORDER BY fecha DESC LIMIT 10`, studentID)
	if err != nil {
		return dashboardStudentStats{}, err
	}
	stats.AsistenciasRecientes = []dashboardStudentAttendance{}
	for attendanceRows.Next() {
		var attendance dashboardStudentAttendance
		if err := attendanceRows.Scan(&attendance.Fecha, &attendance.Estado); err != nil {
			attendanceRows.Close()
			return dashboardStudentStats{}, err
		}
		stats.AsistenciasRecientes = append(stats.AsistenciasRecientes, attendance)
	}
	if err := attendanceRows.Err(); err != nil {
		attendanceRows.Close()
		return dashboardStudentStats{}, err
	}
	if err := attendanceRows.Close(); err != nil {
		return dashboardStudentStats{}, err
	}
	return stats, nil
}

// whereMatriculaVigente limita los conteos del panel a las matrículas del año
// lectivo activo (si hay uno).
//
// Cada fila de `estudiante` es UNA MATRÍCULA: al promover, el alumno conserva
// la del año anterior, así que sin este filtro el panel contaría dos veces al
// mismo alumno y repetiría los grados del año pasado.
func whereMatriculaVigente(alias string) string {
	return fmt.Sprintf(
		" AND ((SELECT id FROM ano_lectivo WHERE activo = 1) IS NULL"+
			" OR %s.ano_lectivo_id = (SELECT id FROM ano_lectivo WHERE activo = 1))", alias)
}

func dashboardStatsOf(fechaHoy string, colegioID *int64) (dashboardStats, error) {
	conn, err := db.Default()
	if err != nil {
		return dashboardStats{}, err
	}

	stats := dashboardStats{
		EstudiantesPorGrado:        []gradoCount{},
		EstudiantesPorGradoSeccion: []gradoSeccionCount{},
	}

	// --- contadores ---
	counters := []struct {
		sql  string
		dest *int64
	}{
		{"SELECT COUNT(*) FROM estudiante_activo e WHERE 1 = 1" + whereMatriculaVigente("e"), &stats.TotalEstudiantes},
		{"SELECT COUNT(*) FROM nota", &stats.TotalNotas},
		{"SELECT COUNT(*) FROM asistencia", &stats.TotalAsistencias},
		{"SELECT COUNT(*) FROM colegio", &stats.TotalColegios},
		{"SELECT COUNT(*) FROM asignatura", &stats.TotalAsignaturas},
	}
	for _, c := range counters {
		if err := conn.QueryRow(c.sql).Scan(c.dest); err != nil {
			return dashboardStats{}, err
		}
	}

	// Con colegio seleccionado, los totales se filtran por colegio.
	if colegioID != nil {
		if err := conn.QueryRow(
			"SELECT COUNT(*) FROM estudiante_activo e WHERE e.colegio_id = ?"+whereMatriculaVigente("e"), *colegioID,
		).Scan(&stats.TotalEstudiantes); err != nil {
			return dashboardStats{}, err
		}
		if err := conn.QueryRow(
			"SELECT COUNT(n.estudiante_id) FROM nota n JOIN estudiante e ON n.estudiante_id = e.id WHERE e.colegio_id = ?",
			*colegioID,
		).Scan(&stats.TotalNotas); err != nil {
			return dashboardStats{}, err
		}
		if err := conn.QueryRow(
			"SELECT COUNT(a.id) FROM asistencia a JOIN estudiante e ON a.estudiante_id = e.id WHERE e.colegio_id = ?",
			*colegioID,
		).Scan(&stats.TotalAsistencias); err != nil {
			return dashboardStats{}, err
		}
	}

	// Grados y secciones REALES: los catálogos grado/seccion son genéricos y
	// compartidos entre colegios, así que la unidad real es la COMBINACIÓN
	// (colegio, grado) / (colegio, sección) que existe entre los estudiantes.
	if err := conn.QueryRow(
		`SELECT COALESCE(COUNT(*), 0) FROM (
			SELECT DISTINCT colegio_id, grado_id FROM estudiante_activo e
			WHERE grado_id IS NOT NULL AND (? IS NULL OR colegio_id = ?)`+whereMatriculaVigente("e")+`
		)`, colegioID, colegioID,
	).Scan(&stats.TotalGrados); err != nil {
		return dashboardStats{}, err
	}

	if err := conn.QueryRow(
		`SELECT COALESCE(COUNT(*), 0) FROM (
			SELECT DISTINCT colegio_id, seccion_id FROM estudiante_activo e
			WHERE seccion_id IS NOT NULL AND (? IS NULL OR colegio_id = ?)`+whereMatriculaVigente("e")+`
		)`, colegioID, colegioID,
	).Scan(&stats.TotalSecciones); err != nil {
		return dashboardStats{}, err
	}

	// --- año y colegio activos ---
	_ = conn.QueryRow("SELECT COALESCE(nombre, '') FROM ano_lectivo WHERE activo = 1 LIMIT 1").
		Scan(&stats.AnoActivo)

	if colegioID != nil {
		_ = conn.QueryRow("SELECT COALESCE(nombre, '') FROM colegio WHERE id = ?", *colegioID).
			Scan(&stats.ColegioActivo)
	} else {
		_ = conn.QueryRow("SELECT COALESCE(nombre, '') FROM colegio WHERE activo = 1 LIMIT 1").
			Scan(&stats.ColegioActivo)
	}

	// --- asistencia de hoy ---
	if colegioID != nil {
		err = conn.QueryRow(
			`SELECT COUNT(a.id) FROM asistencia a JOIN estudiante e ON a.estudiante_id = e.id
			 WHERE a.fecha = ? AND e.colegio_id = ?`, fechaHoy, *colegioID,
		).Scan(&stats.EstudiantesHoy)
	} else {
		err = conn.QueryRow("SELECT COUNT(*) FROM asistencia WHERE fecha = ?", fechaHoy).
			Scan(&stats.EstudiantesHoy)
	}
	if err != nil {
		return dashboardStats{}, err
	}

	if colegioID != nil {
		err = conn.QueryRow(
			`SELECT COALESCE(SUM(CASE WHEN a.estado = 'P' THEN 1 ELSE 0 END), 0),
			        COALESCE(SUM(CASE WHEN a.estado = 'A' THEN 1 ELSE 0 END), 0),
			        COALESCE(SUM(CASE WHEN a.estado = 'J' THEN 1 ELSE 0 END), 0)
			 FROM asistencia a JOIN estudiante e ON a.estudiante_id = e.id
			 WHERE a.fecha = ? AND e.colegio_id = ?`, fechaHoy, *colegioID,
		).Scan(&stats.PresentesHoy, &stats.AusentesHoy, &stats.JustificadosHoy)
	} else {
		err = conn.QueryRow(
			`SELECT COALESCE(SUM(CASE WHEN estado = 'P' THEN 1 ELSE 0 END), 0),
			        COALESCE(SUM(CASE WHEN estado = 'A' THEN 1 ELSE 0 END), 0),
			        COALESCE(SUM(CASE WHEN estado = 'J' THEN 1 ELSE 0 END), 0)
			 FROM asistencia WHERE fecha = ?`, fechaHoy,
		).Scan(&stats.PresentesHoy, &stats.AusentesHoy, &stats.JustificadosHoy)
	}
	if err != nil {
		return dashboardStats{}, err
	}

	// --- estudiantes por grado y sección ---
	rows, err := conn.Query(
		`SELECT g.nombre, s.nombre, c.nombre, COUNT(e.id)
		 FROM estudiante_activo e
		 JOIN grado g ON e.grado_id = g.id
		 JOIN seccion s ON e.seccion_id = s.id
		 JOIN colegio c ON e.colegio_id = c.id
		 WHERE (? IS NULL OR e.colegio_id = ?)`+whereMatriculaVigente("e")+`
		 GROUP BY e.colegio_id, e.grado_id, e.seccion_id
		 ORDER BY c.nombre, g.nombre, s.nombre`, colegioID, colegioID)
	if err != nil {
		return dashboardStats{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var gs gradoSeccionCount
		if err := rows.Scan(&gs.Grado, &gs.Seccion, &gs.Colegio, &gs.Count); err != nil {
			return dashboardStats{}, err
		}
		stats.EstudiantesPorGradoSeccion = append(stats.EstudiantesPorGradoSeccion, gs)
	}
	if err := rows.Err(); err != nil {
		return dashboardStats{}, err
	}

	// Resumen por grado (sumando todas las secciones), ordenado alfabéticamente.
	porGrado := map[string]int64{}
	for _, gs := range stats.EstudiantesPorGradoSeccion {
		porGrado[gs.Grado] += gs.Count
	}
	nombres := make([]string, 0, len(porGrado))
	for g := range porGrado {
		nombres = append(nombres, g)
	}
	sort.Strings(nombres)
	for _, g := range nombres {
		stats.EstudiantesPorGrado = append(stats.EstudiantesPorGrado, gradoCount{Grado: g, Count: porGrado[g]})
	}

	return stats, nil
}

func dashboardDetalle(tipo string, colegioID *int64) ([]detalleItem, error) {
	conn, err := db.Default()
	if err != nil {
		return nil, err
	}

	items := []detalleItem{}

	switch tipo {
	case "colegio":
		rows, err := conn.Query("SELECT nombre, COALESCE(updated_at, '') FROM colegio ORDER BY nombre")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var it detalleItem
			if err := rows.Scan(&it.Nombre, &it.Actualizado); err != nil {
				return nil, err
			}
			items = append(items, it)
		}
		return items, rows.Err()

	case "grado", "seccion":
		// La columna de la tabla cambia por tipo: se construye la consulta de
		// forma segura porque `tabla`/`col` son constantes internas, no entrada
		// del usuario.
		//
		// `colEstudiante` es la columna del ALUMNO (`estudiante_activo`):
		// `e.grado_id` o `e.seccion_id`. Antes se pasaba `col` ("g"/"s") y la
		// consulta quedaba `e.g_id` / `e.s_id` → error de SQL en TODAS las
		// llamadas con tipo "grado" y "seccion" (bug real detectado por el
		// script de paridad contra la referencia Rust).
		tabla, col, colEstudiante := "grado", "g", "grado_id"
		if tipo == "seccion" {
			tabla, col, colEstudiante = "seccion", "s", "seccion_id"
		}
		query := fmt.Sprintf(
			`SELECT DISTINCT c.nombre, %s.nombre, COALESCE(%s.updated_at, '')
			 FROM estudiante_activo e
			 JOIN %s %s ON e.%s = %s.id
			 JOIN colegio c ON e.colegio_id = c.id
			 WHERE (? IS NULL OR e.colegio_id = ?)%s
			 ORDER BY c.nombre, %s.nombre`,
			col, col, tabla, col, colEstudiante, col, whereMatriculaVigente("e"), col,
		)
		rows, err := conn.Query(query, colegioID, colegioID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var colegio, nombre, actualizado string
			if err := rows.Scan(&colegio, &nombre, &actualizado); err != nil {
				return nil, err
			}
			c := colegio
			items = append(items, detalleItem{Nombre: nombre, Colegio: &c, Actualizado: actualizado})
		}
		return items, rows.Err()

	case "asignatura":
		// Catálogo global de asignaturas (sin desglose por colegio), igual
		// que en el original en Rust.
		rows, err := conn.Query("SELECT nombre, COALESCE(updated_at, '') FROM asignatura ORDER BY nombre")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var nombre, actualizado string
			if err := rows.Scan(&nombre, &actualizado); err != nil {
				return nil, err
			}
			items = append(items, detalleItem{Nombre: nombre, Actualizado: actualizado})
		}
		return items, rows.Err()
	}

	return nil, fmt.Errorf("tipo desconocido: %q", tipo)
}

// ---------------------------------------------------------------------------
// Recent activity
// ---------------------------------------------------------------------------

// activityConfigTable is one catalog/settings table that counts as a
// "configuration" change. `colegioCol` is the column used to narrow the table
// to one school; empty means the table is global.
type activityConfigTable struct {
	tabla      string
	colegioCol string
}

var activityConfigTables = []activityConfigTable{
	{"colegio", "id"},
	{"grado", ""},
	{"seccion", ""},
	{"asignatura", ""},
	{"ano_lectivo", ""},
	{"corte_evaluativo", ""},
	{"configuracion_calificacion", ""},
	{"multiplicador_calificacion", ""},
	{"colegio_dias_asistencia", "colegio_id"},
	{"dia_sin_clases", "colegio_id"},
	{"instrumento_plantilla", ""},
	{"app_settings", ""},
}

// dashboardRecentActivity builds the "recent changes" cards and the detailed
// feed used by the dashboard.
//
// It reads the `updated_at` column that every synchronizable table carries, so
// no extra audit table is needed. `dias` is the window in days (default 30) and
// `limite` caps the rows returned per category (default 50).
func dashboardRecentActivity(colegioID *int64, dias, limite int) (dashboardActivity, error) {
	conn, err := db.Default()
	if err != nil {
		return dashboardActivity{}, err
	}

	if dias <= 0 {
		dias = 30
	}
	if dias > 365 {
		dias = 365
	}
	if limite <= 0 {
		limite = 50
	}
	if limite > 200 {
		limite = 200
	}

	ventana := fmt.Sprintf("-%d days", dias)

	out := dashboardActivity{
		Dias:  dias,
		Cards: []dashboardActivityCard{},
		Items: map[string][]dashboardActivityItem{},
	}
	if err := conn.QueryRow("SELECT datetime('now', ?)", ventana).Scan(&out.Desde); err != nil {
		return dashboardActivity{}, err
	}

	const filtroColegio = "(? IS NULL OR e.colegio_id = ?)"

	cardQueries := []struct {
		tipo  string
		query string
		args  []any
	}{
		{
			tipo: "estudiantes",
			query: `SELECT COUNT(*),
				COALESCE(SUM(CASE WHEN date(e.updated_at) = date('now') THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN e.updated_at >= datetime('now', '-7 days') THEN 1 ELSE 0 END), 0),
				COALESCE(MAX(e.updated_at), '')
				FROM estudiante e
				WHERE e.updated_at >= datetime('now', ?) AND ` + filtroColegio,
			args: []any{ventana, colegioID, colegioID},
		},
		{
			tipo: "notas",
			query: `SELECT COUNT(*),
				COALESCE(SUM(CASE WHEN date(n.updated_at) = date('now') THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN n.updated_at >= datetime('now', '-7 days') THEN 1 ELSE 0 END), 0),
				COALESCE(MAX(n.updated_at), '')
				FROM nota n JOIN estudiante e ON e.id = n.estudiante_id
				WHERE n.updated_at >= datetime('now', ?) AND ` + filtroColegio,
			args: []any{ventana, colegioID, colegioID},
		},
		{
			tipo: "asistencias",
			query: `SELECT COUNT(*),
				COALESCE(SUM(CASE WHEN date(a.updated_at) = date('now') THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN a.updated_at >= datetime('now', '-7 days') THEN 1 ELSE 0 END), 0),
				COALESCE(MAX(a.updated_at), '')
				FROM asistencia a JOIN estudiante e ON e.id = a.estudiante_id
				WHERE a.updated_at >= datetime('now', ?) AND ` + filtroColegio,
			args: []any{ventana, colegioID, colegioID},
		},
		{
			tipo: "retirados",
			query: `SELECT COUNT(*),
				COALESCE(SUM(CASE WHEN date(r.updated_at) = date('now') THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN r.updated_at >= datetime('now', '-7 days') THEN 1 ELSE 0 END), 0),
				COALESCE(MAX(r.updated_at), '')
				FROM estudiante_retirado r JOIN estudiante e ON e.id = r.estudiante_id
				WHERE r.updated_at >= datetime('now', ?) AND ` + filtroColegio,
			args: []any{ventana, colegioID, colegioID},
		},
	}

	for _, cq := range cardQueries {
		var card dashboardActivityCard
		card.Tipo = cq.tipo
		if err := conn.QueryRow(cq.query, cq.args...).Scan(
			&card.Total, &card.Hoy, &card.Semana, &card.Ultima,
		); err != nil {
			return dashboardActivity{}, err
		}
		out.Cards = append(out.Cards, card)
	}

	// Configuration changes are spread across several tables: aggregate them
	// into a single card.
	configCard := dashboardActivityCard{Tipo: "configuracion"}
	for _, t := range activityConfigTables {
		query := `SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN date(updated_at) = date('now') THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN updated_at >= datetime('now', '-7 days') THEN 1 ELSE 0 END), 0),
			COALESCE(MAX(updated_at), '')
			FROM ` + t.tabla + ` WHERE updated_at >= datetime('now', ?)`
		args := []any{ventana}
		if t.colegioCol != "" && colegioID != nil {
			query += " AND " + t.colegioCol + " = ?"
			args = append(args, *colegioID)
		}

		var total, hoy, semana int64
		var ultima string
		if err := conn.QueryRow(query, args...).Scan(&total, &hoy, &semana, &ultima); err != nil {
			return dashboardActivity{}, err
		}
		configCard.Total += total
		configCard.Hoy += hoy
		configCard.Semana += semana
		if ultima > configCard.Ultima {
			configCard.Ultima = ultima
		}
	}
	out.Cards = append(out.Cards, configCard)

	detailQueries := []struct {
		tipo  string
		query string
		args  []any
	}{
		{
			tipo: "estudiantes",
			query: `SELECT e.nombre, COALESCE(NULLIF(e.codigo_base, ''), e.codigo), '', c.nombre, e.updated_at
				FROM estudiante e LEFT JOIN colegio c ON c.id = e.colegio_id
				WHERE e.updated_at >= datetime('now', ?) AND ` + filtroColegio + `
				ORDER BY e.updated_at DESC LIMIT ?`,
			args: []any{ventana, colegioID, colegioID, limite},
		},
		{
			tipo: "notas",
			query: `SELECT e.nombre,
				COALESCE(asig.nombre, '') || ' · ' || COALESCE(corte.nombre, '') || ' · ' ||
					CAST(ROUND(n.valor, 2) AS TEXT),
				'', c.nombre, n.updated_at
				FROM nota n
				JOIN estudiante e ON e.id = n.estudiante_id
				LEFT JOIN asignatura asig ON asig.id = n.asignatura_id
				LEFT JOIN corte_evaluativo corte ON corte.id = n.corte_evaluativo_id
				LEFT JOIN colegio c ON c.id = e.colegio_id
				WHERE n.updated_at >= datetime('now', ?) AND ` + filtroColegio + `
				ORDER BY n.updated_at DESC LIMIT ?`,
			args: []any{ventana, colegioID, colegioID, limite},
		},
		{
			tipo: "asistencias",
			query: `SELECT e.nombre, a.fecha, a.estado, c.nombre, a.updated_at
				FROM asistencia a
				JOIN estudiante e ON e.id = a.estudiante_id
				LEFT JOIN colegio c ON c.id = e.colegio_id
				WHERE a.updated_at >= datetime('now', ?) AND ` + filtroColegio + `
				ORDER BY a.updated_at DESC LIMIT ?`,
			args: []any{ventana, colegioID, colegioID, limite},
		},
		{
			tipo: "retirados",
			query: `SELECT e.nombre,
				r.fecha_retiro || CASE WHEN TRIM(r.motivo) <> '' THEN ' · ' || r.motivo ELSE '' END,
				'', c.nombre, r.updated_at
				FROM estudiante_retirado r
				JOIN estudiante e ON e.id = r.estudiante_id
				LEFT JOIN colegio c ON c.id = e.colegio_id
				WHERE r.updated_at >= datetime('now', ?) AND ` + filtroColegio + `
				ORDER BY r.updated_at DESC LIMIT ?`,
			args: []any{ventana, colegioID, colegioID, limite},
		},
	}

	for _, dq := range detailQueries {
		items, err := scanActivityRows(conn, dq.query, dq.args...)
		if err != nil {
			return dashboardActivity{}, err
		}
		out.Items[dq.tipo] = items
	}

	configItems, err := scanActivityRows(conn, configDetailQuery(), configDetailArgs(ventana, limite)...)
	if err != nil {
		return dashboardActivity{}, err
	}
	out.Items["configuracion"] = configItems

	return out, nil
}

// scanActivityRows maps rows shaped (titulo, detalle, colegio, fecha) plus an
// optional leading categoria column into activity items.
func scanActivityRows(conn *sql.DB, query string, args ...any) ([]dashboardActivityItem, error) {
	rows, err := conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	columnas, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	conCategoria := len(columnas) == 6 && columnas[0] == "categoria"

	items := []dashboardActivityItem{}
	for rows.Next() {
		var categoria, titulo, detalle, fecha string
		var colegio sql.NullString
		var estado string

		if conCategoria {
			if err := rows.Scan(&categoria, &titulo, &detalle, &colegio, &estado, &fecha); err != nil {
				return nil, err
			}
		} else {
			if err := rows.Scan(&titulo, &detalle, &estado, &colegio, &fecha); err != nil {
				return nil, err
			}
		}

		it := dashboardActivityItem{
			Categoria: categoria,
			Titulo:    titulo,
			Detalle:   detalle,
			Estado:    estado,
			Fecha:     fecha,
		}
		if colegio.Valid {
			c := colegio.String
			it.Colegio = &c
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// configDetailQuery builds the UNION ALL that lists catalog and settings
// changes. Every SELECT contributes one `?` for the window; the LIMIT gets the
// last placeholder.
func configDetailQuery() string {
	return `SELECT 'colegio' AS categoria, nombre AS titulo, '' AS detalle, NULL AS colegio, '' AS estado, updated_at AS fecha FROM colegio WHERE updated_at >= datetime('now', ?)
		UNION ALL SELECT 'grado', nombre, '', NULL, '', updated_at FROM grado WHERE updated_at >= datetime('now', ?)
		UNION ALL SELECT 'seccion', nombre, '', NULL, '', updated_at FROM seccion WHERE updated_at >= datetime('now', ?)
		UNION ALL SELECT 'asignatura', nombre, '', NULL, '', updated_at FROM asignatura WHERE updated_at >= datetime('now', ?)
		UNION ALL SELECT 'ano_lectivo', nombre, '', NULL, '', updated_at FROM ano_lectivo WHERE updated_at >= datetime('now', ?)
		UNION ALL SELECT 'corte_evaluativo', nombre, '', NULL, '', updated_at FROM corte_evaluativo WHERE updated_at >= datetime('now', ?)
		UNION ALL SELECT 'escala', nombre, '', NULL, '', updated_at FROM configuracion_calificacion WHERE updated_at >= datetime('now', ?)
		UNION ALL SELECT 'multiplicador', id, '', NULL, '', updated_at FROM multiplicador_calificacion WHERE updated_at >= datetime('now', ?)
		UNION ALL SELECT 'dias_asistencia', COALESCE(c.nombre, ''), COALESCE(c.nombre, ''), c.nombre, '', x.updated_at FROM colegio_dias_asistencia x LEFT JOIN colegio c ON c.id = x.colegio_id WHERE x.updated_at >= datetime('now', ?)
		UNION ALL SELECT 'dia_sin_clases', x.fecha || CASE WHEN TRIM(x.descripcion) <> '' THEN ' · ' || x.descripcion ELSE '' END, COALESCE(c.nombre, ''), c.nombre, '', x.updated_at FROM dia_sin_clases x LEFT JOIN colegio c ON c.id = x.colegio_id WHERE x.updated_at >= datetime('now', ?)
		UNION ALL SELECT 'plantilla', nombre, '', NULL, '', updated_at FROM instrumento_plantilla WHERE updated_at >= datetime('now', ?)
		UNION ALL SELECT 'ajustes', key, '', NULL, '', updated_at FROM app_settings WHERE updated_at >= datetime('now', ?) AND key NOT LIKE 'notas_corte_finalizado:%'
		ORDER BY fecha DESC LIMIT ?`
}

func configDetailArgs(ventana string, limite int) []any {
	args := make([]any, 0, len(activityConfigTables)+1)
	for range activityConfigTables {
		args = append(args, ventana)
	}
	return append(args, limite)
}

// unused evita que el compilador marque `sql` como importado sin usar cuando
// se compila con build tags que excluyen partes del archivo.
var _ = sql.ErrNoRows

// ---------------------------------------------------------------------------
// Trends / performers / notifications (dashboard extendido)
// ---------------------------------------------------------------------------

type trendDay struct {
	Fecha        string `json:"fecha"`
	Asistencias  int64  `json:"asistencias"`
	Presentes    int64  `json:"presentes"`
	Ausentes     int64  `json:"ausentes"`
	Justificados int64  `json:"justificados"`
	Notas        int64  `json:"notas"`
}

func dashboardTrends() ([]trendDay, error) {
	conn, err := db.Default()
	if err != nil {
		return []trendDay{}, err
	}
	out := []trendDay{}
	rows2, err := conn.Query(`
		SELECT fecha,
			COUNT(*) AS total,
			SUM(CASE WHEN estado='P' THEN 1 ELSE 0 END) AS p,
			SUM(CASE WHEN estado='A' THEN 1 ELSE 0 END) AS a,
			SUM(CASE WHEN estado='J' THEN 1 ELSE 0 END) AS j
		FROM asistencia
		GROUP BY fecha
		ORDER BY fecha DESC
		LIMIT 7`)
	if err != nil {
		return []trendDay{}, err
	}
	for rows2.Next() {
		var d trendDay
		var total int64
		if err := rows2.Scan(&d.Fecha, &total, &d.Presentes, &d.Ausentes, &d.Justificados); err != nil {
			continue
		}
		d.Asistencias = total
		out = append(out, d)
	}
	rows2.Close()
	// notas por día (fuera del cursor para no bloquear la única conexión)
	for i := range out {
		var n int64
		_ = conn.QueryRow("SELECT COUNT(*) FROM nota WHERE substr(updated_at,1,10) = ?", out[i].Fecha).Scan(&n)
		out[i].Notas = n
	}
	// ordenar ascendente por fecha
	sort.Slice(out, func(i, j int) bool { return out[i].Fecha < out[j].Fecha })
	return out, nil
}

type gradeSectionPerf struct {
	Colegio          string  `json:"colegio"`
	Grado            string  `json:"grado"`
	Seccion          string  `json:"seccion"`
	Promedio         float64 `json:"promedio"`
	TotalEstudiantes int64   `json:"totalEstudiantes"`
	TotalNotas       int64   `json:"totalNotas"`
}

type performer struct {
	EstudianteID int64   `json:"estudianteId"`
	Nombre       string  `json:"nombre"`
	Colegio      string  `json:"colegio"`
	Grado        string  `json:"grado"`
	Seccion      string  `json:"seccion"`
	Promedio     float64 `json:"promedio"`
}

type performersResponse struct {
	GradeSections []gradeSectionPerf `json:"gradeSections"`
	Top           []performer        `json:"top"`
	Bottom        []performer        `json:"bottom"`
}

func dashboardTopPerformers(limite int) (performersResponse, error) {
	if limite < 3 {
		limite = 3
	}
	resp := performersResponse{
		GradeSections: []gradeSectionPerf{},
		Top:           []performer{},
		Bottom:        []performer{},
	}
	conn, err := db.Default()
	if err != nil {
		return resp, err
	}

	// --- promedios por colegio/grado/sección ---
	q1 := `
		SELECT COALESCE(c.nombre,''), COALESCE(g.nombre,''), COALESCE(s.nombre,''),
			AVG(n.valor), COUNT(DISTINCT e.id), COUNT(n.valor)
		FROM estudiante e
		LEFT JOIN colegio c ON c.id = e.colegio_id
		LEFT JOIN grado g ON g.id = e.grado_id
		LEFT JOIN seccion s ON s.id = e.seccion_id
		JOIN nota n ON n.estudiante_id = e.id
		GROUP BY c.id, g.id, s.id
		ORDER BY c.nombre, g.nombre, s.nombre`
	rows, err := conn.Query(q1)
	if err != nil {
		return resp, err
	}
	for rows.Next() {
		var p gradeSectionPerf
		if err := rows.Scan(&p.Colegio, &p.Grado, &p.Seccion, &p.Promedio, &p.TotalEstudiantes, &p.TotalNotas); err != nil {
			rows.Close()
			return resp, err
		}
		resp.GradeSections = append(resp.GradeSections, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return resp, err
	}
	if err := rows.Close(); err != nil {
		return resp, err
	}

	// Top and bottom come from the same window-function pass: the CTE is
	// materialized once and both ranks are read from it, so the notes table is
	// aggregated a single time instead of once per ranking.
	ranked := `
		WITH student_averages AS MATERIALIZED (
			SELECT e.id AS estudiante_id, e.nombre,
				e.colegio_id, e.grado_id, e.seccion_id,
				COALESCE(c.nombre, '') AS colegio,
				COALESCE(g.nombre, '') AS grado,
				COALESCE(s.nombre, '') AS seccion,
				AVG(n.valor) AS promedio
			FROM estudiante e
			LEFT JOIN colegio c ON c.id = e.colegio_id
			LEFT JOIN grado g ON g.id = e.grado_id
			LEFT JOIN seccion s ON s.id = e.seccion_id
			JOIN nota n ON n.estudiante_id = e.id
			GROUP BY e.id
		),
		ranked AS MATERIALIZED (
			SELECT *,
				ROW_NUMBER() OVER (
					PARTITION BY colegio_id, grado_id, seccion_id
					ORDER BY promedio DESC, estudiante_id
				) AS top_rank,
				ROW_NUMBER() OVER (
					PARTITION BY colegio_id, grado_id, seccion_id
					ORDER BY promedio ASC, estudiante_id
				) AS bottom_rank
			FROM student_averages
		)
		SELECT 'top', estudiante_id, nombre, colegio, grado, seccion, promedio, top_rank
		FROM ranked WHERE top_rank <= ?
		UNION ALL
		SELECT 'bottom', estudiante_id, nombre, colegio, grado, seccion, promedio, bottom_rank
		FROM ranked WHERE bottom_rank <= ?
		ORDER BY 1, 4, 5, 6, 8, 2`
	rows2, err := conn.Query(ranked, limite, limite)
	if err != nil {
		return resp, err
	}
	defer rows2.Close()
	for rows2.Next() {
		var (
			tipo string
			p    performer
		)
		if err := rows2.Scan(&tipo, &p.EstudianteID, &p.Nombre, &p.Colegio, &p.Grado, &p.Seccion, &p.Promedio, new(int64)); err != nil {
			return resp, err
		}
		if tipo == "top" {
			resp.Top = append(resp.Top, p)
		} else {
			resp.Bottom = append(resp.Bottom, p)
		}
	}
	if err := rows2.Err(); err != nil {
		return resp, err
	}
	return resp, nil
}

type notificationItem struct {
	ID     int64  `json:"id"`
	Titulo string `json:"titulo"`
	Fecha  string `json:"fecha"`
	Tipo   string `json:"tipo"`
}

func dashboardRecentNotifications(fecha string, colegioID *int64) ([]notificationItem, error) {
	conn, err := db.Default()
	if err != nil {
		return nil, err
	}
	report, err := db.GetDashboardAttendanceReport(conn, fecha, colegioID)
	if err != nil {
		return nil, err
	}
	notifications := make([]notificationItem, 0, len(report.Gaps))
	for index, gap := range report.Gaps {
		notifications = append(notifications, notificationItem{
			ID:     int64(index + 1),
			Titulo: fmt.Sprintf("%s · %s · %s", gap.Colegio, gap.Grado, gap.Seccion),
			Fecha:  fecha,
			Tipo:   "attendance",
		})
	}
	return notifications, nil
}
