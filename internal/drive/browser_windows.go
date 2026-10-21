package drive

// Resolución y apertura del navegador en WINDOWS.
//
// PORTADO DE: `candidatos_navegador()` / `abrir_con_navegador()` /
// `gd_resolve_browser()` / `gd_open_url_browser()` de `src-tauri/src/lib.rs`.
//
// Por qué NO usar la asociación `http`/`https` del usuario: en Windows esa
// asociación casi siempre apunta a Edge (Edge se auto-registra al instalarse
// y es el "predeterminado" de Windows 11), aunque la persona use Firefox a
// diario. Cuando el usuario elige un navegador explícitamente en Ajustes, lo
// arrancamos nosotros con su ejecutable, sin depender de esa asociación.
//
// Se prueba primero la ruta ABSOLUTA (Chrome y Edge casi nunca están en el
// PATH) y al final el nombre pelado, que cubre instalaciones atípicas y lo
// resuelve el propio `exec` vía el PATH del proceso.

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// browserCandidates devuelve las rutas donde puede estar el ejecutable del
// navegador `id`, en orden de probabilidad.
//
// `id` puede ser `firefox`, `chrome`, `edge`, `brave` o cualquier otra cosa:
// en ese caso se trata como una ruta/custom ya resuelta.
func browserCandidates(id string) []string {
	pf := envOr("ProgramFiles", `C:\Program Files`)
	pf86 := envOr("ProgramFiles(x86)", `C:\Program Files (x86)`)
	local := os.Getenv("LOCALAPPDATA")

	switch strings.ToLower(strings.TrimSpace(id)) {
	case "firefox":
		return withLocal([]string{
			filepath.Join(pf, "Mozilla Firefox", "firefox.exe"),
			filepath.Join(pf86, "Mozilla Firefox", "firefox.exe"),
		}, local, "Mozilla Firefox", "firefox.exe", "firefox.exe")

	case "chrome":
		return withLocal([]string{
			filepath.Join(pf, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
		}, local, "Google", "Chrome", "Application", "chrome.exe", "chrome.exe")

	case "edge":
		return withLocal([]string{
			filepath.Join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
		}, local, "Microsoft", "Edge", "Application", "msedge.exe", "msedge.exe")

	case "brave":
		return withLocal([]string{
			filepath.Join(pf, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
			filepath.Join(pf86, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
		}, local, "BraveSoftware", "Brave-Browser", "Application", "brave.exe", "brave.exe")

	default:
		// Cualquier otro valor se trata como una ruta/custom ya resuelta.
		return []string{id}
	}
}

// withLocal agrega el candidato de `%LOCALAPPDATA%` (si existe la variable) y
// el nombre pelado al final.
func withLocal(list []string, local string, parts ...string) []string {
	if local != "" {
		localPath := filepath.Join(append([]string{local}, parts[:len(parts)-1]...)...)
		list = append(list, localPath)
	}
	return append(list, parts[len(parts)-1])
}

// envOr lee una variable de entorno con un valor por defecto.
func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// ResolveBrowser devuelve la ruta del ejecutable que se usaría para
// `browser`, o `""` si no se encuentra ninguno.
//
// No abre nada: es solo el diagnóstico que muestra el selector
// ("Se abrirá: C:\...\firefox.exe"), para que el usuario pueda confirmar si
// su preferencia se aplicó de verdad.
func ResolveBrowser(browser string) string {
	id := strings.TrimSpace(browser)
	// Sin preferencia no hay nada que resolver: manda el del sistema.
	if id == "" || id == "default" {
		return ""
	}
	for _, exe := range browserCandidates(id) {
		if resolved, ok := resolveExecutable(exe); ok {
			return resolved
		}
	}
	log.Printf("[Browser] no se encontró el ejecutable de %q", id)
	return ""
}

// resolveExecutable devuelve la ruta real de un ejecutable.
//
// Para una ruta absoluta/absoluta con separadores basta con que el archivo
// exista. Para un nombre pelado (`chrome.exe`) se consulta el PATH: el Rust
// solo miraba `Path::is_file`, así que nunca encontraba los nombres pelados
// y el selector de navegador siempre mostraba una ruta vacía.
func resolveExecutable(exe string) (string, bool) {
	if exe == "" {
		return "", false
	}
	if strings.ContainsAny(exe, `/\`) {
		info, err := os.Stat(exe)
		if err != nil || info.IsDir() {
			return "", false
		}
		return exe, true
	}
	path, err := exec.LookPath(exe)
	if err != nil {
		return "", false
	}
	return path, true
}

// OpenURL abre la URL con el navegador que el usuario eligió.
//
// Si el elegido no está instalado (o falla), cae al navegador del sistema:
// **elegir un navegador nunca puede romper el login**. Si tampoco hay
// navegador del sistema, devuelve un error claro.
func OpenURL(url, browser string) error {
	if url == "" {
		return fmt.Errorf("URL vacía")
	}

	// 1) Navegador elegido explícitamente en Ajustes (si no, el del sistema).
	id := strings.TrimSpace(browser)
	if id != "" && id != "default" {
		if openWithBrowser(url, id) {
			return nil
		}
		// Si falla se sigue con el del sistema, con un aviso en consola: mejor
		// un login en Edge que un login imposible.
		log.Printf("[Browser] el navegador elegido (%q) no se pudo abrir; se usa el del sistema", id)
	}

	// 2) Navegador del sistema: respeta la asociación http/https del usuario.
	return openWithSystemBrowser(url)
}

// openWithBrowser intenta abrir la URL con el navegador `id`.
//
// Devuelve false si no se pudo (no está instalado, la ruta está mal, etc.).
func openWithBrowser(url, id string) bool {
	for _, exe := range browserCandidates(id) {
		resolved, ok := resolveExecutable(exe)
		if !ok {
			continue
		}
		cmd := exec.Command(resolved, url)
		if err := cmd.Start(); err != nil {
			log.Printf("[Browser] no se pudo lanzar %q (%s): %v", id, resolved, err)
			continue
		}
		// El proceso se queda vivo: el navegador sigue abierto.
		go func() { _ = cmd.Wait() }()
		log.Printf("[Browser] abierto con %q (%s), como pedía el usuario", id, resolved)
		return true
	}
	return false
}

// openWithSystemBrowser abre la URL con el navegador del sistema.
//
// En Windows: `rundll32 url.dll,FileProtocolHandler <url>`, que es
// exactamente lo que hace un doble clic sobre un enlace.
func openWithSystemBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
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
	return nil
}
