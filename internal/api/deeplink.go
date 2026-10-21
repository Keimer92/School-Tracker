package api

import (
	"context"

	"schooltracker/internal/platform"
)

// registerDeepLink registra el comando que entrega al frontend el enlace
// profundo pendiente.
//
// En Android el enlace llega como un Intent y lo emite el lado Java
// (`schooltracker:deeplink`); en escritorio puede venir por la línea de
// comandos (`school-tracker.exe schooltracker://conectar?key=...`), que Go
// recoge al arrancar.
func registerDeepLink(s *Service) {
	s.Register("get_pending_deep_link", func(_ context.Context, _ map[string]any) (any, error) {
		return platform.TakePendingDeepLink(), nil
	})
}
