package drive

// Tests del flujo OAuth y de las primitivas de archivo.
//
// IMPORTANTÍSIMO: estos tests NO abren ningún navegador. Se prueba el
// servidor de callback por HTTP directo y el estado compartido.

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schooltracker/internal/db"
)

// get hace un GET al servidor de callback y devuelve el status y el cuerpo.
func get(t *testing.T, url string) (int, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s falló: %v", url, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

// TestCallbackServerCapturesCode verifica que el servidor del callback
// captura el `?code=` y responde la página de confirmación.
func TestCallbackServerCapturesCode(t *testing.T) {
	ResetOAuthState()

	srv, err := StartCallbackServer(0)
	if err != nil {
		t.Fatalf("no se pudo levantar el servidor: %v", err)
	}
	defer srv.Close()

	url := "http://127.0.0.1:" + itoa(srv.Port()) + "/callback?code=abc"
	status, body := get(t, url)

	if status != http.StatusOK {
		t.Fatalf("status esperado 200, hubo %d", status)
	}
	if !strings.Contains(body, "Conectado a Google Drive") {
		t.Errorf("la respuesta no es la página de confirmación: %q", body)
	}

	code, ok := TakeOAuthCode()
	if !ok {
		t.Fatal("no se guardó el código")
	}
	if code != "abc" {
		t.Errorf("código esperado %q, hubo %q", "abc", code)
	}
	if HasPendingOAuthCode() {
		t.Error("el código no debería quedar pendiente después de tomarlo")
	}
}

// TestCallbackServerError verifica que un `?error=access_denied` devuelve el
// error.
func TestCallbackServerError(t *testing.T) {
	ResetOAuthState()

	srv, err := StartCallbackServer(0)
	if err != nil {
		t.Fatalf("no se pudo levantar el servidor: %v", err)
	}
	defer srv.Close()

	url := "http://127.0.0.1:" + itoa(srv.Port()) + "/callback?error=access_denied"
	status, body := get(t, url)

	if status != http.StatusOK {
		t.Fatalf("status esperado 200, hubo %d", status)
	}
	if !strings.Contains(body, "access_denied") {
		t.Errorf("la respuesta no muestra el error: %q", body)
	}

	err = TakeOAuthError()
	if err == nil {
		t.Fatal("no se guardó el error de OAuth")
	}
	if !strings.Contains(err.Error(), "access_denied") {
		t.Errorf("el error no menciona access_denied: %v", err)
	}
}

// TestCallbackServerViaLocalhost verifica que el callback también llega
// entrando por "localhost" (que en Windows puede resolver a IPv6 `::1`, no a
// `127.0.0.1`).
func TestCallbackServerViaLocalhost(t *testing.T) {
	ResetOAuthState()

	srv, err := StartCallbackServer(0)
	if err != nil {
		t.Fatalf("no se pudo levantar el servidor: %v", err)
	}
	defer srv.Close()

	url := "http://localhost:" + itoa(srv.Port()) + "/callback?code=via-localhost"
	status, _ := get(t, url)
	if status != http.StatusOK {
		t.Fatalf("status esperado 200, hubo %d", status)
	}

	code, ok := TakeOAuthCode()
	if !ok {
		t.Fatal("no se guardó el código")
	}
	if code != "via-localhost" {
		t.Errorf("código esperado %q, hubo %q", "via-localhost", code)
	}
}

// TestCallbackServerUnknownPath verifica que cualquier otra ruta responde 404.
func TestCallbackServerUnknownPath(t *testing.T) {
	ResetOAuthState()

	srv, err := StartCallbackServer(0)
	if err != nil {
		t.Fatalf("no se pudo levantar el servidor: %v", err)
	}
	defer srv.Close()

	status, _ := get(t, "http://127.0.0.1:"+itoa(srv.Port())+"/otra/ruta")
	if status != http.StatusNotFound {
		t.Errorf("status esperado 404, hubo %d", status)
	}
}

// TestPendingWaitAndCancel verifica el estado compartido:
// `gd_has_pending_oauth_code`, `gd_wait_oauth_code` y `gd_cancel_oauth`.
func TestPendingWaitAndCancel(t *testing.T) {
	ResetOAuthState()

	if HasPendingOAuthCode() {
		t.Fatal("no debería haber un código pendiente al arrancar")
	}

	StoreOAuthCode("code-123")
	if !HasPendingOAuthCode() {
		t.Fatal("debería haber un código pendiente")
	}

	code, err := WaitOAuthCode(2, nil)
	if err != nil {
		t.Fatalf("WaitOAuthCode falló: %v", err)
	}
	if code != "code-123" {
		t.Errorf("código esperado %q, hubo %q", "code-123", code)
	}
	if HasPendingOAuthCode() {
		t.Error("el código no debería quedar pendiente")
	}

	// Cancelar limpia el estado pendiente.
	StoreOAuthCode("code-456")
	CancelOAuth()
	if HasPendingOAuthCode() {
		t.Error("gd_cancel_oauth debería limpiar el código pendiente")
	}
	if _, err := WaitOAuthCode(1, nil); err == nil {
		t.Error("WaitOAuthCode debería devolver error tras la cancelación")
	}
}

// TestExtractOAuthPort verifica el parseo del puerto del `redirect_uri`.
func TestExtractOAuthPort(t *testing.T) {
	cases := []struct {
		url  string
		want int
	}{
		{"https://accounts.google.com/o/oauth2/auth?client_id=x&redirect_uri=http%3A%2F%2Flocalhost%3A51733%2Fcallback", DefaultOAuthPort},
		{"https://accounts.google.com/o/oauth2/auth?client_id=x&redirect_uri=http%3A%2F%2Flocalhost%3A12345%2Fcallback", 12345},
		{"https://accounts.google.com/o/oauth2/auth?client_id=x", DefaultOAuthPort},
		{"no es una url", DefaultOAuthPort},
	}
	for _, c := range cases {
		if got := ExtractOAuthPort(c.url); got != c.want {
			t.Errorf("ExtractOAuthPort(%q) = %d, se esperaba %d", c.url, got, c.want)
		}
	}
}

// TestResolveBrowserMissing verifica que un navegador inexistente devuelve "".
func TestResolveBrowserMissing(t *testing.T) {
	if got := ResolveBrowser("no-existe-este-navegador"); got != "" {
		t.Errorf("se esperaba %q, hubo %q", "", got)
	}
	if got := ResolveBrowser(""); got != "" {
		t.Errorf("sin preferencia se esperaba %q, hubo %q", "", got)
	}
	if got := ResolveBrowser("default"); got != "" {
		t.Errorf("\"default\" se esperaba %q, hubo %q", "", got)
	}
}

// TestSnapshotAndFileRoundTrip verifica el snapshot de la base, el round-trip
// de base64 y que el snapshot no deje laterales `-wal`/`-shm` sueltos.
func TestSnapshotAndFileRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "school.db")

	conn, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("no se pudo abrir la base de prueba: %v", err)
	}
	db.SetDefaultConn(conn)
	t.Cleanup(func() {
		_ = conn.Close()
		db.SetDefaultConn(nil)
	})
	t.Setenv(db.EnvDBPath, dbPath)

	// 1) Snapshot consistente.
	snap, err := SnapshotDB()
	if err != nil {
		t.Fatalf("SnapshotDB falló: %v", err)
	}
	if _, err := os.Stat(snap); err != nil {
		t.Fatalf("no se creó el snapshot: %v", err)
	}

	// 2) El snapshot NO debe tener laterales sueltos.
	for _, suffix := range []string{"-wal", "-shm"} {
		lateral := snap + suffix
		if _, err := os.Stat(lateral); err == nil {
			t.Errorf("el snapshot no debería tener el lateral %q", lateral)
		}
	}

	// 3) Round-trip: leer en base64, escribir en otro lado, releer.
	b64, err := ReadFileBase64(snap)
	if err != nil {
		t.Fatalf("ReadFileBase64 falló: %v", err)
	}
	out := filepath.Join(tmp, "copia.db")

	// Se crea un lateral a propósito: `gd_write_file_base64` debe borrarlo
	// (si no, SQLite reproduce el WAL viejo sobre la base nueva).
	if err := os.WriteFile(out+"-wal", []byte("wal viejo"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := WriteFileBase64(out, b64); err != nil {
		t.Fatalf("WriteFileBase64 falló: %v", err)
	}
	if _, err := os.Stat(out + "-wal"); err == nil {
		t.Error("WriteFileBase64 no borró el lateral -wal")
	}

	b64b, err := ReadFileBase64(out)
	if err != nil {
		t.Fatalf("ReadFileBase64 (2) falló: %v", err)
	}
	if b64 != b64b {
		t.Error("el round-trip de base64 no conservó el contenido")
	}
}

// itoa convierte un int en string (helper chico para armar URLs).
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}
