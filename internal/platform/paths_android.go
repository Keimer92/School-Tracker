//go:build android

package platform

import (
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// AppDataDir es el directorio privado de la app (`activity.getFilesDir()`).
// En Android no hay acceso a "Documentos": el sandbox de la app es el único
// lugar estable para la base de datos. Los exports a Descargas públicas se
// hacen vía MediaStore desde Kotlin (Fase 5).
func AppDataDir() string {
	return application.Android.StoragePath()
}

// DocumentsDir cae dentro del sandbox: es el equivalente más cercano a
// "Documentos" en Android.
func DocumentsDir() string {
	return filepath.Join(application.Android.StoragePath(), "Documents")
}

// CacheDir es la caché de la app.
func CacheDir() string {
	return filepath.Join(application.Android.StoragePath(), "cache")
}
