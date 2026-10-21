package db_test

// Helpers compartidos por los tests.
//
// Los estudiantes de demostración ya NO los siembra `db.Seed` (el original en
// Rust tampoco siembra estudiantes: los carga el usuario). Los tests que los
// necesitan los insertan explícitamente con este helper.

import (
	"database/sql"
	"testing"

	"schooltracker/internal/db"
)

// insertarEstudiantesDemo inserta los tres estudiantes de demostración que
// usaban algunos tests ("Estudiante Demo Uno/Dos/Tres", 1er grado, sección A).
func insertarEstudiantesDemo(t *testing.T, conn *sql.DB) {
	t.Helper()

	anoID := consultarID(t, conn, "SELECT id FROM ano_lectivo WHERE nombre = '2026'")
	gradoID := consultarID(t, conn, "SELECT id FROM grado WHERE nombre = '1er grado'")
	seccionID := consultarID(t, conn, "SELECT id FROM seccion WHERE nombre = 'A'")
	colegioID := consultarID(t, conn, "SELECT id FROM colegio WHERE nombre = ?", db.DefaultColegio)

	demos := []struct {
		codigo, nombre, sexo string
	}{
		{"DEMO-001", "Estudiante Demo Uno", "M"},
		{"DEMO-002", "Estudiante Demo Dos", "F"},
		{"DEMO-003", "Estudiante Demo Tres", "M"},
	}
	for _, d := range demos {
		if _, err := conn.Exec(
			"INSERT INTO estudiante "+
				"(nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id, updated_at) "+
				"VALUES (?, ?, ?, ?, ?, ?, ?, datetime('now'))",
			d.nombre, d.codigo, d.sexo, anoID, gradoID, seccionID, colegioID,
		); err != nil {
			t.Fatalf("insertando el estudiante %q: %v", d.nombre, err)
		}
	}
}

// consultarID busca el id de una fila por su nombre.
func consultarID(t *testing.T, conn *sql.DB, query string, args ...any) int64 {
	t.Helper()
	var id int64
	if err := conn.QueryRow(query, args...).Scan(&id); err != nil {
		t.Fatalf("consulta %q: %v", query, err)
	}
	return id
}
