package api_test

// Tests del comando del asistente de bienvenida (`seed_selected_data`).
//
// La forma del argumento es la EXACTA que manda el frontend
// (`frontend/src/svelte/WelcomePage.svelte`):

//	bridge.invoke('seed_selected_data', {
//	  selections: {
//	    anos:        ['2026'],
//	    colegios:    [{ nombre, tipo, dias: {lunes..domingo}, asignaturas: [] }],
//	    grados:      [{ nombre, cualitativo }],
//	    secciones:   ['A'],
//	    asignaturas: [{ nombre, cualitativo }],
//	  }
//	})

import (
	"path/filepath"
	"testing"

	"schooltracker/internal/api"
	"schooltracker/internal/db"
)

func TestSeedSelectedDataDesdeElFrontend(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "wizard.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()
	db.SetDefaultConn(conn)

	svc := api.New()

	// El payload tal cual lo arma el frontend.
	args := map[string]any{
		"selections": map[string]any{
			"anos": []any{"2026", "2027"},
			"colegios": []any{
				map[string]any{
					"nombre": "Colegio Central",
					"tipo":   "Primaria",
					"dias": map[string]any{
						"lunes": true, "martes": true, "miercoles": true,
						"jueves": true, "viernes": true,
						"sabado": false, "domingo": false,
					},
					"asignaturas": []any{"Matematicas"},
				},
			},
			"grados": []any{
				map[string]any{"nombre": "1er grado", "cualitativo": true},
				map[string]any{"nombre": "2do grado", "cualitativo": true},
			},
			"secciones":   []any{"A", "B"},
			"asignaturas": []any{map[string]any{"nombre": "Matematicas", "cualitativo": false}},
		},
	}

	if _, err := svc.Call(api.Request{Command: "seed_selected_data", Args: args}); err != nil {
		t.Fatalf("seed_selected_data: %v", err)
	}

	conteos := map[string]int64{}
	for tabla, want := range map[string]int64{
		"ano_lectivo":      2,
		"colegio":          1,
		"grado":            2,
		"seccion":          2,
		"asignatura":       1,
		"corte_evaluativo": 4,
		"estudiante":       0,
	} {
		var n int64
		if err := conn.QueryRow("SELECT COUNT(*) FROM " + tabla).Scan(&n); err != nil {
			t.Fatalf("contando %q: %v", tabla, err)
		}
		conteos[tabla] = n
		if n != want {
			t.Errorf("%q: se esperaban %d filas, hay %d", tabla, want, n)
		}
	}

	// El colegio con su tipo y sus días de clase.
	var tipo string
	if err := conn.QueryRow("SELECT tipo FROM colegio WHERE nombre = 'Colegio Central'").Scan(&tipo); err != nil {
		t.Fatalf("leyendo el colegio: %v", err)
	}
	if tipo != "Primaria" {
		t.Errorf("colegio.tipo = %q, se esperaba %q", tipo, "Primaria")
	}
	var dias int64
	if err := conn.QueryRow(
		"SELECT lunes + martes + miercoles + jueves + viernes + sabado + domingo " +
			"FROM colegio_dias_asistencia",
	).Scan(&dias); err != nil {
		t.Fatalf("leyendo los días: %v", err)
	}
	if dias != 5 {
		t.Errorf("días de clase = %d, se esperaban 5", dias)
	}

	// El comando `get_seed_options` devuelve las opciones del asistente.
	out, err := svc.Call(api.Request{Command: "get_seed_options", Args: nil})
	if err != nil {
		t.Fatalf("get_seed_options: %v", err)
	}
	opts, ok := out.(db.SeedOptions)
	if !ok {
		t.Fatalf("get_seed_options devolvió %T", out)
	}
	if len(opts.Anos) != 3 || len(opts.Grados) != 11 ||
		len(opts.Secciones) != 4 || len(opts.Asignaturas) != 12 {
		t.Errorf("get_seed_options devolvió opciones inesperadas: %+v", opts)
	}
}
