package api_test

// Tests de los comandos de la ESCALA CUALITATIVA y de los MULTIPLICADORES.
//
// Verifican la FORMA exacta de la respuesta (los nombres de campo que el
// frontend ya consume) y el comportamiento de `update_grade_config` /
// `update_multiplicador`, tal como los define el proyecto original en Rust
// (`src-tauri/src/db.rs`).

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"

	"schooltracker/internal/api"
	"schooltracker/internal/db"
)

func svcConBD(t *testing.T) (*api.Service, *sql.DB) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "grade-config.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	db.SetDefaultConn(conn)
	return api.New(), conn
}

func call(t *testing.T, svc *api.Service, command string, args map[string]any) any {
	t.Helper()
	out, err := svc.Call(api.Request{Command: command, Args: args})
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return out
}

// TestGetGradeConfigsForma verifica la forma exacta de la respuesta de
// `get_grade_configs`: {id, nombre, color, minimo} por escala.
func TestGetGradeConfigsForma(t *testing.T) {
	svc, _ := svcConBD(t)

	raw, err := json.Marshal(call(t, svc, "get_grade_configs", nil))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got []map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got) != 4 {
		t.Fatalf("se esperaban 4 escalas, hay %d (%s)", len(got), raw)
	}
	for _, g := range got {
		for _, campo := range []string{"id", "nombre", "color", "minimo"} {
			if _, ok := g[campo]; !ok {
				t.Errorf("falta el campo %q en la respuesta de get_grade_configs: %s", campo, raw)
			}
		}
	}
	// AA debe ser el primero (orden de siembra del original).
	if got[0]["id"] != "AA" || got[0]["nombre"] != "Aprendizaje Avanzado" ||
		got[0]["color"] != "#22c55e" || got[0]["minimo"].(float64) != 90 {
		t.Errorf("get_grade_configs[0] = %v, se esperaba AA/Aprendizaje Avanzado/#22c55e/90", got[0])
	}
}

// TestGetMultiplicadoresForma verifica la forma exacta de la respuesta de
// `get_multiplicadores`: {id, multiplicador}.
func TestGetMultiplicadoresForma(t *testing.T) {
	svc, _ := svcConBD(t)

	raw, err := json.Marshal(call(t, svc, "get_multiplicadores", nil))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got []map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got) != 4 {
		t.Fatalf("se esperaban 4 multiplicadores, hay %d (%s)", len(got), raw)
	}
	for _, g := range got {
		if _, ok := g["id"]; !ok {
			t.Errorf("falta el campo \"id\" en get_multiplicadores: %s", raw)
		}
		if _, ok := g["multiplicador"]; !ok {
			t.Errorf("falta el campo \"multiplicador\" en get_multiplicadores: %s", raw)
		}
	}
	want := map[string]float64{"AA": 1.0, "AS": 0.85, "AF": 0.65, "AI": 0.40}
	for _, g := range got {
		id, _ := g["id"].(string)
		v, _ := g["multiplicador"].(float64)
		if w, ok := want[id]; !ok || v != w {
			t.Errorf("multiplicador %q = %v, se esperaba %v", id, v, w)
		}
	}
}

// TestUpdateGradeConfigRenumbraLaClave verifica que `update_grade_config`
// renombre la clave (parámetro `oldId`) como hace el original, y que el resto
// de la fila se actualice.
func TestUpdateGradeConfigRenumbraLaClave(t *testing.T) {
	svc, conn := svcConBD(t)

	call(t, svc, "update_grade_config", map[string]any{
		"id":     "AA",
		"nombre": "Aprendizaje Avanzado Plus",
		"color":  "#00ff00",
		"minimo": 95,
		"oldId":  "AA",
		"old_id": "AA",
	})

	var nombre, color string
	var minimo int
	if err := conn.QueryRow(
		"SELECT nombre, color, minimo FROM configuracion_calificacion WHERE id = 'AA'",
	).Scan(&nombre, &color, &minimo); err != nil {
		t.Fatalf("consulta: %v", err)
	}
	if nombre != "Aprendizaje Avanzado Plus" || color != "#00ff00" || minimo != 95 {
		t.Errorf("update_grade_config no actualizó la fila: %q %q %d", nombre, color, minimo)
	}

	// El original NO migra los multiplicadores al renombrar la escala.
	var n int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM multiplicador_calificacion WHERE id = 'AA'",
	).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 1 {
		t.Errorf("el multiplicador 'AA' debería seguir existiendo (el original no lo migra)")
	}
}

// TestUpdateMultiplicadorUPSERT verifica el UPSERT del original: inserta si
// no existe y actualiza si existe.
func TestUpdateMultiplicadorUPSERT(t *testing.T) {
	svc, conn := svcConBD(t)

	call(t, svc, "update_multiplicador", map[string]any{"id": "AS", "multiplicador": 0.5})
	var v float64
	if err := conn.QueryRow(
		"SELECT multiplicador FROM multiplicador_calificacion WHERE id = 'AS'",
	).Scan(&v); err != nil {
		t.Fatalf("consulta: %v", err)
	}
	if v != 0.5 {
		t.Errorf("multiplicador AS = %v, se esperaba 0.5", v)
	}

	// Id nuevo: el original hace UPSERT (inserta).
	call(t, svc, "update_multiplicador", map[string]any{"id": "XX", "multiplicador": 1.25})
	if err := conn.QueryRow(
		"SELECT multiplicador FROM multiplicador_calificacion WHERE id = 'XX'",
	).Scan(&v); err != nil {
		t.Fatalf("consulta XX: %v", err)
	}
	if v != 1.25 {
		t.Errorf("multiplicador XX = %v, se esperaba 1.25", v)
	}
}
