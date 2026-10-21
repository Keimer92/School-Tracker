package platform

import (
	"strings"
	"sync"
)

// DeepLinkScheme es el esquema que usa la app para recibir enlaces profundos.
//
// Formato:  schooltracker://conectar?key=<schoolKey>&worker=<workerUrl>
//
// Se usa para que desde el móvil (o desde el escritorio) se pueda abrir la app
// directamente conectada a la nube, sin escribir la clave a mano.
const DeepLinkScheme = "schooltracker"

var (
	deepLinkMu      sync.Mutex
	pendingDeepLink string
)

// SetPendingDeepLink guarda un enlace profundo pendiente de consumir.
func SetPendingDeepLink(url string) {
	url = strings.TrimSpace(url)
	if url == "" {
		return
	}
	deepLinkMu.Lock()
	pendingDeepLink = url
	deepLinkMu.Unlock()
}

// TakePendingDeepLink devuelve el enlace pendiente y lo limpia (se consume una
// sola vez). Si no hay, devuelve "".
func TakePendingDeepLink() string {
	deepLinkMu.Lock()
	defer deepLinkMu.Unlock()
	url := pendingDeepLink
	pendingDeepLink = ""
	return url
}

// DeepLinkFromArgs busca un enlace profundo entre los argumentos de línea de
// comandos. Es el caso de escritorio: `school-tracker.exe schooltracker://conectar?key=...`
func DeepLinkFromArgs(args []string) string {
	for _, a := range args {
		a = strings.TrimSpace(a)
		if strings.HasPrefix(strings.ToLower(a), DeepLinkScheme+"://") {
			return a
		}
	}
	return ""
}

// IsDeepLink indica si una URL usa el esquema de la app.
func IsDeepLink(url string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(url)), DeepLinkScheme+"://")
}
