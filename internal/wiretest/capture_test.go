package wiretest

// Captura del contrato wire contra un worker REAL en local.
//
// No toca producción. Requires the kit's school-tracker worker instance running
// with local state:
//
//	cd "D:/Mis Proyectos/Core Station/Cloudflare D1/worker/instances/school-tracker"
//	npx wrangler d1 execute school-tracker-mined-go-wails-v3 --local --file=./schema.sql
//	npx wrangler kv key put --binding SCHOOL_ROUTING --local stp_fixture primary
//	npx wrangler dev --local --ip 127.0.0.1 --port 8791
//
//	y luego:
//	FIXTURE_WORKER_URL=http://127.0.0.1:8791 go test ./internal/wiretest -run Capturar -v
//
// The captured session is written to the kit's protocol fixture, next to the
// engine that produced it. La sesión empieza con `/reset` para que repetir la
// captura sobre la misma D1 local dé siempre el mismo resultado.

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
