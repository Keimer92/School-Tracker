// Package drive implementa el login OAuth de Google Drive (escritorio/Windows)
// y las primitivas de archivo que usa la sincronización con Drive.
//
// PORTADO DE: `src-tauri/src/lib.rs` del proyecto Tauri original (solo lectura).
//
// La diferencia central con el original: en vez de un servidor TCP crudo que
// aceptaba UNA conexión y grepeaba "code=" en la petición, acá hay un
// servidor HTTP real (`net/http`) en `127.0.0.1:<puerto>` que sirve la página
// de callback. Motivo: el `redirect_uri` del frontend es
// `http://localhost:51733/callback`, o sea que Google hace una petición HTTP
// completa y espera una respuesta: si solo se acepta el socket y se cierra,
// el navegador muestra "ERR_CONNECTION_RESET" y el usuario no ve la
// confirmación de "ya podés cerrar esta pestaña".
package drive

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// DefaultOAuthPort es el puerto del callback de OAuth cuando la URL de
// autenticación no trae un `redirect_uri` con puerto explícito.
const DefaultOAuthPort = 51733

// oauthTimeout es el tiempo máximo que se espera el código (300 s).
//
// En el Rust eran 1500 iteraciones × 200 ms. Con navegador real el usuario
// puede tener que escribir su contraseña o pasar el 2FA, y eso tarda bastante
// más que completar la pantalla de consentimiento.
const oauthTimeout = 300 * time.Second

// oauthPollInterval es cada cuánto se consulta el estado compartido.
const oauthPollInterval = 200 * time.Millisecond

// ---------------------------------------------------------------------------
// Estado global del OAuth
// ---------------------------------------------------------------------------

// oauthState es el estado compartido del flujo de login: el código pendiente,
// el error pendiente y la bandera de cancelación.
//
// Es global (como el `OnceLock<Mutex<Option<String>>>` del Rust) porque lo
// consultan comandos distintos: `gd_open_auth_webview` (que espera el código),
// `gd_has_pending_oauth_code`, `gd_wait_oauth_code` y `gd_cancel_oauth`.
type oauthState struct {
	mu        sync.Mutex
	code      string
	err       error
	cancelled bool
}

var globalOAuthState = &oauthState{}

// ResetOAuthState limpia el estado (código, error y cancelación).
//
// Se llama al arrancar un login nuevo: si no, el código de un intento anterior
// "envenenaría" el nuevo.
func ResetOAuthState() {
	globalOAuthState.mu.Lock()
	defer globalOAuthState.mu.Unlock()
	globalOAuthState.code = ""
	globalOAuthState.err = nil
	globalOAuthState.cancelled = false
}

// StoreOAuthCode guarda el código de autorización recibido.
func StoreOAuthCode(code string) {
	if code == "" {
		return
	}
	globalOAuthState.mu.Lock()
	defer globalOAuthState.mu.Unlock()
	globalOAuthState.code = code
	globalOAuthState.err = nil
}

// StoreOAuthError guarda el error devuelto por Google (p. ej. `access_denied`).
func StoreOAuthError(err error) {
	if err == nil {
		return
	}
	globalOAuthState.mu.Lock()
	defer globalOAuthState.mu.Unlock()
	globalOAuthState.err = err
	globalOAuthState.code = ""
}

// TakeOAuthCode devuelve el código pendiente y lo consume (solo una vez).
func TakeOAuthCode() (string, bool) {
	globalOAuthState.mu.Lock()
	defer globalOAuthState.mu.Unlock()
	if globalOAuthState.code == "" {
		return "", false
	}
	code := globalOAuthState.code
	globalOAuthState.code = ""
	return code, true
}

// TakeOAuthError devuelve el error pendiente y lo consume.
func TakeOAuthError() error {
	globalOAuthState.mu.Lock()
	defer globalOAuthState.mu.Unlock()
	err := globalOAuthState.err
	globalOAuthState.err = nil
	return err
}

// HasPendingOAuthCode informa si hay un código esperando a ser recogido.
func HasPendingOAuthCode() bool {
	globalOAuthState.mu.Lock()
	defer globalOAuthState.mu.Unlock()
	return globalOAuthState.code != ""
}

// CancelOAuth marca el flujo como cancelado y descarta el código pendiente.
func CancelOAuth() {
	globalOAuthState.mu.Lock()
	defer globalOAuthState.mu.Unlock()
	globalOAuthState.cancelled = true
	globalOAuthState.code = ""
	globalOAuthState.err = nil
}

// OAuthCancelled informa si el flujo fue cancelado (y consume la bandera).
func OAuthCancelled() bool {
	globalOAuthState.mu.Lock()
	defer globalOAuthState.mu.Unlock()
	if !globalOAuthState.cancelled {
		return false
	}
	globalOAuthState.cancelled = false
	return true
}

// ---------------------------------------------------------------------------
// Servidor HTTP de callback
// ---------------------------------------------------------------------------

// CallbackServer es el servidor HTTP local que recibe el callback de Google.
type CallbackServer struct {
	srvs []*http.Server
	ln   net.Listener
	mu   sync.Mutex
	// port es el puerto realmente escucha (puede diferir del pedido si se
	// pidió el 0 = "cualquiera libre", que usan los tests).
	port int
}

// Port devuelve el puerto en el que está escuchando el servidor.
func (s *CallbackServer) Port() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.port
}

// Close detiene el servidor.
func (s *CallbackServer) Close() error {
	if s == nil {
		return nil
	}
	var firstErr error
	for _, srv := range s.srvs {
		if err := srv.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// StartCallbackServer levanta el servidor HTTP de callback en
// `127.0.0.1:<port>`.
//
// Con `port == 0` se escucha en un puerto libre cualquiera (solo tests).
//
// ⚠️ Se abre ALSO un listener en `[::1]`: el `redirect_uri` del frontend es
// `http://localhost:51733/callback` y en Windows `localhost` puede resolver
// primero a IPv6 (`::1`). Con solo el listener de IPv4, el navegador se
// conectaría a `::1` y no llegaría nada. Si IPv6 no está disponible, el
// listener IPv4 sigue funcionando.
func StartCallbackServer(port int) (*CallbackServer, error) {
	addr := net.JoinHostPort("127.0.0.1", fmt.Sprintf("%d", port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("No se pudo iniciar el servidor local en %s: %w", addr, err)
	}

	actualPort := ln.Addr().(*net.TCPAddr).Port

	s := &CallbackServer{ln: ln, port: actualPort}
	s.srvs = append(s.srvs, serve(ln))

	// Segundo listener: IPv6 loopback (mismo puerto).
	if v6, err := net.Listen("tcp", net.JoinHostPort("::1", fmt.Sprintf("%d", actualPort))); err == nil {
		s.srvs = append(s.srvs, serve(v6))
	} else {
		log.Printf("[OAuth] sin listener IPv6 (localhost resuelve a 127.0.0.1): %v", err)
	}

	log.Printf("[OAuth] servidor de callback escuchando en http://127.0.0.1:%d", actualPort)
	return s, nil
}

// serve levanta un `http.Server` sobre el listener, en background.
func serve(ln net.Listener) *http.Server {
	srv := &http.Server{
		Handler:           callbackHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[OAuth] el servidor de callback se detuvo: %v", err)
		}
	}()
	return srv
}

// callbackHandler arma el handler HTTP del callback.
//
// Reglas:
//   - `/callback?code=...`  → guarda el código y responde la página de éxito.
//   - `/callback?error=...` → guarda el error y responde la página de error.
//   - cualquier otra ruta   → 404.
func callbackHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isCallbackPath(r.URL.Path) {
			http.NotFound(w, r)
			return
		}

		query := r.URL.Query()

		if code := strings.TrimSpace(query.Get("code")); code != "" {
			StoreOAuthCode(code)
			log.Printf("[OAuth] código recibido (len=%d)", len(code))
			writeHTML(w, http.StatusOK, successHTML())
			return
		}

		if errCode := strings.TrimSpace(query.Get("error")); errCode != "" {
			desc := query.Get("error_description")
			err := fmt.Errorf("Google devolvió un error: %s", errCode)
			if desc != "" {
				err = fmt.Errorf("Google devolvió un error: %s (%s)", errCode, desc)
			}
			StoreOAuthError(err)
			log.Printf("[OAuth] error de Google: %s", err)
			writeHTML(w, http.StatusOK, errorHTML(errCode, desc))
			return
		}

		http.NotFound(w, r)
	})
}

// isCallbackPath indica si la ruta es la del callback de Google.
func isCallbackPath(path string) bool {
	return strings.Contains(path, "callback")
}

// writeHTML responde con una página HTML.
func writeHTML(w http.ResponseWriter, status int, html string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(html))
}

// ---------------------------------------------------------------------------
// Parseo de la URL de autenticación
// ---------------------------------------------------------------------------

// ExtractOAuthPort saca el puerto del `redirect_uri` de la URL de
// autenticación de Google.
//
// Si no hay `redirect_uri` o no trae puerto, devuelve `DefaultOAuthPort`
// (51733), que es el que usa el frontend.
func ExtractOAuthPort(authURL string) int {
	parsed, err := url.Parse(authURL)
	if err != nil {
		return DefaultOAuthPort
	}
	redirect := parsed.Query().Get("redirect_uri")
	if redirect == "" {
		return DefaultOAuthPort
	}
	rp, err := url.Parse(redirect)
	if err != nil {
		return DefaultOAuthPort
	}
	if p := rp.Port(); p != "" {
		var port int
		if _, err := fmt.Sscanf(p, "%d", &port); err == nil && port > 0 {
			return port
		}
	}
	return DefaultOAuthPort
}

// ExtractOAuthCodeFromURL saca el `code=` de una URL de callback.
func ExtractOAuthCodeFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return parsed.Query().Get("code")
}

// ExtractOAuthErrorFromURL saca el `error=` de una URL de callback.
//
// Valores típicos: `access_denied` (el usuario cerró o Google lo bloquea),
// `redirect_uri_mismatch`, `invalid_client`, `invalid_scope` o
// `disallowed_useragent` (login dentro de una WebView embebida).
func ExtractOAuthErrorFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return parsed.Query().Get("error")
}

// ---------------------------------------------------------------------------
// Flujo completo de login
// ---------------------------------------------------------------------------

// FocusFunc trae la ventana de la app al frente.
//
// Se inyecta desde `internal/api` porque el focus es cosa de la ventana de
// Wails (que solo existe en el proceso de la app), no del paquete `drive`.
type FocusFunc func(motivo string)

// OpenAuthWebView inicia el login OAuth de Google y devuelve el `code`.
//
// A pesar del nombre (histórico, cuando todas las plataformas usaban WebView
// embebida), en Windows abre el **navegador del sistema**: Google bloquea el
// login dentro de WebViews (`error=disallowed_useragent`) y además la WebView2
// embebida no comparte la sesión de Google (el usuario tenía que reingresar
// sus credenciales).
//
// El flujo es:
//  1. se parsea el puerto del `redirect_uri`;
//  2. se levanta el servidor HTTP de callback en `127.0.0.1:<puerto>`;
//  3. se abre la URL en el navegador;
//  4. se espera el código (polling cada 200 ms, hasta 300 s).
func OpenAuthWebView(authURL, browser string, focus FocusFunc) (string, error) {
	if focus == nil {
		focus = func(string) {}
	}

	port := ExtractOAuthPort(authURL)
	ResetOAuthState()

	srv, err := EnsureCallbackServer(port)
	if err != nil {
		return "", err
	}
	log.Printf("[OAuth] servidor de callback en el puerto %d", srv.Port())

	if err := OpenURL(authURL, browser); err != nil {
		return "", fmt.Errorf("No se pudo abrir el navegador del sistema: %w", err)
	}

	deadline := time.Now().Add(oauthTimeout)
	for time.Now().Before(deadline) {
		if OAuthCancelled() {
			focus("cancelado")
			return "", errors.New("Autenticación cancelada")
		}
		if code, ok := TakeOAuthCode(); ok {
			focus("código recibido")
			return code, nil
		}
		if err := TakeOAuthError(); err != nil {
			focus("error de OAuth")
			return "", err
		}
		time.Sleep(oauthPollInterval)
	}

	focus("timeout")
	return "", errors.New("Tiempo de espera agotado (¿se completó el login en el navegador?)")
}

// WaitOAuthCode espera a que llegue el código de autorización.
//
// Es el "polling de respaldo": el frontend lo usa cuando el comando
// `gd_open_auth_webview` no llegó a devolver (por ejemplo, si se recargó la
// WebView del login).
func WaitOAuthCode(timeoutSecs int, focus FocusFunc) (string, error) {
	if focus == nil {
		focus = func(string) {}
	}
	if timeoutSecs <= 0 {
		timeoutSecs = 10
	}

	deadline := time.Now().Add(time.Duration(timeoutSecs) * time.Second)
	for time.Now().Before(deadline) {
		if OAuthCancelled() {
			// El código pendiente ya lo limpia `CancelOAuth`.
			focus("cancelado (polling de respaldo)")
			return "", errors.New("Autenticación cancelada")
		}
		if code, ok := TakeOAuthCode(); ok {
			focus("código recibido (polling de respaldo)")
			return code, nil
		}
		if err := TakeOAuthError(); err != nil {
			focus("error de OAuth (polling de respaldo)")
			return "", err
		}
		time.Sleep(oauthPollInterval)
	}

	focus("timeout (polling de respaldo)")
	return "", errors.New("Tiempo de espera agotado")
}

// ---------------------------------------------------------------------------
// Servidor único (singleton)
// ---------------------------------------------------------------------------

var (
	callbackMu     sync.Mutex
	callbackServer *CallbackServer
)

// EnsureCallbackServer devuelve el servidor de callback, levantándolo si hace
// falta.
//
// Si ya hay uno escuchando en el mismo puerto, se reutiliza (así un segundo
// login no rompe el primero). Si el puerto cambió, se cierra el anterior.
func EnsureCallbackServer(port int) (*CallbackServer, error) {
	callbackMu.Lock()
	defer callbackMu.Unlock()

	if callbackServer != nil {
		if callbackServer.Port() == port {
			return callbackServer, nil
		}
		_ = callbackServer.Close()
		callbackServer = nil
	}

	srv, err := StartCallbackServer(port)
	if err != nil {
		return nil, err
	}
	callbackServer = srv
	return srv, nil
}

// StopCallbackServer cierra el servidor de callback (lo usan los tests).
func StopCallbackServer() {
	callbackMu.Lock()
	defer callbackMu.Unlock()
	if callbackServer != nil {
		_ = callbackServer.Close()
		callbackServer = nil
	}
}
