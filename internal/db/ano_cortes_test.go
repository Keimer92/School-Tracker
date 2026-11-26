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

func TestAnoCortesRoundTrip(t *testing.T) {
	conn := anoCortesSetup(t)

	// No row means "every term".
	cortes, err := db.GetCortesAno(conn, "2026")
	if err != nil {
		t.Fatalf("GetCortesAno (no row): %v", err)
	}
	if len(cortes) != 0 {
		t.Fatalf("expected an empty list, got %v", cortes)
	}

	// Spaces, duplicates and unknown names are normalized/dropped; the
	// caller's order is preserved.
	if err := db.SetCortesAno(conn, "2026", []string{" 2do corte evaluativo ", "4to corte evaluativo", "2do corte evaluativo", "desconocido"}); err != nil {
		t.Fatalf("SetCortesAno: %v", err)
	}
	cortes, err = db.GetCortesAno(conn, "2026")
	if err != nil {
		t.Fatalf("GetCortesAno: %v", err)
	}
	if len(cortes) != 2 || cortes[0] != "2do corte evaluativo" || cortes[1] != "4to corte evaluativo" {
		t.Fatalf("cortes = %v, expected the catalog-ordered subset", cortes)
	}

	// Another year is independent.
	otro, err := db.GetCortesAno(conn, "2027")
	if err != nil {
		t.Fatalf("GetCortesAno (otro año): %v", err)
	}
	if len(otro) != 0 {
		t.Fatalf("another year must keep all terms, got %v", otro)
	}

	lista, err := db.ListarCortesAno(conn)
	if err != nil {
		t.Fatalf("ListarCortesAno: %v", err)
	}
	if len(lista) != 1 || len(lista["2026"]) != 2 {
		t.Fatalf("ListarCortesAno = %v", lista)
	}
}

func TestAnoCortesValidation(t *testing.T) {
	conn := anoCortesSetup(t)

	if err := db.SetCortesAno(conn, "  ", []string{"1er corte evaluativo"}); err == nil {
		t.Fatal("expected an error for an empty school year")
	}
	if err := db.SetCortesAno(conn, "2026", nil); err == nil {
		t.Fatal("expected an error for an empty term list")
	}
	if err := db.SetCortesAno(conn, "2026", []string{"desconocido"}); err == nil {
		t.Fatal("expected an error when no name exists in the catalog")
	}

	// A corrupt row must be treated like "every term".
	if _, err := conn.Exec(
		`INSERT INTO app_settings (key, value, updated_at) VALUES (?, ?, datetime('now'))
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		"ano_lectivo_cortes:2028", "{no es json",
	); err != nil {
		t.Fatalf("inserting a corrupt row: %v", err)
	}
	cortes, err := db.GetCortesAno(conn, "2028")
	if err != nil {
		t.Fatalf("GetCortesAno (corrupt row): %v", err)
	}
	if len(cortes) != 0 {
		t.Fatalf("a corrupt row must mean all terms, got %v", cortes)
	}
	lista, err := db.ListarCortesAno(conn)
	if err != nil {
		t.Fatalf("ListarCortesAno (corrupt row): %v", err)
	}
	if _, ok := lista["2028"]; ok {
		t.Fatal("a corrupt row must be skipped by ListarCortesAno")
	}
}
