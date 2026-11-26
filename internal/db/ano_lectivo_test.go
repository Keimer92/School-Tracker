package db_test

// School-year ordering and rename rules. These run through api.Service.Call
// where possible, because the backend validation is the source of truth.

import (
	"database/sql"
	"testing"

	"schooltracker/internal/api"
	"schooltracker/internal/db"
)

func requestCatalog(command string, args map[string]any) api.Request {
	return api.Request{Command: command, Args: args}
}

func anoID(t *testing.T, conn *sql.DB, nombre string) int64 {
	t.Helper()
	return queryID(t, conn, "SELECT id FROM ano_lectivo WHERE nombre = ?", nombre)
}

func ponerSetting(t *testing.T, conn *sql.DB, key, value string) {
	t.Helper()
	if _, err := conn.Exec(
		`INSERT INTO app_settings (key, value, updated_at) VALUES (?, ?, datetime('now'))
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value,
	); err != nil {
		t.Fatalf("inserting app_settings %q: %v", key, err)
	}
}

func TestValidarAltaAnoLectivo(t *testing.T) {
	svc, conn := setupCatalog(t)

	// The seeded catalog ends at 2028, so only a later year may be added.
	for _, nombre := range []string{"2029", "2099"} {
		if err := db.ValidarAltaAnoLectivo(conn, nombre); err != nil {
			t.Fatalf("ValidarAltaAnoLectivo(%q): %v", nombre, err)
		}
	}
	for _, nombre := range []string{"2028", "2026", "2025", "20xx", "abcd", ""} {
		if err := db.ValidarAltaAnoLectivo(conn, nombre); err == nil {
			t.Fatalf("ValidarAltaAnoLectivo(%q) should have failed", nombre)
		}
	}

	// The API must reject a lower year too (the frontend is only early feedback).
	_, err := svc.Call(requestCatalog("add_ano", map[string]any{"nombre": "2027"}))
	if err == nil {
		t.Fatal("add_ano accepted a year below the current maximum")
	}
	if id := mustCallCatalogID(t, svc, "add_ano", map[string]any{"nombre": "2029"}); id == 0 {
		t.Fatal("add_ano returned an invalid id")
	}
}

func TestValidarRenombradoAnoLectivo(t *testing.T) {
	svc, conn := setupCatalog(t)

	vacio := anoID(t, conn, "2027")
	conDatos := anoID(t, conn, "2026")

	// An empty year can move upward, even above the newly created maximum.
	if err := db.ValidarRenombradoAnoLectivo(conn, vacio, "2099"); err != nil {
		t.Fatalf("upward rename of an empty year: %v", err)
	}
	mustCallCatalog(t, svc, "update_ano", map[string]any{"id": vacio, "nombre": "2099", "cualitativo": false})

	// Downward or duplicate renames are rejected.
	for _, nombre := range []string{"2025", "2026", "2028", "abcd"} {
		if err := db.ValidarRenombradoAnoLectivo(conn, vacio, nombre); err == nil {
			t.Fatalf("rename 2099 -> %q should have failed", nombre)
		}
	}

	// 2026 owns the demo students: it cannot be renamed at all.
	_, err := svc.Call(requestCatalog("update_ano", map[string]any{
		"id": conDatos, "nombre": "2098", "cualitativo": false,
	}))
	if err == nil {
		t.Fatal("update_ano renamed a school year with data")
	}

	// Keeping the name is allowed even with data (other fields may be edited).
	mustCallCatalog(t, svc, "update_ano", map[string]any{
		"id": conDatos, "nombre": "2026", "cualitativo": false,
	})
}

func TestAnoLectivoTieneDatos(t *testing.T) {
	svc, conn := setupCatalog(t)

	conDatos := anoID(t, conn, "2026")
	sinDatos := anoID(t, conn, "2027")

	tiene, err := db.AnoLectivoTieneDatos(conn, conDatos)
	if err != nil || !tiene {
		t.Fatalf("2026 has demo students: tiene=%v err=%v", tiene, err)
	}
	tiene, err = db.AnoLectivoTieneDatos(conn, sinDatos)
	if err != nil || tiene {
		t.Fatalf("2027 is empty: tiene=%v err=%v", tiene, err)
	}

	// An indicator alone makes the year unsafe to rename.
	gradoID := queryID(t, conn, "SELECT id FROM grado LIMIT 1")
	asignaturaID := queryID(t, conn, "SELECT id FROM asignatura LIMIT 1")
	corteID := queryID(t, conn, "SELECT id FROM corte_evaluativo LIMIT 1")
	execID(t, conn, `INSERT INTO indicador
		(grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden, descripcion)
		VALUES (?, ?, ?, ?, 1, 'Indicador de prueba')`,
		gradoID, asignaturaID, corteID, sinDatos)
	tiene, err = db.AnoLectivoTieneDatos(conn, sinDatos)
	if err != nil || !tiene {
		t.Fatalf("an indicator should mark the year as having data: tiene=%v err=%v", tiene, err)
	}

	// app_settings is keyed by year NAME, so the same rule must catch it.
	anio2028 := anoID(t, conn, "2028")
	ponerSetting(t, conn, "ano_lectivo_corte_default:2028", `{"corte":"2do corte evaluativo"}`)
	tiene, err = db.AnoLectivoTieneDatos(conn, anio2028)
	if err != nil || !tiene {
		t.Fatalf("a default-grading-period setting should mark the year: tiene=%v err=%v", tiene, err)
	}

	// The command used by the frontend must agree with the helper.
	out, err := svc.Call(requestCatalog("ano_lectivo_tiene_datos", map[string]any{"id": anio2028}))
	if err != nil {
		t.Fatalf("ano_lectivo_tiene_datos: %v", err)
	}
	if flag, ok := out.(bool); !ok || !flag {
		t.Fatalf("ano_lectivo_tiene_datos returned %T (%v)", out, out)
	}
}

func TestDeleteAnoLectivoCascadaCompleta(t *testing.T) {
	svc, conn := setupCatalog(t)

	anioID := anoID(t, conn, "2026")
	estudianteID := queryID(t, conn, "SELECT id FROM estudiante WHERE codigo = 'DEMO-001'")
	gradoID := queryID(t, conn, "SELECT id FROM grado LIMIT 1")
	asignaturaID := queryID(t, conn, "SELECT id FROM asignatura LIMIT 1")
	corteID := queryID(t, conn, "SELECT id FROM corte_evaluativo LIMIT 1")
	corteNombre := ""
	if err := conn.QueryRow("SELECT nombre FROM corte_evaluativo WHERE id = ?", corteID).Scan(&corteNombre); err != nil {
		t.Fatalf("reading the grading-period name: %v", err)
	}

	indID := execID(t, conn, `INSERT INTO indicador
		(grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden, descripcion)
		VALUES (?, ?, ?, ?, 1, 'Indicador de prueba')`,
		gradoID, asignaturaID, corteID, anioID)
	criterioID := execID(t, conn,
		"INSERT INTO criterio (indicador_id, orden, descripcion, puntaje_maximo) VALUES (?, 1, 'Criterio', 10)",
		indID)
	if _, err := conn.Exec(
		"INSERT INTO nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id, valor) VALUES (?, ?, ?, ?, 8.5)",
		estudianteID, criterioID, corteID, asignaturaID,
	); err != nil {
		t.Fatalf("inserting nota: %v", err)
	}
	if _, err := conn.Exec(
		"INSERT INTO asistencia (estudiante_id, fecha, estado) VALUES (?, '2026-02-02', 'P')",
		estudianteID,
	); err != nil {
		t.Fatalf("inserting asistencia: %v", err)
	}
	if _, err := conn.Exec(
		"INSERT INTO estudiante_retirado (estudiante_id, fecha_retiro, motivo) VALUES (?, '2026-03-01', 'Prueba')",
		estudianteID,
	); err != nil {
		t.Fatalf("inserting estudiante_retirado: %v", err)
	}

	ponerSetting(t, conn, "ano_lectivo_corte_default:2026", `{"corte":"2do corte evaluativo"}`)
	ponerSetting(t, conn, "ano_lectivo_periodo:2026", `{"inicio":"2026-02-01","fin":"2026-12-18"}`)
	ponerSetting(t, conn, "notas_corte_finalizado:2026:"+corteNombre, `{"finalizado":true,"fecha":"2026-11-25"}`)
	ponerSetting(t, conn, "estudiante_cortes:DEMO-001", `{"cortes":["1er corte evaluativo"]}`)

	check := mustCallCatalog(t, svc, "check_category_dependencies", map[string]any{
		"table": "ano_lectivo", "id": anioID,
	}).(db.DeleteCheckResponse)
	if !check.HasStudents || check.NoteCount == 0 || check.AttendanceCount == 0 ||
		check.IndicadorCount == 0 || !check.HasConfig {
		t.Fatalf("incomplete dependency report: %+v", check)
	}

	mustCallCatalog(t, svc, "delete_category_force", map[string]any{
		"table": "ano_lectivo", "id": anioID,
	})

	// Every dependent row is gone, including the two that used to be orphaned.
	for _, tc := range []struct {
		query string
		args  []any
	}{
		{"SELECT COUNT(*) FROM ano_lectivo WHERE id = ?", []any{anioID}},
		{"SELECT COUNT(*) FROM estudiante WHERE ano_lectivo_id = ?", []any{anioID}},
		{"SELECT COUNT(*) FROM indicador WHERE ano_lectivo_id = ?", []any{anioID}},
		{"SELECT COUNT(*) FROM estudiante_retirado WHERE estudiante_id = ?", []any{estudianteID}},
		{"SELECT COUNT(*) FROM nota WHERE estudiante_id = ?", []any{estudianteID}},
		{"SELECT COUNT(*) FROM asistencia WHERE estudiante_id = ?", []any{estudianteID}},
	} {
		var n int
		if err := conn.QueryRow(tc.query, tc.args...).Scan(&n); err != nil {
			t.Fatalf("counting after deletion (%q): %v", tc.query, err)
		}
		if n != 0 {
			t.Fatalf("%q left %d rows behind", tc.query, n)
		}
	}

	// Tombstones must still be present for everything the protocol knows about.
	for _, tc := range []struct {
		query string
		args  []any
	}{
		{"SELECT COUNT(*) FROM sync_pending_deletions WHERE tabla = 'ano_lectivo' AND registro_id = ?", []any{anioID}},
		{"SELECT COUNT(*) FROM sync_pending_deletions WHERE tabla = 'indicador' AND registro_id = ?", []any{indID}},
		{"SELECT COUNT(*) FROM sync_pending_deletions_estudiante WHERE codigo = 'DEMO-001'", nil},
		{"SELECT COUNT(*) FROM sync_pending_deletions_nota WHERE estudiante_id = ?", []any{estudianteID}},
		{"SELECT COUNT(*) FROM sync_pending_deletions_asistencia WHERE estudiante_id = ?", []any{estudianteID}},
	} {
		var n int
		if err := conn.QueryRow(tc.query, tc.args...).Scan(&n); err != nil {
			t.Fatalf("counting tombstones (%q): %v", tc.query, err)
		}
		if n == 0 {
			t.Fatalf("missing tombstone: %q", tc.query)
		}
	}

	// The settings survive with neutral values so a later pull cannot restore
	// the old year-specific configuration.
	for key, want := range map[string]string{
		"ano_lectivo_corte_default:2026":             `{"corte":""}`,
		"ano_lectivo_periodo:2026":                   `{"inicio":"","fin":""}`,
		"notas_corte_finalizado:2026:" + corteNombre: `{"finalizado":false,"fecha":""}`,
		"estudiante_cortes:DEMO-001":                 `{"cortes":[]}`,
	} {
		var got string
		if err := conn.QueryRow("SELECT value FROM app_settings WHERE key = ?", key).Scan(&got); err != nil {
			t.Fatalf("reading neutral setting %q: %v", key, err)
		}
		if got != want {
			t.Fatalf("setting %q = %s, want %s", key, got, want)
		}
	}
}
