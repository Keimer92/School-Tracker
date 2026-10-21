package api_test

// Tests de los comandos de Drive/OAuth en el despachador.
//
// Ninguno de estos tests abre un navegador: el login de Google se prueba en
// `internal/drive` (servidor de callback por HTTP directo).

import (
	"os"
	"path/filepath"
	"testing"

	"schooltracker/internal/api"
	"schooltracker/internal/db"
)

// TestDriveCommandsRegistered comprueba que todos los comandos de Drive que
// usa el frontend estén registrados (y que los de Android nativo devuelvan un
// error explícito en vez de "comando no implementado todavía").
func TestDriveCommandsRegistered(t *testing.T) {
	svc := api.New()

	registered := map[string]bool{}
	for _, c := range svc.Commands() {
		registered[c] = true
	}

	comandos := []string{
		"gd_open_auth_webview",
		"gd_resolve_browser",
		"gd_open_url_browser",
		"gd_cancel_oauth",
		"gd_has_pending_oauth_code",
		"gd_wait_oauth_code",
		"gd_snapshot_db",
		"gd_write_temp_db",
		"gd_read_file_base64",
		"gd_write_file_base64",
		"gd_delete_backup",
		"gd_reload_database",
		"gd_create_backup",
		"gd_get_backups",
		"gd_import_db_from_file",
		"open_account_db",
		"desvincular_cuenta",
		"gd_salir_app",
		"gd_show_notification",
		"gd_request_notification_permission",
		// Android nativo (Fase 5): se registran igual, con error explícito.
		"gd_start_native_signin",
		"gd_take_last_native_result",
		"gd_request_drive_token",
		"gd_take_drive_token_result",
	}

	for _, c := range comandos {
		if !registered[c] {
			t.Errorf("el comando %q no está registrado", c)
		}
	}
}

// TestDriveResolveBrowser verifica que un navegador inexistente devuelve "".
func TestDriveResolveBrowser(t *testing.T) {
	svc := api.New()

	res, err := svc.Call(api.Request{
		Command: "gd_resolve_browser",
		Args:    map[string]any{"browser": "no-existe-este-navegador"},
	})
	if err != nil {
		t.Fatalf("gd_resolve_browser falló: %v", err)
	}
	if res != "" {
		t.Errorf("se esperaba %q, hubo %q", "", res)
	}

	// Sin preferencia tampoco hay nada que resolver: manda el del sistema.
	res, err = svc.Call(api.Request{Command: "gd_resolve_browser"})
	if err != nil {
		t.Fatalf("gd_resolve_browser (sin args) falló: %v", err)
	}
	if res != "" {
		t.Errorf("se esperaba %q, hubo %q", "", res)
	}
}

// TestDriveNativeAndroidCommandsError verifica que los comandos de Android
// nativo devuelven un error claro (no un panic ni un "no implementado").
func TestDriveNativeAndroidCommandsError(t *testing.T) {
	svc := api.New()

	for _, c := range []string{
		"gd_start_native_signin",
		"gd_take_last_native_result",
		"gd_request_drive_token",
		"gd_take_drive_token_result",
	} {
		if _, err := svc.Call(api.Request{Command: c}); err == nil {
			t.Errorf("%q debería devolver un error en Windows", c)
		}
	}
}

// TestDriveFileRoundTripThroughAPI prueba el round-trip de archivos a través
// del despachador (base64) y que `gd_write_file_base64` borre los laterales
// `-wal`/`-shm`.
func TestDriveFileRoundTripThroughAPI(t *testing.T) {
	svc := api.New()
	tmp := t.TempDir()
	path := filepath.Join(tmp, "prueba.bin")

	if err := os.WriteFile(path+"-wal", []byte("wal viejo"), 0o644); err != nil {
		t.Fatal(err)
	}

	contenido := "hola school tracker"
	if _, err := svc.Call(api.Request{
		Command: "gd_write_file_base64",
		Args: map[string]any{
			"path":          path,
			"contentBase64": "aG9sYSBzY2hvb2wgdHJhY2tlcg==",
		},
	}); err != nil {
		t.Fatalf("gd_write_file_base64 falló: %v", err)
	}

	if _, err := os.Stat(path + "-wal"); err == nil {
		t.Error("gd_write_file_base64 no borró el lateral -wal")
	}

	res, err := svc.Call(api.Request{
		Command: "gd_read_file_base64",
		Args:    map[string]any{"path": path},
	})
	if err != nil {
		t.Fatalf("gd_read_file_base64 falló: %v", err)
	}
	if res != "aG9sYSBzY2hvb2wgdHJhY2tlcg==" {
		t.Errorf("base64 inesperado: %v", res)
	}

	// El archivo escrito debe tener el contenido esperado.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != contenido {
		t.Errorf("contenido inesperado: %q", string(data))
	}
}

// TestDriveSnapshotThroughAPI comprueba que `gd_snapshot_db` devuelve una ruta
// existente y que no deja laterales sueltos.
func TestDriveSnapshotThroughAPI(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "school.db")

	conn, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	db.SetDefaultConn(conn)
	t.Cleanup(func() {
		_ = conn.Close()
		db.SetDefaultConn(nil)
	})
	t.Setenv(db.EnvDBPath, dbPath)

	svc := api.New()

	res, err := svc.Call(api.Request{Command: "gd_snapshot_db"})
	if err != nil {
		t.Fatalf("gd_snapshot_db falló: %v", err)
	}
	snap, ok := res.(string)
	if !ok || snap == "" {
		t.Fatalf("gd_snapshot_db no devolvió una ruta: %v", res)
	}
	if _, err := os.Stat(snap); err != nil {
		t.Fatalf("no se creó el snapshot: %v", err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(snap + suffix); err == nil {
			t.Errorf("el snapshot no debería tener el lateral %q", snap+suffix)
		}
	}
}
