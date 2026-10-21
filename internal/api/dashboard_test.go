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
