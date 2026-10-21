// Package platform resuelve rutas y behaviours del sistema operativo.
//
// REGLA (heredada del proyecto Tauri): NUNCA hardcodear el separador de ruta
// ni armar un `file://` a mano. En Linux, mezclar `/` y `\` rompía el listado
// de plantillas de instrumentos. Todo pasa por acá.
package platform

import (
	"os"
	"path/filepath"
)

// JoinPath une segmentos de ruta con el separador del SO.
func JoinPath(parts ...string) string {
	return filepath.Join(parts...)
}

// FileURL convierte una ruta absoluta en una URL `file://` válida.
func FileURL(path string) string {
	return "file://" + filepath.ToSlash(path)
}

// EnsureDir crea el directorio (y sus padres) si no existe.
func EnsureDir(path string) error {
	return os.MkdirAll(path, 0o755)
}
