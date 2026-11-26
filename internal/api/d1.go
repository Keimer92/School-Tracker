package api

// Handlers del sync bilateral con Cloudflare D1.
//
// Los NOMBRES de los comandos son EXACTAMENTE los que el frontend ya invocaba
// contra Tauri (`d1.rs`): el frontend no se toca.
//
// La lógica vive en `internal/d1` (transcripción de `src-tauri/src/d1.rs`);
// acá solo se despacha, se toman los argumentos y se conecta con el evento de
// progreso.

import (
	"context"
	"errors"

	d1 "github.com/Keimer92/Compass-Go/Kit-D1/go/syncengine"
	"schooltracker/internal/db"
	"schooltracker/internal/syncschema"
)

// d1Reg is School Tracker's syncable schema, injected into the generic engine.
var d1Reg = syncschema.Must()

// registerD1 registra los comandos de la nube D1.
func registerD1(s *Service) {
	// --- Configuración ---------------------------------------------------

	s.Register("d1_get_config", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		cfg, err := d1.ReadConfig(conn)
		if err != nil {
			return nil, err
		}
		if cfg == nil {
			return nil, nil
		}
		return cfg, nil
	})

	s.Register("d1_save_config", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			WorkerURL string `json:"workerUrl"`
			SchoolKey string `json:"schoolKey"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		cfg, err := d1.ReadConfig(conn)
		if err != nil {
			return nil, err
		}
		if cfg == nil {
			cfg = &d1.Config{}
		}
		cfg.WorkerURL = a.WorkerURL
		cfg.SchoolKey = a.SchoolKey
		if cfg.DeviceID == "" {
			cfg.DeviceID = d1.GenerateDeviceID()
		}
		if err := d1.WriteConfig(conn, cfg); err != nil {
			return nil, err
		}
		return cfg, nil
	})

	s.Register("d1_clear_config", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		if _, err := conn.Exec("DELETE FROM d1_config WHERE id = 1"); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// d1_reset_device_id regenera el device_id de esta instalación.
	//
	// ⚠️ Solo pone `last_sync` (cursor de PULL) en NULL, NUNCA `last_push_sync`.
	// Si se anulara, el siguiente push mandaría TODO (~8.000 filas) y se agotaría
	// la cuota diaria de D1 (100.000 filas/día) sin que el usuario tocara nada.
	//
	// El freno de reintentos se limpia: `d1_config` (con push_retry_after)
	// viaja dentro del respaldo de Drive, así que al restaurar puede venir una
	// espera heredada de otra máquina. El push siguiente es incremental
	// (last_push_sync intacto), así que un intento extra es barato.
	s.Register("d1_reset_device_id", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		newID := d1.GenerateDeviceID()
		res, err := conn.Exec(
			"UPDATE d1_config SET device_id = ?1, last_sync = NULL, "+
				"push_fail_count = 0, push_retry_after = NULL, updated_at = datetime('now') "+
				"WHERE id = 1",
			newID,
		)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil, errors.New("D1 no está configurado")
		}
		return newID, nil
	})

	// d1_push_en_espera: ¿está armado el freno de reintentos?
	s.Register("d1_push_en_espera", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		_, esperando := d1.PushEnEspera(conn)
		return esperando, nil
	})

	// --- Estado remoto ----------------------------------------------------

	s.Register("d1_remote_stats", func(_ context.Context, _ map[string]any) (any, error) {
		client, err := d1Cliente()
		if err != nil {
			return nil, err
		}
		return d1.RemoteStats(client)
	})

	s.Register("d1_daily_usage", func(_ context.Context, _ map[string]any) (any, error) {
		client, err := d1Cliente()
		if err != nil {
			return nil, err
		}
		return d1.DailyUsage(client)
	})

	s.Register("d1_status", func(_ context.Context, _ map[string]any) (any, error) {
		client, err := d1Cliente()
		if err != nil {
			return nil, err
		}
		return d1.Status(client)
	})

	// --- Sync -------------------------------------------------------------

	s.Register("d1_sync_all", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Source string `json:"source"`
			Full   bool   `json:"full"`
			Force  bool   `json:"force"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		client, err := d1Cliente()
		if err != nil {
			return nil, err
		}
		return d1.SyncAll(d1Reg, conn, client, d1.Options{
			Source: a.Source,
			Full:   a.Full,
			Force:  a.Force,
		}, d1Emitir)
	})

	// d1_wipe_remote: purga total de la nube (filas + tombstones por push).
	s.Register("d1_wipe_remote", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		client, err := d1Cliente()
		if err != nil {
			return nil, err
		}
		return d1.WipeRemote(d1Reg, conn, client)
	})

	// d1_reset_remote: borra TODAS las filas y TODOS los tombstones (`/reset`).
	s.Register("d1_reset_remote", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		client, err := d1Cliente()
		if err != nil {
			return nil, err
		}
		return d1.ResetRemote(conn, client)
	})

	// d1_restore_from_cloud: restauración autoritativa desde la nube.
	s.Register("d1_restore_from_cloud", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		client, err := d1Cliente()
		if err != nil {
			return nil, err
		}
		return d1.RestoreFromCloud(d1Reg, conn, client, d1Emitir)
	})

	// d1_reserve_ids: reserva de bloques de ids.
	s.Register("d1_reserve_ids", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Blocks map[string]int64 `json:"blocks"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		client, err := d1Cliente()
		if err != nil {
			return nil, err
		}
		return d1.ReserveIDs(conn, client, a.Blocks)
	})

	// contar_filas_sincronizables: cuántas filas sincronizables hay ahora mismo.
	//
	// Se compara contra `d1_remote_stats` para decidir si la nube está vacía o
	// atrasada (ahí toca push completo) o si ya tiene datos (donde alcanza con
	// un merge incremental).
	s.Register("contar_filas_sincronizables", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return d1Reg.CountSyncableRows(conn)
	})
}

// d1Cliente arma el cliente HTTP con la configuración guardada.
func d1Cliente() (*d1.Client, error) {
	conn, err := db.Default()
	if err != nil {
		return nil, err
	}
	cfg, err := d1.ReadConfig(conn)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, errors.New("D1 no está configurado")
	}
	return d1.NewClient(cfg.WorkerURL, cfg.SchoolKey), nil
}

// d1Emitir manda un evento al frontend (progreso del sync).
//
// En Wails v3 los eventos emitidos desde Go llegan al `Events.On` del
// frontend con el payload DIRECTO (no envuelto en `{payload}`).
func d1Emitir(name string, data any) {
	app := CurrentApp()
	if app == nil || app.Event == nil {
		return
	}
	app.Event.Emit(name, data)
}
