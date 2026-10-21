package api_test

// Helpers compartidos por los tests de la API.
//
// El seed ya NO crea estudiantes (el original en Rust tampoco: los carga el
// usuario), así que los tests que los necesitan los insertan explícitamente.

import (
	"database/sql"
	"testing"
)

// insertarEstudiante mete un estudiante en el primer año/colegio/grado/sección
// que encuentre.
func insertarEstudiante(t *testing.T, conn *sql.DB, nombre, codigo, grado, seccion string) {
	t.Helper()

	anoID := idDe(t, conn, "SELECT id FROM ano_lectivo ORDER BY id LIMIT 1")
	gradoID := idDe(t, conn, "SELECT id FROM grado WHERE nombre = ?", grado)
	seccionID := idDe(t, conn, "SELECT id FROM seccion WHERE nombre = ?", seccion)
	colegioID := idDe(t, conn, "SELECT id FROM colegio ORDER BY id LIMIT 1")

	if _, err := conn.Exec(
		"INSERT INTO estudiante "+
			"(nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id, updated_at) "+
			"VALUES (?, ?, 'M', ?, ?, ?, ?, datetime('now'))",
		nombre, codigo, anoID, gradoID, seccionID, colegioID,
	); err != nil {
		t.Fatalf("insertando el estudiante %q: %v", nombre, err)
	}
}

// idDe busca el id de una fila por su nombre.
func idDe(t *testing.T, conn *sql.DB, query string, args ...any) int64 {
	t.Helper()
	var id int64
	if err := conn.QueryRow(query, args...).Scan(&id); err != nil {
		t.Fatalf("consulta %q: %v", query, err)
	}
	return id
}
