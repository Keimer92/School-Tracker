package d1_test

// Tests de las tablas sincronizables y sus PK canónicas.
//
// La lista de tablas y la de `pk_cols` son el contrato con el worker: si
// difieren, el push manda filas que el worker ignora y el pull no trae nada.

import (
	"testing"

	"schooltracker/internal/d1"
)

func TestListaDeTablas(t *testing.T) {
	if len(d1.Tablas) != 22 {
		t.Fatalf("hay %d tablas sincronizables (esperadas 22)", len(d1.Tablas))
	}
	vistos := map[string]bool{}
	for _, tabla := range d1.Tablas {
		if vistos[tabla] {
			t.Fatalf("la tabla %q está repetida", tabla)
		}
		vistos[tabla] = true
	}
	esperadas := []string{
		"ano_lectivo", "corte_evaluativo", "colegio", "asignatura", "grado", "seccion",
		"grado_asignatura", "colegio_asignatura", "colegio_grado", "indicador", "criterio",
		"indicador_colegio_seccion_activo", "estudiante", "configuracion_calificacion",
		"multiplicador_calificacion", "colegio_dias_asistencia", "asistencia", "nota",
		"dia_sin_clases", "instrumento_plantilla", "estudiante_retirado", "app_settings",
	}
	for _, tabla := range esperadas {
		if !vistos[tabla] {
			t.Errorf("falta la tabla %q", tabla)
		}
	}
}

func TestPKCanonicas(t *testing.T) {
	esperadas := map[string][]string{
		"grado_asignatura":                 {"grado_id", "asignatura_id"},
		"colegio_asignatura":               {"colegio_id", "asignatura_id"},
		"colegio_grado":                    {"colegio_id", "grado_id"},
		"colegio_dias_asistencia":          {"colegio_id"},
		"dia_sin_clases":                   {"id"},
		"instrumento_plantilla":            {"nombre"},
		"nota":                             {"estudiante_id", "criterio_id", "corte_evaluativo_id", "asignatura_id"},
		"estudiante_retirado":              {"estudiante_id"},
		"indicador_colegio_seccion_activo": {"colegio_id", "seccion_id", "indicador_id"},
		"asistencia":                       {"estudiante_codigo", "fecha"},
		"app_settings":                     {"key"},
		"estudiante":                       {"codigo"},
		"colegio":                          {"id"},
		"nota_inexistente":                 {"id"},
	}
	for tabla, cols := range esperadas {
		got := d1.PKCols(tabla)
		if len(got) != len(cols) {
			t.Fatalf("%s: PK %v (esperada %v)", tabla, got, cols)
		}
		for i := range cols {
			if got[i] != cols[i] {
				t.Fatalf("%s: PK %v (esperada %v)", tabla, got, cols)
			}
		}
	}
}

func TestColumnasPorTablaCubrenTodasLasTablas(t *testing.T) {
	for _, tabla := range d1.Tablas {
		cols, ok := d1.ColumnasPorTabla[tabla]
		if !ok {
			t.Errorf("la tabla %q no tiene columnas declaradas", tabla)
			continue
		}

		if len(cols) == 0 {
			t.Errorf("la tabla %q no tiene columnas", tabla)
		}
		// Toda columna de la PK canónica tiene que existir en la tabla, salvo
		// las calculadas por el worker (`estudiante_codigo`).
		for _, c := range d1.PKCols(tabla) {
			encontrada := false
			for _, col := range cols {
				if col == c {
					encontrada = true
					break
				}
			}
			for _, col := range d1.ColumnasCalculadas[tabla] {
				if col == c {
					encontrada = true
					break
				}
			}
			if !encontrada {
				t.Errorf("en %s la PK canónica %q no está entre las columnas del worker", tabla, c)
			}
		}
	}
}

func TestIndicadorSyncIncludesCurriculumUnit(t *testing.T) {
	for _, col := range d1.ColumnasPorTabla["indicador"] {
		if col == "unidad_numero" {
			return
		}
	}
	t.Fatal("indicador sync columns must include unidad_numero to preserve curriculum assignments")
}

func TestClavesDeNegocio(t *testing.T) {
	esperadas := map[string]string{
		"ano_lectivo":           "nombre",
		"corte_evaluativo":      "nombre",
		"colegio":               "nombre",
		"asignatura":            "nombre",
		"grado":                 "nombre",
		"seccion":               "nombre",
		"estudiante":            "codigo",
		"instrumento_plantilla": "nombre",
	}
	if len(d1.BusinessKeyTables) != len(esperadas) {
		t.Fatalf("hay %d claves de negocio (esperadas %d)", len(d1.BusinessKeyTables), len(esperadas))
	}
	for tabla, clave := range esperadas {
		if d1.BusinessKeyTables[tabla] != clave {
			t.Fatalf("%s: clave de negocio %q (esperada %q)", tabla, d1.BusinessKeyTables[tabla], clave)
		}
	}
}

func TestBackoffDeReintentos(t *testing.T) {
	esperado := []int64{5, 15, 30, 60, 120, 240}
	if len(d1.PushBackoffMin) != len(esperado) {
		t.Fatalf("el backoff tiene %d pasos", len(d1.PushBackoffMin))
	}
	for i, v := range esperado {
		if d1.PushBackoffMin[i] != v {
			t.Fatalf("el backoff[%d] = %d (esperado %d)", i, d1.PushBackoffMin[i], v)
		}
	}
}
