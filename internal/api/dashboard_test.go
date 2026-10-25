package api_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"schooltracker/internal/api"
	"schooltracker/internal/db"
)

// TestDashboardDetallePorTipo cubre los cuatro tipos de detalle del dashboard.
//
// Regresión: el SQL de los tipos "grado" y "seccion" usaba `e.g_id`/`e.s_id`
// (en vez de `e.grado_id`/`e.seccion_id`) y la consulta fallaba SIEMPRE con
// "no such column". El tipo "asignatura" no estaba implementado y devolvía
// una lista vacía. Todo esto lo detectó el script de paridad contra la
// referencia del proyecto original en Rust.
func TestDashboardDetallePorTipo(t *testing.T) {
	tmp := t.TempDir()
	conn, err := db.Open(filepath.Join(tmp, "school.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	// El seed ya NO crea estudiantes (como el original en Rust): el detalle
	// por grado/sección necesita alumnos para tener algo que mostrar.
	insertarEstudiante(t, conn, "Ana", "A-1", "1er grado", "A")
	insertarEstudiante(t, conn, "Beto", "B-1", "1er grado", "A")
	db.SetDefaultConn(conn)

	svc := api.New()

	detalle := func(tipo string) []map[string]any {
		t.Helper()
		out, err := svc.Call(api.Request{
			Command: "get_dashboard_detalle",
			Args:    map[string]any{"tipo": tipo},
		})
		if err != nil {
			t.Fatalf("get_dashboard_detalle(%q): %v", tipo, err)
		}
		items, err := json.Marshal(out)
		if err != nil {
			t.Fatalf("get_dashboard_detalle(%q): marshal: %v", tipo, err)
		}
		var gen []map[string]any
		if err := json.Unmarshal(items, &gen); err != nil {
			t.Fatalf("get_dashboard_detalle(%q): %v", tipo, err)
		}
		return gen
	}

	// "colegio": el colegio sembrado, sin columna colegio (null).
	colegios := detalle("colegio")
	if len(colegios) != 1 {
		t.Fatalf("tipo colegio: se esperaba 1 elemento, hubo %d", len(colegios))
	}
	if colegios[0]["nombre"] != db.DefaultColegio {
		t.Errorf("tipo colegio: nombre = %v", colegios[0]["nombre"])
	}
	if colegios[0]["colegio"] != nil {
		t.Errorf("tipo colegio: colegio = %v, se esperaba null", colegios[0]["colegio"])
	}

	// "grado": los grados con estudiantes, con el colegio.
	grados := detalle("grado")
	if len(grados) == 0 {
		t.Fatal("tipo grado: lista vacía")
	}
	if grados[0]["nombre"] != "1er grado" {
		t.Errorf("tipo grado: nombre = %v, se esperaba '1er grado'", grados[0]["nombre"])
	}
	if grados[0]["colegio"] != db.DefaultColegio {
		t.Errorf("tipo grado: colegio = %v", grados[0]["colegio"])
	}

	// "seccion": idem con secciones.
	secciones := detalle("seccion")
	if len(secciones) == 0 {
		t.Fatal("tipo seccion: lista vacía")
	}
	if secciones[0]["nombre"] != "A" {
		t.Errorf("tipo seccion: nombre = %v, se esperaba 'A'", secciones[0]["nombre"])
	}

	// "asignatura": el catálogo global de asignaturas.
	asignaturas := detalle("asignatura")
	if len(asignaturas) != len(db.DefaultAsignaturas) {
		t.Errorf("tipo asignatura: %d elementos, se esperaban %d",
			len(asignaturas), len(db.DefaultAsignaturas))
	}

	// Un tipo desconocido es un error (como en el original).
	if _, err := svc.Call(api.Request{
		Command: "get_dashboard_detalle",
		Args:    map[string]any{"tipo": "inventado"},
	}); err == nil {
		t.Error("tipo inventado: se esperaba un error")
	}
}

func TestDashboardStudentStats(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "school.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	insertarEstudiante(t, conn, "Ana", "A-1", "1er grado", "A")
	studentID := idDe(t, conn, "SELECT id FROM estudiante WHERE codigo = ?", "A-1")
	yearID := idDe(t, conn, "SELECT id FROM ano_lectivo ORDER BY id LIMIT 1")
	gradeID := idDe(t, conn, "SELECT id FROM grado WHERE nombre = ?", "1er grado")
	subjectID := idDe(t, conn, "SELECT id FROM asignatura ORDER BY id LIMIT 1")
	cutID := idDe(t, conn, "SELECT id FROM corte_evaluativo ORDER BY id LIMIT 1")
	if _, err := conn.Exec(
		"INSERT INTO indicador (grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden) VALUES (?, ?, ?, ?, 1)",
		gradeID, subjectID, cutID, yearID,
	); err != nil {
		t.Fatalf("insertando indicador: %v", err)
	}
	indicatorID := idDe(t, conn, "SELECT id FROM indicador ORDER BY id DESC LIMIT 1")
	for i, score := range []int{80, 100} {
		if _, err := conn.Exec(
			"INSERT INTO criterio (indicador_id, orden, puntaje_maximo) VALUES (?, ?, 100)",
			indicatorID, i+1,
		); err != nil {
			t.Fatalf("insertando criterio: %v", err)
		}
		criterionID := idDe(t, conn, "SELECT id FROM criterio ORDER BY id DESC LIMIT 1")
		if _, err := conn.Exec(
			"INSERT INTO nota (estudiante_id, criterio_id, valor, corte_evaluativo_id, asignatura_id) VALUES (?, ?, ?, ?, ?)",
			studentID, criterionID, score, cutID, subjectID,
		); err != nil {
			t.Fatalf("insertando nota: %v", err)
		}
	}
	for offset, score := range []int{70, 60, 90} {
		otherCutID := idDe(t, conn, "SELECT id FROM corte_evaluativo ORDER BY id LIMIT 1 OFFSET ?", offset+1)
		if _, err := conn.Exec(
			"INSERT INTO indicador (grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden) VALUES (?, ?, ?, ?, 1)",
			gradeID, subjectID, otherCutID, yearID,
		); err != nil {
			t.Fatalf("insertando indicador para corte %d: %v", offset+2, err)
		}
		otherIndicatorID := idDe(t, conn, "SELECT id FROM indicador ORDER BY id DESC LIMIT 1")
		if _, err := conn.Exec(
			"INSERT INTO criterio (indicador_id, orden, puntaje_maximo) VALUES (?, 1, 100)",
			otherIndicatorID,
		); err != nil {
			t.Fatalf("insertando criterio para corte %d: %v", offset+2, err)
		}
		criterionID := idDe(t, conn, "SELECT id FROM criterio ORDER BY id DESC LIMIT 1")
		if _, err := conn.Exec(
			"INSERT INTO nota (estudiante_id, criterio_id, valor, corte_evaluativo_id, asignatura_id) VALUES (?, ?, ?, ?, ?)",
			studentID, criterionID, score, otherCutID, subjectID,
		); err != nil {
			t.Fatalf("insertando nota para corte %d: %v", offset+2, err)
		}
	}
	for _, attendance := range []struct {
		date  string
		state string
	}{
		{"2026-10-20", "P"},
		{"2026-10-21", "P"},
		{"2026-10-22", "A"},
		{"2026-10-23", "J"},
	} {
		if _, err := conn.Exec(
			"INSERT INTO asistencia (estudiante_id, fecha, estado) VALUES (?, ?, ?)",
			studentID, attendance.date, attendance.state,
		); err != nil {
			t.Fatalf("insertando asistencia: %v", err)
		}
	}

	db.SetDefaultConn(conn)
	svc := api.New()
	out, err := svc.Call(api.Request{
		Command: "get_dashboard_student_stats",
		Args:    map[string]any{"studentId": studentID},
	})
	if err != nil {
		t.Fatalf("get_dashboard_student_stats: %v", err)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var result struct {
		Nombre               string  `json:"nombre"`
		TotalNotas           int64   `json:"totalNotas"`
		Promedio             float64 `json:"promedio"`
		TotalAsistencias     int64   `json:"totalAsistencias"`
		Presentes            int64   `json:"presentes"`
		Ausentes             int64   `json:"ausentes"`
		Justificados         int64   `json:"justificados"`
		PorcentajeAsistencia float64 `json:"porcentajeAsistencia"`
		NotasPorAsignatura   []struct {
			TotalNotas int64 `json:"totalNotas"`
		} `json:"notasPorAsignatura"`
		NotasFinalesPorCorte []struct {
			Nota       float64 `json:"nota"`
			Maximo     float64 `json:"maximo"`
			TotalNotas int64   `json:"totalNotas"`
			Disponible bool    `json:"disponible"`
		} `json:"notasFinalesPorCorte"`
		NotasFinalesPorPeriodo []struct {
			Nombre     string  `json:"nombre"`
			Nota       float64 `json:"nota"`
			Maximo     float64 `json:"maximo"`
			Disponible bool    `json:"disponible"`
		} `json:"notasFinalesPorPeriodo"`
		AsistenciasRecientes []struct {
			Fecha string `json:"fecha"`
		} `json:"asistenciasRecientes"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if result.Nombre != "Ana" || result.TotalNotas != 5 || result.Promedio != 80 {
		t.Errorf("student grade stats = %+v", result)
	}
	if result.TotalAsistencias != 4 || result.Presentes != 2 || result.Ausentes != 1 || result.Justificados != 1 {
		t.Errorf("student attendance stats = %+v", result)
	}
	if result.PorcentajeAsistencia != 50 {
		t.Errorf("attendance percentage = %v; want 50", result.PorcentajeAsistencia)
	}
	if len(result.NotasPorAsignatura) != 1 || result.NotasPorAsignatura[0].TotalNotas != 5 {
		t.Errorf("subject stats = %+v", result.NotasPorAsignatura)
	}
	if len(result.NotasFinalesPorCorte) != 4 {
		t.Fatalf("final grade cuts = %d; want 4", len(result.NotasFinalesPorCorte))
	}
	wantCutGrades := []float64{180, 70, 60, 90}
	wantCutMaximums := []float64{200, 100, 100, 100}
	for i, want := range wantCutGrades {
		got := result.NotasFinalesPorCorte[i]
		if !got.Disponible || got.Nota != want || got.Maximo != wantCutMaximums[i] {
			t.Errorf("cut %d final grade = %+v; want %.2f/%.2f", i+1, got, want, wantCutMaximums[i])
		}
	}
	if len(result.NotasFinalesPorPeriodo) != 3 {
		t.Fatalf("final grades by period = %d; want 3", len(result.NotasFinalesPorPeriodo))
	}
	wantPeriods := []struct {
		name    string
		score   float64
		maximum float64
	}{{"semester1", 125, 150}, {"semester2", 75, 100}, {"yearFinal", 100, 125}}
	for i, want := range wantPeriods {
		got := result.NotasFinalesPorPeriodo[i]
		if got.Nombre != want.name || !got.Disponible || got.Nota != want.score || got.Maximo != want.maximum {
			t.Errorf("period %d final grade = %+v; want %s %.2f/%.2f", i, got, want.name, want.score, want.maximum)
		}
	}
	if len(result.AsistenciasRecientes) != 4 {
		t.Errorf("recent attendance length = %d; want 4", len(result.AsistenciasRecientes))
	}
	if _, err := svc.Call(api.Request{
		Command: "get_dashboard_student_stats",
		Args:    map[string]any{"studentId": int64(999999)},
	}); err == nil {
		t.Error("unknown student id should return an error")
	}
}

func TestDashboardAttendanceReportAndNotifications(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "school.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}

	schoolA := idDe(t, conn, "SELECT id FROM colegio ORDER BY id LIMIT 1")
	yearID := idDe(t, conn, "SELECT id FROM ano_lectivo WHERE activo = 1")
	gradeID := idDe(t, conn, "SELECT id FROM grado WHERE nombre = ?", "1er grado")
	sectionID := idDe(t, conn, "SELECT id FROM seccion WHERE nombre = ?", "A")
	if err := db.SaveColegioDiasAsistencia(conn, db.ColegioDiasAsistencia{
		ColegioID: schoolA, Lunes: true,
	}); err != nil {
		t.Fatalf("saving school A attendance days: %v", err)
	}
	insertarEstudiante(t, conn, "Ana", "A-1", "1er grado", "A")

	result, err := conn.Exec(
		"INSERT INTO colegio (nombre, activo) VALUES (?, 1)",
		"School B",
	)
	if err != nil {
		t.Fatalf("inserting school B: %v", err)
	}
	schoolB, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("reading school B id: %v", err)
	}
	if err := db.SaveColegioDiasAsistencia(conn, db.ColegioDiasAsistencia{
		ColegioID: schoolB,
	}); err != nil {
		t.Fatalf("saving school B attendance days: %v", err)
	}
	if _, err := conn.Exec(
		`INSERT INTO estudiante (nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id)
		 VALUES ('Bea', 'B-1', 'F', ?, ?, ?, ?)`,
		yearID, gradeID, sectionID, schoolB,
	); err != nil {
		t.Fatalf("inserting student in school B: %v", err)
	}

	db.SetDefaultConn(conn)
	svc := api.New()
	monday := "2026-10-26"
	out, err := svc.Call(api.Request{
		Command: "get_dashboard_attendance_report",
		Args:    map[string]any{"fechaHoy": monday},
	})
	if err != nil {
		t.Fatalf("get_dashboard_attendance_report: %v", err)
	}
	report, ok := out.(db.DashboardAttendanceReport)
	if !ok {
		t.Fatalf("attendance report type = %T", out)
	}
	if !report.HasWorkingDay || len(report.Gaps) != 1 {
		t.Fatalf("attendance report = %+v; expected one missing group on a working day", report)
	}
	gap := report.Gaps[0]
	if gap.ColegioID != schoolA || gap.Colegio != db.DefaultColegio || gap.Grado != "1er grado" || gap.Seccion != "A" {
		t.Errorf("attendance gap = %+v", gap)
	}

	notificationsOut, err := svc.Call(api.Request{
		Command: "get_recent_notifications",
		Args:    map[string]any{"fechaHoy": monday},
	})
	if err != nil {
		t.Fatalf("get_recent_notifications: %v", err)
	}
	raw, err := json.Marshal(notificationsOut)
	if err != nil {
		t.Fatalf("marshal notifications: %v", err)
	}
	var notifications []struct {
		Tipo   string `json:"tipo"`
		Titulo string `json:"titulo"`
		Fecha  string `json:"fecha"`
	}
	if err := json.Unmarshal(raw, &notifications); err != nil {
		t.Fatalf("unmarshal notifications: %v", err)
	}
	if len(notifications) != 1 || notifications[0].Tipo != "attendance" ||
		notifications[0].Titulo != "Colegio Ejemplo · 1er grado · A" || notifications[0].Fecha != monday {
		t.Errorf("attendance notifications = %+v", notifications)
	}

	studentID := idDe(t, conn, "SELECT id FROM estudiante WHERE codigo = ?", "A-1")
	if _, err := conn.Exec(
		"INSERT INTO asistencia (estudiante_id, fecha, estado) VALUES (?, ?, 'P')",
		studentID, monday,
	); err != nil {
		t.Fatalf("recording attendance: %v", err)
	}
	out, err = svc.Call(api.Request{
		Command: "get_dashboard_attendance_report",
		Args:    map[string]any{"fechaHoy": monday},
	})
	if err != nil {
		t.Fatalf("get_dashboard_attendance_report after attendance: %v", err)
	}
	report = out.(db.DashboardAttendanceReport)
	if !report.HasWorkingDay || len(report.Gaps) != 0 {
		t.Errorf("completed attendance report = %+v; want a workday with no gaps", report)
	}
	notificationsOut, err = svc.Call(api.Request{
		Command: "get_recent_notifications",
		Args:    map[string]any{"fechaHoy": monday},
	})
	if err != nil {
		t.Fatalf("get_recent_notifications after attendance: %v", err)
	}
	raw, err = json.Marshal(notificationsOut)
	if err != nil {
		t.Fatalf("marshal cleared notifications: %v", err)
	}
	notifications = nil
	if err := json.Unmarshal(raw, &notifications); err != nil {
		t.Fatalf("unmarshal cleared notifications: %v", err)
	}
	if len(notifications) != 0 {
		t.Errorf("attendance reminders after recording attendance = %+v; want none", notifications)
	}

	selectedSchoolB := schoolB
	out, err = svc.Call(api.Request{
		Command: "get_dashboard_attendance_report",
		Args: map[string]any{
			"fechaHoy":  monday,
			"colegioId": selectedSchoolB,
		},
	})
	if err != nil {
		t.Fatalf("get_dashboard_attendance_report for non-working school: %v", err)
	}
	report = out.(db.DashboardAttendanceReport)
	if report.HasWorkingDay || len(report.Gaps) != 0 {
		t.Errorf("non-working school report = %+v; want no workday and no gaps", report)
	}

	out, err = svc.Call(api.Request{
		Command: "get_dashboard_attendance_report",
		Args:    map[string]any{"fechaHoy": "2026-10-24"},
	})
	if err != nil {
		t.Fatalf("get_dashboard_attendance_report for weekend: %v", err)
	}
	report = out.(db.DashboardAttendanceReport)
	if report.HasWorkingDay || len(report.Gaps) != 0 {
		t.Errorf("weekend report = %+v; want no workday and no gaps", report)
	}

	if _, err := svc.Call(api.Request{
		Command: "get_dashboard_attendance_report",
		Args:    map[string]any{"fechaHoy": "not-a-date"},
	}); err == nil {
		t.Error("invalid report date should return an error")
	}
}

func TestDashboardTopPerformersByGradeSection(t *testing.T) {
	tmp := t.TempDir()
	conn, err := db.Open(filepath.Join(tmp, "school.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	yearID := idDe(t, conn, "SELECT id FROM ano_lectivo ORDER BY id LIMIT 1")
	gradeID := idDe(t, conn, "SELECT id FROM grado WHERE nombre = ?", "1er grado")
	subjectID := idDe(t, conn, "SELECT id FROM asignatura ORDER BY id LIMIT 1")
	cutID := idDe(t, conn, "SELECT id FROM corte_evaluativo ORDER BY id LIMIT 1")
	if _, err := conn.Exec(
		"INSERT INTO indicador (grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden) VALUES (?, ?, ?, ?, 1)",
		gradeID, subjectID, cutID, yearID,
	); err != nil {
		t.Fatalf("insertando indicador: %v", err)
	}
	indicatorID := idDe(t, conn, "SELECT id FROM indicador ORDER BY id DESC LIMIT 1")
	if _, err := conn.Exec(
		"INSERT INTO criterio (indicador_id, orden, puntaje_maximo) VALUES (?, 1, 100)",
		indicatorID,
	); err != nil {
		t.Fatalf("insertando criterio: %v", err)
	}
	criterionID := idDe(t, conn, "SELECT id FROM criterio ORDER BY id DESC LIMIT 1")

	insertGroup := func(section string, scores []float64) {
		t.Helper()
		for i, score := range scores {
			name := section + " Student " + string(rune('A'+i))
			code := section + "-" + string(rune('1'+i))
			insertarEstudiante(t, conn, name, code, "1er grado", section)
			studentID := idDe(t, conn, "SELECT id FROM estudiante WHERE codigo = ?", code)
			if _, err := conn.Exec(
				"INSERT INTO nota (estudiante_id, criterio_id, valor, corte_evaluativo_id, asignatura_id) VALUES (?, ?, ?, ?, ?)",
				studentID, criterionID, score, cutID, subjectID,
			); err != nil {
				t.Fatalf("insertando nota de %s: %v", name, err)
			}
		}
	}
	insertGroup("A", []float64{10, 20, 30, 40, 50, 60, 70})
	insertGroup("B", []float64{65, 75, 85, 95})

	db.SetDefaultConn(conn)
	svc := api.New()
	out, err := svc.Call(api.Request{
		Command: "get_top_performers",
		Args:    map[string]any{"limite": 3},
	})
	if err != nil {
		t.Fatalf("get_top_performers: %v", err)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	type rankedPerformer struct {
		Seccion  string  `json:"seccion"`
		Promedio float64 `json:"promedio"`
	}
	var result struct {
		Top    []rankedPerformer `json:"top"`
		Bottom []rankedPerformer `json:"bottom"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	for label, students := range map[string][]rankedPerformer{"top": result.Top, "bottom": result.Bottom} {
		bySection := map[string][]rankedPerformer{}
		for _, student := range students {
			bySection[student.Seccion] = append(bySection[student.Seccion], student)
		}
		for _, section := range []string{"A", "B"} {
			if len(bySection[section]) != 3 {
				t.Errorf("%s section %s = %d students; want 3", label, section, len(bySection[section]))
			}
		}
	}

	if result.Top[0].Seccion != "A" || result.Top[0].Promedio != 70 {
		t.Errorf("top rank should start with the highest student in section A, got %+v", result.Top[0])
	}
	if result.Bottom[0].Seccion != "A" || result.Bottom[0].Promedio != 10 {
		t.Errorf("low rank should start with the lowest student in section A, got %+v", result.Bottom[0])
	}
}

// TestDashboardRecentActivity verifies the "recent changes" cards: every
// category is present, recent rows are counted and the detailed feed carries
// the attendance state and the retirement reason.
func TestDashboardRecentActivity(t *testing.T) {
	tmp := t.TempDir()
	conn, err := db.Open(filepath.Join(tmp, "school.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	insertarEstudiante(t, conn, "Ana", "A-1", "1er grado", "A")
	insertarEstudiante(t, conn, "Beto", "B-1", "1er grado", "A")

	anaID := idDe(t, conn, "SELECT id FROM estudiante WHERE codigo = 'A-1'")
	betoID := idDe(t, conn, "SELECT id FROM estudiante WHERE codigo = 'B-1'")

	if _, err := conn.Exec(
		"INSERT INTO asistencia (estudiante_id, fecha, estado, updated_at) "+
			"VALUES (?, date('now'), 'P', datetime('now'))", anaID,
	); err != nil {
		t.Fatalf("insertando asistencia: %v", err)
	}
	if _, err := conn.Exec(
		"INSERT INTO estudiante_retirado (estudiante_id, fecha_retiro, motivo, updated_at) "+
			"VALUES (?, date('now'), 'Mudanza', datetime('now'))", betoID,
	); err != nil {
		t.Fatalf("insertando retiro: %v", err)
	}

	db.SetDefaultConn(conn)
	svc := api.New()

	out, err := svc.Call(api.Request{
		Command: "get_dashboard_recent_activity",
		Args:    map[string]any{"dias": 30},
	})
	if err != nil {
		t.Fatalf("get_dashboard_recent_activity: %v", err)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var res struct {
		Dias  int `json:"dias"`
		Cards []struct {
			Tipo  string `json:"tipo"`
			Total int64  `json:"total"`
			Hoy   int64  `json:"hoy"`
		} `json:"cards"`
		Items map[string][]struct {
			Categoria string `json:"categoria"`
			Titulo    string `json:"titulo"`
			Detalle   string `json:"detalle"`
			Estado    string `json:"estado"`
			Fecha     string `json:"fecha"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if res.Dias != 30 {
		t.Errorf("dias = %d, se esperaba 30", res.Dias)
	}

	cards := map[string]int64{}
	for _, c := range res.Cards {
		cards[c.Tipo] = c.Total
	}
	for _, tipo := range []string{"estudiantes", "notas", "asistencias", "retirados", "configuracion"} {
		if _, ok := cards[tipo]; !ok {
			t.Errorf("falta la card %q", tipo)
		}
	}
	if cards["estudiantes"] != 2 {
		// Beto está retirado, pero su fila sigue en `estudiante`.
		t.Errorf("estudiantes = %d, se esperaba 2", cards["estudiantes"])
	}
	if cards["asistencias"] != 1 {
		t.Errorf("asistencias = %d, se esperaba 1", cards["asistencias"])
	}
	if cards["retirados"] != 1 {
		t.Errorf("retirados = %d, se esperaba 1", cards["retirados"])
	}
	if cards["configuracion"] == 0 {
		t.Error("configuracion = 0, se esperaba al menos el colegio sembrado")
	}

	asistencias := res.Items["asistencias"]
	if len(asistencias) != 1 {
		t.Fatalf("items de asistencias = %d, se esperaba 1", len(asistencias))
	}
	if asistencias[0].Titulo != "Ana" || asistencias[0].Estado != "P" {
		t.Errorf("asistencia = %+v", asistencias[0])
	}
	if asistencias[0].Fecha == "" {
		t.Error("la asistencia no trae fecha")
	}

	retirados := res.Items["retirados"]
	if len(retirados) != 1 || retirados[0].Titulo != "Beto" {
		t.Fatalf("items de retirados = %+v", retirados)
	}
	if retirados[0].Detalle == "" {
		t.Error("el retiro no trae fecha/motivo")
	}

	if len(res.Items["configuracion"]) == 0 {
		t.Error("no hay items de configuración")
	}
	if len(res.Items["notas"]) != 0 {
		t.Errorf("items de notas = %d, se esperaban 0", len(res.Items["notas"]))
	}
}
