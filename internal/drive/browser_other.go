//go:build !windows && !android

package drive

// Resolución y apertura del navegador en Linux/macOS.
//
// (El equivalente de Windows está en `browser_windows.go` y el de Android en
// `browser_android.go`.)

import (
	"fmt"
	"log"
	"os/exec"
	"runtime"
)

// ResolveBrowser devuelve "" en Linux/macOS: no hay selector de navegador.
func ResolveBrowser(browser string) string {
	return ""
}

// OpenURL abre la URL con la herramienta del sistema (`xdg-open` en Linux,
// `open` en macOS).
func OpenURL(url, browser string) error {
	if url == "" {
		return fmt.Errorf("URL vacía")
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	default:
		return fmt.Errorf("no hay navegador del sistema conocido para %s", runtime.GOOS)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("No se pudo abrir el navegador del sistema: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	log.Printf("[Browser] URL abierta con el navegador del sistema")
	return nil
}
