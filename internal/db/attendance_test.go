package db_test

// Test de los comandos de ASISTENCIA.
//
// Crea una base temporal, la siembra, agrega estudiantes y datos conocidos, y
// verifica el comportamiento de los comandos de asistencia a través del
// despachador (`api.Service.Call`), igual que el frontend los invoca.

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"schooltracker/internal/api"
	"schooltracker/internal/db"
)

// fechaLunes es un lunes cualquiera (2026-01-05) para que el colegio de
// ejemplo (lunes a viernes) sea laborable.
const fechaLunes = "2026-01-05"

func mustCall(t *testing.T, svc *api.Service, command string, args map[string]any) any {
	t.Helper()
	out, err := svc.Call(api.Request{Command: command, Args: args})
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return out
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(raw)
}

// testIDs son los ids de los catálogos y de los estudiantes usados por el test.
type testIDs struct {
	colegioID int64
	anoID     int64
	grado1ro  int64
	grado2do  int64
	seccionA  int64
	seccionB  int64
	// id de cada estudiante de demostración, por nombre.
	uno  int64 // Estudiante Demo Uno   (1ro A)
	dos  int64 // Estudiante Demo Dos   (1ro A)
	tres int64 // Estudiante Demo Tres  (1ro A)
	unoB int64 // Test Uno B            (1ro B)
	dosA int64 // Test Dos A            (2do A)
}

func setup(t *testing.T) (*api.Service, *sql.DB, testIDs) {
	t.Helper()

	conn, err := db.Open(filepath.Join(t.TempDir(), "school.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}

	// El seed ya NO crea estudiantes (como el original en Rust).
	insertarEstudiantesDemo(t, conn)

	// Los handlers usan db.Default(): se les pasa la base temporal.
	db.SetDefaultConn(conn)

	var ids testIDs
	q := func(query string, args []any, dest *int64) {
		t.Helper()
		if err := conn.QueryRow(query, args...).Scan(dest); err != nil {
			t.Fatalf("consulta %q: %v", query, err)
		}
	}
	q("SELECT id FROM colegio WHERE nombre = ?", []any{db.DefaultColegio}, &ids.colegioID)
	q("SELECT id FROM ano_lectivo WHERE activo = 1", nil, &ids.anoID)
	q("SELECT id FROM grado WHERE nombre = '1er grado'", nil, &ids.grado1ro)
	q("SELECT id FROM grado WHERE nombre = '2do grado'", nil, &ids.grado2do)
	q("SELECT id FROM seccion WHERE nombre = 'A'", nil, &ids.seccionA)
	q("SELECT id FROM seccion WHERE nombre = 'B'", nil, &ids.seccionB)

	porNombre := func(nombre string) int64 {
		t.Helper()
		var id int64
		q("SELECT id FROM estudiante WHERE nombre = ?", []any{nombre}, &id)
		return id
	}
	ids.uno = porNombre("Estudiante Demo Uno")
	ids.dos = porNombre("Estudiante Demo Dos")
	ids.tres = porNombre("Estudiante Demo Tres")

	// Dos estudiantes más: uno en 1ro B (sección "sin tomar") y uno en 2do A
	// (sección que se marcará como día sin clases).
	extra := []struct {
		codigo, nombre, sexo string
		grado, seccion       int64
	}{
		{"TEST-001", "Test Uno B", "M", ids.grado1ro, ids.seccionB},
		{"TEST-002", "Test Dos A", "F", ids.grado2do, ids.seccionA},
	}
	for _, e := range extra {
		if _, err := conn.Exec(
			`INSERT INTO estudiante (nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			e.nombre, e.codigo, e.sexo, ids.anoID, e.grado, e.seccion, ids.colegioID,
		); err != nil {
			t.Fatalf("insertando estudiante %q: %v", e.codigo, err)
		}
	}
	ids.unoB = porNombre("Test Uno B")
	ids.dosA = porNombre("Test Dos A")

	return api.New(), conn, ids
}

// ---------------------------------------------------------------------------
// Test principal
// ---------------------------------------------------------------------------

func TestAsistencia(t *testing.T) {
	svc, conn, ids := setup(t)

	// ── 1. save_asistencia (UPSERT) ───────────────────────────────────────
	records := []map[string]any{
		{"estudianteId": ids.uno, "fecha": fechaLunes, "estado": "P"},
		{"estudianteId": ids.dos, "fecha": fechaLunes, "estado": "A", "observacion": "enfermedad"},
		{"estudianteId": ids.tres, "fecha": fechaLunes, "estado": "J"},
	}
	mustCall(t, svc, "save_asistencia", map[string]any{"records": records})

	// Re-guardar el primero cambia el estado (upsert, no duplicado).
	mustCall(t, svc, "save_asistencia", map[string]any{"records": []map[string]any{
		{"estudianteId": ids.uno, "fecha": fechaLunes, "estado": "A"},
	}})

	var n int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM asistencia WHERE estudiante_id = ? AND fecha = ?",
		ids.uno, fechaLunes).Scan(&n); err != nil {
		t.Fatalf("contando asistencias: %v", err)
	}
	if n != 1 {
		t.Fatalf("save_asistencia no hizo upsert: %d filas", n)
	}

	// ── 2. get_asistencia_estudiantes ─────────────────────────────────────
	out := mustCall(t, svc, "get_asistencia_estudiantes", map[string]any{
		"fecha": fechaLunes, "anoLectivoId": ids.anoID, "colegioId": ids.colegioID,
		"gradoId": ids.grado1ro, "seccionId": ids.seccionA,
	})
	list := out.([]db.AsistenciaEstudiante)
	if len(list) != 3 {
		t.Fatalf("get_asistencia_estudiantes devolvió %d estudiantes: %s", len(list), mustJSON(t, out))
	}
	estados := map[string]string{}
	for _, e := range list {
		if e.Estado == nil {
			t.Fatalf("el estudiante %q no tiene estado: %s", e.Nombre, mustJSON(t, out))
		}
		estados[e.Nombre] = *e.Estado
	}
	if estados["Estudiante Demo Uno"] != "A" {
		t.Errorf("estado de Demo Uno = %q, se esperaba \"A\" (upsert)", estados["Estudiante Demo Uno"])
	}
	if estados["Estudiante Demo Dos"] != "A" {
		t.Errorf("estado de Demo Dos = %q, se esperaba \"A\"", estados["Estudiante Demo Dos"])
	}
	if estados["Estudiante Demo Tres"] != "J" {
		t.Errorf("estado de Demo Tres = %q, se esperaba \"J\"", estados["Estudiante Demo Tres"])
	}
	fmt.Printf("get_asistencia_estudiantes -> %s\n", mustJSON(t, out))

	// El filtro por sexo funciona (solo hay una F en 1ro A).
	outF := mustCall(t, svc, "get_asistencia_estudiantes", map[string]any{
		"fecha": fechaLunes, "gradoId": ids.grado1ro, "seccionId": ids.seccionA, "sexo": "F",
	})
	if len(outF.([]db.AsistenciaEstudiante)) != 1 {
		t.Errorf("el filtro por sexo no filtró: %s", mustJSON(t, outF))
	}

	// ── 3. get_asistencia_estudiantes_rango ───────────────────────────────
	// Se agrega un día más de asistencia para el primero.
	mustCall(t, svc, "save_asistencia", map[string]any{"records": []map[string]any{
		{"estudianteId": ids.uno, "fecha": "2026-01-06", "estado": "P"},
	}})

	out = mustCall(t, svc, "get_asistencia_estudiantes_rango", map[string]any{
		"fechaInicio": "2026-01-01", "fechaFin": "2026-01-31",
		"gradoId": ids.grado1ro, "seccionId": ids.seccionA,
	})
	multi := out.([]db.AsistenciaEstudianteMulti)
	if len(multi) != 3 {
		t.Fatalf("get_asistencia_estudiantes_rango devolvió %d: %s", len(multi), mustJSON(t, out))
	}
	diasPor := map[string]int{}
	for _, e := range multi {
		diasPor[e.Nombre] = len(e.Dias)
		if e.Nombre == "Estudiante Demo Dos" {
			if len(e.Dias) != 1 || e.Dias[0].Fecha != fechaLunes || e.Dias[0].Estado == nil || *e.Dias[0].Estado != "A" {
				t.Errorf("días de Demo Dos incorrectos: %s", mustJSON(t, e.Dias))
			}
			if e.Dias[0].Observacion == nil || *e.Dias[0].Observacion != "enfermedad" {
				t.Errorf("observación de Demo Dos incorrecta: %s", mustJSON(t, e.Dias))
			}
		}
	}
	if diasPor["Estudiante Demo Uno"] != 2 {
		t.Errorf("Demo Uno tiene %d días, se esperaban 2", diasPor["Estudiante Demo Uno"])
	}
	fmt.Printf("get_asistencia_estudiantes_rango -> %s\n", mustJSON(t, out))

	// ── 4. get_asistencia_rango (formato "fecha:estado") ──────────────────
	out = mustCall(t, svc, "get_asistencia_rango", map[string]any{
		"fechaInicio": "2026-01-01", "fechaFin": "2026-01-31",
		"anoLectivoId": ids.anoID, "colegioId": ids.colegioID,
		"gradoId": ids.grado1ro, "seccionId": ids.seccionA,
	})
	reporte := out.([]db.AsistenciaReporteItem)
	if len(reporte) != 3 {
		t.Fatalf("get_asistencia_rango devolvió %d: %s", len(reporte), mustJSON(t, out))
	}
	found := false
	for _, r := range reporte {
		for _, f := range r.Fechas {
			if f == fechaLunes+":J" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("get_asistencia_rango no devolvió la fecha con estado: %s", mustJSON(t, out))
	}
	fmt.Printf("get_asistencia_rango -> %s\n", mustJSON(t, out))

	// ── 5. get_monthly_attendance_pct ─────────────────────────────────────
	out = mustCall(t, svc, "get_monthly_attendance_pct", map[string]any{
		"gradoId": ids.grado1ro, "seccionId": ids.seccionA, "fecha": "2026-01-05",
	})
	pcts := out.([]db.MonthlyPctItem)
	if len(pcts) != 3 {
		t.Fatalf("get_monthly_attendance_pct devolvió %d: %s", len(pcts), mustJSON(t, out))
	}
	// Demo Dos: 1 registro (A) -> 0%. Demo Tres: 1 registro (J) -> 0%.
	// Demo Uno: 2 registros (A y P) -> 50%.
	porID := map[int64]float64{}
	for _, p := range pcts {
		porID[p.EstudianteID] = p.Pct
	}
	if porID[ids.uno] != 50 {
		t.Errorf("pct de Demo Uno = %v, se esperaba 50", porID[ids.uno])
	}
	if porID[ids.dos] != 0 {
		t.Errorf("pct de Demo Dos = %v, se esperaba 0", porID[ids.dos])
	}
	fmt.Printf("get_monthly_attendance_pct -> %s\n", mustJSON(t, out))

	// ── 6. días sin clases ────────────────────────────────────────────────
	// 2do A queda marcado como día sin clases a nivel grado+seccion.
	mustCall(t, svc, "set_dias_sin_clases", map[string]any{
		"colegioId": ids.colegioID, "gradoId": ids.grado2do, "seccionId": ids.seccionA,
		"fechas": []string{fechaLunes}, "descripcion": "paro", "activo": true,
	})
	// Y un día a nivel colegio (grado_id/seccion_id NULL).
	mustCall(t, svc, "set_dias_sin_clases", map[string]any{
		"colegioId": ids.colegioID,
		"fechas":    []string{"2026-01-07"}, "descripcion": "colegio cerrado", "activo": true,
	})

	out = mustCall(t, svc, "get_dias_sin_clases", map[string]any{
		"colegioId": ids.colegioID, "gradoId": ids.grado2do, "seccionId": ids.seccionA,
		"fechaInicio": "2026-01-01", "fechaFin": "2026-01-31",
	})
	sinClases := out.([]db.DiaSinClase)
	if len(sinClases) != 2 {
		t.Fatalf("get_dias_sin_clases devolvió %d: %s", len(sinClases), mustJSON(t, out))
	}
	// El de 2do A trae grado_id/seccion_id; el de nivel colegio viene en NULL.
	var conAlcance, sinAlcance int
	for _, d := range sinClases {
		if d.GradoID != nil {
			conAlcance++
			if *d.GradoID != ids.grado2do || d.SeccionID == nil || *d.SeccionID != ids.seccionA {
				t.Errorf("alcance inesperado: %s", mustJSON(t, d))
			}
		} else {
			sinAlcance++
			if d.SeccionID != nil {
				t.Errorf("el día a nivel colegio no debería tener seccion_id: %s", mustJSON(t, d))
			}
		}
	}
	if conAlcance != 1 || sinAlcance != 1 {
		t.Errorf("alcances inesperados: conAlcance=%d sinAlcance=%d", conAlcance, sinAlcance)
	}
	fmt.Printf("get_dias_sin_clases -> %s\n", mustJSON(t, out))

	// Un grado/seccion distinto NO ve el día específico, solo el de colegio.
	out = mustCall(t, svc, "get_dias_sin_clases", map[string]any{
		"colegioId": ids.colegioID, "gradoId": ids.grado1ro, "seccionId": ids.seccionB,
		"fechaInicio": "2026-01-01", "fechaFin": "2026-01-31",
	})
	if got := len(out.([]db.DiaSinClase)); got != 1 {
		t.Errorf("get_dias_sin_clases debería traer 1 (solo el de colegio), trajo %d: %s",
			got, mustJSON(t, out))
	}

	// ── 7. grados/secciones sin asistencia hoy ────────────────────────────
	// 1ro A tiene asistencia; 1ro B no; 2do A no (y está marcado sin clases).
	out = mustCall(t, svc, "get_grados_secciones_sin_asistencia_hoy", map[string]any{
		"colegioId": ids.colegioID, "fecha": fechaLunes,
	})
	pendientes := 0
	for _, g := range out.([]db.GradoSeccionSinAsistencia) {
		if g.Grado == "1er grado" && g.Seccion == "A" {
			t.Errorf("1ro A no debería estar pendiente: %s", mustJSON(t, out))
		}
		if g.Grado == "2do grado" && g.Seccion == "A" {
			t.Errorf("2do A está marcado como día sin clase, no debería avisarse: %s", mustJSON(t, out))
		}
		if g.Grado == "1er grado" && g.Seccion == "B" {
			pendientes++
		}
	}
	if pendientes != 1 {
		t.Errorf("1ro B debería estar pendiente: %s", mustJSON(t, out))
	}
	fmt.Printf("get_grados_secciones_sin_asistencia_hoy -> %s\n", mustJSON(t, out))

	// Con el filtro de colegio/grado se acota (2do A está marcado: no avisa).
	out = mustCall(t, svc, "get_pendientes_asistencia_filtrados", map[string]any{
		"colegios": []int64{ids.colegioID}, "grados": []int64{ids.grado2do},
		"secciones": []int64{ids.seccionA}, "fecha": fechaLunes,
	})
	if len(out.([]db.GradoSeccionSinAsistencia)) != 0 {
		t.Errorf("2do A está sin clases, no debería avisarse: %s", mustJSON(t, out))
	}
	fmt.Printf("get_pendientes_asistencia_filtrados -> %s\n", mustJSON(t, out))

	// ── 8. desmarcar el día sin clases: borra y deja el pendiente de sync ──
	mustCall(t, svc, "set_dias_sin_clases", map[string]any{
		"colegioId": ids.colegioID, "gradoId": ids.grado2do, "seccionId": ids.seccionA,
		"fechas": []string{fechaLunes}, "descripcion": "paro", "activo": false,
	})
	var pendientesSync int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM sync_pending_deletions WHERE tabla = 'dia_sin_clases'").Scan(&pendientesSync); err != nil {
		t.Fatalf("contando pendientes: %v", err)
	}
	if pendientesSync != 1 {
		t.Errorf("pendientes de dia_sin_clases = %d, se esperaba 1", pendientesSync)
	}
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM dia_sin_clases WHERE grado_id IS NOT NULL").Scan(&n); err != nil {
		t.Fatalf("contando días sin clases: %v", err)
	}
	if n != 0 {
		t.Errorf("quedaron %d días sin clases de grado+sección", n)
	}

	// Ahora 2do A sí avisa (ya no está marcado).
	out = mustCall(t, svc, "get_pendientes_asistencia_filtrados", map[string]any{
		"colegios": []int64{ids.colegioID}, "grados": []int64{ids.grado2do},
		"secciones": []int64{ids.seccionA}, "fecha": fechaLunes,
	})
	if len(out.([]db.GradoSeccionSinAsistencia)) != 1 {
		t.Errorf("2do A debería avisarse ahora: %s", mustJSON(t, out))
	}

	// ── 9. delete_asistencia_batch + tombstone ────────────────────────────
	mustCall(t, svc, "delete_asistencia_batch", map[string]any{
		"estudianteIds": []int64{ids.uno}, "fecha": fechaLunes,
	})
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM asistencia WHERE estudiante_id = ? AND fecha = ?",
		ids.uno, fechaLunes).Scan(&n); err != nil {
		t.Fatalf("contando asistencias: %v", err)
	}
	if n != 0 {
		t.Errorf("la asistencia no se borró (%d filas)", n)
	}
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM sync_pending_deletions_asistencia WHERE estudiante_id = ? AND fecha = ?",
		ids.uno, fechaLunes).Scan(&n); err != nil {
		t.Fatalf("contando tombstones: %v", err)
	}
	if n != 1 {
		t.Errorf("el tombstone no quedó en sync_pending_deletions_asistencia (%d filas)", n)
	}

	// ── 10. delete_asistencia_rango + tombstones ──────────────────────────
	mustCall(t, svc, "delete_asistencia_rango", map[string]any{
		"estudianteIds": []int64{ids.uno}, "fechaInicio": "2026-01-01", "fechaFin": "2026-01-31",
	})
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM asistencia WHERE estudiante_id = ?", ids.uno).Scan(&n); err != nil {
		t.Fatalf("contando asistencias: %v", err)
	}
	if n != 0 {
		t.Errorf("el rango no se borró (%d filas)", n)
	}
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM sync_pending_deletions_asistencia WHERE estudiante_id = ?", ids.uno).Scan(&n); err != nil {
		t.Fatalf("contando tombstones: %v", err)
	}
	if n != 2 {
		t.Errorf("tombstones = %d, se esperaban 2 (una por fecha borrada)", n)
	}

	// ── 11. días de clase del colegio ─────────────────────────────────────
	out = mustCall(t, svc, "get_colegio_dias_asistencia", map[string]any{"colegioId": ids.colegioID})
	cfg := out.(db.ColegioDiasAsistencia)
	if !cfg.Lunes || !cfg.Viernes || cfg.Sabado || cfg.Domingo {
		t.Errorf("config de días incorrecta: %s", mustJSON(t, out))
	}
	if cfg.ColegioID != ids.colegioID {
		t.Errorf("colegioId = %d, se esperaba %d", cfg.ColegioID, ids.colegioID)
	}

	mustCall(t, svc, "save_colegio_dias_asistencia", map[string]any{"config": map[string]any{
		"colegioId": ids.colegioID, "lunes": true, "martes": true, "miercoles": true,
		"jueves": true, "viernes": true, "sabado": true, "domingo": false,
	}})
	out = mustCall(t, svc, "get_colegio_dias_asistencia", map[string]any{"colegioId": ids.colegioID})
	cfg = out.(db.ColegioDiasAsistencia)
	if !cfg.Sabado || cfg.Domingo {
		t.Errorf("la config no se guardó: %s", mustJSON(t, out))
	}

	// Sin fila guardada, el default es lunes a viernes.
	otro, err := conn.Exec("INSERT INTO colegio (nombre, activo) VALUES ('Colegio Sin Dias', 0)")
	if err != nil {
		t.Fatalf("creando colegio: %v", err)
	}
	nuevoID, _ := otro.LastInsertId()
	out = mustCall(t, svc, "get_colegio_dias_asistencia", map[string]any{"colegioId": nuevoID})
	cfg = out.(db.ColegioDiasAsistencia)
	if !cfg.Lunes || !cfg.Viernes || cfg.Sabado || cfg.Domingo {
		t.Errorf("default de días incorrecto: %s", mustJSON(t, out))
	}
}
