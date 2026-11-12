package db_test

// School-year period: it lives in `app_settings`, keyed by the year NAME, and
// the rule is fail-open (a year without a period restricts nothing).

import (
	"database/sql"
	"path/filepath"
	"testing"

	"schooltracker/internal/db"
)

func openPeriodoDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "periodo.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	return conn
}

func enPeriodo(t *testing.T, conn *sql.DB, fecha string) bool {
	t.Helper()
	ok, err := db.AnioLectivoEnPeriodo(conn, fecha)
	if err != nil {
		t.Fatalf("AnioLectivoEnPeriodo(%q): %v", fecha, err)
	}
	return ok
}

func TestAnioLectivoEnPeriodoSinConfigurar(t *testing.T) {
	conn := openPeriodoDB(t)

	// No rows at all: every date is a school day (an existing install behaves
	// exactly as before the feature).
	for _, fecha := range []string{"2026-01-15", "2026-06-15", "2026-12-25", "2027-03-01"} {
		if !enPeriodo(t, conn, fecha) {
			t.Errorf("%s should be a school day when no period is configured", fecha)
		}
	}
}

func TestAnioLectivoEnPeriodoIntervalo(t *testing.T) {
	conn := openPeriodoDB(t)

	if err := db.GuardarPeriodoAnoLectivo(conn, "2026", "2026-02-01", "2026-12-18"); err != nil {
		t.Fatalf("GuardarPeriodoAnoLectivo: %v", err)
	}

	cases := map[string]bool{
		"2026-01-15": false, // before the start
		"2026-02-01": true,  // inclusive start
		"2026-06-15": true,
		"2026-12-18": true, // inclusive end
		"2026-12-25": false,
	}
	for fecha, esperado := range cases {
		if got := enPeriodo(t, conn, fecha); got != esperado {
			t.Errorf("%s: got %v, want %v", fecha, got, esperado)
		}
	}

	// A different year with no period stays fail-open.
	if !enPeriodo(t, conn, "2028-06-15") {
		t.Error("2028 has no period and must not restrict anything")
	}
}

func TestAnioLectivoEnPeriodoSoloUnLimite(t *testing.T) {
	conn := openPeriodoDB(t)

	if err := db.GuardarPeriodoAnoLectivo(conn, "2026", "2026-03-01", ""); err != nil {
		t.Fatalf("GuardarPeriodoAnoLectivo (inicio only): %v", err)
	}
	if enPeriodo(t, conn, "2026-02-28") {
		t.Error("2026-02-28 is before the start bound")
	}
	if !enPeriodo(t, conn, "2026-12-31") {
		t.Error("2026-12-31 is after the start bound and has no end bound")
	}

	if err := db.GuardarPeriodoAnoLectivo(conn, "2026", "", "2026-11-30"); err != nil {
		t.Fatalf("GuardarPeriodoAnoLectivo (fin only): %v", err)
	}
	if !enPeriodo(t, conn, "2026-01-01") {
		t.Error("2026-01-01 has no lower bound")
	}
	if enPeriodo(t, conn, "2026-12-01") {
		t.Error("2026-12-01 is after the end bound")
	}
}

func TestPendientesAsistenciaRespetanPeriodo(t *testing.T) {
	conn := openPeriodoDB(t)

	// One student in the active year (2026), so the "who owes me attendance"
	// query has something to report when the date IS a school day.
	var anoID, colegioID, gradoID, seccionID int64
	for _, q := range []struct {
		sql  string
		dest *int64
	}{
		{"SELECT id FROM ano_lectivo WHERE activo = 1", &anoID},
		{"SELECT id FROM colegio ORDER BY id LIMIT 1", &colegioID},
		{"SELECT id FROM grado ORDER BY id LIMIT 1", &gradoID},
		{"SELECT id FROM seccion ORDER BY id LIMIT 1", &seccionID},
	} {
		if err := conn.QueryRow(q.sql).Scan(q.dest); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	if _, err := conn.Exec(
		"INSERT INTO estudiante (nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id, updated_at) "+
			"VALUES ('Test Periodo', 'TP-1', 'M', ?, ?, ?, ?, datetime('now'))",
		anoID, gradoID, seccionID, colegioID,
	); err != nil {
		t.Fatalf("insertando estudiante: %v", err)
	}

	// 2026-01-05 and 2026-06-01 are Mondays.
	if err := db.GuardarPeriodoAnoLectivo(conn, "2026", "2026-02-01", "2026-12-18"); err != nil {
		t.Fatalf("GuardarPeriodoAnoLectivo: %v", err)
	}

	outside, err := db.GetPendientesAsistenciaFiltrados(conn, nil, nil, nil, "2026-01-05")
	if err != nil {
		t.Fatalf("GetPendientesAsistenciaFiltrados (outside): %v", err)
	}
	if len(outside) != 0 {
		t.Errorf("outside the period the app must not ask for attendance, got %+v", outside)
	}

	inside, err := db.GetPendientesAsistenciaFiltrados(conn, nil, nil, nil, "2026-06-01")
	if err != nil {
		t.Fatalf("GetPendientesAsistenciaFiltrados (inside): %v", err)
	}
	if len(inside) == 0 {
		t.Error("inside the period the app must still report the missing attendance")
	}
}

func TestGuardarPeriodoAnoLectivoValida(t *testing.T) {
	conn := openPeriodoDB(t)

	if err := db.GuardarPeriodoAnoLectivo(conn, "2026", "2026-12-18", "2026-02-01"); err == nil {
		t.Error("inverted period must be rejected")
	}
	for _, mala := range []string{"2026-2-1", "2026-13-01", "01/02/2026", "ayer"} {
		if err := db.GuardarPeriodoAnoLectivo(conn, "2026", mala, ""); err == nil {
			t.Errorf("malformed date %q must be rejected", mala)
		}
	}
	if err := db.GuardarPeriodoAnoLectivo(conn, "", "2026-02-01", ""); err == nil {
		t.Error("an empty school-year name must be rejected")
	}
}

func TestGuardarPeriodoAnoLectivoUpsertYLimpiar(t *testing.T) {
	conn := openPeriodoDB(t)

	if err := db.GuardarPeriodoAnoLectivo(conn, "2026", "2026-02-01", "2026-12-18"); err != nil {
		t.Fatalf("guardando: %v", err)
	}
	p, ok, err := db.ObtenerPeriodoAnoLectivo(conn, "2026")
	if err != nil {
		t.Fatalf("ObtenerPeriodoAnoLectivo: %v", err)
	}
	if !ok || p.Inicio != "2026-02-01" || p.Fin != "2026-12-18" {
		t.Fatalf("periodo guardado = %+v, configured=%v", p, ok)
	}

	// Updating replaces the value instead of adding a second row.
	if err := db.GuardarPeriodoAnoLectivo(conn, "2026", "2026-03-02", "2026-11-30"); err != nil {
		t.Fatalf("actualizando: %v", err)
	}
	var n int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM app_settings WHERE key = 'ano_lectivo_periodo:2026'",
	).Scan(&n); err != nil {
		t.Fatalf("contando filas: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 row after upsert, got %d", n)
	}

	// Clearing writes the empty JSON and KEEPS the row (app_settings has no
	// tombstone: a local DELETE would resurrect on the next pull).
	if err := db.GuardarPeriodoAnoLectivo(conn, "2026", "", ""); err != nil {
		t.Fatalf("limpiando: %v", err)
	}
	var raw string
	if err := conn.QueryRow(
		"SELECT value FROM app_settings WHERE key = 'ano_lectivo_periodo:2026'",
	).Scan(&raw); err != nil {
		t.Fatalf("reading the cleared row: %v", err)
	}
	if raw != `{"inicio":"","fin":""}` {
		t.Fatalf("cleared value = %q", raw)
	}
	if _, ok, err := db.ObtenerPeriodoAnoLectivo(conn, "2026"); err != nil || ok {
		t.Fatalf("a cleared period must report configured=false (ok=%v, err=%v)", ok, err)
	}

	periodos, err := db.ListarPeriodosAnoLectivo(conn)
	if err != nil {
		t.Fatalf("ListarPeriodosAnoLectivo: %v", err)
	}
	if _, existe := periodos["2026"]; existe {
		t.Error("a cleared period must not be listed")
	}
}
