package wiretest

// Replay del contrato wire: la MISMA sesión determinista corre contra las
// respuestas grabadas y exige que cada petición salga byte a byte como en la
// captura. Si el motor (o una refactorización del sync-kit) desvía un solo
// byte del contrato, este test falla — sin red.

import (
	"testing"
)

func TestReplayDelContratoWire(t *testing.T) {
	s := leerSession(t)
	p := &reproductor{t: t, exchanges: s.Exchanges}
	defer p.cerrar()

	correrSesion(t, p)
}
