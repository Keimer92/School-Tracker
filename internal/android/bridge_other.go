//go:build !android || !cgo

// Versión "de escritorio" del puente: el JNI no existe fuera de Android (ni
// tampoco en builds Android sin cgo, como el de `wails3 generate bindings`),
// así que las funciones devuelven un error explícito y el código de negocio
// compila igual en todas las plataformas.
package android

import "errors"

// ErrNoAndroid es el error que devuelven todas las operaciones del puente
// cuando la app no corre en Android.
var ErrNoAndroid = errors.New(
	"esta función nativa solo está disponible en Android (el puente JNI no existe en esta plataforma)",
)

// callJava siempre falla fuera de Android.
func callJava(method, payload string) (string, error) {
	return "", ErrNoAndroid
}

// (stubs for the new helpers are unnecessary: commands.go calls callJava,
// which returns ErrNoAndroid on desktop, so they fail with the standard
// message and the frontend, which only invokes them on Android, never notices.)
