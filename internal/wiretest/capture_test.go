package wiretest

// Captura del contrato wire contra un worker REAL en local.
//
// No toca producción. Requiere el worker de `cloudflare-sync` corriendo con
// estado local:
//
//	npx wrangler d1 execute school-tracker-mined-go-wails-v3 --local --file=./schema.sql
//	npx wrangler kv key put --binding SCHOOL_ROUTING --local stp_fixture primary
//	npx wrangler dev --local --ip 127.0.0.1 --port 8791
//
//	y luego:
//	FIXTURE_WORKER_URL=http://127.0.0.1:8791 go test ./internal/wiretest -run Capturar -v
//
// La sesión empieza con `/reset` para que repetir la captura sobre la misma
// D1 local dé siempre el mismo resultado.

import (
	"os"
	"testing"
	"time"
)

func TestCapturarSesionWire(t *testing.T) {
	base := os.Getenv("FIXTURE_WORKER_URL")
	if base == "" {
		t.Skip("set FIXTURE_WORKER_URL (ej. http://127.0.0.1:8791) and re-run")
	}

	s := &Session{}
	s.Meta.CapturedAt = time.Now().UTC().Format(time.RFC3339)
	s.Meta.Worker = base + " (wrangler dev --local)"
	s.Meta.SchoolKey = SchoolKey
	s.Meta.Reloj = RelojFijo
	g := &grabador{baseURL: base, sesion: s}

	correrSesion(t, g)
	escribirSession(t, s)
}
