package api_test

// Tests del motor de sincronización con Cloudflare D1.
//
// NO hay llamadas a la red real: se usa un `httptest.Server` que simula el
// worker (`/push`, `/pull`, `/reset`, `/ids`, `/hello`, `/stats`, `/usage`).
//
// Se prueba por el MISMO punto de entrada que usa el frontend
// (`api.Service.Call`), así que también se verifica el nombre exacto de los
// comandos y la forma de sus argumentos.

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"

	"schooltracker/internal/api"
	d1 "github.com/Keimer92/Compass-Go/kit-d1/go/syncengine"
	"schooltracker/internal/db"
	"schooltracker/internal/syncschema"
)

// ---------------------------------------------------------------------------
// Worker simulado
// ---------------------------------------------------------------------------

type fakeWorker struct {
	mu       sync.Mutex
	pushes   []map[string]any
	pulls    []map[string]any
	pushFail bool
	pullResp map[string]any
	server   *httptest.Server
}

func newFakeWorker(t *testing.T) *fakeWorker {
	t.Helper()
	w := &fakeWorker{
		pullResp: map[string]any{
			"rows":       map[string]any{},
			"deleted":    []any{},
			"serverTime": "2026-05-05 12:00:00",
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/push", w.handlePush)
	mux.HandleFunc("/pull", w.handlePull)
	mux.HandleFunc("/reset", func(rw http.ResponseWriter, _ *http.Request) {
		writeJSON(rw, 200, map[string]any{"ok": true, "borradas": 0})
	})
	mux.HandleFunc("/hello", func(rw http.ResponseWriter, _ *http.Request) {
		writeJSON(rw, 200, map[string]any{"ok": true, "databaseId": "fake"})
	})
	mux.HandleFunc("/stats", func(rw http.ResponseWriter, _ *http.Request) {
		writeJSON(rw, 200, map[string]any{"ok": true, "total": 0, "tombstones": 0, "porTabla": map[string]any{}})
	})
	mux.HandleFunc("/usage", func(rw http.ResponseWriter, _ *http.Request) {
		writeJSON(rw, 200, map[string]any{"ok": true, "rowsWritten": 0})
	})
	mux.HandleFunc("/ids", func(rw http.ResponseWriter, _ *http.Request) {
		writeJSON(rw, 200, map[string]any{"ok": true, "blocks": map[string]any{}})
	})
	w.server = httptest.NewServer(mux)
	t.Cleanup(w.server.Close)
	return w
}

func (w *fakeWorker) handlePush(rw http.ResponseWriter, r *http.Request) {
	body := map[string]any{}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	_ = dec.Decode(&body)

	w.mu.Lock()
	w.pushes = append(w.pushes, body)
	fail := w.pushFail
	w.mu.Unlock()

	if fail {
		writeJSON(rw, 500, map[string]any{"ok": false, "error": "cuota diaria de D1 agotada"})
		return
	}

	applied := map[string]any{}
	if data, ok := body["data"].(map[string]any); ok {
		for tabla, filas := range data {
			if lista, ok := filas.([]any); ok {
				applied[tabla] = len(lista)
			}
		}
	}
	writeJSON(rw, 200, map[string]any{"ok": true, "applied": applied})
}

func (w *fakeWorker) handlePull(rw http.ResponseWriter, r *http.Request) {
	body := map[string]any{}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	_ = dec.Decode(&body)

	w.mu.Lock()
	w.pulls = append(w.pulls, body)
	resp := w.pullResp
	w.mu.Unlock()

	writeJSON(rw, 200, resp)
}

func (w *fakeWorker) setPull(resp map[string]any) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pullResp = resp
}

func (w *fakeWorker) failPush(v bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pushFail = v
}

func (w *fakeWorker) pushCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.pushes)
}

func (w *fakeWorker) pullCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.pulls)
}

func (w *fakeWorker) lastPush() map[string]any {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.pushes) == 0 {
		return nil
	}
	return w.pushes[len(w.pushes)-1]
}

func writeJSON(rw http.ResponseWriter, status int, body any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	_ = json.NewEncoder(rw).Encode(body)
}

// ---------------------------------------------------------------------------
// Utilidades
// ---------------------------------------------------------------------------

// nuevoEntorno crea una base temporal, la conecta como base por defecto y
// devuelve el despachador de comandos con D1 configurado contra el worker
// simulado.
func nuevoEntorno(t *testing.T, worker *fakeWorker) (*sql.DB, *api.Service) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "school.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	db.SetDefaultConn(conn)

	svc := api.New()
	if _, err := svc.Call(api.Request{
		Command: "d1_save_config",
		Args:    map[string]any{"workerUrl": worker.server.URL, "schoolKey": "clave-de-prueba"},
	}); err != nil {
		t.Fatalf("d1_save_config: %v", err)
	}
	return conn, svc
}

func llamar(t *testing.T, svc *api.Service, command string, args map[string]any) any {
	t.Helper()
	if args == nil {
		args = map[string]any{}
	}
	out, err := svc.Call(api.Request{Command: command, Args: args})
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return out
}

func deviceID(t *testing.T, conn *sql.DB) string {
	t.Helper()
	var id string
	if err := conn.QueryRow("SELECT device_id FROM d1_config WHERE id = 1").Scan(&id); err != nil {
		t.Fatalf("leyendo device_id: %v", err)
	}
	return id
}

func cursor(t *testing.T, conn *sql.DB, columna string) any {
	t.Helper()
	var v any
	if err := conn.QueryRow("SELECT " + columna + " FROM d1_config WHERE id = 1").Scan(&v); err != nil {
		t.Fatalf("leyendo %s: %v", columna, err)
	}
	return v
}

// filasDelPush devuelve las filas de una tabla dentro del `data` del push.
func filasDelPush(t *testing.T, push map[string]any, tabla string) []any {
	t.Helper()
	if push == nil {
		return nil
	}
	data, ok := push["data"].(map[string]any)
	if !ok {
		return nil
	}
	arr, _ := data[tabla].([]any)
	return arr
}

// ---------------------------------------------------------------------------
// 0. Todos los comandos de D1 están registrados (el frontend los invoca por
//    nombre: un typo aquí rompe la nube silenciosamente).
// ---------------------------------------------------------------------------

func TestD1ComandosRegistrados(t *testing.T) {
	svc := api.New()
	registrados := map[string]bool{}
	for _, c := range svc.Commands() {
		registrados[c] = true
	}
	for _, c := range []string{
		"d1_get_config", "d1_save_config", "d1_clear_config", "d1_reset_device_id",
		"d1_push_en_espera", "d1_remote_stats", "d1_daily_usage", "d1_status",
		"d1_sync_all", "d1_wipe_remote", "d1_reset_remote", "d1_restore_from_cloud",
		"d1_reserve_ids", "contar_filas_sincronizables",
		"d1_configure_background_sync", "d1_take_background_sync_changes",
	} {
		if !registrados[c] {
			t.Errorf("el comando %q no está registrado", c)
		}
	}
}

func TestD1BackgroundSyncCommandsAreSafeOutsideAndroid(t *testing.T) {
	svc := api.New()
	if _, err := svc.Call(api.Request{
		Command: "d1_configure_background_sync",
		Args:    map[string]any{"enabled": true},
	}); err != nil {
		t.Fatalf("configuring background sync on desktop: %v", err)
	}

	result, err := svc.Call(api.Request{Command: "d1_take_background_sync_changes"})
	if err != nil {
		t.Fatalf("reading background sync marker on desktop: %v", err)
	}
	if result != false {
		t.Fatalf("expected no background marker on desktop, got %v", result)
	}
}

// ---------------------------------------------------------------------------
// 1. Anti-rebote: el push NO manda lo que el pull anterior acaba de traer
// ---------------------------------------------------------------------------

func TestD1AntiReboteNoReenviaLasFilasPulladas(t *testing.T) {
	worker := newFakeWorker(t)
	conn, svc := nuevoEntorno(t, worker)

	// El pull trae una fila con `updated_at` en el FUTURO (reloj torcido):
	// sin la memoria anti-rebote, esa fila se re-mandaría en cada sync.
	worker.setPull(map[string]any{
		"rows": map[string]any{
			"app_settings": []any{
				map[string]any{
					"key":        "main",
					"value":      `{"tema":"oscuro"}`,
					"updated_at": "2099-01-01 00:00:00",
				},
			},
		},
		"deleted":    []any{},
		"serverTime": "2026-05-05 12:00:00",
	})

	res := llamar(t, svc, "d1_sync_all", map[string]any{"source": "test"})
	sinc, ok := res.(*d1.Result)
	if !ok {
		t.Fatalf("d1_sync_all devolvió %T", res)
	}
	if !sinc.OK {
		t.Fatal("el sync no debería haber fallado")
	}
	if sinc.Pulled["app_settings"] != 1 {
		t.Fatalf("el pull no aplicó la fila: %+v", sinc.Pulled)
	}

	// La fila quedó local con el sello remoto.
	var valor, updatedAt string
	if err := conn.QueryRow("SELECT value, updated_at FROM app_settings WHERE key = 'main'").
		Scan(&valor, &updatedAt); err != nil {
		t.Fatalf("leyendo app_settings: %v", err)
	}
	if valor != `{"tema":"oscuro"}` {
		t.Fatalf("la fila del pull no se aplicó: %q", valor)
	}
	if updatedAt != "2099-01-01 00:00:00" {
		t.Fatalf("updated_at local = %q (esperado el remoto)", updatedAt)
	}

	// ── Segundo sync: la fila (futura) NO debe volver a empujarse ──
	// Se agrega una fila local futura para que el push tenga algo que mandar:
	// así se verifica que la fila pulled queda EXCLUIDA y no que no había nada.
	if _, err := conn.Exec(
		"INSERT INTO ano_lectivo (nombre, updated_at) VALUES ('2099', '2099-02-02 00:00:00')",
	); err != nil {
		t.Fatalf("insertando año lectivo: %v", err)
	}
	pushesAntes := worker.pushCount()
	llamar(t, svc, "d1_sync_all", map[string]any{"source": "test"})
	if worker.pushCount() != pushesAntes+1 {
		t.Fatalf("el segundo sync no hizo push (%d pushes): el test no probaría nada",
			worker.pushCount())
	}
	push := worker.lastPush()
	filas := filasDelPush(t, push, "app_settings")
	for _, f := range filas {
		m, _ := f.(map[string]any)
		if m != nil && m["key"] == "main" {
			t.Fatalf("el push re-envió la fila recién pulled: %+v", m)
		}
	}
	// La fila local sí se mandó (el push no está vacío).
	if len(filasDelPush(t, push, "ano_lectivo")) == 0 {
		t.Fatal("el push no mandó la fila local nueva")
	}
}

// ---------------------------------------------------------------------------
// 2. Freno de reintentos: solo pull, el cursor NO avanza, los borrados NO se
//    limpian
// ---------------------------------------------------------------------------

func TestD1FrenoDeReintentosHaceSoloPull(t *testing.T) {
	worker := newFakeWorker(t)
	conn, svc := nuevoEntorno(t, worker)

	// Un borrado pendiente que NO se debe perder.
	if _, err := conn.Exec(
		"INSERT INTO sync_pending_deletions (tabla, registro_id) VALUES ('colegio', 7)",
	); err != nil {
		t.Fatalf("insertando tombstone: %v", err)
	}

	// El push falla (cuota agotada).
	worker.failPush(true)
	if _, err := svc.Call(api.Request{
		Command: "d1_sync_all",
		Args:    map[string]any{"source": "test"},
	}); err == nil {
		t.Fatal("el sync debió fallar con el push caído")
	}

	// El freno quedó armado.
	var failCount int64
	if err := conn.QueryRow("SELECT push_fail_count FROM d1_config WHERE id = 1").Scan(&failCount); err != nil {
		t.Fatalf("leyendo push_fail_count: %v", err)
	}
	if failCount < 1 {
		t.Fatalf("push_fail_count = %d (esperado >= 1)", failCount)
	}
	esperando := llamar(t, svc, "d1_push_en_espera", nil)
	if esperando != true {
		t.Fatalf("d1_push_en_espera = %v (esperado true)", esperando)
	}
	// El cursor de push NO advanced (el push no llegó a la nube).
	if c := cursor(t, conn, "last_push_sync"); c != nil {
		t.Fatalf("last_push_sync = %v (esperado NULL: el push falló)", c)
	}

	// ── El sync siguiente: solo pull ──
	worker.failPush(false)
	pushesAntes := worker.pushCount()
	pullsAntes := worker.pullCount()
	llamar(t, svc, "d1_sync_all", map[string]any{"source": "test"})

	if worker.pushCount() != pushesAntes {
		t.Fatalf("el sync hizo push con el freno armado (%d pushes)", worker.pushCount())
	}
	if worker.pullCount() != pullsAntes+1 {
		t.Fatalf("el sync no hizo pull (%d pulls)", worker.pullCount())
	}
	// El cursor de push sigue intacto.
	if c := cursor(t, conn, "last_push_sync"); c != nil {
		t.Fatalf("last_push_sync = %v (esperado NULL)", c)
	}
	// Los borrados pendientes NO se limpiaron.
	var pendientes int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM sync_pending_deletions").Scan(&pendientes); err != nil {
		t.Fatalf("contando pendientes: %v", err)
	}
	if pendientes != 1 {
		t.Fatalf("los borrados pendientes se perdieron (%d filas)", pendientes)
	}
}

// ---------------------------------------------------------------------------
// 3. force=true ignora el freno
// ---------------------------------------------------------------------------

func TestD1ForceIgnoraElFrenoDeReintentos(t *testing.T) {
	worker := newFakeWorker(t)
	conn, svc := nuevoEntorno(t, worker)

	if _, err := conn.Exec(
		"INSERT INTO sync_pending_deletions (tabla, registro_id) VALUES ('colegio', 7)",
	); err != nil {
		t.Fatalf("insertando tombstone: %v", err)
	}

	worker.failPush(true)
	if _, err := svc.Call(api.Request{
		Command: "d1_sync_all",
		Args:    map[string]any{"source": "test"},
	}); err == nil {
		t.Fatal("el sync debió fallar con el push caído")
	}
	worker.failPush(false)

	pushesAntes := worker.pushCount()
	res := llamar(t, svc, "d1_sync_all", map[string]any{"source": "manual", "force": true})
	if worker.pushCount() != pushesAntes+1 {
		t.Fatalf("con force=true no hubo push (%d pushes)", worker.pushCount())
	}
	sinc, _ := res.(*d1.Result)
	if sinc == nil || sinc.PushOmitido {
		t.Fatalf("con force=true el push no debería estar omitido: %+v", res)
	}
	// El push sí se hizo → los borrados pendientes se confirman.
	var pendientes int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM sync_pending_deletions").Scan(&pendientes); err != nil {
		t.Fatalf("contando pendientes: %v", err)
	}
	if pendientes != 0 {
		t.Fatalf("los borrados pendientes no se limpiaron tras un push OK (%d)", pendientes)
	}
	// Y el cursor de push YA avanzó (el push sí llegó a la nube).
	if c := cursor(t, conn, "last_push_sync"); c == nil {
		t.Fatal("last_push_sync quedó en NULL tras un push exitoso")
	}
}

// ---------------------------------------------------------------------------
// 4. d1_reset_device_id NO toca last_push_sync
// ---------------------------------------------------------------------------

func TestD1ResetDeviceIDNoTocaLastPushSync(t *testing.T) {
	worker := newFakeWorker(t)
	conn, svc := nuevoEntorno(t, worker)

	if _, err := conn.Exec(
		"UPDATE d1_config SET last_push_sync = '2026-03-03 10:00:00', last_sync = '2026-03-03 11:00:00' WHERE id = 1",
	); err != nil {
		t.Fatalf("preparando cursores: %v", err)
	}
	antes := deviceID(t, conn)

	nuevo := llamar(t, svc, "d1_reset_device_id", nil)
	nuevoID, ok := nuevo.(string)
	if !ok || nuevoID == "" {
		t.Fatalf("d1_reset_device_id devolvió %T (%v)", nuevo, nuevo)
	}
	if nuevoID == antes {
		t.Fatal("el device_id no cambió")
	}
	// last_push_sync INTACTO (si se anulara, el siguiente push mandaría TODO
	// y se agotaría la cuota diaria de D1).
	var pushSync any
	if err := conn.QueryRow("SELECT last_push_sync FROM d1_config WHERE id = 1").Scan(&pushSync); err != nil {
		t.Fatalf("leyendo last_push_sync: %v", err)
	}
	if pushSync != "2026-03-03 10:00:00" {
		t.Fatalf("last_push_sync = %v (esperado '2026-03-03 10:00:00', NO debe tocarse)", pushSync)
	}
	// last_sync sí se anula (reconciliación).
	var lastSync any
	if err := conn.QueryRow("SELECT last_sync FROM d1_config WHERE id = 1").Scan(&lastSync); err != nil {
		t.Fatalf("leyendo last_sync: %v", err)
	}
	if lastSync != nil {
		t.Fatalf("last_sync = %v (esperado NULL)", lastSync)
	}
}

// ---------------------------------------------------------------------------
// 5. El pull aplica filas y borra las marcadas en `deleted` de OTRO device
// ---------------------------------------------------------------------------

func TestD1PullAplicaFilasYBorraLosDeOtroDevice(t *testing.T) {
	worker := newFakeWorker(t)
	conn, svc := nuevoEntorno(t, worker)

	// Dos estudiantes locales (con sus catálogos, por las FK).
	for _, q := range []string{
		"INSERT INTO ano_lectivo (nombre) VALUES ('2026')",
		"INSERT INTO grado (nombre) VALUES ('1er grado')",
		"INSERT INTO seccion (nombre) VALUES ('A')",
		"INSERT INTO colegio (nombre) VALUES ('Colegio Local')",
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	for i, codigo := range []string{"LOC-1", "LOC-2"} {
		if _, err := conn.Exec(
			"INSERT INTO estudiante (nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id, updated_at) "+
				"VALUES (?, ?, 'M', 1, 1, 1, 1, datetime('now'))",
			fmt.Sprintf("Local %d", i+1), codigo,
		); err != nil {
			t.Fatalf("insertando estudiante: %v", err)
		}
	}
	var id1, id2 int64
	if err := conn.QueryRow("SELECT id FROM estudiante WHERE codigo = 'LOC-1'").Scan(&id1); err != nil {
		t.Fatalf("leyendo id: %v", err)
	}
	if err := conn.QueryRow("SELECT id FROM estudiante WHERE codigo = 'LOC-2'").Scan(&id2); err != nil {
		t.Fatalf("leyendo id: %v", err)
	}

	mio := deviceID(t, conn)

	worker.setPull(map[string]any{
		"rows": map[string]any{
			"colegio": []any{
				map[string]any{
					"id": 5, "nombre": "Colegio Remoto", "activo": 1, "cualitativo": 0,
					"orden": 0, "tipo": "Primaria", "updated_at": "2026-05-05 11:00:00",
				},
			},
		},
		"deleted": []any{
			// De OTRO device: se aplica.
			// El tombstone de un estudiante viaja por su CODIGO (clave de
			// negocio), no por su id local: los ids divergen entre dispositivos.
			map[string]any{"tabla": "estudiante", "pk": []any{"LOC-1"}, "device_id": "otro-device"},
			// Propio: se IGNORA.
			map[string]any{"tabla": "estudiante", "pk": []any{"LOC-2"}, "device_id": mio},
		},
		"serverTime": "2026-05-05 12:00:00",
	})

	res := llamar(t, svc, "d1_sync_all", map[string]any{"source": "test"})
	sinc, _ := res.(*d1.Result)
	if sinc == nil {
		t.Fatalf("d1_sync_all devolvió %T", res)
	}
	if sinc.Pulled["colegio"] != 1 {
		t.Fatalf("la fila del pull no se aplicó: %+v", sinc.Pulled)
	}
	if sinc.DeletedApplied != 1 {
		t.Fatalf("deletedApplied = %d (esperado 1: solo el de otro device)", sinc.DeletedApplied)
	}

	// El colegio remoto existe (upsert por clave de negocio).
	var nombre string
	if err := conn.QueryRow("SELECT nombre FROM colegio WHERE nombre = 'Colegio Remoto'").Scan(&nombre); err != nil {
		t.Fatalf("el colegio del pull no se aplicó: %v", err)
	}
	// El estudiante del tombstone de otro device se borró.
	var n int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM estudiante WHERE codigo = 'LOC-1'").Scan(&n); err != nil {
		t.Fatalf("contando: %v", err)
	}
	if n != 0 {
		t.Fatal("el tombstone de otro device no se aplicó")
	}
	// El del propio device NO se borró.
	if err := conn.QueryRow("SELECT COUNT(*) FROM estudiante WHERE codigo = 'LOC-2'").Scan(&n); err != nil {
		t.Fatalf("contando: %v", err)
	}
	if n != 1 {
		t.Fatal("se aplicó un tombstone del propio device (no debe)")
	}
	_ = id1
	_ = id2
}

// ---------------------------------------------------------------------------
// 7. d1_reset_remote: borra filas y tombstones, y anula los cursores
// ---------------------------------------------------------------------------

func TestD1ResetRemoteAnulaLosCursores(t *testing.T) {
	worker := newFakeWorker(t)
	conn, svc := nuevoEntorno(t, worker)

	if _, err := conn.Exec(
		"UPDATE d1_config SET last_sync = '2026-03-03 11:00:00', last_push_sync = '2026-03-03 10:00:00' WHERE id = 1",
	); err != nil {
		t.Fatalf("preparando cursores: %v", err)
	}

	res := llamar(t, svc, "d1_reset_remote", nil)
	m, ok := res.(map[string]any)
	if !ok || m["ok"] != true {
		t.Fatalf("d1_reset_remote devolvió %#v", res)
	}
	if c := cursor(t, conn, "last_sync"); c != nil {
		t.Fatalf("last_sync = %v (esperado NULL)", c)
	}
	if c := cursor(t, conn, "last_push_sync"); c != nil {
		t.Fatalf("last_push_sync = %v (esperado NULL)", c)
	}
}

// ---------------------------------------------------------------------------
// 8. d1_wipe_remote: pull-sonda + tombstones por lotes
// ---------------------------------------------------------------------------

func TestD1WipeRemoteMandaTombstones(t *testing.T) {
	worker := newFakeWorker(t)
	conn, svc := nuevoEntorno(t, worker)

	// La nube "tiene" 3 filas (la sonda las ve todas).
	worker.setPull(map[string]any{
		"rows": map[string]any{
			"colegio": []any{
				map[string]any{"id": 1, "nombre": "C1", "updated_at": "2026-05-05 11:00:00"},
				map[string]any{"id": 2, "nombre": "C2", "updated_at": "2026-05-05 11:00:00"},
			},
			"app_settings": []any{
				map[string]any{"key": "main", "value": "{}", "updated_at": "2026-05-05 11:00:00"},
			},
		},
		"deleted":    []any{},
		"serverTime": "2026-05-05 12:00:00",
	})

	res := llamar(t, svc, "d1_wipe_remote", nil)
	m, ok := res.(map[string]any)
	if !ok || m["ok"] != true {
		t.Fatalf("d1_wipe_remote devolvió %#v", res)
	}
	if m["deleted"] != 3 {
		t.Fatalf("deleted = %v (esperado 3)", m["deleted"])
	}

	// El push lleva los tombstones de las 3 filas (con la PK canónica).
	push := worker.lastPush()
	dels, _ := push["deletions"].([]any)
	if len(dels) != 3 {
		t.Fatalf("el push mandó %d tombstones (esperados 3)", len(dels))
	}
	vistos := map[string]bool{}
	for _, d := range dels {
		dm, _ := d.(map[string]any)
		tabla, _ := dm["tabla"].(string)
		pk, _ := dm["pk"].([]any)
		vistos[fmt.Sprintf("%s:%v", tabla, pk)] = true
	}
	if !vistos["colegio:[1]"] || !vistos["colegio:[2]"] || !vistos["app_settings:[main]"] {
		t.Fatalf("faltan tombstones: %v", vistos)
	}

	// Los cursores quedan en NULL (el próximo sync es push+pull completos).
	if c := cursor(t, conn, "last_sync"); c != nil {
		t.Fatalf("last_sync = %v (esperado NULL)", c)
	}
	if c := cursor(t, conn, "last_push_sync"); c != nil {
		t.Fatalf("last_push_sync = %v (esperado NULL)", c)
	}
}

// ---------------------------------------------------------------------------
// 9. d1_restore_from_cloud: la nube pasa a ser la fuente de verdad
// ---------------------------------------------------------------------------

func TestD1RestoreFromCloudReinsertaConservandoLosIDsRemotos(t *testing.T) {
	worker := newFakeWorker(t)
	conn, svc := nuevoEntorno(t, worker)

	// Dato local que el restore debe BORRAR.
	if _, err := conn.Exec("INSERT INTO colegio (nombre) VALUES ('Colegio Local')"); err != nil {
		t.Fatalf("insertando colegio local: %v", err)
	}
	deviceAntes := deviceID(t, conn)

	worker.setPull(map[string]any{
		"rows": map[string]any{
			"colegio": []any{
				map[string]any{
					"id": 42, "nombre": "Colegio Nube", "activo": 1, "cualitativo": 0,
					"orden": 0, "tipo": "Primaria", "updated_at": "2026-05-05 11:00:00",
				},
			},
		},
		"deleted":    []any{},
		"serverTime": "2026-05-05 12:00:00",
	})

	res := llamar(t, svc, "d1_restore_from_cloud", nil)
	m, ok := res.(map[string]any)
	if !ok || m["ok"] != true {
		t.Fatalf("d1_restore_from_cloud devolvió %#v", res)
	}

	// El device_id se regeneró (si no, el worker excluiría sus propias filas).
	if deviceID(t, conn) == deviceAntes {
		t.Fatal("el restore no regeneró el device_id")
	}

	// La tabla local quedó con SOLO la fila de la nube, y con el id remoto.
	var id int64
	var nombre string
	if err := conn.QueryRow("SELECT id, nombre FROM colegio").Scan(&id, &nombre); err != nil {
		t.Fatalf("leyendo colegio: %v", err)
	}
	if id != 42 || nombre != "Colegio Nube" {
		t.Fatalf("colegio = (%d, %q) (esperado 42, Colegio Nube)", id, nombre)
	}
	var n int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM colegio").Scan(&n); err != nil {
		t.Fatalf("contando colegios: %v", err)
	}
	if n != 1 {
		t.Fatalf("quedaron %d colegios (esperado 1: el restore borra lo local)", n)
	}
}

// ---------------------------------------------------------------------------
// 6. contar_filas_sincronizables cuenta las 22 tablas
// ---------------------------------------------------------------------------

func TestD1ContarFilasSincronizables(t *testing.T) {
	worker := newFakeWorker(t)
	conn, svc := nuevoEntorno(t, worker)

	tablas := syncschema.Must().Tables()
	if len(tablas) != 22 {
		t.Fatalf("la lista de tablas tiene %d entradas (esperadas 22)", len(tablas))
	}

	base := llamar(t, svc, "contar_filas_sincronizables", nil)
	baseN, ok := base.(int64)
	if !ok {
		t.Fatalf("contar_filas_sincronizables devolvió %T", base)
	}

	// Una fila por cada tabla sincronizable.
	if _, err := conn.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		t.Fatalf("PRAGMA: %v", err)
	}
	inserts := []string{
		"INSERT INTO ano_lectivo (nombre) VALUES ('A1')",
		"INSERT INTO corte_evaluativo (nombre) VALUES ('A2')",
		"INSERT INTO colegio (nombre) VALUES ('A3')",
		"INSERT INTO asignatura (nombre) VALUES ('A4')",
		"INSERT INTO grado (nombre) VALUES ('A5')",
		"INSERT INTO seccion (nombre) VALUES ('A6')",
		"INSERT INTO grado_asignatura (grado_id, asignatura_id) VALUES (1, 1)",
		"INSERT INTO colegio_asignatura (colegio_id, asignatura_id) VALUES (1, 1)",
		"INSERT INTO colegio_grado (colegio_id, grado_id) VALUES (1, 1)",
		"INSERT INTO indicador (grado_id, asignatura_id, corte_evaluativo_id, orden) VALUES (1, 1, 1, 1)",
		"INSERT INTO criterio (indicador_id, orden, puntaje_maximo) VALUES (1, 1, 10)",
		"INSERT INTO indicador_colegio_seccion_activo (colegio_id, seccion_id, indicador_id) VALUES (1, 1, 1)",
		"INSERT INTO estudiante (nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id) VALUES ('E', 'C1', 'M', 1, 1, 1, 1)",
		"INSERT INTO configuracion_calificacion (id, nombre, color, minimo) VALUES ('X1', 'N', '#fff', 0)",
		"INSERT INTO multiplicador_calificacion (id, multiplicador) VALUES ('M1', 1.0)",
		"INSERT INTO colegio_dias_asistencia (colegio_id) VALUES (1)",
		"INSERT INTO asistencia (estudiante_id, fecha, estado) VALUES (1, '2026-01-05', 'P')",
		"INSERT INTO nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id, valor) VALUES (1, 1, 1, 1, 5)",
		"INSERT INTO dia_sin_clases (colegio_id, fecha) VALUES (1, '2026-01-05')",
		"INSERT INTO instrumento_plantilla (nombre) VALUES ('P1')",
		"INSERT INTO estudiante_retirado (estudiante_id, fecha_retiro) VALUES (1, '2026-01-05')",
		"INSERT INTO app_settings (key) VALUES ('k1')",
	}
	if len(inserts) != len(tablas) {
		t.Fatalf("el fixture tiene %d inserts y hay %d tablas", len(inserts), len(tablas))
	}
	for _, q := range inserts {
		if _, err := conn.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	total := llamar(t, svc, "contar_filas_sincronizables", nil)
	totalN, ok := total.(int64)
	if !ok {
		t.Fatalf("contar_filas_sincronizables devolvió %T", total)
	}
	if totalN != baseN+22 {
		t.Fatalf("contar_filas_sincronizables = %d (esperado %d = base + 22)", totalN, baseN+22)
	}
}
