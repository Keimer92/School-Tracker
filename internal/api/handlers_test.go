package api_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"schooltracker/internal/api"
	"schooltracker/internal/db"
)

// TestSmoke abre una base temporal, aplica el esquema, corre la semilla y
// llama a los primeros comandos del despachador, comprobando que devuelven
// datos.
func TestSmoke(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "school.db")

	conn, err := db.Open(path)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}

	// Los handlers usan db.Default(): se les pasa la base temporal.
	db.SetDefaultConn(conn)

	svc := api.New()

	calls := []struct {
		command string
		args    map[string]any
	}{
		{"is_app_initialized", nil},
		{"get_anos", nil}, {"get_periodos_ano_lectivo", nil}, {"get_cortes_ano_lectivo", nil},
		{"get_colegios", nil},
		{"get_grados", nil},
		{"get_grados_by_colegio", map[string]any{"colegioId": 1, "anoLectivoId": 1}},
		{"get_secciones", nil},
		{"get_secciones_by_grado_colegio", map[string]any{"gradoId": 1, "colegioId": 1, "anoLectivoId": 1}},
		{"get_all_subjects", nil},
		{"get_subjects_by_colegio", map[string]any{"colegioId": 1}},
		{"get_subjects_by_grade", map[string]any{"gradoId": 1}},
		{"get_cortes", nil},
		{"get_grade_configs", nil},
		{"get_multiplicadores", nil},
		{"get_recommended_colegio", nil},
		{"get_students", nil},
		{"get_estudiantes_by_filters", map[string]any{"gradoId": 1, "seccionId": 1, "anoLectivoId": 1}},
		{"get_app_settings", nil},
		{"get_db_path", nil},
	}

	for _, c := range calls {
		out, err := svc.Call(api.Request{Command: c.command, Args: c.args})
		if err != nil {
			t.Errorf("%s: %v", c.command, err)
			continue
		}
		raw, err := json.Marshal(out)
		if err != nil {
			t.Errorf("%s: marshal: %v", c.command, err)
			continue
		}
		fmt.Printf("%-32s -> %s\n", c.command, string(raw))
	}

	// Escrituras: settings + flag de inicialización.
	if _, err := svc.Call(api.Request{
		Command: "set_app_settings",
		Args:    map[string]any{"settingsJson": `{"tema":"oscuro"}`},
	}); err != nil {
		t.Fatalf("set_app_settings: %v", err)
	}
	out, err := svc.Call(api.Request{Command: "get_app_settings"})
	if err != nil {
		t.Fatalf("get_app_settings: %v", err)
	}
	fmt.Printf("%-32s -> %v\n", "get_app_settings (tras set)", out)

	// Per-year grading periods: the write command must be registered.
	var anoNombre string
	_ = conn.QueryRow("SELECT nombre FROM ano_lectivo ORDER BY nombre LIMIT 1").Scan(&anoNombre)
	if anoNombre != "" {
		if _, err := svc.Call(api.Request{
			Command: "set_cortes_ano_lectivo",
			Args:    map[string]any{"nombre": anoNombre, "cortes": []string{"1er corte evaluativo"}},
		}); err != nil {
			t.Fatalf("set_cortes_ano_lectivo: %v", err)
		}
	}

	if _, err := svc.Call(api.Request{Command: "set_app_initialized"}); err != nil {
		t.Fatalf("set_app_initialized: %v", err)
	}
	out, _ = svc.Call(api.Request{Command: "is_app_initialized"})
	fmt.Printf("%-32s -> %v\n", "is_app_initialized (tras set)", out)

	if _, err := svc.Call(api.Request{Command: "clear_app_initialized"}); err != nil {
		t.Fatalf("clear_app_initialized: %v", err)
	}
	out, _ = svc.Call(api.Request{Command: "is_app_initialized"})
	fmt.Printf("%-32s -> %v\n", "is_app_initialized (tras clear)", out)

	// La semilla es idempotente: correrla dos veces no duplica nada.
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed (2ª vez): %v", err)
	}
	out, _ = svc.Call(api.Request{Command: "get_anos"})
	raw, _ := json.Marshal(out)
	fmt.Printf("%-32s -> %s\n", "get_anos (tras 2ª semilla)", string(raw))

	// Reabrir la base (migraciones sobre una base existente) no debe fallar.
	conn2, err := db.Open(path)
	if err != nil {
		t.Fatalf("db.Open (reapertura): %v", err)
	}
	defer conn2.Close()
	var n int
	if err := conn2.QueryRow("SELECT COUNT(*) FROM ano_lectivo").Scan(&n); err != nil {
		t.Fatalf("contando años lectivos: %v", err)
	}
	fmt.Printf("%-32s -> %d filas\n", "reapertura + migraciones", n)

	_ = os.Stdout.Sync()
}
