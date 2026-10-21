package api_test

// Comandos de auto-actualización: los cuatro que usa el frontend.
//
// La app real inicializa el actualizador en `main.go` (`updater.Configure`),
// así que en los tests el `pkg/updater` no está configurado: los comandos
// tienen que fallar con un error EXPLÍCITO, nunca con "comando no implementado".

import (
	"strings"
	"testing"

	"schooltracker/internal/api"
)

// TestComandosUpdaterRegistrados comprueba que los cuatro comandos existen.
func TestComandosUpdaterRegistrados(t *testing.T) {
	svc := api.New()

	registrados := map[string]bool{}
	for _, c := range svc.Commands() {
		registrados[c] = true
	}

	for _, c := range []string{"updater_check", "updater_download", "updater_install", "updater_cancel"} {
		if !registrados[c] {
			t.Errorf("falta el comando %q", c)
		}
	}
}

// TestComandosUpdaterSinConfigurar: sin `updater.Configure` los comandos
// devuelven un error claro (no "comando no implementado todavía").
func TestComandosUpdaterSinConfigurar(t *testing.T) {
	svc := api.New()

	for _, c := range []string{"updater_check", "updater_download", "updater_install"} {
		_, err := svc.Call(api.Request{Command: c, Args: map[string]any{}})
		if err == nil {
			t.Errorf("%q: se esperaba un error sin actualizador configurado", c)
			continue
		}
		if strings.Contains(err.Error(), "no implementado") {
			t.Errorf("%q: el comando no está registrado: %v", c, err)
		}
	}
}

// TestComandoUpdaterCancel: cancelar sin descarga en curso no falla.
func TestComandoUpdaterCancel(t *testing.T) {
	svc := api.New()
	if _, err := svc.Call(api.Request{Command: "updater_cancel", Args: map[string]any{}}); err != nil {
		t.Errorf("updater_cancel: %v", err)
	}
}
