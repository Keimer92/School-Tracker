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
