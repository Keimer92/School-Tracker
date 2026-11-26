package db_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"schooltracker/internal/db"
)

func anoCortesSetup(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "school.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	return conn
}

func TestAnoCorteDefaultRoundTrip(t *testing.T) {
	conn := anoCortesSetup(t)

	// No row means "no default".
	corte, err := db.GetCorteDefaultAno(conn, "2026")
	if err != nil {
		t.Fatalf("GetCorteDefaultAno (no row): %v", err)
	}
	if corte != "" {
		t.Fatalf("expected no default, got %q", corte)
	}

	// Spaces are trimmed; the name is stored as given.
	if err := db.SetCorteDefaultAno(conn, "2026", "  2do corte evaluativo "); err != nil {
		t.Fatalf("SetCorteDefaultAno: %v", err)
	}
	corte, err = db.GetCorteDefaultAno(conn, "2026")
	if err != nil {
		t.Fatalf("GetCorteDefaultAno: %v", err)
	}
	if corte != "2do corte evaluativo" {
		t.Fatalf("corte = %q, expected the trimmed default", corte)
	}

	// Another year is independent.
	otro, err := db.GetCorteDefaultAno(conn, "2027")
	if err != nil {
		t.Fatalf("GetCorteDefaultAno (otro año): %v", err)
	}
	if otro != "" {
		t.Fatalf("another year must have no default, got %q", otro)
	}

	lista, err := db.ListarCortesDefaultAno(conn)
	if err != nil {
		t.Fatalf("ListarCortesDefaultAno: %v", err)
	}
	if len(lista) != 1 || lista["2026"] != "2do corte evaluativo" {
		t.Fatalf("ListarCortesDefaultAno = %v", lista)
	}

	// Overwriting the same year updates the value.
	if err := db.SetCorteDefaultAno(conn, "2026", "4to corte evaluativo"); err != nil {
		t.Fatalf("SetCorteDefaultAno (overwrite): %v", err)
	}
	corte, _ = db.GetCorteDefaultAno(conn, "2026")
	if corte != "4to corte evaluativo" {
		t.Fatalf("corte = %q, expected the overwritten default", corte)
	}
}

func TestAnoCorteDefaultValidation(t *testing.T) {
	conn := anoCortesSetup(t)

	if err := db.SetCorteDefaultAno(conn, "  ", "1er corte evaluativo"); err == nil {
		t.Fatal("expected an error for an empty school year")
	}
	if err := db.SetCorteDefaultAno(conn, "2026", "   "); err == nil {
		t.Fatal("expected an error for an empty grading period")
	}
	if err := db.SetCorteDefaultAno(conn, "2026", "desconocido"); err == nil {
		t.Fatal("expected an error when the name is not in the catalog")
	}

	// A corrupt row must be treated like "no default".
	if _, err := conn.Exec(
		`INSERT INTO app_settings (key, value, updated_at) VALUES (?, ?, datetime('now'))
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		"ano_lectivo_corte_default:2028", "{no es json",
	); err != nil {
		t.Fatalf("inserting a corrupt row: %v", err)
	}
	corte, err := db.GetCorteDefaultAno(conn, "2028")
	if err != nil {
		t.Fatalf("GetCorteDefaultAno (corrupt row): %v", err)
	}
	if corte != "" {
		t.Fatalf("a corrupt row must mean no default, got %q", corte)
	}
	lista, err := db.ListarCortesDefaultAno(conn)
	if err != nil {
		t.Fatalf("ListarCortesDefaultAno (corrupt row): %v", err)
	}
	if _, ok := lista["2028"]; ok {
		t.Fatal("a corrupt row must be skipped by ListarCortesDefaultAno")
	}
}
