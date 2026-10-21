package db_test

// RED DE SEGURIDAD de los valores por defecto.
//
// Este test compara, valor por valor, la base de datos freshly-seeded del
// proyecto Go con los del proyecto ORIGINAL en Rust
// (`D:\Mis Proyectos\Tauri\School Tracker\src-tauri\src\db.rs`).
//
// Si alguien cambia un valor por defecto (un color, un mínimo, un
// multiplicador, un nombre de catálogo, un flag `cualitativo`), este test
// falla. Los valores esperados NO son negociables: el original es la verdad.

import (
	"database/sql"
	"path/filepath"
	"testing"

	"schooltracker/internal/db"
)

// ── Utilidades ─────────────────────────────────────────────────────────────

// nuevaBD crea una base temporal con el esquema y la migración aplicadas
// (lo mismo que hace `db.Open`).
func nuevaBD(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "defaults.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// filas ejecuta una consulta y devuelve los valores de la primera columna
// como []string, en el orden devuelto por la consulta.
func filas(t *testing.T, conn *sql.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := conn.Query(query, args...)
	if err != nil {
		t.Fatalf("consulta %q: %v", query, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatalf("scan %q: %v", query, err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows %q: %v", query, err)
	}
	return out
}

// ── 1. Escala cualitativa (configuracion_calificacion) ─────────────────────

// TestDefaultEscalaCualitativa fija la escala AA/AS/AF/AI: id, nombre, color
// y mínimo, EXACTAMENTE como el original.
func TestDefaultEscalaCualitativa(t *testing.T) {
	conn := nuevaBD(t)
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}

	type fila struct {
		ID     string
		Nombre string
		Color  string
		Minimo int
	}
	rows, err := conn.Query(
		"SELECT id, nombre, color, minimo FROM configuracion_calificacion ORDER BY rowid",
	)
	if err != nil {
		t.Fatalf("consulta: %v", err)
	}
	defer rows.Close()

	var got []fila
	for rows.Next() {
		var f fila
		if err := rows.Scan(&f.ID, &f.Nombre, &f.Color, &f.Minimo); err != nil {
			t.Fatalf("scan: %v", err)
		}
		got = append(got, f)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}

	// Original (Rust `db.rs`, `seed_default_data` y `seed_selected_data`).
	want := []fila{
		{"AA", "Aprendizaje Avanzado", "#22c55e", 90},
		{"AS", "Aprendizaje Satisfactorio", "#3b82f6", 70},
		{"AF", "Aprendizaje Fundamental", "#eab308", 50},
		{"AI", "Aprendizaje Inicial", "#ef4444", 0},
	}

	if len(got) != len(want) {
		t.Fatalf("configuracion_calificacion: se esperaban %d filas, hay %d (%+v)",
			len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("configuracion_calificacion[%d]:\n  want %+v\n  got  %+v", i, want[i], got[i])
		}
	}
}

// TestDefaultEscalaCualitativaSinDuplicados verifica que la escala no tenga
// filas extra (por ejemplo, ids viejos 'destacado'/'basico' sin migrar).
func TestDefaultEscalaCualitativaSinDuplicados(t *testing.T) {
	conn := nuevaBD(t)
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	var n int
	if err := conn.QueryRow("SELECT COUNT(*) FROM configuracion_calificacion").Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 4 {
		t.Fatalf("configuracion_calificacion: se esperaban 4 filas, hay %d", n)
	}
}

// ── 2. Multiplicadores (multiplicador_calificacion) ────────────────────────

// TestDefaultMultiplicadores fija los multiplicadores de criterios.
func TestDefaultMultiplicadores(t *testing.T) {
	conn := nuevaBD(t)
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}

	rows, err := conn.Query(
		"SELECT id, multiplicador FROM multiplicador_calificacion ORDER BY rowid",
	)
	if err != nil {
		t.Fatalf("consulta: %v", err)
	}
	defer rows.Close()

	type par struct {
		ID  string
		Val float64
	}
	var got []par
	for rows.Next() {
		var p par
		if err := rows.Scan(&p.ID, &p.Val); err != nil {
			t.Fatalf("scan: %v", err)
		}
		got = append(got, p)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}

	// Original (Rust `db.rs`, `seed_default_data`).
	want := []par{
		{"AA", 1.0},
		{"AS", 0.85},
		{"AF", 0.65},
		{"AI", 0.40},
	}
	if len(got) != len(want) {
		t.Fatalf("multiplicador_calificacion: se esperaban %d filas, hay %d (%+v)",
			len(want), len(got), got)
	}
	for i := range want {
		if got[i].ID != want[i].ID || got[i].Val != want[i].Val {
			t.Errorf("multiplicador_calificacion[%d]: want %+v, got %+v", i, want[i], got[i])
		}
	}
}

// TestDefaultMultiplicadorPorDefectoDeColumna verifica el DEFAULT de la
// columna `multiplicador` (1.0 en el original).
func TestDefaultMultiplicadorPorDefectoDeColumna(t *testing.T) {
	conn := nuevaBD(t)
	def := defaultDeColumna(t, conn, "multiplicador_calificacion", "multiplicador")
	if def != "1.0" {
		t.Errorf("multiplicador_calificacion.multiplicador DEFAULT = %q, se esperaba %q", def, "1.0")
	}
}

// ── 3. El flag `cualitativo` en TODOS los catálogos ────────────────────────

// defaultDeColumna devuelve el DEFAULT declarado de una columna.
func defaultDeColumna(t *testing.T, conn *sql.DB, tabla, columna string) string {
	t.Helper()
	rows, err := conn.Query("SELECT dflt_value FROM pragma_table_info(?) WHERE name = ?", tabla, columna)
	if err != nil {
		t.Fatalf("pragma_table_info(%q): %v", tabla, err)
	}
	defer rows.Close()
	if !rows.Next() {
		return "" // la columna no existe
	}
	var d sql.NullString
	if err := rows.Scan(&d); err != nil {
		t.Fatalf("scan: %v", err)
	}
	return d.String
}

// TestDefaultCualitativoEnCatalogos fija el DEFAULT 0 de la columna
// `cualitativo` en todas las tablas que la tienen en el original.
func TestDefaultCualitativoEnCatalogos(t *testing.T) {
	conn := nuevaBD(t)

	// Tablas con columna `cualitativo` en el original (Rust `db.rs`,
	// `init_database`): todas con `cualitativo INTEGER DEFAULT 0`.
	conColumna := []string{
		"ano_lectivo",
		"corte_evaluativo",
		"colegio",
		"asignatura",
		"grado",
		"seccion",
		"colegio_grado",
	}
	for _, tabla := range conColumna {
		def := defaultDeColumna(t, conn, tabla, "cualitativo")
		if def == "" {
			t.Errorf("%s: falta la columna `cualitativo`", tabla)
			continue
		}
		if def != "0" {
			t.Errorf("%s.cualitativo DEFAULT = %q, se esperaba %q", tabla, def, "0")
		}
	}
}

// TestDefaultCualitativoNoExisteEnNoCatalogos verifica que las tablas que en
// el original NO tienen columna `cualitativo` tampoco la tengan acá.
//
// - `estudiante`: el original deriva el flag del GRADO (`g.cualitativo`).
// - `indicador` / `criterio`: no la tienen.
// - `indicador_colegio_seccion_activo`: solo tiene `activo INTEGER DEFAULT 0`.
func TestDefaultCualitativoNoExisteEnNoCatalogos(t *testing.T) {
	conn := nuevaBD(t)
	for _, tabla := range []string{
		"estudiante",
		"indicador",
		"criterio",
		"indicador_colegio_seccion_activo",
	} {
		if def := defaultDeColumna(t, conn, tabla, "cualitativo"); def != "" {
			t.Errorf("%s: no debería tener columna `cualitativo` (el original no la tiene)", tabla)
		}
	}
}

// TestDefaultCualitativoDeRelacionColegioGrado verifica el DEFAULT de
// `colegio_grado.activo` (1) y `cualitativo` (0), como el original.
func TestDefaultCualitativoDeRelacionColegioGrado(t *testing.T) {
	conn := nuevaBD(t)
	if def := defaultDeColumna(t, conn, "colegio_grado", "activo"); def != "1" {
		t.Errorf("colegio_grado.activo DEFAULT = %q, se esperaba %q", def, "1")
	}
	if def := defaultDeColumna(t, conn, "colegio_grado", "cualitativo"); def != "0" {
		t.Errorf("colegio_grado.cualitativo DEFAULT = %q, se esperaba %q", def, "0")
	}
	if def := defaultDeColumna(t, conn, "indicador_colegio_seccion_activo", "activo"); def != "0" {
		t.Errorf("indicador_colegio_seccion_activo.activo DEFAULT = %q, se esperaba %q", def, "0")
	}
}

// TestDefaultCualitativoHeredadoEnColegioGrado verifica que
// `colegio_grado.cualitativo` se herede del GRADO (como en
// `seed_colegio_grados` del original).
func TestDefaultCualitativoHeredadoEnColegioGrado(t *testing.T) {
	conn := nuevaBD(t)
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	var n int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM colegio_grado cg " +
			"JOIN grado g ON g.id = cg.grado_id WHERE cg.cualitativo != g.cualitativo",
	).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Errorf("colegio_grado: %d fila(s) con `cualitativo` distinto al grado", n)
	}
	// El colegio sembrado es de tipo Primaria → grados 1 a 6.
	ids := filas(t, conn, "SELECT g.nombre FROM colegio_grado cg "+
		"JOIN grado g ON g.id = cg.grado_id WHERE cg.colegio_id = "+
		"(SELECT id FROM colegio WHERE nombre = ?) ORDER BY g.nombre", db.DefaultColegio)
	want := []string{"1er grado", "2do grado", "3er grado", "4to grado", "5to grado", "6to grado"}
	if len(ids) != len(want) {
		t.Fatalf("colegio_grado: se esperaban %d grados, hay %d (%v)", len(want), len(ids), ids)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Errorf("colegio_grado[%d]: want %q, got %q", i, want[i], ids[i])
		}
	}
}

// ── 4. Los catálogos que siembra el ASISTENTE de bienvenida ───────────────
//
// El `Seed` (arranque de la app) NO siembra catálogos de usuario: solo los
// cortes evaluativos (ver `seed_test.go`). Los catálogos los siembra el
// asistente "Configurar manualmente" (`seed_selected_data`), que es lo que
// estos tests ejercitan con `db.SeedCatalogoPorDefecto`.

// TestAsistenteSemillaAnosLectivos fija los años lectivos que siembra el asistente.
func TestAsistenteSemillaAnosLectivos(t *testing.T) {
	conn := nuevaBD(t)
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	got := filas(t, conn, "SELECT nombre FROM ano_lectivo ORDER BY nombre")
	want := []string{"2026", "2027", "2028"}
	assertFilas(t, "ano_lectivo", want, got)
}

// TestAsistenteSemillaCortesEvaluativos fija los cortes evaluativos sembrados.
func TestAsistenteSemillaCortesEvaluativos(t *testing.T) {
	conn := nuevaBD(t)
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	got := filas(t, conn, "SELECT nombre FROM corte_evaluativo ORDER BY id")
	want := []string{
		"1er corte evaluativo",
		"2do corte evaluativo",
		"3er corte evaluativo",
		"4to corte evaluativo",
	}
	assertFilas(t, "corte_evaluativo", want, got)
}

// TestAsistenteSemillaGrados fija los grados sembrados y su flag `cualitativo`
// (1er y 2do grado cualitativos, como en `get_seed_options` del original).
func TestAsistenteSemillaGrados(t *testing.T) {
	conn := nuevaBD(t)
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	got := filas(t, conn, "SELECT nombre || '|' || cualitativo FROM grado ORDER BY id")
	want := []string{
		"1er grado|1",
		"2do grado|1",
		"3er grado|0",
		"4to grado|0",
		"5to grado|0",
		"6to grado|0",
		"7mo grado|0",
		"8vo grado|0",
		"9no grado|0",
		"10mo grado|0",
		"11mo grado|0",
	}
	assertFilas(t, "grado", want, got)
}

// TestAsistenteSemillaSecciones fija las secciones sembradas.
func TestAsistenteSemillaSecciones(t *testing.T) {
	conn := nuevaBD(t)
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	got := filas(t, conn, "SELECT nombre FROM seccion ORDER BY id")
	want := []string{"A", "B", "C", "D"}
	assertFilas(t, "seccion", want, got)
}

// TestAsistenteSemillaAsignaturas fija las asignaturas sembradas y su flag
// `cualitativo` (6 cuantitativas + 6 cualitativas, como en el original).
func TestAsistenteSemillaAsignaturas(t *testing.T) {
	conn := nuevaBD(t)
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	got := filas(t, conn, "SELECT nombre || '|' || cualitativo FROM asignatura ORDER BY id")
	want := []string{
		"Ingles|0",
		"Matematicas|0",
		"Fisica|0",
		"Biologia|0",
		"Ciencias Naturales|0",
		"Ciencias Sociales|0",
		"TAC|1",
		"AEP|1",
		"Convivencia & Civismo|1",
		"Creciendo en Valores|1",
		"Derecho & Dignidad de la Mujer|1",
		"Educación Física|1",
	}
	assertFilas(t, "asignatura", want, got)
}

// TestAsistenteSemillaColegio verifica el `tipo` del colegio sembrado
// ('Primaria', el default del original) y su `cualitativo` (0).
func TestAsistenteSemillaColegio(t *testing.T) {
	conn := nuevaBD(t)
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	var tipo string
	var cualitativo int
	if err := conn.QueryRow(
		"SELECT tipo, cualitativo FROM colegio WHERE nombre = ?", db.DefaultColegio,
	).Scan(&tipo, &cualitativo); err != nil {
		t.Fatalf("consulta colegio: %v", err)
	}
	if tipo != "Primaria" {
		t.Errorf("colegio.tipo = %q, se esperaba %q", tipo, "Primaria")
	}
	if cualitativo != 0 {
		t.Errorf("colegio.cualitativo = %d, se esperaba 0", cualitativo)
	}
}

// TestAsistenteSemillaCualitativoDeCatalogosVacios verifica que los catálogos
// que el original NO siembra con `cualitativo = 1` (año lectivo, corte
// evaluativo, colegio, sección) queden en 0.
func TestAsistenteSemillaCualitativoDeCatalogosVacios(t *testing.T) {
	conn := nuevaBD(t)
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	for _, tabla := range []string{"ano_lectivo", "corte_evaluativo", "colegio", "seccion"} {
		var n int
		if err := conn.QueryRow(
			"SELECT COUNT(*) FROM " + tabla + " WHERE cualitativo != 0",
		).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", tabla, err)
		}
		if n != 0 {
			t.Errorf("%s: %d fila(s) con cualitativo != 0", tabla, n)
		}
	}
}

// ── 5. Migración de ids viejos de la escala ───────────────────────────────

// TestMigracionIdsViejosDeEscala verifica que los ids antiguos
// 'destacado'/'satisfactorio'/'basico'/'insuficiente' se renombren a
// 'AA'/'AS'/'AF'/'AI' (mismo criterio que el original).
func TestMigracionIdsViejosDeEscala(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")

	// Base "vieja": se crea con el esquema pero SIN la migración de ids.
	conn, err := db.Open(path)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	// La escala por defecto la siembran las MIGRACIONES (si la tabla está
	// vacía): se borra para simular una base vieja con los ids antiguos.
	if _, err := conn.Exec("DELETE FROM configuracion_calificacion"); err != nil {
		t.Fatalf("borrando la escala por defecto: %v", err)
	}
	if _, err := conn.Exec(
		"INSERT INTO configuracion_calificacion (id, nombre, color, minimo) VALUES (?, ?, ?, ?)",
		"destacado", "Aprendizaje Avanzado", "#22c55e", 90,
	); err != nil {
		t.Fatalf("insertando id viejo: %v", err)
	}
	if _, err := conn.Exec(
		"INSERT INTO configuracion_calificacion (id, nombre, color, minimo) VALUES (?, ?, ?, ?)",
		"basico", "Aprendizaje Fundamental", "#eab308", 50,
	); err != nil {
		t.Fatalf("insertando id viejo: %v", err)
	}
	conn.Close()

	// Reabrir corre la migración.
	conn2, err := db.Open(path)
	if err != nil {
		t.Fatalf("db.Open (reapertura): %v", err)
	}
	defer conn2.Close()

	got := filas(t, conn2, "SELECT id FROM configuracion_calificacion ORDER BY id")
	want := []string{"AA", "AF"}
	assertFilas(t, "configuracion_calificacion (ids migrados)", want, got)
}

// assertFilas compara dos listas de strings y falla con un mensaje claro.
func assertFilas(t *testing.T, concepto string, want, got []string) {
	t.Helper()
	if len(want) != len(got) {
		t.Errorf("%s: se esperaban %d filas, hay %d\n  want %v\n  got  %v",
			concepto, len(want), len(got), want, got)
		return
	}
	for i := range want {
		if want[i] != got[i] {
			t.Errorf("%s[%d]: want %q, got %q", concepto, i, want[i], got[i])
		}
	}
}
