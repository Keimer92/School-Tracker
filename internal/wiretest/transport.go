package wiretest

// Grabador y reproductor del transporte HTTP.
//
// La sesión (session.go) es idéntica en ambos modos: lo único que cambia es
// el RoundTripper. El grabador reescribe la URL al worker real y registra
// cada intercambio (bytes de ida y de vuelta). El reproductor sirve esos
// bytes en orden y exige que la petición salga BYTE-FOR-BYTE igual: así el
// contrato wire queda clavado sin tocar la red.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Exchange es un ida-y-vuelta del contrato wire.
type Exchange struct {
	Path     string `json:"path"`
	Status   int    `json:"status"`
	Request  string `json:"request"`  // cuerpo JSON crudo enviado por el motor
	Response string `json:"response"` // cuerpo JSON crudo del worker
}

// Session es el archivo de fixtures completo.
type Session struct {
	Meta struct {
		CapturedAt string `json:"capturedAt"`
		Worker     string `json:"worker"`
		SchoolKey  string `json:"schoolKey"`
		Reloj      string `json:"pinnedClock"`
	} `json:"meta"`
	Exchanges []Exchange `json:"exchanges"`
}

// fixturePath resolves the kit's protocol fixture relative to this package.
// The kit now lives inside Compass Go UX (kit-d1/), so from here we climb to
// "Go + Wails v3" and descend into Compass Go UX/kit-d1/protocol/fixtures.
// It is the single source of truth for the Go replay and for the worker's
// parity harness (Phase 2); the copy under cloudflare-sync/fixtures is the
// frozen legacy recording of the pre-kit worker.
func fixturePath() string {
	_, here, _, _ := runtime.Caller(0)
	return filepath.Join(
		filepath.Dir(here),
		"..", "..", "..",
		"Compass Go UX", "kit-d1", "protocol", "fixtures", "wire-session.json",
	)
}

func escribirSession(t *testing.T, s *Session) {
	t.Helper()
	p := fixturePath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("creando la carpeta de fixtures: %v", err)
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		t.Fatalf("serializando la sesión: %v", err)
	}
	if err := os.WriteFile(p, append(raw, '\n'), 0o644); err != nil {
		t.Fatalf("escribiendo %s: %v", p, err)
	}
	t.Logf("fixture escrito en %s (%d intercambios)", p, len(s.Exchanges))
}

func leerSession(t *testing.T) *Session {
	t.Helper()
	raw, err := os.ReadFile(fixturePath())
	if err != nil {
		t.Fatalf("leyendo el fixture (¿corrió la captura?): %v", err)
	}
	var s Session
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatalf("parseando el fixture: %v", err)
	}
	return &s
}

func bodyString(r *http.Request) string {
	if r.Body == nil {
		return ""
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return "<leyendo el cuerpo: " + err.Error() + ">"
	}
	return string(raw)
}

// grabador forwards to the real worker and records every exchange.
type grabador struct {
	baseURL string // http://127.0.0.1:<port>
	sesion  *Session
}

func (g *grabador) RoundTrip(r *http.Request) (*http.Response, error) {
	body := bodyString(r)
	r.Body = io.NopCloser(strings.NewReader(body))

	real, err := http.NewRequest(r.Method, g.baseURL+r.URL.Path, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range r.Header {
		for _, h := range v {
			real.Header.Add(k, h)
		}
	}
	resp, err := http.DefaultTransport.RoundTrip(real)
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	g.sesion.Exchanges = append(g.sesion.Exchanges, Exchange{
		Path: r.URL.Path, Status: resp.StatusCode, Request: body, Response: string(raw),
	})
	return &http.Response{
		StatusCode: resp.StatusCode,
		Header:     resp.Header,
		Body:       io.NopCloser(bytes.NewReader(raw)),
	}, nil
}

// reproductor sirve la sesión grabada y verifica las peticiones byte a byte.
type reproductor struct {
	t         *testing.T
	exchanges []Exchange
	next      int
}

func (p *reproductor) RoundTrip(r *http.Request) (*http.Response, error) {
	p.t.Helper()
	if p.next >= len(p.exchanges) {
		return nil, fmt.Errorf("el motor pidió %s y el fixture se agotó (%d intercambios)", r.URL.Path, len(p.exchanges))
	}
	x := p.exchanges[p.next]
	p.next++

	body := bodyString(r)
	if x.Path != r.URL.Path {
		p.t.Fatalf("intercambio %d: el motor pidió %q, el fixture tiene %q", p.next, r.URL.Path, x.Path)
	}
	if body != x.Request {
		p.t.Errorf("intercambio %d (%s): la petición cambió byte a byte\n grabado: %s\n replay:  %s",
			p.next, x.Path, x.Request, body)
	}
	return &http.Response{
		StatusCode: x.Status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(x.Response)),
	}, nil
}

func (p *reproductor) cerrar() {
	p.t.Helper()
	if p.next != len(p.exchanges) {
		p.t.Fatalf("la sesión reprodujo %d de %d intercambios", p.next, len(p.exchanges))
	}
}
