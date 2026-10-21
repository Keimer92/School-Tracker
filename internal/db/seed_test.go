package db_test

// Tests de la SEMÁNTICA del seed.
//
// El seed tiene que comportarse EXACTAMENTE como el del proyecto original en
// Rust (`seed_default_data` en `src-tauri/src/db.rs`):
//
//   - Si la base ya tiene datos (hay años lectivos) → NO se siembra NADA.
//   - Si la nube D1 está configurada → NO se siembra NADA.
//   - Si la base está vacía → se siembran SOLO los cortes evaluativos.
//
// Los catálogos de usuario (año lectivo, colegio, asignatura, grado, sección)
// y los estudiantes los crea el asistente "Configurar manualmente"
// (`seed_selected_data`).

import (
	"database/sql"
	"path/filepath"
	"testing"

	"schooltracker/internal/db"
)

// abrirBD crea una base temporal con el esquema y las migraciones aplicadas
// (lo mismo que `db.Open`).
func abrirBD(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "seed.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// contarTablas devuelve el número de filas de TODAS las tablas de la base.
func contarTablas(t *testing.T, conn *sql.DB) map[string]int64 {
	t.Helper()
	rows, err := conn.Query(
		"SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'",
	)
	if err != nil {
		t.Fatalf("listando las tablas: %v", err)
	}
	defer rows.Close()
	var nombres []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatalf("leyendo las tablas: %v", err)
		}
		nombres = append(nombres, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("leyendo las tablas: %v", err)
	}

	out := map[string]int64{}
	for _, n := range nombres {
		var c int64
		if err := conn.QueryRow("SELECT COUNT(*) FROM \"" + n + "\"").Scan(&c); err != nil {
			t.Fatalf("contando %q: %v", n, err)
		}
		out[n] = c
	}
	return out
}

// assertMismosConteos falla si alguna tabla cambió de número de filas.
func assertMismosConteos(t *testing.T, antes, despues map[string]int64) {
	t.Helper()
	for tabla, c := range antes {
		got, ok := despues[tabla]
		if !ok {
			t.Errorf("la tabla %q desapareció", tabla)
			continue
		}
		if got != c {
			t.Errorf("la tabla %q cambió de %d a %d filas", tabla, c, got)
		}
	}
	for tabla := range despues {
		if _, ok := antes[tabla]; !ok {
			t.Errorf("apareció la tabla %q", tabla)
		}
	}
}

// llenarBase mete datos de usuario en la base: un año lectivo, un colegio,
// un grado, una sección, una asignatura, dos estudiantes y sus notas.
func llenarBase(t *testing.T, conn *sql.DB) {
	t.Helper()

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(query, args...); err != nil {
			t.Fatalf("insertando datos de prueba: %v", err)
		}
	}

	exec("INSERT INTO ano_lectivo (id, nombre, activo, cualitativo) VALUES (1, '2026', 1, 0)")
	exec("INSERT INTO colegio (id, nombre, activo, cualitativo, orden, tipo) VALUES (1, 'Colegio Real', 1, 0, 1, 'Primaria')")
	exec("INSERT INTO grado (id, nombre, cualitativo) VALUES (1, '1er grado', 1)")
	exec("INSERT INTO seccion (id, nombre, cualitativo) VALUES (1, 'A', 0)")
	exec("INSERT INTO asignatura (id, nombre, cualitativo) VALUES (1, 'Matematicas', 0)")
	exec("INSERT INTO corte_evaluativo (id, nombre) VALUES (1, '1er corte evaluativo')")
	exec("INSERT INTO indicador (id, grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden, descripcion) " +
		"VALUES (1, 1, 1, 1, 1, 1, 'Indicador de prueba')")
	exec("INSERT INTO criterio (id, indicador_id, orden, descripcion, puntaje_maximo) VALUES (1, 1, 1, 'Criterio', 10)")
	exec("INSERT INTO estudiante (id, nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id) " +
		"VALUES (1, 'Ana', 'A-1', 'F', 1, 1, 1, 1), (2, 'Beto', 'B-1', 'M', 1, 1, 1, 1)")
	exec("INSERT INTO nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id, valor) " +
		"VALUES (1, 1, 1, 1, 8.5), (2, 1, 1, 1, 9.0)")
	exec("INSERT INTO asistencia (estudiante_id, fecha, estado) " +
		"VALUES (1, '2026-03-02', 'P'), (2, '2026-03-02', 'A')")
}

// TestSeedNoAgregaFilasEnBaseConDatos es el test central del fix: con una
// base de usuario (164 estudiantes, notas, asistencias…) el seed NO puede
// agregar ni una fila.
func TestSeedNoAgregaFilasEnBaseConDatos(t *testing.T) {
	conn := abrirBD(t)
	llenarBase(t, conn)

	antes := contarTablas(t, conn)

	if err := db.Seed(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}

	assertMismosConteos(t, antes, contarTablas(t, conn))

	// Y tampoco catálogos de ejemplo: ni "Colegio Ejemplo", ni los grados,
	// secciones, asignaturas ni años lectivos que sembraba el seed viejo.
	prohibidos := map[string]bool{
		"Colegio Ejemplo": true,
		"2027":            true,
		"2028":            true,
		"2do grado":       true,
		"7mo grado":       true,
		"B":               true,
		"C":               true,
		"D":               true,
		"Ingles":          true,
		"TAC":             true,
	}
	for _, tabla := range []string{"ano_lectivo", "colegio", "grado", "seccion", "asignatura"} {
		rows, err := conn.Query("SELECT nombre FROM " + tabla)
		if err != nil {
			t.Fatalf("leyendo %q: %v", tabla, err)
		}
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				rows.Close()
				t.Fatalf("leyendo %q: %v", tabla, err)
			}
			if prohibidos[n] {
				t.Errorf("el seed agregó %q a %q", n, tabla)
			}
		}
		rows.Close()
	}

	// Tampoco estudiantes de demostración.
	var demos int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM estudiante WHERE codigo LIKE 'DEMO-%'",
	).Scan(&demos); err != nil {
		t.Fatalf("contando los estudiantes de demostración: %v", err)
	}
	if demos != 0 {
		t.Errorf("el seed agregó %d estudiantes de demostración", demos)
	}
}

// TestSeedEsIdempotente: correrlo dos veces no cambia nada.
func TestSeedEsIdempotente(t *testing.T) {
	conn := abrirBD(t)
	llenarBase(t, conn)

	if err := db.Seed(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	antes := contarTablas(t, conn)
	if err := db.Seed(conn); err != nil {
		t.Fatalf("db.Seed (2ª vez): %v", err)
	}
	assertMismosConteos(t, antes, contarTablas(t, conn))
}

// TestSeedEnBaseVaciaSoloSiembraCortes: base vacía → SOLO los 4 cortes
// evaluativos (configuración del sistema).
func TestSeedEnBaseVaciaSoloSiembraCortes(t *testing.T) {
	conn := abrirBD(t)

	if err := db.Seed(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}

	var cortes int
	if err := conn.QueryRow("SELECT COUNT(*) FROM corte_evaluativo").Scan(&cortes); err != nil {
		t.Fatalf("contando los cortes: %v", err)
	}
	if cortes != 4 {
		t.Fatalf("corte_evaluativo: se esperaban 4 filas, hay %d", cortes)
	}
	got := filas(t, conn, "SELECT nombre FROM corte_evaluativo ORDER BY id")
	want := []string{
		"1er corte evaluativo",
		"2do corte evaluativo",
		"3er corte evaluativo",
		"4to corte evaluativo",
	}
	assertFilas(t, "corte_evaluativo", want, got)

	// Los catálogos de usuario NO se siembran.
	for _, tabla := range []string{"ano_lectivo", "colegio", "grado", "seccion", "asignatura", "estudiante"} {
		var n int
		if err := conn.QueryRow("SELECT COUNT(*) FROM " + tabla).Scan(&n); err != nil {
			t.Fatalf("contando %q: %v", tabla, err)
		}
		if n != 0 {
			t.Errorf("la tabla %q tiene %d filas: el seed no debe sembrar catálogos de usuario", tabla, n)
		}
	}

	// La escala cualitativa y los multiplicadores los siembran las MIGRACIONES.
	var escala int
	if err := conn.QueryRow("SELECT COUNT(*) FROM configuracion_calificacion").Scan(&escala); err != nil {
		t.Fatalf("contando la escala: %v", err)
	}
	if escala != 4 {
		t.Errorf("configuracion_calificacion: se esperaban 4 filas, hay %d", escala)
	}
	var mult int
	if err := conn.QueryRow("SELECT COUNT(*) FROM multiplicador_calificacion").Scan(&mult); err != nil {
		t.Fatalf("contando los multiplicadores: %v", err)
	}
	if mult != 4 {
		t.Errorf("multiplicador_calificacion: se esperaban 4 filas, hay %d", mult)
	}
}

// TestSeedNoSiembraConNubeConfigurada: si la nube D1 está configurada, los
// catálogos los trae la nube → el seed no siembra nada.
func TestSeedNoSiembraConNubeConfigurada(t *testing.T) {
	conn := abrirBD(t)

	if _, err := conn.Exec(
		"INSERT INTO d1_config (id, worker_url, school_key, device_id) " +
			"VALUES (1, 'https://ejemplo.workers.dev', 'sk-de-prueba', 'dev-1')",
	); err != nil {
		t.Fatalf("configurando la nube: %v", err)
	}

	if err := db.Seed(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}

	var cortes int
	if err := conn.QueryRow("SELECT COUNT(*) FROM corte_evaluativo").Scan(&cortes); err != nil {
		t.Fatalf("contando los cortes: %v", err)
	}
	if cortes != 0 {
		t.Errorf("con la nube configurada se sembraron %d cortes evaluativos", cortes)
	}
}

// TestSeedSelectedDataSiembraLoElegido ejercita el comando del asistente
// "Configurar manualmente": siembra EXACTAMENTE lo que el usuario eligió.
func TestSeedSelectedDataSiembraLoElegido(t *testing.T) {
	conn := abrirBD(t)

	sel := db.SeedSelections{
		Anos:      []string{"2026", "2027"},
		Secciones: []string{"A", "B"},
		Grados: []db.SeedItem{
			{Nombre: "1er grado", Cualitativo: true},
			{Nombre: "7mo grado", Cualitativo: false},
		},
		Asignaturas: []db.SeedItem{
			{Nombre: "Matematicas", Cualitativo: false},
			{Nombre: "TAC", Cualitativo: true},
		},
		Colegios: []db.ColegioSeed{{
			Nombre: "Colegio del Usuario",
			Tipo:   "Secundaria",
			Dias: db.ColegioDias{
				Lunes: true, Martes: true, Miercoles: true, Jueves: true, Viernes: true,
			},
			Asignaturas: []string{"Matematicas"},
		}},
	}

	if err := db.SeedSelectedData(conn, sel); err != nil {
		t.Fatalf("db.SeedSelectedData: %v", err)
	}

	assertFilas(t, "ano_lectivo",
		[]string{"2026", "2027"},
		filas(t, conn, "SELECT nombre FROM ano_lectivo ORDER BY nombre"))
	assertFilas(t, "seccion",
		[]string{"A", "B"},
		filas(t, conn, "SELECT nombre FROM seccion ORDER BY nombre"))
	assertFilas(t, "grado",
		[]string{"1er grado|1", "7mo grado|0"},
		filas(t, conn, "SELECT nombre || '|' || cualitativo FROM grado ORDER BY id"))
	assertFilas(t, "asignatura",
		[]string{"Matematicas|0", "TAC|1"},
		filas(t, conn, "SELECT nombre || '|' || cualitativo FROM asignatura ORDER BY id"))

	// El colegio con su tipo y su orden de captura.
	var tipo string
	var orden int
	if err := conn.QueryRow(
		"SELECT tipo, orden FROM colegio WHERE nombre = 'Colegio del Usuario'",
	).Scan(&tipo, &orden); err != nil {
		t.Fatalf("leyendo el colegio: %v", err)
	}
	if tipo != "Secundaria" {
		t.Errorf("colegio.tipo = %q, se esperaba %q", tipo, "Secundaria")
	}
	if orden != 1 {
		t.Errorf("colegio.orden = %d, se esperaba 1", orden)
	}

	// Los cortes evaluativos se siembran siempre.
	var cortes int
	if err := conn.QueryRow("SELECT COUNT(*) FROM corte_evaluativo").Scan(&cortes); err != nil {
		t.Fatalf("contando los cortes: %v", err)
	}
	if cortes != 4 {
		t.Errorf("corte_evaluativo: se esperaban 4 filas, hay %d", cortes)
	}

	//Producto cartesiano grado × asignatura (2 × 2 = 4).
	var ga int
	if err := conn.QueryRow("SELECT COUNT(*) FROM grado_asignatura").Scan(&ga); err != nil {
		t.Fatalf("contando grado_asignatura: %v", err)
	}
	if ga != 4 {
		t.Errorf("grado_asignatura: se esperaban 4 filas, hay %d", ga)
	}

	//_grados del colegio: Secundaria → 7 a 11 (solo hay "7mo grado").
	var cg int
	if err := conn.QueryRow("SELECT COUNT(*) FROM colegio_grado").Scan(&cg); err != nil {
		t.Fatalf("contando colegio_grado: %v", err)
	}
	if cg != 1 {
		t.Errorf("colegio_grado: se esperaba 1 fila, hay %d", cg)
	}

	// Los días de clase del colegio.
	var dias int
	if err := conn.QueryRow(
		"SELECT lunes + martes + miercoles + jueves + viernes + sabado + domingo FROM colegio_dias_asistencia",
	).Scan(&dias); err != nil {
		t.Fatalf("leyendo los días de asistencia: %v", err)
	}
	if dias != 5 {
		t.Errorf("días de clase = %d, se esperaban 5", dias)
	}

	// La relación colegio ↔ asignatura elegida.
	var ca int
	if err := conn.QueryRow("SELECT COUNT(*) FROM colegio_asignatura").Scan(&ca); err != nil {
		t.Fatalf("contando colegio_asignatura: %v", err)
	}
	if ca != 1 {
		t.Errorf("colegio_asignatura: se esperaba 1 fila, hay %d", ca)
	}
}

// TestSeedSelectedDataEsIdempotente: llamarlo dos veces no duplica nada.
func TestSeedSelectedDataEsIdempotente(t *testing.T) {
	conn := abrirBD(t)

	sel := db.SeedSelections{
		Anos:        []string{"2026"},
		Secciones:   []string{"A"},
		Grados:      []db.SeedItem{{Nombre: "1er grado", Cualitativo: true}},
		Asignaturas: []db.SeedItem{{Nombre: "Matematicas"}},
		Colegios: []db.ColegioSeed{{
			Nombre: "Colegio del Usuario",
			Tipo:   "Primaria",
			Dias:   db.ColegioDias{Lunes: true, Martes: true, Miercoles: true, Jueves: true, Viernes: true},
		}},
	}

	if err := db.SeedSelectedData(conn, sel); err != nil {
		t.Fatalf("db.SeedSelectedData: %v", err)
	}
	antes := contarTablas(t, conn)
	if err := db.SeedSelectedData(conn, sel); err != nil {
		t.Fatalf("db.SeedSelectedData (2ª vez): %v", err)
	}
	assertMismosConteos(t, antes, contarTablas(t, conn))
}

// TestGetSeedOptionsCoincideConElOriginal fija las opciones que ofrece el
// asistente (las mismas del `get_seed_options` del original en Rust).
func TestGetSeedOptionsCoincideConElOriginal(t *testing.T) {
	opts := db.GetSeedOptions()

	if len(opts.Anos) != 3 || opts.Anos[0].Nombre != "2026" ||
		opts.Anos[1].Nombre != "2027" || opts.Anos[2].Nombre != "2028" {
		t.Errorf("anos = %+v", opts.Anos)
	}
	if len(opts.Secciones) != 4 || opts.Secciones[0].Nombre != "A" ||
		opts.Secciones[3].Nombre != "D" {
		t.Errorf("secciones = %+v", opts.Secciones)
	}
	if len(opts.Grados) != 11 || opts.Grados[0].Nombre != "1er grado" ||
		!opts.Grados[0].Cualitativo || opts.Grados[2].Nombre != "3er grado" ||
		opts.Grados[2].Cualitativo {
		t.Errorf("grados = %+v", opts.Grados)
	}
	if len(opts.Asignaturas) != 12 || opts.Asignaturas[0].Nombre != "Ingles" ||
		opts.Asignaturas[0].Cualitativo || opts.Asignaturas[6].Nombre != "TAC" ||
		!opts.Asignaturas[6].Cualitativo {
		t.Errorf("asignaturas = %+v", opts.Asignaturas)
	}
	if len(opts.Colegios) != 2 || opts.Colegios[0].Orden != 1 || opts.Colegios[1].Orden != 2 {
		t.Errorf("colegios = %+v", opts.Colegios)
	}
}
