package wiretest

// Shared deterministic sync session for the wire-contract fixtures.
//
// The SAME script runs twice: once against a real worker (capture, via
// `wrangler dev --local`) and once against the recorded responses (replay).
// The replay asserts the engine's requests are byte-for-byte the recorded
// ones, pinning the wire contract for the sync-kit split.
//
// Determinism needs three pins:
//   - the engine clock (`d1.NowSQLite`) and device-id generator,
//   - every seeded `updated_at` is an explicit constant,
//   - local mutations between syncs run as raw SQL (never `datetime('now')`).

import (
	"database/sql"
	"net/http"
	"path/filepath"
	"testing"

	d1 "github.com/Keimer92/Compass-Go/kit-d1/go/syncengine"
	"schooltracker/internal/db"
	"schooltracker/internal/syncschema"
)

const (
	// RelojFijo pins d1.NowSQLite for the whole session.
	RelojFijo = "2026-11-01 00:00:00"

	SchoolKey = "stp_fixture"
	DeviceA   = "dev-fixture-A"
	DeviceB   = "dev-fixture-B"
	// DeviceC is what the pinned generator returns (RestoreFromCloud
	// regenerates the device id before the full pull).
	DeviceC = "dev-fixture-C"

	// URL base del placeholder; el transporte la reescribe al worker real
	// (capture) o sirve respuestas grabadas (replay).
	workerPlaceholder = "http://fixture.worker"
)

// fijaPinos makes the engine's clock and device-id generator deterministic.
// Returns the restore function.
func fijaPinos(t *testing.T) func() {
	t.Helper()
	now, gen := d1.NowSQLite, d1.GenerateDeviceID
	d1.NowSQLite = func() string { return RelojFijo }
	d1.GenerateDeviceID = func() string { return DeviceC }
	return func() { d1.NowSQLite, d1.GenerateDeviceID = now, gen }
}

// nuevaBase abre una base local recién sembrada con valores fijos y la
// configura para el sync (sin tocar la red).
func nuevaBase(t *testing.T, deviceID string) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "school.db"))
	if err != nil {
		t.Fatalf("abriendo la base: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	if _, err := conn.Exec(SeedSQL); err != nil {
		t.Fatalf("sembrando la base: %v", err)
	}
	if err := d1.WriteConfig(conn, &d1.Config{
		WorkerURL: workerPlaceholder, SchoolKey: SchoolKey, DeviceID: deviceID,
	}); err != nil {
		t.Fatalf("escribiendo d1_config: %v", err)
	}
	return conn
}

// correrSesion ejecuta la sesión completa contra el transporte dado. El
// ORDEN de las llamadas es parte del contrato: capture y replay lo comparten.
func correrSesion(t *testing.T, rt http.RoundTripper) {
	t.Helper()
	defer fijaPinos(t)()
	reg := syncschema.Must()

	clientA := d1.NewClient(workerPlaceholder, SchoolKey)
	clientA.HTTP.Transport = rt
	clientB := d1.NewClient(workerPlaceholder, SchoolKey)
	clientB.HTTP.Transport = rt

	connA := nuevaBase(t, DeviceA)

	// Limpiar el namespace antes de nada: repetir la captura sobre la misma
	// D1 local da el mismo resultado (device_ids fijos no excluir filas
	// residuales).
	if _, err := d1.ResetRemote(connA, clientA); err != nil {
		t.Fatalf("ResetRemote inicial: %v", err)
	}
	if _, err := d1.Status(clientA); err != nil {
		t.Fatalf("/hello: %v", err)
	}
	if _, err := d1.RemoteStats(clientA); err != nil {
		t.Fatalf("/stats: %v", err)
	}
	// /usage se captura aparte: necesita la Analytics API de Cloudflare,
	// indisponible en la simulación local (su request es `{}` y no escribe).
	if _, err := d1.ReserveIDs(connA, clientA, map[string]int64{"estudiante": 10, "dia_sin_clases": 5}); err != nil {
		t.Fatalf("/ids: %v", err)
	}
	if _, err := d1.SyncAll(reg, connA, clientA, d1.Options{Source: "fixture"}, nil); err != nil {
		t.Fatalf("SyncAll A#1: %v", err)
	}

	// Cambios locales con marca de tiempo explícita (ver comentario cabecera).
	if _, err := connA.Exec(MutationSQL); err != nil {
		t.Fatalf("aplicando las mutaciones locales: %v", err)
	}
	if _, err := d1.SyncAll(reg, connA, clientA, d1.Options{Source: "fixture"}, nil); err != nil {
		t.Fatalf("SyncAll A#2: %v", err)
	}

	// Dispositivo B: empuja su base sembrada y su primer pull debe traer lo
	// que escribió A (filas ajenas + tombstones ajenos).
	connB := nuevaBase(t, DeviceB)
	if _, err := d1.SyncAll(reg, connB, clientB, d1.Options{Source: "fixture"}, nil); err != nil {
		t.Fatalf("SyncAll B#1: %v", err)
	}
	// Restauración autoritativa (regenera device id y hace pull total).
	if _, err := d1.RestoreFromCloud(reg, connB, clientB, nil); err != nil {
		t.Fatalf("RestoreFromCloud B: %v", err)
	}
	// Wipe del lado nube: pull-sonda total + push de tombstones por CloudPK.
	if _, err := d1.WipeRemote(reg, connB, clientB); err != nil {
		t.Fatalf("WipeRemote B: %v", err)
	}
	// Reset remoto (borra todo el namespace): el último para no vaciar la
	// base antes de las etapas que leen de la nube.
	if _, err := d1.ResetRemote(connA, clientA); err != nil {
		t.Fatalf("ResetRemote A: %v", err)
	}
}

// SeedSQL deja el namespace de tablas SIN FILA con updated_at de reloj de
// pared (las migraciones/seed de db.Open traen escalas, cortes y app_settings
// creados con datetime('now'), que romperían el byte-for-byte) y siembra las
// 22 tablas sincronizables con ids y updated_at fijos. El orden respeta las
// FKs.
const SeedSQL = `
PRAGMA foreign_keys = OFF;

DELETE FROM asistencia;
DELETE FROM nota;
DELETE FROM criterio;
DELETE FROM indicador;
DELETE FROM indicador_colegio_seccion_activo;
DELETE FROM estudiante_retirado;
DELETE FROM estudiante;
DELETE FROM grado_asignatura;
DELETE FROM colegio_asignatura;
DELETE FROM colegio_grado;
DELETE FROM configuracion_calificacion;
DELETE FROM multiplicador_calificacion;
DELETE FROM colegio_dias_asistencia;
DELETE FROM dia_sin_clases;
DELETE FROM instrumento_plantilla;
DELETE FROM app_settings;
DELETE FROM corte_evaluativo;
DELETE FROM asignatura;
DELETE FROM seccion;
DELETE FROM grado;
DELETE FROM colegio;
DELETE FROM ano_lectivo;

INSERT INTO ano_lectivo (id, nombre, activo, cualitativo, updated_at)
VALUES (1, '2026', 1, 0, '2026-10-20 08:00:00');
INSERT INTO corte_evaluativo (id, nombre, activo, cualitativo, updated_at)
VALUES (1, 'Corte 1', 1, 0, '2026-10-20 08:00:00');
INSERT INTO colegio (id, nombre, activo, cualitativo, orden, tipo, updated_at)
VALUES (1, 'Colegio F', 1, 0, 1, 'Primaria', '2026-10-20 08:00:00');
INSERT INTO asignatura (id, nombre, cualitativo, updated_at)
VALUES (1, 'Matemática', 0, '2026-10-20 08:00:00'),
       (2, 'Lengua', 1, '2026-10-20 08:00:00');
INSERT INTO grado (id, nombre, cualitativo, updated_at)
VALUES (1, '1er grado', 1, '2026-10-20 08:00:00');
INSERT INTO seccion (id, nombre, cualitativo, updated_at)
VALUES (1, 'A', 1, '2026-10-20 08:00:00');

INSERT INTO grado_asignatura (grado_id, asignatura_id, updated_at)
VALUES (1, 1, '2026-10-20 08:00:00'), (1, 2, '2026-10-20 08:00:00');
INSERT INTO colegio_asignatura (colegio_id, asignatura_id, updated_at)
VALUES (1, 1, '2026-10-20 08:00:00'), (1, 2, '2026-10-20 08:00:00');
INSERT INTO colegio_grado (colegio_id, grado_id, activo, cualitativo, updated_at)
VALUES (1, 1, 1, 1, '2026-10-20 08:00:00');

INSERT INTO indicador (id, grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id,
                       orden, descripcion, activo, instrumento, unidad_numero, updated_at)
VALUES (1, 1, 1, 1, 1, 1, 'Indicador 1', 1, '', 1, '2026-10-20 08:00:00'),
       (2, 1, 2, 1, 1, 1, 'Indicador 2', 1, '', 1, '2026-10-20 08:00:00');
INSERT INTO criterio (id, indicador_id, orden, descripcion, puntaje_maximo, updated_at)
VALUES (1, 1, 1, 'Criterio 1', 10, '2026-10-20 08:00:00'),
       (2, 2, 1, 'Criterio 2', 10, '2026-10-20 08:00:00');
INSERT INTO indicador_colegio_seccion_activo (colegio_id, seccion_id, indicador_id, activo, updated_at)
VALUES (1, 1, 1, 1, '2026-10-20 08:00:00');

INSERT INTO estudiante (id, nombre, codigo, codigo_base, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id, updated_at)
VALUES (1, 'Ana', 'COD-A', 'COD-A', 'F', 1, 1, 1, 1, '2026-10-20 08:00:00'),
       (2, 'Beto', 'COD-B', 'COD-B', 'M', 1, 1, 1, 1, '2026-10-20 08:00:00');
INSERT INTO estudiante_retirado (estudiante_id, fecha_retiro, motivo, updated_at)
VALUES (2, '2026-10-15', 'cambio de colegio', '2026-10-20 08:00:00');

INSERT INTO configuracion_calificacion (id, nombre, color, minimo, updated_at)
VALUES ('AA', 'Avanzado', '#22c55e', 90, '2026-10-20 08:00:00');
INSERT INTO multiplicador_calificacion (id, multiplicador, updated_at)
VALUES ('AA', 1.0, '2026-10-20 08:00:00');
INSERT INTO colegio_dias_asistencia (colegio_id, lunes, martes, miercoles, jueves, viernes, sabado, domingo, updated_at)
VALUES (1, 1, 1, 1, 1, 1, 0, 0, '2026-10-20 08:00:00');

INSERT INTO asistencia (id, estudiante_id, fecha, estado, observacion, updated_at)
VALUES (101, 1, '2026-10-20', 'P', NULL, '2026-10-20 08:00:00'),
       (102, 1, '2026-10-21', 'A', NULL, '2026-10-20 08:00:00'),
       (103, 2, '2026-10-20', 'P', NULL, '2026-12-31 23:59:59');
INSERT INTO nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id, valor, updated_at)
VALUES (1, 1, 1, 1, 15, '2026-10-20 08:00:00');

INSERT INTO dia_sin_clases (id, colegio_id, grado_id, seccion_id, fecha, descripcion, updated_at)
VALUES (1, 1, NULL, NULL, '2026-10-31', 'Dia festivo', '2026-10-20 08:00:00');
INSERT INTO instrumento_plantilla (id, nombre, tipo, definicion, updated_at)
VALUES (1, 'Plantilla 1', 'lista', '{"grid":true}', '2026-10-20 08:00:00');

INSERT INTO app_settings (key, value, updated_at)
VALUES ('k1', 'v1', '2026-10-20 08:00:00');

PRAGMA foreign_keys = ON;
`

// MutationSQL aplica los cambios locales que viajan en el segundo push:
// una asistencia modificada (futura, para probar el cursor), una borrada
// (tombstone por codigo), una alumna borrada (tombstone por codigo) y una
// nota tocada.
const MutationSQL = `
PRAGMA foreign_keys = OFF;

UPDATE asistencia SET estado = 'J', updated_at = '2027-01-05 10:00:00'
WHERE id = 101;

DELETE FROM asistencia WHERE id = 102;
INSERT INTO sync_pending_deletions_asistencia (estudiante_id, fecha, codigo)
VALUES (1, '2026-10-21', 'COD-A');

DELETE FROM estudiante_retirado WHERE estudiante_id = 2;
DELETE FROM nota WHERE estudiante_id = 2;
DELETE FROM estudiante WHERE id = 2;
INSERT INTO sync_pending_deletions_estudiante (codigo) VALUES ('COD-B');

INSERT INTO nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id, valor, updated_at)
VALUES (1, 2, 1, 2, 12, '2027-01-05 10:00:00');

PRAGMA foreign_keys = ON;
`
