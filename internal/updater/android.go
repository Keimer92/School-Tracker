package updater

// Actualización en Android.
//
// Android no permite que una app se reemplace a sí misma en silencio, así que
// el flujo es: descargar el APK con progreso, verificar el sha256 del
// manifiesto y abrir el instalador del sistema (Java, vía JNI). El usuario
// confirma la instalación, como con cualquier APK.
//
// Dos reglas que no se pueden saltar:
//   - Si la app vino de Google Play, no se ofrece nada: la política prohíbe la
//     auto-actualización y Play ya la gestiona.
//   - El APK nuevo debe estar firmado con la MISMA clave que el instalado y
//     llevar un `versionCode` mayor, o el instalador lo rechaza.
//
// Las llamadas a Java pasan por variables para poder sustituirlas en tests
// (en escritorio el puente devuelve ErrNoAndroid).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"

	"schooltracker/internal/android"
	"schooltracker/internal/platform"
)

// ErrAndroidPermisoInstalacion: el usuario todavía no autorizó "instalar apps
// desconocidas" para School Tracker. Java ya abrió el ajuste y guardó el APK
// pendiente; al volver con el permiso concedido relanza el instalador solo.
var ErrAndroidPermisoInstalacion = errors.New(
	"needs_permission: habilitá «Instalar apps desconocidas» para School Tracker y volvé a la app")

// Hooks del puente nativo, sustituibles en tests.
var (
	origenInstaladorAndroid = func() (string, error) { return android.InstallerSource() }
	instalarApkAndroid      = func(path string) (string, error) { return android.InstallApk(path) }
)

// comprobarAndroid consulta el manifiesto con el artefacto android/arm64.
func (s *Service) comprobarAndroid(ctx context.Context) (*Estado, error) {
	s.mu.Lock()
	prov := s.prov
	version := s.version
	s.mu.Unlock()

	if origen, err := origenInstaladorAndroid(); err == nil && origen == "play" {
		return nil, ErrAndroidPlayStore
	}
	if prov == nil {
		return nil, errNoConfigurado
	}

	rel, err := prov.Check(ctx, wailsupdater.CheckRequest{
		CurrentVersion: version,
		Platform:       "android",
		Arch:           "arm64",
	})
	if err != nil {
		return nil, fmt.Errorf("no se pudo comprobar si hay actualizaciones: %w", err)
	}
	if rel == nil {
		return &Estado{
			Plataforma: "android",
			Soporte:    "propia",
			Mensaje:    "no hay actualizaciones disponibles",
		}, nil
	}
	return estadoDesdeRelease(rel, "android"), nil
}

// descargarAndroid baja el APK en segundo plano; el progreso y el final salen
// por los mismos eventos que en escritorio.
func (s *Service) descargarAndroid(ctx context.Context) error {
	if origen, err := origenInstaladorAndroid(); err == nil && origen == "play" {
		return ErrAndroidPlayStore
	}

	s.mu.Lock()
	prov := s.prov
	version := s.version
	descargando := s.descarga
	s.mu.Unlock()
	if prov == nil {
		return errNoConfigurado
	}
	if descargando {
		return errors.New("ya hay una descarga en curso")
	}

	rel, err := prov.Check(ctx, wailsupdater.CheckRequest{
		CurrentVersion: version,
		Platform:       "android",
		Arch:           "arm64",
	})
	if err != nil {
		return fmt.Errorf("no se pudo comprobar si hay actualizaciones: %w", err)
	}
	if rel == nil {
		return errors.New("no hay actualizaciones disponibles")
	}

	nombre := rel.Artifact.Filename
	if nombre == "" {
		nombre = "school-tracker.apk"
	}
	dir := filepath.Join(platform.CacheDir(), "updates")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("no se pudo preparar la carpeta de descargas: %w", err)
	}
	destino := filepath.Join(dir, filepath.Base(nombre))

	dlCtx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancel = cancel
	s.descarga = true
	s.apkPath = ""
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			s.descarga = false
			s.cancel = nil
			s.mu.Unlock()
		}()

		// Si el APK ya se descargó antes (p. ej. el usuario fue a conceder el
		// permiso de instalación y volvió, o el instalador falló), se reutiliza
		// sin volver a bajarlo mientras coincida el sha256 del manifiesto.
		if ok, tam := apkCacheValido(destino, rel); ok {
			s.mu.Lock()
			s.apkPath = destino
			s.mu.Unlock()
			s.emitir(EventoProgreso, Progreso{Escrito: tam, Total: tam, Porcentaje: 100})
			s.emitir(EventoListo, DetalleEvento{
				Etapa:   "instalacion",
				Mensaje: "el APK ya estaba descargado y verificado",
				Version: rel.Version,
			})
			return
		}

		var ultimo time.Time
		err := descargarAPK(dlCtx, prov, rel, destino, func(escrito, total int64) {
			// Un evento cada 250 ms: suficiente para la barra y no satura el
			// puente con un evento por bloque.
			if time.Since(ultimo) < 250*time.Millisecond && escrito != total {
				return
			}
			ultimo = time.Now()
			pct := 0
			if total > 0 {
				pct = int(float64(escrito) * 100 / float64(total))
				if pct > 100 {
					pct = 100
				}
			}
			s.emitir(EventoProgreso, Progreso{
				Escrito:    escrito,
				Total:      total,
				Porcentaje: pct,
			})
		})
		if err != nil {
			if !esCancelacion(err.Error()) {
				log.Printf("[Updater] la descarga del APK falló: %v", err)
			}
			s.emitir(EventoError, DetalleEvento{Etapa: "descarga", Mensaje: err.Error()})
			return
		}

		s.mu.Lock()
		s.apkPath = destino
		s.mu.Unlock()
		s.emitir(EventoListo, DetalleEvento{
			Etapa:   "instalacion",
			Mensaje: "el APK está descargado y verificado",
			Version: rel.Version,
		})
	}()

	return nil
}

// apkCacheValido comprueba si el archivo ya descargado corresponde al release
// actual (tamaño y sha256 cuando el manifiesto los declara).
func apkCacheValido(destino string, rel *wailsupdater.Release) (bool, int64) {
	info, err := os.Stat(destino)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return false, 0
	}
	if rel.Artifact.Size > 0 && info.Size() != rel.Artifact.Size {
		return false, 0
	}
	if rel.Verification != nil && len(rel.Verification.Digest) > 0 {
		f, err := os.Open(destino)
		if err != nil {
			return false, 0
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		_ = f.Close()
		if err != nil || !bytes.Equal(h.Sum(nil), rel.Verification.Digest) {
			return false, 0
		}
	}
	return true, info.Size()
}

// descargarAPK escribe el artefacto en `destino` y comprueba el sha256 del
// manifiesto. Se escribe a un `.part` y se renombra al final: un corte a mitad
// de descarga nunca deja un APK a medio escribir con el nombre definitivo.
func descargarAPK(
	ctx context.Context,
	prov *Provider,
	rel *wailsupdater.Release,
	destino string,
	onProgress func(escrito, total int64),
) error {
	parcial := destino + ".part"
	f, err := os.Create(parcial)
	if err != nil {
		return fmt.Errorf("no se pudo crear el archivo: %w", err)
	}

	hash := sha256.New()
	err = prov.Download(ctx, rel, io.MultiWriter(f, hash), onProgress)
	if cerrarErr := f.Close(); err == nil {
		err = cerrarErr
	}
	if err != nil {
		_ = os.Remove(parcial)
		return err
	}

	if rel.Verification != nil && len(rel.Verification.Digest) > 0 {
		if !bytes.Equal(hash.Sum(nil), rel.Verification.Digest) {
			_ = os.Remove(parcial)
			return errors.New("el APK descargado no coincide con el sha256 del manifiesto")
		}
	}

	if err := os.Rename(parcial, destino); err != nil {
		_ = os.Remove(parcial)
		return fmt.Errorf("no se pudo guardar el APK: %w", err)
	}
	return nil
}

// instalarAndroid abre el instalador del sistema con el APK descargado.
func (s *Service) instalarAndroid(_ context.Context) error {
	s.mu.Lock()
	ruta := s.apkPath
	s.mu.Unlock()
	if ruta == "" {
		return errors.New("no hay una actualización descargada")
	}

	res, err := instalarApkAndroid(ruta)
	if err != nil {
		return fmt.Errorf("no se pudo abrir el instalador: %w", err)
	}
	if res == "needs_permission" {
		return ErrAndroidPermisoInstalacion
	}
	return nil
}
