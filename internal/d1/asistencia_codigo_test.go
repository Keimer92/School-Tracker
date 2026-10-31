package d1

// La identidad de una asistencia en la nube es (codigo del alumno, fecha).
//
// El `estudiante_id` local diverge entre dispositivos (cada base tiene los
// suyos), y usarlo como identidad producía el bug real: una asistencia tomada
// sin internet en el teléfono llegaba al PC con un id que allí era otro alumno
// (o ninguno), la purga de huérfanos la borraba y su tombstone mataba la fila
// buena en todos los equipos, una y otra vez.

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"schooltracker/internal/db"
)

// consultador permite leer tanto de la conexión como de la transacción abierta
// (`db.Open` deja UNA sola conexión, así que consultar con `conn` mientras hay
// un `tx` activo bloquearía hasta el busy_timeout).
type consultador interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func nuevaBase(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "school.db"))
	if err != nil {
		t.Fatalf("abriendo la base: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	// `applyPull` escribe aquí sin crearla (la crea `SyncAll`).
	if _, err := conn.Exec(
		"CREATE TABLE IF NOT EXISTS sync_recent_pulls (" +
			"tabla TEXT NOT NULL, pk TEXT NOT NULL, updated_at TEXT NOT NULL, ts INTEGER NOT NULL, " +
			"PRIMARY KEY (tabla, pk))",
	); err != nil {
		t.Fatalf("creando sync_recent_pulls: %v", err)
	}

	for _, q := range []string{
		"INSERT INTO ano_lectivo (id, nombre) VALUES (1, '2026')",
		"INSERT INTO grado (id, nombre) VALUES (1, '1er grado')",
		"INSERT INTO seccion (id, nombre) VALUES (1, 'A')",
		"INSERT INTO colegio (id, nombre) VALUES (1, 'Colegio')",
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return conn
}

func nuevoEstudiante(t *testing.T, conn *sql.DB, id int, codigo string) {
	t.Helper()
	if _, err := conn.Exec(
		"INSERT INTO estudiante (id, nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id, updated_at) "+
			"VALUES (?1, ?2, ?3, 'F', 1, 1, 1, 1, datetime('now'))",
		id, "Alumno "+codigo, codigo,
	); err != nil {
		t.Fatalf("insertando el estudiante %s: %v", codigo, err)
	}
}

func nuevaAsistencia(t *testing.T, exec execer, estudianteID int, fecha, estado string) {
	t.Helper()
	if _, err := exec.Exec(
		"INSERT INTO asistencia (estudiante_id, fecha, estado, updated_at) VALUES (?1, ?2, ?3, datetime('now'))",
		estudianteID, fecha, estado,
	); err != nil {
		t.Fatalf("insertando la asistencia de %d el %s: %v", estudianteID, fecha, err)
	}
}

func asistenciasDe(t *testing.T, q consultador, fecha string) map[int]string {
	t.Helper()
	rows, err := q.Query("SELECT estudiante_id, estado FROM asistencia WHERE fecha = ?", fecha)
	if err != nil {
		t.Fatalf("leyendo las asistencias: %v", err)
	}
	defer rows.Close()
	out := map[int]string{}
	for rows.Next() {
		var id int
		var estado string
		if err := rows.Scan(&id, &estado); err != nil {
			t.Fatalf("escaneando una asistencia: %v", err)
		}
		out[id] = estado
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("leyendo las asistencias: %v", err)
	}
	return out
}

// TestApplyPullRemapaLaAsistenciaAlAlumnoLocal: una fila que llega con el
// `estudiante_id` de OTRO dispositivo se guarda apuntando al alumno local que
// comparte su `codigo`; la que apunta a un alumno inexistente se descarta
// (meterla huérfana era lo que generaba el tombstone asesino).
func TestApplyPullRemapaLaAsistenciaAlAlumnoLocal(t *testing.T) {
	conn := nuevaBase(t)
	nuevoEstudiante(t, conn, 35, "0035")

	pullResp := map[string]any{
		"rows": map[string]any{
			"asistencia": []any{
				map[string]any{
					"id": json.Number("77"),
					// 47 es el id del alumno EN EL TELÉFONO: aquí es otro (o ninguno).
					"estudiante_id":     json.Number("47"),
					"estudiante_codigo": "0035",
					"fecha":             "2026-10-21",
					"estado":            "P",
					"observacion":       nil,
					"updated_at":        "2026-10-21 17:07:00",
				},
				map[string]any{
					"id":                json.Number("78"),
					"estudiante_id":     json.Number("48"),
					"estudiante_codigo": "9999", // este dispositivo no tiene esa alumna
					"fecha":             "2026-10-21",
					"estado":            "A",
					"observacion":       nil,
					"updated_at":        "2026-10-21 17:07:00",
				},
			},
		},
		"deleted":    []any{},
		"serverTime": "2026-10-30 12:00:00",
	}

	pulled, _, _, err := applyPull(
		conn, pullResp, "dev-test", nil, true, "2026-10-30 11:00:00", time.Now().Unix(),
	)
	if err != nil {
		t.Fatalf("applyPull: %v", err)
	}
	if pulled["asistencia"] != 1 {
		t.Fatalf("asistencias aplicadas: %d (esperado 1)", pulled["asistencia"])
	}

	got := asistenciasDe(t, conn, "2026-10-21")
	if len(got) != 1 {
		t.Fatalf("asistencias guardadas: %d (esperado 1): %v", len(got), got)
	}
	if estado, ok := got[35]; !ok || estado != "P" {
		t.Fatalf("la asistencia quedó en el alumno equivocado: %v", got)
	}

	// El anti-rebote se apunta por la clave canónica, así que esta fila ya no
	// vuelve a subirse desde este dispositivo.
	var pk string
	if err := conn.QueryRow(
		"SELECT pk FROM sync_recent_pulls WHERE tabla = 'asistencia'",
	).Scan(&pk); err != nil {
		t.Fatalf("leyendo el anti-rebote: %v", err)
	}
	if pk != `"0035"|"2026-10-21"|` {
		t.Fatalf("la clave de anti-rebote es %q, esperaba %q", pk, `"0035"|"2026-10-21"|`)
	}
}

// TestApplyPullRespetaElIdCuandoNoHayCodigo: un worker antiguo (o una fila
// heredada) sin `estudiante_codigo` conserva el comportamiento de antes.
func TestApplyPullRespetaElIdCuandoNoHayCodigo(t *testing.T) {
	conn := nuevaBase(t)
	nuevoEstudiante(t, conn, 35, "0035")

	pullResp := map[string]any{
		"rows": map[string]any{
			"asistencia": []any{
				map[string]any{
					"id": json.Number("77"), "estudiante_id": json.Number("35"),
					"fecha": "2026-10-21", "estado": "J", "observacion": nil,
					"updated_at": "2026-10-21 17:07:00",
				},
			},
		},
		"serverTime": "2026-10-30 12:00:00",
	}

	if _, _, _, err := applyPull(conn, pullResp, "dev-test", nil, true, "", time.Now().Unix()); err != nil {
		t.Fatalf("applyPull: %v", err)
	}
	if got := asistenciasDe(t, conn, "2026-10-21"); got[35] != "J" {
		t.Fatalf("la asistencia sin codigo no se aplicó: %v", got)
	}
}

// TestDeleteByPkAsistencia: el tombstone nuevo viaja por `codigo` (string) y el
// de una versión anterior por id local (número); las dos ramas borran la fila
// que son y ninguna la del compañero.
func TestDeleteByPkAsistencia(t *testing.T) {
	conn := nuevaBase(t)
	nuevoEstudiante(t, conn, 10, "COD-A")
	nuevoEstudiante(t, conn, 11, "COD-B")
	nuevaAsistencia(t, conn, 10, "2026-10-21", "P")
	nuevaAsistencia(t, conn, 11, "2026-10-21", "P")

	if err := deleteByPk(conn, "asistencia", []any{"COD-A", "2026-10-21"}); err != nil {
		t.Fatalf("borrando por codigo: %v", err)
	}
	got := asistenciasDe(t, conn, "2026-10-21")
	if _, ok := got[10]; ok {
		t.Fatalf("la asistencia de COD-A siguió viva: %v", got)
	}
	if _, ok := got[11]; !ok {
		t.Fatalf("la asistencia de COD-B se borró con el tombstone de otra alumna: %v", got)
	}

	// Tombstone heredado: un número, no un codigo.
	if err := deleteByPk(conn, "asistencia", []any{json.Number("11"), "2026-10-21"}); err != nil {
		t.Fatalf("borrando por id heredado: %v", err)
	}
	if got = asistenciasDe(t, conn, "2026-10-21"); len(got) != 0 {
		t.Fatalf("el tombstone heredado no borró la fila: %v", got)
	}
}

// TestTombstoneDeAsistenciaViajaPorCodigo: borrar una asistencia registra el
// pendiente con el `codigo` del alumno, y una fila legada (sin codigo) sigue
// viajando por id.
func TestTombstoneDeAsistenciaViajaPorCodigo(t *testing.T) {
	conn := nuevaBase(t)
	nuevoEstudiante(t, conn, 35, "0035")
	nuevaAsistencia(t, conn, 35, "2026-10-21", "P")
	// Pendiente de una versión anterior: la tabla no tenía `codigo`.
	if _, err := conn.Exec(
		"INSERT INTO sync_pending_deletions_asistencia (estudiante_id, fecha) VALUES (47, '2026-10-22')",
	); err != nil {
		t.Fatalf("insertando el pendiente legado: %v", err)
	}

	if err := db.DeleteAsistenciaBatch(conn, []int64{35}, "2026-10-21"); err != nil {
		t.Fatalf("DeleteAsistenciaBatch: %v", err)
	}

	dels, err := CollectPendingDeletions(conn)
	if err != nil {
		t.Fatalf("CollectPendingDeletions: %v", err)
	}
	porFecha := map[string][]any{}
	for _, d := range dels {
		if d.Tabla == "asistencia" {
			porFecha[toString(d.PK[len(d.PK)-1])] = d.PK
		}
	}
	nuevo := porFecha["2026-10-21"]
	if len(nuevo) != 2 || toString(nuevo[0]) != "0035" {
		t.Fatalf("el tombstone nuevo deberia viajar por codigo, es %v", nuevo)
	}
	legado := porFecha["2026-10-22"]
	if len(legado) != 2 || toString(legado[0]) != "47" {
		t.Fatalf("el tombstone legado perdio su id: %v", legado)
	}
}

// TestPushDeAsistenciaLlevaCodigo: el payload del push trae el `codigo` del
// alumno y su clave de anti-rebote es idéntica a la que calcula el pull, que es
// lo corta el bucle de re-relevo entre dispositivos.
func TestPushDeAsistenciaLlevaCodigo(t *testing.T) {
	conn := nuevaBase(t)
	nuevoEstudiante(t, conn, 35, "0035")
	if _, err := conn.Exec(
		"INSERT INTO asistencia (id, estudiante_id, fecha, estado, updated_at) " +
			"VALUES (77, 35, '2026-10-21', 'P', '2026-10-21 17:07:00')",
	); err != nil {
		t.Fatalf("insertando la asistencia: %v", err)
	}

	data, err := CollectLocalDataSince(conn, "1970-01-01 00:00:00", nil)
	if err != nil {
		t.Fatalf("CollectLocalDataSince: %v", err)
	}
	filas := data["asistencia"]
	if len(filas) != 1 {
		t.Fatalf("asistencias en el push: %d (esperado 1)", len(filas))
	}
	push := filas[0]
	if toString(push["estudiante_codigo"]) != "0035" {
		t.Fatalf("el push no trae el codigo del alumno: %v", push)
	}
	if PKPart("asistencia", push) != `"0035"|"2026-10-21"|` {
		t.Fatalf("la PK canónica del push es %q", PKPart("asistencia", push))
	}

	// La misma fila, devuelta por el worker: la clave debe coincidir.
	pull := Row{
		"id": json.Number("77"), "estudiante_id": json.Number("47"),
		"estudiante_codigo": "0035", "fecha": "2026-10-21", "estado": "P",
		"updated_at": "2026-10-21 17:07:00",
	}
	if RowRecentKey("asistencia", pull) != RowRecentKey("asistencia", push) {
		t.Fatal("el pull y el push calculan claves de anti-rebote distintas: la fila se re-enviaria para siempre")
	}
}

// TestInsertRestoreRowRemapaLaAsistencia: el restore autoritativo también
// reconcilia la FK por `codigo` y no filtra `estudiante_codigo` hacia el SQL
// (no es una columna de la tabla).
func TestInsertRestoreRowRemapaLaAsistencia(t *testing.T) {
	conn := nuevaBase(t)
	nuevoEstudiante(t, conn, 35, "0035")

	tx, err := conn.Begin()
	if err != nil {
		t.Fatalf("abriendo la transacción: %v", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op si ya se hizo commit
	codigos := nuevoCodigoLocal(tx)

	aplicada, err := insertRestoreRow(tx, "asistencia", Row{
		"id": json.Number("77"), "estudiante_id": json.Number("47"),
		"estudiante_codigo": "0035", "fecha": "2026-10-21", "estado": "P",
		"observacion": nil, "updated_at": "2026-10-21 17:07:00",
	}, codigos)
	if err != nil {
		t.Fatalf("insertRestoreRow: %v", err)
	}
	if !aplicada {
		t.Fatal("la asistencia se descartó teniendo al alumno en local")
	}

	aplicada, err = insertRestoreRow(tx, "asistencia", Row{
		"id": json.Number("78"), "estudiante_id": json.Number("48"),
		"estudiante_codigo": "9999", "fecha": "2026-10-22", "estado": "P",
		"observacion": nil, "updated_at": "2026-10-22 08:00:00",
	}, codigos)
	if err != nil {
		t.Fatalf("insertRestoreRow (alumna inexistente): %v", err)
	}
	if aplicada {
		t.Fatal("se insertó una asistencia huérfana en el restore")
	}

	if got := asistenciasDe(t, tx, "2026-10-21"); got[35] != "P" {
		t.Fatalf("la asistencia no quedó en el alumno local: %v", got)
	}
}

// TestPurgaDeHuerfanosNoGeneraTombstone: una asistencia con el id de otro
// dispositivo se limpia LOCAL, sin propagar el borrado.
func TestPurgaDeHuerfanosNoGeneraTombstone(t *testing.T) {
	conn := nuevaBase(t)
	nuevoEstudiante(t, conn, 35, "0035")
	nuevaAsistencia(t, conn, 35, "2026-10-21", "P")

	// Fuera el control de FK: así se reproduce la fila que llegó de otro
	// equipo, apuntando a un id que en esta base no existe.
	if _, err := conn.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		t.Fatalf("desactivando las FK: %v", err)
	}
	nuevaAsistencia(t, conn, 47, "2026-10-21", "P")

	n, err := purgarAsistenciasHuerfanas(conn)
	if err != nil {
		t.Fatalf("purgando huérfanos: %v", err)
	}
	if n != 1 {
		t.Fatalf("filas purgadas: %d (esperado 1)", n)
	}
	if got := asistenciasDe(t, conn, "2026-10-21"); len(got) != 1 || got[35] != "P" {
		t.Fatalf("la purga se llevó una asistencia válida: %v", got)
	}

	dels, err := CollectPendingDeletions(conn)
	if err != nil {
		t.Fatalf("CollectPendingDeletions: %v", err)
	}
	for _, d := range dels {
		if d.Tabla == "asistencia" {
			t.Fatalf("la purga de huérfanos volvió a tombstonear una asistencia: %v", d.PK)
		}
	}
}

func toString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case nil:
		return ""
	default:
		return ""
	}
}
