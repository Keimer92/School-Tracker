package api_test

// Tests de los comandos de REPORTES.
//
// Verifican la FORMA exacta de la respuesta (los nombres de campo que el
// frontend ya consume, tal como los produce el original en Rust) y el
// comportamiento de solo lectura.

import (
	"encoding/json"
	"testing"
)

// TestEstadoBaseLocalForma verifica la forma exacta de la respuesta de
// `estado_base_local`: {tieneEstudiantes, estudiantes, tieneEscuela}.
//
// El Rust declara `EstadoBaseLocal` SIN `rename_all`, así que los nombres de
// campo son tal cual (el frontend no cambia).
func TestEstadoBaseLocalForma(t *testing.T) {
	svc, conn := svcConBD(t)

	// El seed NO crea estudiantes (como el original en Rust): se inserta uno a
	// propósito para comprobar el conteo.
	insertarEstudiante(t, conn, "Ana", "A-1", "1er grado", "A")

	raw, err := json.Marshal(call(t, svc, "estado_base_local", nil))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, campo := range []string{"tieneEstudiantes", "estudiantes", "tieneEscuela"} {
		if _, ok := got[campo]; !ok {
			t.Errorf("falta el campo %q en la respuesta de estado_base_local: %s", campo, raw)
		}
	}
	if len(got) != 3 {
		t.Errorf("estado_base_local devolvió %d campos, se esperaban 3: %s", len(got), raw)
	}

	// El seed NO crea estudiantes (como el original en Rust): el conteo sale
	// del estudiante insertado arriba.
	if got["estudiantes"].(float64) != 1 {
		t.Errorf("estudiantes = %v, se esperaba 1", got["estudiantes"])
	}
	if got["tieneEstudiantes"] != true {
		t.Errorf("tieneEstudiantes = %v, se esperaba true", got["tieneEstudiantes"])
	}
	// Sin `school_key` en `d1_config` NO hay escuela configurada.
	if got["tieneEscuela"] != false {
		t.Errorf("tieneEscuela = %v, se esperaba false", got["tieneEscuela"])
	}

	// Con `school_key` configurado, `tieneEscuela` pasa a true.
	if _, err := conn.Exec(
		"INSERT INTO d1_config (id, school_key) VALUES (1, 'sk-de-prueba') " +
			"ON CONFLICT(id) DO UPDATE SET school_key = excluded.school_key",
	); err != nil {
		t.Fatalf("configurando d1_config: %v", err)
	}

	raw2, err := json.Marshal(call(t, svc, "estado_base_local", nil))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got2 map[string]any
	if err := json.Unmarshal(raw2, &got2); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got2["tieneEscuela"] != true {
		t.Errorf("con school_key, tieneEscuela = %v, se esperaba true: %s", got2["tieneEscuela"], raw2)
	}
}

// TestEstadoBaseLocalSinEstudiantes verifica que una base vacía reporte
// `tieneEstudiantes = false` y 0 estudiantes.
func TestEstadoBaseLocalSinEstudiantes(t *testing.T) {
	svc, conn := svcConBD(t)

	if _, err := conn.Exec("DELETE FROM estudiante"); err != nil {
		t.Fatalf("borrando estudiantes: %v", err)
	}

	raw, err := json.Marshal(call(t, svc, "estado_base_local", nil))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got["estudiantes"].(float64) != 0 {
		t.Errorf("estudiantes = %v, se esperaba 0", got["estudiantes"])
	}
	if got["tieneEstudiantes"] != false {
		t.Errorf("tieneEstudiantes = %v, se esperaba false", got["tieneEstudiantes"])
	}
}

// TestGetGradosConfigByColegio verifica la forma de la respuesta de
// `get_grados_config_by_colegio`: [{id, nombre, activo, cualitativo}] y el
// orden por número de grado.
func TestGetGradosConfigByColegio(t *testing.T) {
	svc, conn := svcConBD(t)

	var colegioID int64
	if err := conn.QueryRow(
		"SELECT id FROM colegio ORDER BY id LIMIT 1",
	).Scan(&colegioID); err != nil {
		t.Fatalf("leyendo el colegio: %v", err)
	}

	raw, err := json.Marshal(call(t, svc, "get_grados_config_by_colegio", map[string]any{
		"colegioId": colegioID,
	}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got []map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got) == 0 {
		t.Fatalf("get_grados_config_by_colegio no devolvió grados: %s", raw)
	}
	for _, g := range got {
		for _, campo := range []string{"id", "nombre", "activo", "cualitativo"} {
			if _, ok := g[campo]; !ok {
				t.Errorf("falta el campo %q en la respuesta de get_grados_config_by_colegio: %s", campo, raw)
			}
		}
		if len(g) != 4 {
			t.Errorf("get_grados_config_by_colegio devolvió %d campos, se esperaban 4: %s", len(g), raw)
		}
		if _, ok := g["activo"].(bool); !ok {
			t.Errorf("\"activo\" debe ser booleano: %s", raw)
		}
		if _, ok := g["cualitativo"].(bool); !ok {
			t.Errorf("\"cualitativo\" debe ser booleano: %s", raw)
		}
	}

	// La semilla crea un colegio tipo Primaria con los grados 1..6.
	if len(got) != 6 {
		t.Errorf("se esperaban 6 grados para el colegio de la semilla, hay %d", len(got))
	}
	// Orden: por el número del grado (los 2 primeros caracteres del nombre).
	if got[0]["nombre"] != "1er grado" {
		t.Errorf("el primer grado es %v, se esperaba \"1er grado\"", got[0]["nombre"])
	}
	if got[1]["nombre"] != "2do grado" {
		t.Errorf("el segundo grado es %v, se esperaba \"2do grado\"", got[1]["nombre"])
	}
	// 1er y 2do grado son cualitativos; el resto no.
	if got[0]["cualitativo"] != true || got[1]["cualitativo"] != true {
		t.Errorf("1er y 2do grado deberían ser cualitativos: %s", raw)
	}
	if got[2]["cualitativo"] != false {
		t.Errorf("3er grado no debería ser cualitativo: %s", raw)
	}
	// Todos vienen activos por defecto.
	for _, g := range got {
		if g["activo"] != true {
			t.Errorf("el grado %v debería venir activo: %s", g["nombre"], raw)
		}
	}
}

// TestGetGradosConfigByColegioRespetaActivoYCuálitativo verifica que los
// flags `activo` y `cualitativo` de `colegio_grado` viajen en la respuesta.
func TestGetGradosConfigByColegioRespetaActivoYCuálitativo(t *testing.T) {
	svc, conn := svcConBD(t)

	var colegioID, gradoID int64
	if err := conn.QueryRow("SELECT id FROM colegio ORDER BY id LIMIT 1").Scan(&colegioID); err != nil {
		t.Fatalf("leyendo el colegio: %v", err)
	}
	if err := conn.QueryRow("SELECT id FROM grado WHERE nombre = '3er grado'").Scan(&gradoID); err != nil {
		t.Fatalf("leyendo el grado: %v", err)
	}
	if _, err := conn.Exec(
		"UPDATE colegio_grado SET activo = 0, cualitativo = 1 WHERE colegio_id = ? AND grado_id = ?",
		colegioID, gradoID,
	); err != nil {
		t.Fatalf("actualizando colegio_grado: %v", err)
	}

	raw, err := json.Marshal(call(t, svc, "get_grados_config_by_colegio", map[string]any{
		"colegioId": colegioID,
	}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got []map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, g := range got {
		if g["nombre"] != "3er grado" {
			continue
		}
		if g["activo"] != false {
			t.Errorf("3er grado: activo = %v, se esperaba false", g["activo"])
		}
		if g["cualitativo"] != true {
			t.Errorf("3er grado: cualitativo = %v, se esperaba true", g["cualitativo"])
		}
		return
	}
	t.Errorf("no se encontró el 3er grado en la respuesta: %s", raw)
}

// TestGetGradosConfigByColegioInexistente verifica que un colegio sin grados
// devuelva una lista vacía (y no un error).
func TestGetGradosConfigByColegioInexistente(t *testing.T) {
	svc, _ := svcConBD(t)

	raw, err := json.Marshal(call(t, svc, "get_grados_config_by_colegio", map[string]any{
		"colegioId": 999999,
	}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got []map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("se esperaba una lista vacía, hay %d grados: %s", len(got), raw)
	}
}
