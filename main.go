package main

import (
	"embed"
	"log"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"schooltracker/internal/api"
	"schooltracker/internal/platform"
	"schooltracker/internal/updater"
)

//go:embed all:frontend/dist
var assets embed.FS

// version es la versión de la app. Es la misma que se usa para tagear las
// releases (sin prefijo `v`): la usa el `pkg/updater` para decidir si hay
// actualización.
const version = "0.1.0"

func main() {
	apiService := api.New()
	// Enlace profundo por linea de comandos: school-tracker.exe schooltracker://conectar?key=...
	platform.SetPendingDeepLink(platform.DeepLinkFromArgs(os.Args))
	api.Version = version

	app := application.New(application.Options{
		Name:        "school-tracker",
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
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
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
	})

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
