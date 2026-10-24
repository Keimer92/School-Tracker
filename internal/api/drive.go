package api

// Handlers de Google Drive / OAuth de escritorio.
//
// PORTADO DE: los comandos `gd_*`, `open_account_db` y `desvincular_cuenta` de
// `src-tauri/src/lib.rs` del proyecto Tauri original (solo lectura).
//
// Los nombres de los comandos son EXACTAMENTE los que usa el frontend: no se
// toca `frontend/`.

import (
	"context"
	"fmt"
	"log"

	"schooltracker/internal/drive"

	native "schooltracker/internal/android"
)

// registerDrive registra los comandos de Drive/OAuth.
func registerDrive(s *Service) {
	// -----------------------------------------------------------------
	// OAuth
	// -----------------------------------------------------------------

	// gd_open_auth_webview inicia el login OAuth de Google y devuelve el
	// `code` de autorización.
	//
	// En Windows abre el navegador del SISTEMA (no una WebView embebida:
	// Google bloquea el login en user-agents embebidos con
	// `error=disallowed_useragent`) y el código lo captura el servidor HTTP
	// local de callback.
	s.Register("gd_open_auth_webview", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			URL     string `json:"url"`
			Browser string `json:"browser"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		if a.URL == "" {
			return nil, fmt.Errorf("falta la URL de autenticación")
		}
		code, err := drive.OpenAuthWebView(a.URL, a.Browser, bringAppToFront)
		if err != nil {
			return nil, err
		}
		return code, nil
	})

	// gd_resolve_browser devuelve la ruta del ejecutable que se usaría para
	// `browser`, o "" si no se encuentra.
	s.Register("gd_resolve_browser", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Browser string `json:"browser"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return drive.ResolveBrowser(a.Browser), nil
	})

	// gd_open_url_browser abre una URL en el navegador elegido (o en el del
	// sistema).
	s.Register("gd_open_url_browser", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			URL     string `json:"url"`
			Browser string `json:"browser"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		if err := drive.OpenURL(a.URL, a.Browser); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// gd_cancel_oauth cancela el login en curso y descarta el código
	// pendiente.
	s.Register("gd_cancel_oauth", func(_ context.Context, _ map[string]any) (any, error) {
		log.Printf("[OAuth] gd_cancel_oauth llamado")
		drive.CancelOAuth()
		return nil, nil
	})

	// gd_has_pending_oauth_code informa si hay un código esperando a ser
	// recogido.
	s.Register("gd_has_pending_oauth_code", func(_ context.Context, _ map[string]any) (any, error) {
		return drive.HasPendingOAuthCode(), nil
	})

	// gd_wait_oauth_code espera a que llegue el código (polling de respaldo).
	s.Register("gd_wait_oauth_code", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			TimeoutSecs int `json:"timeoutSecs"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		code, err := drive.WaitOAuthCode(a.TimeoutSecs, bringAppToFront)
		if err != nil {
			return nil, err
		}
		return code, nil
	})

	// -----------------------------------------------------------------
	// Archivos
	// -----------------------------------------------------------------

	// gd_snapshot_db deja un snapshot consistente de la base activa en TEMP y
	// devuelve su ruta.
	s.Register("gd_snapshot_db", func(_ context.Context, _ map[string]any) (any, error) {
		return drive.SnapshotDB()
	})

	// gd_write_temp_db escribe la base descargada de Drive en un temporal y
	// devuelve su ruta (para leer su huella sin tocar la base activa).
	s.Register("gd_write_temp_db", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ContentBase64 string `json:"contentBase64"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return drive.WriteTempDB(a.ContentBase64)
	})

	// gd_read_file_base64 lee un archivo y lo devuelve en base64.
	s.Register("gd_read_file_base64", func(_ context.Context, args map[string]any) (any, error) {
		path, err := StringArg(args, "path")
		if err != nil {
			return nil, err
		}
		return drive.ReadFileBase64(path)
	})

	// gd_write_file_base64 escribe un archivo desde su contenido en base64.
	//
	// ⚠️ Borra antes los laterales `-wal`/`-shm`: si no, SQLite reproduce el
	// WAL viejo sobre la base nueva y la corrompe.
	s.Register("gd_write_file_base64", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Path          string `json:"path"`
			ContentBase64 string `json:"contentBase64"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		if err := drive.WriteFileBase64(a.Path, a.ContentBase64); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// gd_delete_backup borra un respaldo.
	s.Register("gd_delete_backup", func(_ context.Context, args map[string]any) (any, error) {
		path, err := StringArg(args, "path")
		if err != nil {
			return nil, err
		}
		if err := drive.DeleteBackup(path); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// gd_reload_database reabre la base activa y la re-migra.
	s.Register("gd_reload_database", func(_ context.Context, _ map[string]any) (any, error) {
		if err := drive.ReloadDatabase(); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// gd_create_backup copia la base activa a `backups/backup_<ts>.db`.
	s.Register("gd_create_backup", func(_ context.Context, _ map[string]any) (any, error) {
		return drive.CreateBackup()
	})

	// gd_get_backups lista los respaldos (del más nuevo al más viejo).
	s.Register("gd_get_backups", func(_ context.Context, _ map[string]any) (any, error) {
		return drive.ListBackups()
	})

	// gd_import_db_from_file reemplaza la base activa por un `.db`.
	s.Register("gd_import_db_from_file", func(_ context.Context, args map[string]any) (any, error) {
		sourcePath, err := StringArg(args, "sourcePath")
		if err != nil {
			return nil, err
		}
		return drive.ImportDBFromFile(sourcePath)
	})

	// -----------------------------------------------------------------
	// Multi-cuenta
	// -----------------------------------------------------------------

	// open_account_db abre la base de la cuenta y escribe el marcador
	// `active_account.txt`.
	s.Register("open_account_db", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Email              string `json:"email"`
			MigrateFromDefault bool   `json:"migrateFromDefault"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return drive.OpenAccountDB(a.Email, a.MigrateFromDefault)
	})

	// desvincular_cuenta borra el marcador de cuenta, limpia `d1_config` y
	// vuelve a la base por defecto.
	s.Register("desvincular_cuenta", func(_ context.Context, _ map[string]any) (any, error) {
		return drive.UnlinkAccount()
	})

	// -----------------------------------------------------------------
	// Plataforma
	// -----------------------------------------------------------------

	// gd_salir_app cierra la app.
	//
	// La usa el flujo de auto-actualización en Windows: el instalador NSIS no
	// puede sobrescribir el `.exe` mientras está en uso, así que hay que
	// cerrar el proceso antes de lanzar el instalador.
	s.Register("gd_salir_app", func(_ context.Context, _ map[string]any) (any, error) {
		log.Printf("[App] gd_salir_app: cerrando para ejecutar el instalador")
		if a := CurrentApp(); a != nil {
			go a.Quit()
		}
		return nil, nil
	})

	// gd_show_notification muestra una notificación nativa.
	//
	// En Windows Wails v3 NO tiene API de notificaciones (solo existe
	// `application.Android.Notify`), así que es un no-op con log: que no
	// rompa el flujo del respaldo automático.
	//
	// TODO(Fase 5): implementar con `application.Android.Notify`.
	s.Register("gd_show_notification", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Title string `json:"title"`
			Body  string `json:"body"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		log.Printf("[Notificación] %s: %s (Windows: no-op, Wails v3 no expone notificaciones de escritorio)", a.Title, a.Body)
		return nil, nil
	})

	// gd_request_notification_permission pide el permiso de notificaciones.
	//
	// En Windows no hace falta permiso (no hay notificaciones nativas).
	// TODO(Fase 5): pedir POST_NOTIFICATIONS en Android 13+.
	s.Register("gd_request_notification_permission", func(_ context.Context, _ map[string]any) (any, error) {
		status, err := native.RequestNotificationPermission()
		if err != nil {
			log.Printf("[Notificación] permiso de notificaciones: %v (no-Android)", err)
			return "unsupported", nil
		}
		return status, nil
	})

	// -----------------------------------------------------------------
	// Comandos de Android nativo (Fase 5)
	// -----------------------------------------------------------------

	// Los comandos `gd_start_native_signin`, `gd_take_last_native_result`,
	// `gd_request_drive_token` y `gd_take_drive_token_result` viven en
	// `android.go`: hablan con el puente JNI (`internal/android`), así que
	// en Windows devuelven un error explícito de "solo en Android".
}
