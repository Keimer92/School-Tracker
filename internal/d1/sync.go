package d1

// Motor de sincronización: cursores, freno de reintentos, push, pull y apply.
//
// Transcripción de `src-tauri/src/d1.rs`.
//
// ⚠️ LA CUOTA DE D1 ES EL RECURSO MÁS ESCASO: el plan gratis da 100.000 filas
// escritas/día y un push completo son ~8.000. Por eso:
//
//   - `last_push_sync` (cursor LOCAL del push) NUNCA se anula sin un motivo
//     claro (identidad / reconciliación / recuperación real);
//   - si el push falla, el cursor NO avanza (si avanzara, los cambios locales
//     que nunca llegaron a la nube quedarían marcados como subidos → pérdida
//     silenciosa);
//   - los borrados pendientes NO se limpian si el push fue omitido.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Config es la configuración D1 (tabla `d1_config`, una sola fila).
//
// Los nombres JSON son los de Rust con `#[serde(rename_all = "camelCase")]`.
type Config struct {
	WorkerURL string `json:"workerUrl"`
	SchoolKey string `json:"schoolKey"`
	DeviceID  string `json:"deviceId"`
	// LastSync es el cursor del PULL: hora del SERVIDOR (autoritativo).
	LastSync *string `json:"lastSync"`
	// LastPushSync es el cursor del PUSH: hora LOCAL.
	LastPushSync *string `json:"lastPushSync"`
}

// ReadConfig lee la configuración; nil si no hay fila.
func ReadConfig(conn *sql.DB) (*Config, error) {
	var (
		cfg       Config
		lastSync  sql.NullString
		lastPush  sql.NullString
		workerURL string
		schoolKey string
		deviceID  string
	)
	err := conn.QueryRow(
		"SELECT worker_url, school_key, device_id, last_sync, last_push_sync FROM d1_config WHERE id = 1",
	).Scan(&workerURL, &schoolKey, &deviceID, &lastSync, &lastPush)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	cfg.WorkerURL = workerURL
	cfg.SchoolKey = schoolKey
	cfg.DeviceID = deviceID
	if lastSync.Valid {
		v := lastSync.String
		cfg.LastSync = &v
	}
	if lastPush.Valid {
		v := lastPush.String
		cfg.LastPushSync = &v
	}
	return &cfg, nil
}

// WriteConfig guarda la configuración (upsert de la fila id = 1).
func WriteConfig(conn *sql.DB, cfg *Config) error {
	var lastSync, lastPush any
	if cfg.LastSync != nil {
		lastSync = *cfg.LastSync
	}
	if cfg.LastPushSync != nil {
		lastPush = *cfg.LastPushSync
	}
	_, err := conn.Exec(
		"INSERT INTO d1_config (id, worker_url, school_key, device_id, last_sync, last_push_sync, updated_at) "+
			"VALUES (1, ?1, ?2, ?3, ?4, ?5, datetime('now')) "+
			"ON CONFLICT(id) DO UPDATE SET worker_url = ?1, school_key = ?2, device_id = ?3, "+
			"last_sync = ?4, last_push_sync = ?5, updated_at = datetime('now')",
		cfg.WorkerURL, cfg.SchoolKey, cfg.DeviceID, lastSync, lastPush,
	)
	return err
}

// GenerateDeviceID genera un identificador de dispositivo nuevo.
//
// Espejo de `generate_device_id` del Rust.
func GenerateDeviceID() string {
	now := time.Now()
	return fmt.Sprintf("dev-%d-%x", now.UnixMilli(), now.UnixNano())
}

// NowSQLite es la hora local en formato SQLite ("YYYY-MM-DD HH:MM:SS").
func NowSQLite() string {
	return time.Now().UTC().Format("2006-01-02 15:04:05")
}

// PushBackoffMin son los minutos de espera entre reintentos de push.
//
// El último valor es el tope: a partir de ahí se espera 4 h entre intentos.
var PushBackoffMin = []int64{5, 15, 30, 60, 120, 240}

// PushEnEspera dice si el freno de reintentos está armado y cuánto falta.
//
// Devuelve ("", false) si no hay freno.
func PushEnEspera(conn *sql.DB) (string, bool) {
	var hasta sql.NullString
	if err := conn.QueryRow("SELECT push_retry_after FROM d1_config WHERE id = 1").Scan(&hasta); err != nil {
		return "", false
	}
	if !hasta.Valid || hasta.String == "" {
		return "", false
	}
	var minutos int64
	if err := conn.QueryRow(
		"SELECT CAST((julianday(?1) - julianday('now')) * 24 * 60 AS INTEGER)", hasta.String,
	).Scan(&minutos); err != nil {
		return "", false
	}
	if minutos > 0 {
		return fmt.Sprintf("%d min", minutos), true
	}
	return "", false
}

// RegistrarPushFallido sube el contador de fallos y rearma el freno.
func RegistrarPushFallido(conn *sql.DB, motivo string) error {
	var prev int64
	_ = conn.QueryRow("SELECT COALESCE(push_fail_count, 0) FROM d1_config WHERE id = 1").Scan(&prev)
	n := prev + 1
	idx := n - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= int64(len(PushBackoffMin)) {
		idx = int64(len(PushBackoffMin)) - 1
	}
	minutos := PushBackoffMin[idx]
	_, err := conn.Exec(
		"UPDATE d1_config SET push_fail_count = ?1, push_retry_after = datetime('now', ?2), "+
			"updated_at = datetime('now') WHERE id = 1",
		n, fmt.Sprintf("+%d minutes", minutos),
	)
	return err
}

// LimpiarPushFallidos limpia el freno (push o sync bien aplicado).
func LimpiarPushFallidos(exec execer) {
	_, _ = exec.Exec("UPDATE d1_config SET push_fail_count = 0, push_retry_after = NULL WHERE id = 1")
}

// ---------------------------------------------------------------------------
// El sync
// ---------------------------------------------------------------------------

// Emitter manda un evento al frontend (p. ej. el progreso del sync).
type Emitter func(name string, data any)

// Options son las opciones de `d1_sync_all`.
type Options struct {
	// Source es el origen del sync (para diagnóstico).
	Source string
	// Full ignora los cursores y manda toda la base (cambio de cuenta,
	// importación de un .db). Es el ÚNICO motivo que justifica un push
	// completo.
	Full bool
	// Force ignora el freno de reintentos: lo usan los botones manuales del
	// usuario. NUNCA se pasa en un trigger automático.
	Force bool
}

// Result es el resultado de `d1_sync_all` (mismos campos que el Rust).
type Result struct {
	OK             bool           `json:"ok"`
	Pushed         map[string]int `json:"pushed"`
	PushOmitido    bool           `json:"pushOmitido"`
	Pulled         map[string]int `json:"pulled"`
	DeletedApplied int64          `json:"deletedApplied"`
	LastSync       string         `json:"lastSync"`
}

// SyncAll: sync bilateral (push de lo local + pull de la nube + apply).
var syncAllMu sync.Mutex

func SyncAll(conn *sql.DB, client *Client, opts Options, emit Emitter) (*Result, error) {
	syncAllMu.Lock()
	defer syncAllMu.Unlock()

	nowEpoch := time.Now().Unix()

	// ── Fase local ─────────────────────────────────────────────────────────
	cfg, err := ReadConfig(conn)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, errors.New("D1 no está configurado")
	}

	// Anti re-relevo: recordar filas recién PULLADAS para no volver a
	// pushearlas mientras no se modifiquen localmente. Corte elástico: sin
	// esta memoria, filas con updated_at "a futuro" (relojes torcidos) eran
	// re-enviadas por cada dispositivo y revertaban cambios ajenos.
	if _, err := conn.Exec(
		"CREATE TABLE IF NOT EXISTS sync_recent_pulls (" +
			"tabla TEXT NOT NULL, pk TEXT NOT NULL, updated_at TEXT NOT NULL, ts INTEGER NOT NULL, " +
			"PRIMARY KEY (tabla, pk))",
	); err != nil {
		return nil, err
	}
	if _, err := conn.Exec("DELETE FROM sync_recent_pulls WHERE ts < ?", nowEpoch-86400); err != nil {
		return nil, err
	}

	recent := map[string]bool{}
	if !opts.Full {
		rows, err := conn.Query("SELECT tabla, pk, updated_at FROM sync_recent_pulls")
		if err != nil {
			return nil, err
		}
		lista, err := scanRows(rows)
		if err != nil {
			return nil, err
		}
		for _, r := range lista {
			tabla, _ := r["tabla"].(string)
			pk, _ := r["pk"].(string)
			ua, _ := r["updated_at"].(string)
			recent[tabla+"|"+pk+"|"+ua] = true
		}
	}

	// DOS cursores independientes:
	//  - pushSince = reloj LOCAL (comparable con los updated_at que este
	//    dispositivo estampa en sus propias filas) -> nunca come ediciones propias.
	//  - since (pull) = reloj del SERVIDOR (autoritativo entre dispositivos).
	pushSince := "1970-01-01 00:00:00"
	if !opts.Full && cfg.LastPushSync != nil {
		pushSince = *cfg.LastPushSync
	}
	since := "1970-01-01 00:00:00"
	if cfg.LastSync != nil {
		since = *cfg.LastSync
	}

	// ── 0. Purga de huérfanos: asistencias cuyo estudiante ya no existe ────
	nHuerfanas, err := purgarAsistenciasHuerfanas(conn)
	if err != nil {
		return nil, err
	}
	if nHuerfanas > 0 {
		log.Printf("[d1] purga de huérfanos: %d asistencias borradas localmente (sin tombstone)", nHuerfanas)
	}

	// ── 1. PUSH (cursor local) ─────────────────────────────────────────────
	data, err := CollectLocalDataSince(conn, pushSince, recent)
	if err != nil {
		return nil, err
	}
	deletions, err := CollectPendingDeletions(conn)
	if err != nil {
		return nil, err
	}
	totalPush := 0
	for _, filas := range data {
		totalPush += len(filas)
	}

	espera, frenado := PushEnEspera(conn)
	if frenado && !opts.Force {
		// El push se omite: los cambios pendientes NO se pierden (el cursor de
		// push no avanza), solo se aplaza hasta que venza la espera.
		log.Printf("[D1] push OMITIDO por el freno de reintentos (faltan %s). "+
			"El pull sigue adelante; los %d cambios pendientes se reintentan al vencer la espera.",
			espera, totalPush)
	} else if frenado {
		log.Printf("[D1] push FORZADO por el usuario (freno activo, quedaban %s).", espera)
	}

	// El cursor de push reconoce al menos el `updated_at` más nuevo incluido
	// en este push: si no, las filas con fecha futura se re-pushean en cada
	// arranque hasta que el reloj local las alcance.
	pushCursor := NowSQLite()
	for _, filas := range data {
		for _, fila := range filas {
			ua, ok := fila["updated_at"].(string)
			if ok && ua > pushCursor {
				pushCursor = ua
			}
		}
	}

	// ── Freno de reintentos ────────────────────────────────────────────────
	// Si el push anterior falló y todavía estamos dentro de la ventana de
	// espera, se OMITE el push y se sigue solo con el pull (que lee, no escribe,
	// y por tanto no consume la cuota de escrituras). Los cambios pendientes NO
	// se pierden: `last_push_sync` no avanza.
	pushOmitido := frenado && !opts.Force

	var pushResp map[string]any
	switch {
	case pushOmitido:
		pushResp = map[string]any{"ok": true, "applied": map[string]any{}, "omitidoPorFreno": true}
	case totalPush == 0 && len(deletions) == 0:
		pushResp = map[string]any{"ok": true, "applied": map[string]any{}}
	default:
		emitProgress(emit, "Subiendo cambios a la nube…")
		pushResp, err = client.Post("/push", map[string]any{
			"since":     pushSince,
			"deviceId":  cfg.DeviceID,
			"data":      data,
			"deletions": deletions,
		})
		if err != nil {
			// Se registra el fallo ANTES de propagarlo. El sync se aborta acá
			// (no se hace pull) a propósito: el pull podría pisar cambios
			// locales que todavía no se han subido a la nube.
			_ = RegistrarPushFallido(conn, err.Error())
			return nil, err
		}
	}

	// ── 1b. Cursor de PUSH guardado YA, antes de tocar la nube ────────────
	// El push de arriba terminó bien: esas filas ESTÁN en D1. Antes el cursor
	// solo se guardaba dentro de la transacción del apply, así que si el PULL
	// fallaba el UPDATE nunca se ejecutaba y el SIGUIENTE trigger volvía a
	// empujar exactamente las mismas filas (con ~8.000 filas por push, eso
	// vaciaba la cuota diaria de D1 sin que el usuario tocara nada).
	//
	// Si el push se omitió por el freno NO se toca (los cambios siguen sin
	// estar en la nube y hay que reintentarlos).
	if !pushOmitido {
		if _, err := conn.Exec(
			"UPDATE d1_config SET last_push_sync = ?1, updated_at = datetime('now') WHERE id = 1",
			pushCursor,
		); err != nil {
			return nil, err
		}
	}

	// ── 2. PULL ────────────────────────────────────────────────────────────
	emitProgress(emit, "Descargando cambios de la nube…")
	pullResp, err := client.Post("/pull", map[string]any{
		"since":    since,
		"deviceId": cfg.DeviceID,
	})
	if err != nil {
		// Un pull fallido también frena el sync: si no, cada trigger repetía
		// el ciclo push+pull sin pausa.
		motivo := "Error en pull: " + err.Error()
		_ = RegistrarPushFallido(conn, motivo)
		return nil, errors.New(motivo)
	}

	// ── 3. Apply ───────────────────────────────────────────────────────────
	emitProgress(emit, "Guardando datos localmente…")
	pulled, deletedApplied, newSync, err := applyPull(conn, pullResp, cfg.DeviceID, deletions, pushOmitido, pushCursor, nowEpoch)
	if err != nil {
		return nil, err
	}

	return &Result{
		OK:             true,
		Pushed:         appliedCounts(pushResp),
		PushOmitido:    pushOmitido,
		Pulled:         pulled,
		DeletedApplied: deletedApplied,
		LastSync:       newSync,
	}, nil
}

// purgarAsistenciasHuerfanas elimina LOCALMENTE las asistencias cuyo estudiante
// ya no existe, y devuelve cuántas borró.
//
// NO generan tombstone. Una fila huérfana es una asistencia que llegó de la
// nube con el id de OTRO dispositivo: este equipo no sabe a qué alumno
// pertenece, y tombstonearla propagaba un borrado que mataba la asistencia buena
// en TODOS los equipos (el ciclo se repetía cada vez que alguien la volvía a
// marcar). Los borrados reales de asistencia se tombstonean al borrarse, con el
// `codigo` del alumno (`sync_pending_deletions_asistencia`).
func purgarAsistenciasHuerfanas(exec execer) (int64, error) {
	res, err := exec.Exec(
		"DELETE FROM asistencia WHERE estudiante_id NOT IN (SELECT id FROM estudiante)",
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// applyPull aplica la respuesta del pull en UNA transacción con
// `foreign_keys = OFF` (como el Rust).
func applyPull(
	conn *sql.DB,
	pullResp map[string]any,
	deviceID string,
	deletions []Deletion,
	pushOmitido bool,
	pushCursor string,
	nowEpoch int64,
) (map[string]int, int64, string, error) {
	// El PRAGMA no tiene efecto dentro de una transacción: va antes del BEGIN.
	if _, err := conn.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		return nil, 0, "", err
	}
	tx, err := conn.Begin()
	if err != nil {
		_, _ = conn.Exec("PRAGMA foreign_keys = ON")
		return nil, 0, "", err
	}
	defer func() {
		_ = tx.Rollback()
		_, _ = conn.Exec("PRAGMA foreign_keys = ON")
	}()

	pulled := map[string]int{}
	var omitidasPorAlumno int
	// Traduce el `codigo` del alumno a su id LOCAL. Es perezoso: la primera
	// consulta ocurre al llegar a `asistencia`, cuando los `estudiante` de esta
	// misma pasada ya están aplicados.
	codigos := nuevoCodigoLocal(tx)
	if filasObj, ok := pullResp["rows"].(map[string]any); ok {
		// El ORDEN de `Tablas` importa: `estudiante` se declara antes que
		// `asistencia`, y las asistencias se reconcilian por el `codigo` del
		// alumno. Recorrer el mapa de la respuesta (orden aleatorio) haría que
		// una asistencia llegara antes que su estudiante y se descartara.
		for _, table := range Tablas {
			arr, ok := filasObj[table].([]any)
			if !ok {
				continue
			}
			n := 0
			for _, entry := range arr {
				obj, ok := entry.(map[string]any)
				if !ok {
					continue
				}
				row := Row(obj)
				aplicada, err := upsertRow(tx, table, row, codigos)
				if err != nil {
					return nil, 0, "", err
				}
				if !aplicada {
					omitidasPorAlumno++
					continue
				}
				// Registrar en anti re-relevo: esta fila (pk + sello) no debe
				// volver a pushearse sin modificación local.
				ua, _ := row["updated_at"].(string)
				if _, err := tx.Exec(
					"INSERT INTO sync_recent_pulls (tabla, pk, updated_at, ts) VALUES (?1, ?2, ?3, ?4) "+
						"ON CONFLICT(tabla, pk) DO UPDATE SET updated_at = excluded.updated_at, ts = excluded.ts",
					table, PKPart(table, row), ua, nowEpoch,
				); err != nil {
					return nil, 0, "", err
				}
				n++
			}
			pulled[table] = n
		}
	}
	if omitidasPorAlumno > 0 {
		log.Printf("[d1] pull: %d filas se descartaron porque su estudiante no existe en este dispositivo",
			omitidasPorAlumno)
	}

	var deletedApplied int64
	if deletedArr, ok := pullResp["deleted"].([]any); ok {
		for _, d := range deletedArr {
			del, ok := d.(map[string]any)
			if !ok {
				continue
			}
			tabla, _ := del["tabla"].(string)
			pk := del["pk"]
			// Ignorar tombstones creados por este mismo dispositivo (ya
			// aplicados localmente).
			dev, _ := del["device_id"].(string)
			if dev == deviceID {
				continue
			}
			if err := deleteByPk(tx, tabla, pk); err != nil {
				return nil, 0, "", err
			}
			deletedApplied++
		}
	}

	// Confirmar: los borrados pendientes locales ya se aplicaron en el Worker.
	// ⚠️ Solo si el push NO fue omitido.
	if !pushOmitido {
		if err := ClearAllPendingDeletions(tx); err != nil {
			return nil, 0, "", err
		}
	}

	// Cursor AUTORITATIVO del servidor (reloj único de Cloudflare).
	newSync := NowSQLite()
	if st, ok := pullResp["serverTime"].(string); ok && st != "" {
		newSync = st
	}

	if pushOmitido {
		// ⚠️ El push se saltó por el freno: `last_push_sync` NO puede avanzar.
		// Si avanzara, los cambios locales que nunca llegaron a la nube
		// quedarían marcados como "ya subidos" y se perderían para siempre.
		if _, err := tx.Exec(
			"UPDATE d1_config SET last_sync = ?1, updated_at = datetime('now') WHERE id = 1",
			newSync,
		); err != nil {
			return nil, 0, "", err
		}
	} else {
		if _, err := tx.Exec(
			"UPDATE d1_config SET last_sync = ?1, last_push_sync = ?2, updated_at = datetime('now') WHERE id = 1",
			newSync, pushCursor,
		); err != nil {
			return nil, 0, "", err
		}
		// El push llegó bien: si venía de un fallo anterior, el freno se limpia.
		LimpiarPushFallidos(tx)
	}

	if err := tx.Commit(); err != nil {
		return nil, 0, "", err
	}
	return pulled, deletedApplied, newSync, nil
}

// appliedCounts saca el "applied" del push (tabla → filas aplicadas).
func appliedCounts(pushResp map[string]any) map[string]int {
	out := map[string]int{}
	applied, ok := pushResp["applied"].(map[string]any)
	if !ok {
		return out
	}
	for tabla, n := range applied {
		switch v := n.(type) {
		case json.Number:
			if i, err := v.Int64(); err == nil {
				out[tabla] = int(i)
			}
		case float64:
			out[tabla] = int(v)
		}
	}
	return out
}

// emitProgress manda el evento de progreso del sync.
func emitProgress(emit Emitter, mensaje string) {
	if emit == nil {
		return
	}
	emit("d1-sync-progress", map[string]any{"message": mensaje})
}

// ---------------------------------------------------------------------------
// Upserts (apply del pull)
// ---------------------------------------------------------------------------

// upsertRow inserta o actualiza una fila traída del pull.
//
// Devuelve `false` cuando la fila se descartó (no se aplicó) porque este
// dispositivo no tiene al alumno al que apunta: meterla con el id de otro equipo
// la dejaría huérfana y la purga la convertiría en un borrado para TODOS los
// dispositivos.
//
// - asistencia → por clave de negocio (codigo del estudiante, fecha);
// - criterio → por clave de negocio (indicador_id, orden);
// - catálogos → por clave de negocio (nombre/codigo), conservando el id local;
// - el resto → INSERT OR REPLACE por id.
func upsertRow(exec execer, table string, row Row, codigos *codigoLocal) (bool, error) {
	if table == "asistencia" {
		return upsertAsistencia(exec, row, codigos)
	}
	if table == "criterio" {
		return true, upsertCriterio(exec, row)
	}
	if bk, ok := BusinessKeyTables[table]; ok {
		return true, upsertCatalog(exec, table, bk, row)
	}
	return true, insertOrReplace(exec, table, row)
}

// codigoLocal resuelve el id LOCAL de un alumno a partir de su `codigo`.
//
// El `codigo` es la clave de negocio del estudiante: es el mismo en todos los
// dispositivos, mientras que el id local diverge (cada base tiene los suyos).
// La tabla se carga una sola vez por pasada, DESPUÉS de aplicar los
// `estudiante` del mismo pull (por eso `Tablas` declara `estudiante` antes que
// `asistencia`).
type codigoLocal struct {
	tx      *sql.Tx
	mapa    map[string]int64
	cargada bool
}

func nuevoCodigoLocal(tx *sql.Tx) *codigoLocal { return &codigoLocal{tx: tx} }

// ID devuelve el id local del estudiante con ese codigo.
func (r *codigoLocal) ID(codigo string) (int64, bool, error) {
	if !r.cargada {
		r.mapa = map[string]int64{}
		rows, err := r.tx.Query("SELECT codigo, id FROM estudiante")
		if err != nil {
			return 0, false, err
		}
		defer rows.Close()
		for rows.Next() {
			var (
				c  string
				id int64
			)
			if err := rows.Scan(&c, &id); err != nil {
				return 0, false, err
			}
			r.mapa[c] = id
		}
		if err := rows.Err(); err != nil {
			return 0, false, err
		}
		r.cargada = true
	}
	id, ok := r.mapa[codigo]
	return id, ok, nil
}

// insertOrReplace hace un INSERT OR REPLACE con las columnas del JSON.
func insertOrReplace(exec execer, table string, row Row) error {
	cols := sortedKeys(row)
	// Las columnas calculadas (`estudiante_codigo`) son del protocolo: no son
	// columnas de la tabla local.
	if extra, ok := ColumnasCalculadas[table]; ok {
		esCalculada := make(map[string]bool, len(extra))
		for _, c := range extra {
			esCalculada[c] = true
		}
		filtradas := make([]string, 0, len(cols))
		for _, c := range cols {
			if !esCalculada[c] {
				filtradas = append(filtradas, c)
			}
		}
		cols = filtradas
	}
	if len(cols) == 0 {
		return nil
	}
	placeholders := make([]string, len(cols))
	vals := make([]any, len(cols))
	for i, c := range cols {
		placeholders[i] = "?"
		vals[i] = sqliteValue(row[c])
	}
	sql := fmt.Sprintf("INSERT OR REPLACE INTO %s (%s) VALUES (%s)",
		table, strings.Join(cols, ", "), strings.Join(placeholders, ", "))
	_, err := exec.Exec(sql, vals...)
	return err
}

// upsertCatalog actualiza la fila local existente (conservando su id) o
// inserta una nueva (id autoincrement local) si la clave de negocio no existe.
//
// Evita colisionar con UNIQUE(nombre/codigo) cuando los ids locales divergen
// de los remotos tras reseeds/restores.
func upsertCatalog(exec execer, table, bk string, row Row) error {
	cols := sortedKeys(row)
	filtered := cols[:0:0]
	for _, c := range cols {
		if c == "id" {
			continue
		}
		filtered = append(filtered, c)
	}
	if len(filtered) == 0 {
		return nil
	}
	setClause := make([]string, len(filtered))
	vals := make([]any, len(filtered))
	for i, c := range filtered {
		setClause[i] = c + " = ?"
		vals[i] = sqliteValue(row[c])
	}
	updateSQL := fmt.Sprintf("UPDATE %s SET %s WHERE %s = ?", table, strings.Join(setClause, ", "), bk)
	res, err := exec.Exec(updateSQL, append(vals, sqliteValue(row[bk]))...)
	if err != nil {
		return err
	}
	updated, _ := res.RowsAffected()
	if updated > 0 {
		return nil
	}
	placeholders := make([]string, len(filtered))
	for i := range filtered {
		placeholders[i] = "?"
	}
	insertSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		table, strings.Join(filtered, ", "), strings.Join(placeholders, ", "))
	_, err = exec.Exec(insertSQL, vals...)
	return err
}

// upsertAsistencia upserta por clave de negocio (codigo del estudiante, fecha).
//
// El `estudiante_id` del payload es el id LOCAL del dispositivo que tomó la
// asistencia: en este equipo puede no existir (y entonces la purga de huérfanos
// la borraba y generaba un tombstone que mata la fila buena en todos los
// equipos) o puede ser OTRO alumno (y la asistencia se asignaba mal). El
// `codigo` sí es el mismo en todos los dispositivos, así que manda él.
//
// Sin `estudiante_codigo` (worker antiguo) se conservaba el comportamiento de
// antes: insertar el id que llega.
func upsertAsistencia(exec execer, row Row, codigos *codigoLocal) (bool, error) {
	estudianteID := row["estudiante_id"]
	if codigo, _ := row["estudiante_codigo"].(string); codigo != "" {
		localID, ok, err := codigos.ID(codigo)
		if err != nil {
			return false, err
		}
		if !ok {
			// El alumno no existe en este dispositivo: no se inserta una fila
			// huérfana (ver `upsertRow`).
			return false, nil
		}
		estudianteID = localID
	}
	_, err := exec.Exec(
		"INSERT INTO asistencia (estudiante_id, fecha, estado, observacion, updated_at) "+
			"VALUES (?1, ?2, ?3, ?4, ?5) "+
			"ON CONFLICT(estudiante_id, fecha) DO UPDATE SET "+
			"estado = excluded.estado, observacion = excluded.observacion, updated_at = excluded.updated_at",
		sqliteValue(estudianteID), sqliteValue(row["fecha"]), sqliteValue(row["estado"]),
		sqliteValue(row["observacion"]), sqliteValue(row["updated_at"]),
	)
	return true, err
}

// upsertCriterio upserta por clave de negocio (indicador_id, orden).
//
// Conserva el id local (las notas referencian criterio_id) y solo actualiza los
// campos editables. Evita duplicados "mismo orden, dos ids" en el pull.
func upsertCriterio(exec execer, row Row) error {
	_, err := exec.Exec(
		"INSERT INTO criterio (indicador_id, orden, descripcion, puntaje_maximo, updated_at, id) "+
			"VALUES (?1, ?2, ?3, ?4, ?5, ?6) "+
			"ON CONFLICT(indicador_id, orden) DO UPDATE SET "+
			"descripcion = excluded.descripcion, puntaje_maximo = excluded.puntaje_maximo, "+
			"updated_at = excluded.updated_at",
		sqliteValue(row["indicador_id"]), sqliteValue(row["orden"]), sqliteValue(row["descripcion"]),
		sqliteValue(row["puntaje_maximo"]), sqliteValue(row["updated_at"]), sqliteValue(row["id"]),
	)
	return err
}

// deleteByPk borra localmente por pk (array de valores según la PK de la tabla).
func deleteByPk(exec execer, table string, pk any) error {
	arr, _ := pk.([]any)
	var sql string
	switch {
	case table == "asistencia" && len(arr) >= 2:
		if _, esCodigo := arr[0].(string); esCodigo {
			// El tombstone viaja por el `codigo` del alumno (clave de negocio).
			sql = "DELETE FROM asistencia WHERE estudiante_id IN (SELECT id FROM estudiante WHERE codigo = ?) AND fecha = ?"
		} else {
			// Tombstone de una versión anterior: viaja por el id local del emisor.
			sql = "DELETE FROM asistencia WHERE estudiante_id = ? AND fecha = ?"
		}
	case table == "nota" && len(arr) >= 4:
		sql = "DELETE FROM nota WHERE estudiante_id = ? AND criterio_id = ? AND corte_evaluativo_id = ? AND asignatura_id = ?"
	case table == "grado_asignatura" && len(arr) >= 2:
		sql = "DELETE FROM grado_asignatura WHERE grado_id = ? AND asignatura_id = ?"
	case table == "colegio_asignatura" && len(arr) >= 2:
		sql = "DELETE FROM colegio_asignatura WHERE colegio_id = ? AND asignatura_id = ?"
	case table == "colegio_grado" && len(arr) >= 2:
		sql = "DELETE FROM colegio_grado WHERE colegio_id = ? AND grado_id = ?"
	case table == "colegio_dias_asistencia":
		sql = "DELETE FROM colegio_dias_asistencia WHERE colegio_id = ?"
	case table == "indicador_colegio_seccion_activo":
		// La tabla local NO tiene columna `id`: la rama por defecto del Rust
		// ("WHERE id = ?") sería un SQL inválido y abortaría TODO el sync.
		sql = "DELETE FROM indicador_colegio_seccion_activo WHERE colegio_id = ? AND seccion_id = ? AND indicador_id = ?"
	case table == "estudiante_retirado":
		// Su PK canónica es `estudiante_id` (es UNO por estudiante), no `id`.
		sql = "DELETE FROM estudiante_retirado WHERE estudiante_id = ?"
	case table == "app_settings":
		// Su PK canónica es `key`.
		sql = "DELETE FROM app_settings WHERE key = ?"
	case table == "instrumento_plantilla":
		// La plantilla se identifica por `nombre`: borrar por el id del emisor
		// eliminaría otra plantilla en este dispositivo.
		sql = "DELETE FROM instrumento_plantilla WHERE nombre = ?"
	case table == "estudiante":
		// El estudiante se identifica por su `codigo` (clave de negocio): su id
		// local es distinto en cada dispositivo, asi que borrar por id no
		// eliminaba nada (el tombstone viaja por el codigo).
		sql = "DELETE FROM estudiante WHERE codigo = ?"
	default:
		sql = fmt.Sprintf("DELETE FROM %s WHERE id = ?", table)
	}
	vals := make([]any, 0, len(arr))
	for _, v := range arr {
		vals = append(vals, sqliteValue(v))
	}
	_, err := exec.Exec(sql, vals...)
	return err
}

// sortedKeys devuelve las columnas de la fila en orden alfabético (determinista).
func sortedKeys(row Row) []string {
	cols := make([]string, 0, len(row))
	for c := range row {
		cols = append(cols, c)
	}
	sort.Strings(cols)
	return cols
}

// ---------------------------------------------------------------------------
// Comandos de nube
// ---------------------------------------------------------------------------

// RemoteStats: cuántas filas tiene la nube para este school key.
func RemoteStats(client *Client) (map[string]any, error) {
	return client.Post("/stats", map[string]any{})
}

// DailyUsage: consumo diario de filas (Analytics de Cloudflare).
func DailyUsage(client *Client) (map[string]any, error) {
	return client.Post("/usage", map[string]any{})
}

// Status: estado de la conexión (test contra `/hello`).
func Status(client *Client) (map[string]any, error) {
	return client.Post("/hello", map[string]any{})
}

// WipeRemote purga TOTAL la nube del perfil (school key) sin tocar la config
// local.
//
// Estrategia: /pull completo con un deviceId "probe" (el worker excluye en
// /pull las filas escritas por el propio device_id; con un id distinto
// devuelve TODO), luego /push por lotes con TODAS las PKs como tombstones.
// Al final, cursores a NULL para que el próximo sync sea push+pull completos.
func WipeRemote(conn *sql.DB, client *Client) (map[string]any, error) {
	cfg, err := ReadConfig(conn)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, errors.New("D1 no está configurado")
	}

	// ── 1. Pull completo (deviceId probe → no excluye filas propias) ──
	resp, err := client.Post("/pull", map[string]any{
		"since":    "1970-01-01 00:00:00",
		"deviceId": "wipe-probe",
	})
	if err != nil {
		return nil, err
	}

	// ── 2. Construir la lista de borrados [{tabla, pk}] con PKs en orden ──
	deletions := []Deletion{}
	if filasObj, ok := resp["rows"].(map[string]any); ok {
		for _, table := range Tablas {
			arr, ok := filasObj[table].([]any)
			if !ok {
				continue
			}
			for _, entry := range arr {
				obj, ok := entry.(map[string]any)
				if !ok {
					continue
				}
				row := Row(obj)
				pk := make([]any, 0, 2)
				cols := PKCols(table)
				if table == "asistencia" {
					// El vaciado opera sobre filas de LA NUBE: su clave exacta es
					// la que está guardada, `estudiante_id`. Si además hay
					// `estudiante_codigo` se manda como respaldo, pero el worker
					// resuelve primero por el id numérico.
					cols = []string{"estudiante_id", "fecha"}
				}
				for _, c := range cols {
					pk = append(pk, row[c])
				}
				deletions = append(deletions, Deletion{Tabla: table, PK: pk})
			}
		}
	}
	total := len(deletions)

	// ── 3. Push de tombstones por lotes (el worker crea 2 statements por fila) ──
	for i := 0; i < len(deletions); i += 100 {
		fin := i + 100
		if fin > len(deletions) {
			fin = len(deletions)
		}
		if _, err := client.Post("/push", map[string]any{
			"deviceId":  cfg.DeviceID,
			"data":      map[string]any{},
			"deletions": deletions[i:fin],
		}); err != nil {
			return nil, err
		}
	}

	// ── 4. Cursores a NULL → el próximo sync será push+pull completos ──
	if _, err := conn.Exec(
		"UPDATE d1_config SET last_sync = NULL, last_push_sync = NULL, updated_at = datetime('now') WHERE id = 1",
	); err != nil {
		return nil, err
	}

	return map[string]any{"ok": true, "deleted": total}, nil
}

// ResetRemote borra TODAS las filas y TODOS los tombstones de la nube.
//
// Se usa ANTES de importar un respaldo: los tombstones residuales (con
// updated_at más reciente que los datos restaurados) borrarían en el pull las
// filas recién subidas.
func ResetRemote(conn *sql.DB, client *Client) (map[string]any, error) {
	cfg, err := ReadConfig(conn)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, errors.New("D1 no está configurado")
	}
	resp, err := client.Post("/reset", map[string]any{})
	if err != nil {
		return nil, err
	}
	// Cursores a NULL → el próximo sync será push+pull completos desde época.
	if _, err := conn.Exec(
		"UPDATE d1_config SET last_sync = NULL, last_push_sync = NULL, updated_at = datetime('now') WHERE id = 1",
	); err != nil {
		return nil, err
	}
	return resp, nil
}

// TablasRestore son las tablas que se borran en un restore autoritativo.
//
// Espejo del Rust: NO incluye `estudiante_retirado` (las bajas lógicas
// sobreviven al restore, igual que en el original).
var TablasRestore = []string{
	"ano_lectivo", "corte_evaluativo", "colegio", "asignatura", "grado", "seccion",
	"grado_asignatura", "colegio_asignatura", "colegio_grado", "indicador", "criterio",
	"indicador_colegio_seccion_activo",
	"estudiante", "configuracion_calificacion", "multiplicador_calificacion",
	"colegio_dias_asistencia", "asistencia", "nota",
	"dia_sin_clases", "instrumento_plantilla", "app_settings",
}

// RestoreFromCloud: restauración autoritativa desde la nube.
//
// Diferencias con SyncAll:
//   - Regenera el device_id ANTES del pull: el worker excluye en /pull las
//     filas escritas por el propio device_id, así que si se reusara el id
//     anterior el pull vendría VACÍO.
//   - BORRA todas las tablas locales antes de aplicar (el pull es la fuente de
//     verdad y no colisiona por ids distintos en columnas UNIQUE).
//   - NO hace push: es una restauración nube→local.
func RestoreFromCloud(conn *sql.DB, client *Client, emit Emitter) (map[string]any, error) {
	nowEpoch := time.Now().Unix()

	// 1) Config: regenerar device_id y anular cursores para un pull completo.
	cfg, err := ReadConfig(conn)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, errors.New("D1 no está configurado")
	}
	cfg.DeviceID = GenerateDeviceID()
	cfg.LastSync = nil
	cfg.LastPushSync = nil
	if err := WriteConfig(conn, cfg); err != nil {
		return nil, err
	}

	// 2) PULL completo PRIMERO. Si el pull falla, la BD local queda intacta.
	emitProgress(emit, "Descargando datos de la nube…")
	pullResp, err := client.Post("/pull", map[string]any{
		"since":    "1970-01-01 00:00:00",
		"deviceId": cfg.DeviceID,
	})
	if err != nil {
		return nil, err
	}

	// 3) Aplicar en UNA sola transacción como restore autoritativo.
	emitProgress(emit, "Guardando datos localmente…")
	if _, err := conn.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		return nil, err
	}
	tx, err := conn.Begin()
	if err != nil {
		_, _ = conn.Exec("PRAGMA foreign_keys = ON")
		return nil, err
	}
	defer func() {
		_ = tx.Rollback()
		_, _ = conn.Exec("PRAGMA foreign_keys = ON")
	}()

	for _, table := range TablasRestore {
		if _, err := tx.Exec("DELETE FROM " + table); err != nil {
			return nil, fmt.Errorf("Error limpiando %s: %w", table, err)
		}
	}

	if _, err := tx.Exec(
		"CREATE TABLE IF NOT EXISTS sync_recent_pulls (" +
			"tabla TEXT NOT NULL, pk TEXT NOT NULL, updated_at TEXT NOT NULL, ts INTEGER NOT NULL, " +
			"PRIMARY KEY (tabla, pk))",
	); err != nil {
		return nil, err
	}
	// Limpiar solo la memoria anti re-relevo (no las tablas de datos): cada
	// pull regenera el device_id, así que las filas pulled no deben re-enviarse.
	if _, err := tx.Exec("DELETE FROM sync_recent_pulls"); err != nil {
		return nil, err
	}

	pulled := map[string]int{}
	var omitidasPorAlumno int
	codigos := nuevoCodigoLocal(tx)
	if filasObj, ok := pullResp["rows"].(map[string]any); ok {
		// Orden declarado (no el del mapa): `estudiante` tiene que estar aplicado
		// antes de reconciliar las asistencias por su `codigo`.
		for _, table := range Tablas {
			arr, ok := filasObj[table].([]any)
			if !ok {
				continue
			}
			n := 0
			for _, entry := range arr {
				obj, ok := entry.(map[string]any)
				if !ok {
					continue
				}
				row := Row(obj)
				aplicada, err := insertRestoreRow(tx, table, row, codigos)
				if err != nil {
					return nil, err
				}
				if !aplicada {
					omitidasPorAlumno++
					continue
				}
				ua, _ := row["updated_at"].(string)
				if _, err := tx.Exec(
					"INSERT INTO sync_recent_pulls (tabla, pk, updated_at, ts) VALUES (?1, ?2, ?3, ?4) "+
						"ON CONFLICT(tabla, pk) DO UPDATE SET updated_at = excluded.updated_at, ts = excluded.ts",
					table, PKPart(table, row), ua, nowEpoch,
				); err != nil {
					return nil, err
				}
				n++
			}
			pulled[table] = n
		}
	}
	if omitidasPorAlumno > 0 {
		log.Printf("[d1] restore: %d filas se descartaron porque su estudiante no existe en este dispositivo",
			omitidasPorAlumno)
	}

	var deletedApplied int64
	if deletedArr, ok := pullResp["deleted"].([]any); ok {
		for _, d := range deletedArr {
			del, ok := d.(map[string]any)
			if !ok {
				continue
			}
			tabla, _ := del["tabla"].(string)
			dev, _ := del["device_id"].(string)
			if dev == cfg.DeviceID {
				continue
			}
			if err := deleteByPk(tx, tabla, del["pk"]); err != nil {
				return nil, err
			}
			deletedApplied++
		}
	}

	newSync := NowSQLite()
	if st, ok := pullResp["serverTime"].(string); ok && st != "" {
		newSync = st
	}
	if _, err := tx.Exec(
		"UPDATE d1_config SET last_sync = ?1, last_push_sync = ?2, updated_at = datetime('now') WHERE id = 1",
		newSync, NowSQLite(),
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	if emit != nil {
		emit("schooltracker-sync", map[string]any{"source": "restore"})
		emit("data-updated", map[string]any{"source": "restore"})
	}

	return map[string]any{
		"ok":             true,
		"pulled":         pulled,
		"deletedApplied": deletedApplied,
		"lastSync":       newSync,
	}, nil
}

// insertRestoreRow inserta una fila en el restore autoritativo conservando los
// IDs remotos.
//
// La BD local se limpia antes, así que no hace falta reconciliar por nombre y
// las relaciones con claves compuestas conservan sus referencias originales —
// salvo `asistencia`, cuya FK se reconcilia por el `codigo` del alumno: el id
// que viaja en la fila es el del dispositivo que la escribió.
func insertRestoreRow(exec execer, table string, row Row, codigos *codigoLocal) (bool, error) {
	if table == "asistencia" {
		if codigo, _ := row["estudiante_codigo"].(string); codigo != "" {
			localID, ok, err := codigos.ID(codigo)
			if err != nil {
				return false, err
			}
			if !ok {
				return false, nil
			}
			fila := Row{}
			for k, v := range row {
				fila[k] = v
			}
			fila["estudiante_id"] = localID
			return true, insertOrReplace(exec, table, fila)
		}
	}
	return true, insertOrReplace(exec, table, row)
}

// ReserveIDs reserva bloques de IDs y los guarda en `d1_id_blocks`.
func ReserveIDs(conn *sql.DB, client *Client, blocks map[string]int64) (map[string]any, error) {
	cfg, err := ReadConfig(conn)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, errors.New("D1 no está configurado")
	}

	body := map[string]any{"deviceId": cfg.DeviceID}
	if blocks != nil {
		body["blocks"] = blocks
	} else {
		body["blocks"] = map[string]int64{}
	}
	resp, err := client.Post("/ids", body)
	if err != nil {
		return nil, err
	}

	if b, ok := resp["blocks"].(map[string]any); ok {
		for tabla, rango := range b {
			r, ok := rango.(map[string]any)
			if !ok {
				continue
			}
			start := jsonInt(r["start"])
			end := jsonInt(r["end"])
			if _, err := conn.Exec(
				"INSERT INTO d1_id_blocks (tabla, next_id, end_id, updated_at) "+
					"VALUES (?1, ?2, ?3, datetime('now')) "+
					"ON CONFLICT(tabla) DO UPDATE SET next_id = ?2, end_id = ?3, updated_at = datetime('now')",
				tabla, start, end,
			); err != nil {
				return nil, err
			}
		}
	}
	return resp, nil
}

// jsonInt saca un entero de un valor JSON.
func jsonInt(v any) int64 {
	switch x := v.(type) {
	case json.Number:
		i, err := x.Int64()
		if err != nil {
			f, ferr := x.Float64()
			if ferr != nil {
				return 0
			}
			return int64(f)
		}
		return i
	case float64:
		return int64(x)
	case int64:
		return x
	case string:
		i, err := strconv.ParseInt(x, 10, 64)
		if err != nil {
			return 0
		}
		return i
	default:
		return 0
	}
}
