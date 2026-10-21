//go:build android

package drive

// Resolución y apertura del navegador en ANDROID.
//
// En Android no hay "navegador elegido": el sistema decide. La app usa el
// Sign-In nativo de Google (el puente JNI de `internal/android`), así que esta
// función solo sirve para abrir URLs en el navegador del sistema.
//
// (El equivalente de escritorio está en `browser_windows.go`.)

import (
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// ResolveBrowser devuelve "" en Android: no hay selector de navegador.
//
// El frontend lo usa solo como diagnóstico ("Se abrirá: …").
func ResolveBrowser(browser string) string {
	return ""
}

// OpenURL abre la URL en el navegador del sistema de Android.
func OpenURL(url, browser string) error {
	if url == "" {
		return fmt.Errorf("URL vacía")
	}
	application.Android.OpenURL(url)
	return nil
}
