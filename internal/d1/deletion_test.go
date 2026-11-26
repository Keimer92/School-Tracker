package d1_test

import (
	"fmt"
	"path/filepath"
	"testing"

	d1 "github.com/Keimer92/Compass-Go/kit-d1/go/syncengine"
	"schooltracker/internal/db"
	"schooltracker/internal/syncschema"
)

// TestElBorradoDeEstudianteViajaPorCodigo: el tombstone de un estudiante lleva
// su CODIGO (clave de negocio), no su id local.
//
// Motivo: los ids locales divergen entre dispositivos (cada base tiene los
// suyos), asi que un tombstone por id no borraba la fila remota (que tenia el
// id del otro equipo) y el alumno reaparecia en los demas dispositivos.
func TestElBorradoDeEstudianteViajaPorCodigo(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "school.db"))
	if err != nil {
		t.Fatalf("abriendo la base: %v", err)
	}
	defer conn.Close()

	for _, q := range []string{
		"INSERT INTO ano_lectivo (nombre) VALUES ('2026')",
		"INSERT INTO grado (nombre) VALUES ('1er grado')",
		"INSERT INTO seccion (nombre) VALUES ('A')",
		"INSERT INTO colegio (nombre) VALUES ('Colegio')",
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := conn.Exec(
		"INSERT INTO estudiante (nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id, updated_at) " +
			"VALUES ('Alumno', 'COD-1', 'M', 1, 1, 1, 1, datetime('now'))",
	); err != nil {
		t.Fatalf("insertando estudiante: %v", err)
	}

	// Se borra el colegio: el estudiante se va en cascada y se tombstonea.
	if err := db.DeleteCategoryForce(conn, "colegio", 1); err != nil {
		t.Fatalf("borrando el colegio: %v", err)
	}

	// El pendiente esta en SU tabla (por codigo), no en la generica (por id).
	var n int
	if err := conn.QueryRow("SELECT COUNT(*) FROM sync_pending_deletions_estudiante WHERE codigo = 'COD-1'").Scan(&n); err != nil {
		t.Fatalf("contando el pendiente por codigo: %v", err)
	}
	if n != 1 {
		t.Fatalf("pendientes por codigo: %d (esperado 1)", n)
	}
	if err := conn.QueryRow("SELECT COUNT(*) FROM sync_pending_deletions WHERE tabla = 'estudiante'").Scan(&n); err != nil {
		t.Fatalf("contando el pendiente generico: %v", err)
	}
	if n != 0 {
		t.Fatalf("el pendiente generico (por id) deberia estar vacio: %d", n)
	}

	// Y lo que se manda al worker lleva el codigo en el pk.
	dels, err := d1.CollectPendingDeletions(syncschema.Must(), conn)
	if err != nil {
		t.Fatalf("CollectPendingDeletions: %v", err)
	}
	var pk []any
	for _, d := range dels {
		if d.Tabla == "estudiante" {
			pk = d.PK
		}
	}
	if pk == nil {
		t.Fatal("no se recolecto el borrado del estudiante")
	}
	if len(pk) != 1 || toString(pk[0]) != "COD-1" {
		t.Fatalf("el pk del estudiante deberia ser [COD-1], es %v", pk)
	}
}

// toString convierte un valor de JSON a string (los numeros vienen como
// float64 desde el scan de SQLite).
func toString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", x)
	}
}
