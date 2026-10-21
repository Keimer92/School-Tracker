package api

// Acceso a la app de Wails desde el servicio.
//
// El servicio `api.Service` es un struct plano que se registra en
// `main.go` ANTES de que exista la app (`api.New()` va primero, porque la app
// necesita la lista de servicios). Por eso la app se inyecta después, con
// `api.SetApp(app)`, y los handlers la leen en el momento de la llamada.
//
// Alternativa descartada: `application.Get()` no existe en Wails v3; el
// acceso es por la instancia (`app.Window`), que es lo que se guarda acá.

import (
	"log"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// wailsApp guarda la app de Wails (nil hasta que `main.go` la inyecta).
var wailsApp atomic.Pointer[application.App]

// SetApp inyecta la app de Wails. La llama `main.go` después de crearla.
func SetApp(a *application.App) {
	wailsApp.Store(a)
}

// CurrentApp devuelve la app de Wails (nil si todavía no se inyectó).
func CurrentApp() *application.App {
	return wailsApp.Load()
}

// mainWindow devuelve la ventana principal de la app.
//
// En Wails v3 la ventana no tiene nombre por defecto (`main.go` la crea con
// `app.Window.NewWithOptions` sin `Name`), así que se busca la ventana actual
// y, si no hay, la primera registrada.
func mainWindow(a *application.App) application.Window {
	if a == nil || a.Window == nil {
		return nil
	}
	if w := a.Window.Current(); w != nil {
		return w
	}
	if all := a.Window.GetAll(); len(all) > 0 {
		return all[0]
	}
	return nil
}

// bringAppToFront devuelve la ventana principal al frente.
//
// Hace falta porque el login de Google ocurre en el NAVEGADOR DEL SISTEMA:
// al abrirlo, el SO le roba el foco a la app, y cuando el servidor de callback
// recibe el `code` el usuario sigue mirando el navegador (que solo muestra
// "Ya podés cerrar esta pestaña") y tiene que ir a buscar el ícono en la
// barra de tareas a mano.
//
// Detalle de Windows: `SetForegroundWindow` está restringido a procesos que no
// tienen el foco, así que `Focus()` solo puede no alcanzar. El truco de
// `SetAlwaysOnTop(true)` → `Focus()` → `SetAlwaysOnTop(false)` fuerza a
// Windows a traer la ventana adelante (es lo que hacen los lanzadores y los
// Toasts).
//
// ⚠️ Va en un goroutine propio: los métodos de ventana son round-trips
// **síncronos** al event loop del SO. Bloquear el hilo que llama (el del
// handler del comando) dejaría el comando sin responder.
func bringAppToFront(motivo string) {
	a := CurrentApp()
	if a == nil {
		return
	}
	go func() {
		// Un pequeño retardo: si se llama justo después de abrir el
		// navegador, el SO todavía está cambiando el foco.
		time.Sleep(120 * time.Millisecond)
		application.InvokeSync(func() {
			w := mainWindow(a)
			if w == nil {
				log.Printf("[OAuth] ventana principal no encontrada; no se puede traer al frente")
				return
			}
			if w.IsMinimised() {
				w.Restore()
			}
			w.Show()
			w.Focus()
			// always_on_top(true) y de inmediato (false): el primer aviso la
			// levanta por encima del navegador, el segundo la devuelve a su
			// z-order normal.
			w.SetAlwaysOnTop(true)
			w.Focus()
			w.SetAlwaysOnTop(false)
			log.Printf("[OAuth] ventana principal traída al frente (%s)", motivo)
		})
	}()
}
