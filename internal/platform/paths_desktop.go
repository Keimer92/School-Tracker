//go:build !android

package platform

import (
	"os"
	"path/filepath"
)

// AppDataDir es el directorio de datos de la app (configuración, base de datos).
//
// Windows: %APPDATA%\SchoolTracker
// macOS:   ~/Library/Application Support/SchoolTracker
// Linux:   $XDG_CONFIG_HOME/SchoolTracker
func AppDataDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base, _ = os.UserHomeDir()
	}
	return filepath.Join(base, "SchoolTracker")
}

// DocumentsDir es la carpeta "Documentos" del usuario.
func DocumentsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return AppDataDir()
	}
	return filepath.Join(home, "Documents")
}

// CacheDir es la carpeta de caché de la app.
func CacheDir() string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "SchoolTracker")
}
