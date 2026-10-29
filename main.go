package main

import (
	"embed"
	"log"
	"os"
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"schooltracker/internal/api"
	"schooltracker/internal/db"
	"schooltracker/internal/platform"
	"schooltracker/internal/updater"
)

//go:embed all:frontend/dist
var assets embed.FS

// version es la versión de la app. Es la misma que se usa para tagear las
// releases (sin prefijo `v`): la usa el `pkg/updater` para decidir si hay
// actualización.
//
// Es también la versión que se publica en el manifiesto del auto-actualizador
// (ver `cloudflare-sync/scripts/publicar-release.mjs`).
const version = "0.1.1"

func main() {
	apiService := api.New()
	// Enlace profundo por linea de comandos: school-tracker.exe schooltracker://conectar?key=...
	platform.SetPendingDeepLink(platform.DeepLinkFromArgs(os.Args))
	api.Version = version

	// Diagnostic builds: setting `SCHOOLTRACKER_REMOTE_DEBUG=<port>` opens the
	// WebView2 CDP remote-debugging port so the page can be inspected from a
	// real browser (http://localhost:<port>). It exists because Wails hard
	// `AreBrowserAcceleratorKeysEnabled(false)` in Windows webviews, so F12
	// never opens devtools inside a Wails window. Without the env var the port
	// is never opened (normal releases are unaffected).
	var winOptions application.WindowsOptions
	if port := os.Getenv("SCHOOLTRACKER_REMOTE_DEBUG"); port != "" {
		winOptions.AdditionalBrowserArgs = []string{"--remote-debugging-port=" + port}
	}

	app := application.New(application.Options{
		Name:        "School Tracker",
		Description: "School Tracker — gestión escolar",
		Services: []application.Service{
			application.NewService(apiService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		Windows: winOptions,
	})

	windowOptions := application.WebviewWindowOptions{
		Title:     "School Tracker",
		Width:     1280,
		Height:    820,
		MinWidth:  720,
		MinHeight: 520,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 52,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(242, 242, 245),
		URL:              "/",
	}

	// En Windows la app arranca MAXIMIZADA.
	//
	// Solo Windows: en macOS el "botón verde" ya maximiza (y `StartState` ahí
	// controla el zoom de la ventana de macOS, no el de Windows), y en Linux
	// el gestor de ventanas decide. En Windows el comportamiento por defecto
	// era una ventana de 1280x820 en una esquina, que en pantallas con
	// escalado >100% deja el ancho real por debajo de 1024 CSS px: la app cae
	// en el layout "estrecho" (769-1024) y el sidebar se come toda la ventana.
	if runtime.GOOS == "windows" {
		windowOptions.StartState = application.WindowStateMaximised
	}

	window := app.Window.NewWithOptions(windowOptions)

	// Respaldo local al cerrar la app.
	//
	// Es el equivalente del `CloseRequested` del proyecto Tauri (Rust), que
	// copiaba la base a `School Tracker/Backups` antes de cerrar. Va en Go y
	// no en el frontend porque al cerrar el WebView ya se esta desmontando y
	// un `invoke` en vuelo puede no resolver nunca.
	//
	// Se engancha en DOS puntos porque cada uno cubre un caso distinto:
	//  - `RegisterHook(WindowClosing)`: corre de forma SINCRONA en el hilo de
	//    la UI, justo antes de que la ventana se destruya.
	//  - `app.OnShutdown`: corre si la app se apaga por otra via (senal del
	//    sistema, `Quit()`, etc).
	// El `sync.Once` evita que se hagan dos respaldos.
	//
	// Solo en escritorio: en Android el respaldo lo hace la alarma nativa
	// (`LocalBackupScheduler`), que ademas corre con la app CERRADA.
	if runtime.GOOS != "android" {
		var backupOnce sync.Once
		backupLocal := func() { backupOnce.Do(db.BackupOnClose) }
		window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			backupLocal()
		})
		app.OnShutdown(backupLocal)
	}

	// El servicio necesita la app para (a) traer la ventana al frente cuando
	// vuelve del login de Google y (b) cerrar la app (`gd_salir_app`).
	api.SetApp(app)

	// Auto-actualización: se inicializa el `pkg/updater` de Wails v3 con el
	// manifiesto de releases. Si falla (URL mal escrita, sin red…) la app
	// sigue arrancando: la actualización es una función opcional.
	if err := updater.Configure(app, version); err != nil {
		log.Printf("[Updater] no se pudo configurar la auto-actualización: %v", err)
	}

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
