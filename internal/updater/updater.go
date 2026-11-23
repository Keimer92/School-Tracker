// Package updater implementa la auto-actualización de School Tracker sobre el
// `pkg/updater` de Wails v3.
//
// ── Cómo funciona ──
//
// Wails v3 trae un actualizador completo (descarga, verificación por digest,
// reemplazo del binario y reinicio) en `pkg/updater`. Este paquete lo envuelve
// con la API que necesita el frontend:
//
//	updater_check    → ¿hay actualización? (versión, notas, URL de descarga)
//	updater_download → empieza la descarga en segundo plano (con progreso)
//	updater_install  → aplica la actualización y reinicia la app
//	updater_cancel   → cancela la descarga en curso
//
// Los comandos se registran en `internal/api/updater.go` (el despachador que ya
// usa el resto de la app) y el frontend los llama por `bridge.invoke`.
//
// ── Por qué el control pasa de JS a Go ──
//
// El flujo viejo (del proyecto Tauri) livingía en el frontend: consultaba la
// API de releases de GitHub, bajaba el instalador con `fetch` y lo ejecutaba
// con un comando Rust que en la migración a Wails nunca existió. Con Wails el
// `pkg/updater` hace todo eso en Go: el navegador no toca el disco, no abre
// ejecutables y no depende de permisos de filesystem.
//
// ── Android ──
//
// Android no permite que la app se reemplace a sí misma en silencio, pero sí
// puede entregarle un APK al instalador del sistema. El flujo vive en
// `android.go`: `Comprobar` elige el artefacto android/arm64, `Descargar` baja
// el APK y verifica el sha256 del manifiesto, e `Instalar` abre el instalador
// (el usuario confirma). Si la app vino de Google Play no se ofrece nada: la
// política prohíbe la auto-actualización y Play ya la gestiona.

package updater

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
)

// ---------------------------------------------------------------------------
// Configuración
// ---------------------------------------------------------------------------

// releaseURL es la URL del MANIFIESTO de releases (un JSON con la versión
// nueva y los artefactos a descargar).
//
// La URL es la del WORKER: el manifiesto y los binarios se publican en el KV
// `RELEASES` del mismo worker que ya sirve el sync (ver
// `scripts/publicar-release.mjs` y las rutas `/release.json` y
// `/release/<archivo>` del worker).
//
// Publicar una release es: `wails3 build` y después
// `node scripts/publicar-release.mjs --version <x.y.z> --exe bin/school-tracker.exe`.
//
// También se puede sobreescribir SIN recompilar con la variable de entorno
// `SCHOOL_TRACKER_UPDATE_URL` (útil para probar contra un servidor local).
const releaseURL = "https://schooltracker-go-wails-v3.pedroluisnfc.workers.dev/release.json"

// envReleaseURL es la variable de entorno que pisa `releaseURL`.
const envReleaseURL = "SCHOOL_TRACKER_UPDATE_URL"

// ReleaseURL devuelve la URL del manifiesto configurada.
func ReleaseURL() string {
	if v := os.Getenv(envReleaseURL); v != "" {
		return v
	}
	return releaseURL
}

// ---------------------------------------------------------------------------
// Eventos hacia el frontend
// ---------------------------------------------------------------------------

// Nombres de los eventos que el servicio emite hacia el frontend.
const (
	// EventoProgreso: avance de la descarga. Payload: Progreso.
	EventoProgreso = "updater:progreso"
	// EventoListo: la descarga terminó y el artefacto quedó verificado.
	// Payload: DetalleEvento.
	EventoListo = "updater:listo"
	// EventoError: la descarga o la verificación falló. Payload: DetalleEvento.
	EventoError = "updater:error"
)

// Progreso es el avance de la descarga.
type Progreso struct {
	// Escrito: bytes ya bajados.
	Escrito int64 `json:"escrito"`
	// Total: bytes esperados (0 si el servidor no lo dice).
	Total int64 `json:"total"`
	// Porcentaje: 0..100 (0 si no se conoce el total).
	Porcentaje int `json:"porcentaje"`
	// Velocidad: bytes por segundo (promedio suavizado).
	Velocidad float64 `json:"velocidad"`
}

// DetalleEvento es el payload de `EventoListo` y `EventoError`.
type DetalleEvento struct {
	// Etapa: "check", "descarga", "verificacion" o "instalacion".
	Etapa string `json:"etapa"`
	// Mensaje: texto para mostrar al usuario.
	Mensaje string `json:"mensaje"`
	// Version: la versión afectada (solo en `EventoListo`).
	Version string `json:"version,omitempty"`
}

// ---------------------------------------------------------------------------
// Estado que devuelve `updater_check`
// ---------------------------------------------------------------------------

// Asset es el archivo a descargar de la release.
type Asset struct {
	// Nombre: nombre del archivo (p. ej. `school-tracker.exe`).
	Nombre string `json:"nombre"`
	// URL: de dónde se baja.
	URL string `json:"url"`
	// Tam: tamaño en bytes (0 si no se conoce).
	Tam int64 `json:"tam"`
}

// Estado es la respuesta de `updater_check`.
type Estado struct {
	// Disponible: hay una versión nueva.
	Disponible bool `json:"disponible"`
	// Version: versión nueva (sin `v`).
	Version string `json:"version"`
	// Nombre: título de la release.
	Nombre string `json:"nombre"`
	// Notas: notas de la release.
	Notas string `json:"notas"`
	// URLPublica: página pública de la release (para el botón "ver en GitHub").
	URLPublica string `json:"urlPublica"`
	// Publicado: fecha de publicación en RFC3339.
	Publicado string `json:"publicado"`
	// Asset: el archivo a descargar (null si la release no trae uno para esta
	// plataforma).
	Asset *Asset `json:"asset"`
	// Mensaje: texto para el usuario cuando no hay actualización.
	Mensaje string `json:"mensaje"`
	// Plataforma: "windows", "android", …
	Plataforma string `json:"plataforma"`
	// Soporte: "propia" (la app se actualiza sola) o "play" (Android instalado
	// desde Google Play, donde la política prohíbe la auto-actualización).
	Soporte string `json:"soporte"`
}

// InicioDescarga es la respuesta de `updater_download`: la descarga arranca en
// segundo plano y el frontend espera los eventos `updater:listo` /
// `updater:error`.
type InicioDescarga struct {
	// Iniciado: la descarga arrancó.
	Iniciado bool `json:"iniciado"`
	// Mensaje: texto para el usuario.
	Mensaje string `json:"mensaje"`
}

// ---------------------------------------------------------------------------
// Errores
// ---------------------------------------------------------------------------

// ErrAndroidPlayStore es el error que devuelve `updater_check` en Android.
var ErrAndroidPlayStore = errors.New(
	"en Android las actualizaciones las gestiona Google Play: " +
		"no hay auto-actualización dentro de la app")

// errNoConfigurado se devuelve cuando el actualizador no se inicializó.
var errNoConfigurado = errors.New("el actualizador no está configurado")

// plataformaAndroid permite probar la rama de Android en los tests.
var plataformaAndroid = runtime.GOOS == "android"

// ---------------------------------------------------------------------------
// Servicio
// ---------------------------------------------------------------------------

// Service envuelve el `pkg/updater` de Wails y expone el flujo de
// actualización como comandos.
type Service struct {
	mu       sync.Mutex
	app      *application.App
	prov     *Provider
	version  string
	cancel   context.CancelFunc
	descarga bool
	// apkPath es el APK descargado y verificado, listo para `Instalar` (solo
	// Android: en escritorio lo que se reemplaza es el binario).
	apkPath string
}

// defaultService es el servicio que usan los comandos registrados.
var defaultService = &Service{}

// Default devuelve el servicio global.
func Default() *Service { return defaultService }

// Configure inicializa el actualizador de Wails y lo conecta con el frontend.
//
// La llama `main.go` una vez, después de crear la app y antes de `app.Run()`.
//
// `version` es la versión que está corriendo (la misma que se usa para tagear
// las releases, SIN el prefijo `v`).
func Configure(app *application.App, version string) error {
	if app == nil {
		return errors.New("updater: la app es nil")
	}
	if version == "" {
		return errors.New("updater: la versión está vacía")
	}

	prov, err := NewProvider(ReleaseURL())
	if err != nil {
		return err
	}

	// El `pkg/updater` de Wails reemplaza el binario en disco y lo relanza: eso
	// no existe en Android, donde el APK se entrega al instalador del sistema
	// (ver `android.go`). Ahí solo hace falta el proveedor del manifiesto, así
	// que no se inicializa el actualizador de Wails ni se escuchan sus eventos.
	if !plataformaAndroid {
		if err := app.Updater.Init(wailsupdater.Config{
			CurrentVersion: version,
			Providers:      []wailsupdater.Provider{prov},
			// La UI la pone el frontend (Ajustes → Actualizaciones), así que el
			// actualizador no abre ninguna ventana propia.
			Window: wailsupdater.WindowNone,
		}); err != nil {
			return err
		}
	}

	s := defaultService
	s.mu.Lock()
	s.app = app
	s.prov = prov
	s.version = version
	s.mu.Unlock()

	if !plataformaAndroid {
		s.suscribirEventos(app)
	}
	log.Printf("[Updater] configurado: versión %s, manifiesto %s", version, ReleaseURL())
	return nil
}

// suscripción a los eventos del `pkg/updater` para reemitirlos al frontend
// con nombres propios (y un payload estable).
func (s *Service) suscribirEventos(app *application.App) {
	app.Event.On(wailsupdater.EventDownloadProgress, func(e *application.CustomEvent) {
		p, ok := progresoDeEvento(e)
		if !ok {
			return
		}
		pct := 0
		if p.Total > 0 {
			pct = int(float64(p.Written) * 100 / float64(p.Total))
			if pct > 100 {
				pct = 100
			}
		}
		s.emitir(EventoProgreso, Progreso{
			Escrito:    p.Written,
			Total:      p.Total,
			Porcentaje: pct,
			Velocidad:  p.Rate,
		})
	})

	app.Event.On(wailsupdater.EventUpdateReady, func(e *application.CustomEvent) {
		rel, ok := releaseDeEvento(e)
		version := ""
		if ok && rel != nil {
			version = rel.Version
		}
		s.emitir(EventoListo, DetalleEvento{
			Etapa:   "instalacion",
			Mensaje: "la actualización está descargada y verificada",
			Version: version,
		})
	})

	app.Event.On(wailsupdater.EventError, func(e *application.CustomEvent) {
		info, ok := errorDeEvento(e)
		if !ok {
			return
		}
		mensaje := info.Message
		// El `pkg/updater` reporta la cancelación como "context canceled":
		// para el usuario es mejor un mensaje entendible.
		if info.Stage == wailsupdater.StageDownload && esCancelacion(mensaje) {
			mensaje = "descarga cancelada"
		}
		s.emitir(EventoError, DetalleEvento{
			Etapa:   string(info.Stage),
			Mensaje: mensaje,
		})
	})
}

// ---------------------------------------------------------------------------
// Lectura de los payloads del `pkg/updater`
// ---------------------------------------------------------------------------
//
// OJO con el tipo: el updater NO es consistente. `Progress` y `ErrorInfo` los
// emite POR VALOR (`Emit(EventDownloadProgress, Progress{...})`), mientras que
// `Release` viaja como PUNTERO (`Emit(EventUpdateReady, pending)`).
//
// Asumir puntero en `Progress` hacía que la aserción fallara en silencio y la
// barra de progreso se quedara en 0 % aunque la actualización funcionara.
// Los tres helpers aceptan las dos formas para no volver a romperse si el
// updater cambia de criterio en una versión futura.

// progresoDeEvento extrae el `Progress` de un evento `EventDownloadProgress`.
func progresoDeEvento(e *application.CustomEvent) (wailsupdater.Progress, bool) {
	if e == nil {
		return wailsupdater.Progress{}, false
	}
	switch v := e.Data.(type) {
	case wailsupdater.Progress:
		return v, true
	case *wailsupdater.Progress:
		if v != nil {
			return *v, true
		}
	}
	return wailsupdater.Progress{}, false
}

// releaseDeEvento extrae el `Release` de `EventUpdateReady`.
func releaseDeEvento(e *application.CustomEvent) (*wailsupdater.Release, bool) {
	if e == nil {
		return nil, false
	}
	switch v := e.Data.(type) {
	case *wailsupdater.Release:
		return v, v != nil
	case wailsupdater.Release:
		return &v, true
	}
	return nil, false
}

// errorDeEvento extrae el `ErrorInfo` de `EventError`.
func errorDeEvento(e *application.CustomEvent) (wailsupdater.ErrorInfo, bool) {
	if e == nil {
		return wailsupdater.ErrorInfo{}, false
	}
	switch v := e.Data.(type) {
	case wailsupdater.ErrorInfo:
		return v, true
	case *wailsupdater.ErrorInfo:
		if v != nil {
			return *v, true
		}
	}
	return wailsupdater.ErrorInfo{}, false
}

// esCancelacion detecta el mensaje de cancelación del `pkg/updater`.
func esCancelacion(mensaje string) bool {
	return strings.Contains(mensaje, "context canceled") || strings.Contains(mensaje, "canceled")
}

// emitir manda un evento al frontend (a todas las ventanas).
func (s *Service) emitir(nombre string, datos any) {
	s.mu.Lock()
	app := s.app
	s.mu.Unlock()
	if app == nil {
		return
	}
	app.Event.Emit(nombre, datos)
}

// ---------------------------------------------------------------------------
// Operaciones
// ---------------------------------------------------------------------------

// Comprobar consulta el manifiesto y devuelve el estado de la actualización.
//
// En Android depende del origen de instalación: si la app vino de Google Play
// devuelve `ErrAndroidPlayStore` (la política prohíbe que se reemplace sola);
// si es un APK sideload, ofrece la descarga igual que en escritorio.
func (s *Service) Comprobar(ctx context.Context) (*Estado, error) {
	if plataformaAndroid {
		return s.comprobarAndroid(ctx)
	}
	s.mu.Lock()
	app := s.app
	s.mu.Unlock()
	if app == nil {
		return nil, errNoConfigurado
	}

	rel, err := app.Updater.Check(ctx)
	if err != nil {
		return nil, fmt.Errorf("no se pudo comprobar si hay actualizaciones: %w", err)
	}
	if rel == nil {
		return &Estado{
			Plataforma: runtime.GOOS,
			Soporte:    "propia",
			Mensaje:    "no hay actualizaciones disponibles",
		}, nil
	}
	return estadoDesdeRelease(rel, runtime.GOOS), nil
}

// estadoDesdeRelease traduce la release del proveedor al estado que consume el
// frontend. Es el mismo mapeo en escritorio y en Android.
func estadoDesdeRelease(rel *wailsupdater.Release, plataforma string) *Estado {
	estado := &Estado{
		Disponible: true,
		Version:    rel.Version,
		Nombre:     rel.Name,
		Notas:      rel.Notes,
		Mensaje:    "hay una actualización disponible",
		Plataforma: plataforma,
		Soporte:    "propia",
	}
	if !rel.PublishedAt.IsZero() {
		estado.Publicado = rel.PublishedAt.Format("2006-01-02T15:04:05Z07:00")
	}
	estado.URLPublica, _ = rel.Metadata[claveURLRelease].(string)

	// El artefacto va aparte: si la release no trae uno para esta plataforma,
	// el frontend lo dice ("no hay actualización para esta plataforma") en vez
	// de ofrecer una descarga que va a fallar.
	if url, _ := rel.Metadata[claveURLArtifacto].(string); url != "" {
		estado.Asset = &Asset{
			Nombre: rel.Artifact.Filename,
			URL:    url,
			Tam:    rel.Artifact.Size,
		}
	}
	return estado
}

// Descargar empieza la descarga de la actualización en segundo plano.
//
// Devuelve enseguida: el progreso llega por el evento `updater:progreso` y el
// final por `updater:listo` (o `updater:error`).
func (s *Service) Descargar(ctx context.Context) error {
	if plataformaAndroid {
		return s.descargarAndroid(ctx)
	}
	s.mu.Lock()
	app := s.app
	descargando := s.descarga
	s.mu.Unlock()
	if app == nil {
		return errNoConfigurado
	}
	if descargando {
		return errors.New("ya hay una descarga en curso")
	}

	// Si el usuario nunca comprobó, o la comprobación quedó vieja, se
	// comprueba de nuevo: `DownloadAndInstall` necesita una release "pendiente".
	if app.Updater.State() != wailsupdater.StateAvailable {
		rel, err := app.Updater.Check(ctx)
		if err != nil {
			return fmt.Errorf("no se pudo comprobar si hay actualizaciones: %w", err)
		}
		if rel == nil {
			return errors.New("no hay actualizaciones disponibles")
		}
	}

	// El contexto se cancela con `updater_cancel`: la petición HTTP se corta
	// y el `pkg/updater` abandona la descarga.
	dlCtx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancel = cancel
	s.descarga = true
	s.mu.Unlock()

	go func() {
		err := app.Updater.DownloadAndInstall(dlCtx)
		s.mu.Lock()
		s.descarga = false
		s.cancel = nil
		s.mu.Unlock()
		if err != nil && !esCancelacion(err.Error()) {
			log.Printf("[Updater] la descarga falló: %v", err)
		}
	}()

	return nil
}

// Instalar aplica la actualización descargada y reinicia la app.
//
// En Windows el `pkg/updater` lanza un proceso ayudante que espera a que esta
// app salga, reemplaza el binario y vuelve a arrancar la versión nueva. En
// Android abre el instalador del sistema con el APK ya verificado.
func (s *Service) Instalar(ctx context.Context) error {
	if plataformaAndroid {
		return s.instalarAndroid(ctx)
	}
	s.mu.Lock()
	app := s.app
	s.mu.Unlock()
	if app == nil {
		return errNoConfigurado
	}
	if err := app.Updater.Restart(ctx); err != nil {
		return fmt.Errorf("no se pudo instalar la actualización: %w", err)
	}
	return nil
}

// Cancelar corta la descarga en curso (si la hay).
func (s *Service) Cancelar() error {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	return nil
}

// Descargando dice si hay una descarga en curso.
func (s *Service) Descargando() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.descarga
}
