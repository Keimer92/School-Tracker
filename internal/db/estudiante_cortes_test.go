package db_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"schooltracker/internal/db"
)

func estudianteCortesSetup(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "school.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestEstudianteCortesRoundTrip(t *testing.T) {
	conn := estudianteCortesSetup(t)

	// Sin fila: visible en todos los cortes.
	cortes, err := db.GetEstudianteCortes(conn, "A-001")
	if err != nil {
		t.Fatalf("GetEstudianteCortes (sin fila): %v", err)
	}
	if len(cortes) != 0 {
		t.Fatalf("sin fila se esperaba lista vacía, se obtuvo %v", cortes)
	}

	// Se guardan con espacios y duplicados: deben normalizarse.
	if err := db.SetEstudianteCortes(conn, "A-001", []string{" 2do corte ", "2do corte", "1er corte", ""}); err != nil {
		t.Fatalf("SetEstudianteCortes: %v", err)
	}
	cortes, err = db.GetEstudianteCortes(conn, "A-001")
	if err != nil {
		t.Fatalf("GetEstudianteCortes: %v", err)
	}
	if len(cortes) != 2 || cortes[0] != "2do corte" || cortes[1] != "1er corte" {
		t.Fatalf("cortes = %v, se esperaba [2do corte 1er corte]", cortes)
	}

	// Lista vacía = todos los cortes otra vez.
	if err := db.SetEstudianteCortes(conn, "A-001", nil); err != nil {
		t.Fatalf("SetEstudianteCortes (vacío): %v", err)
	}
	cortes, err = db.GetEstudianteCortes(conn, "A-001")
	if err != nil {
		t.Fatalf("GetEstudianteCortes (vacío): %v", err)
	}
	if len(cortes) != 0 {
		t.Fatalf("lista vacía se esperaba [], se obtuvo %v", cortes)
	}

	// El código es obligatorio.
	if err := db.SetEstudianteCortes(conn, "  ", []string{"1er corte"}); err == nil {
		t.Fatal("se esperaba error con un código vacío")
	}
}

func TestEstudiantesCortesBulk(t *testing.T) {
	conn := estudianteCortesSetup(t)
	if err := db.SetEstudianteCortes(conn, "A-001", []string{"1er corte"}); err != nil {
		t.Fatalf("SetEstudianteCortes: %v", err)
	}
	if err := db.SetEstudianteCortes(conn, "A-002", []string{"1er corte", "2do corte"}); err != nil {
		t.Fatalf("SetEstudianteCortes: %v", err)
	}

	m, err := db.GetEstudiantesCortes(conn, []string{"A-001", "A-002", "A-003", "A-001"})
	if err != nil {
		t.Fatalf("GetEstudiantesCortes: %v", err)
	}
	if len(m["A-001"]) != 1 || m["A-001"][0] != "1er corte" {
		t.Fatalf("A-001 = %v", m["A-001"])
	}
	if len(m["A-002"]) != 2 {
		t.Fatalf("A-002 = %v", m["A-002"])
	}
	if _, ok := m["A-003"]; ok {
		t.Fatalf("A-003 no debería estar en el mapa: %v", m)
	}
}

func TestCortesFinalizados(t *testing.T) {
	conn := estudianteCortesSetup(t)
	insert := func(key, value string) {
		t.Helper()
		if _, err := conn.Exec(
			"INSERT INTO app_settings (key, value, updated_at) VALUES (?, ?, datetime('now'))",
			key, value,
		); err != nil {
			t.Fatalf("insertando %s: %v", key, err)
		}
	}
	insert("notas_corte_finalizado:2026:1er corte", `{"finalizado":true,"fecha":"2026-11-25"}`)
	insert("notas_corte_finalizado:2026:2do corte", `{"finalizado":false,"fecha":""}`)
	insert("notas_corte_finalizado:2027:1er corte", `{"finalizado":true,"fecha":"2027-03-01"}`)
	insert("estudiante_cortes:A-001", `{"cortes":["1er corte"]}`)

	cortes, err := db.CortesFinalizados(conn, "2026")
	if err != nil {
		t.Fatalf("CortesFinalizados: %v", err)
	}
	if len(cortes) != 1 || cortes[0] != "1er corte" {
		t.Fatalf("cortes finalizados de 2026 = %v, se esperaba [1er corte]", cortes)
	}

	cortes, err = db.CortesFinalizados(conn, "2028")
	if err != nil {
		t.Fatalf("CortesFinalizados (año sin cortes): %v", err)
	}
	if len(cortes) != 0 {
		t.Fatalf("2028 se esperaba vacío, se obtuvo %v", cortes)
	}
}
