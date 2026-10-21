package api

// Comandos de auto-actualización.
//
// El flujo viejo (proyecto Tauri) livingía en el frontend: consultaba la API de
// releases de GitHub, bajaba el instalador con `fetch` y lo ejecutaba con un
// comando Rust (`gd_instalar_actualizacion`) que en la migración a Wails nunca
// se implementó. Con Wails v3 el `pkg/updater` hace todo eso en Go, así que
// acá solo se exponen los cuatro comandos que el frontend necesita:
//
//	updater_check    → ¿hay actualización? (versión, notas, URL de descarga)
//	updater_download → empieza la descarga en segundo plano (con progreso)
//	updater_install  → aplica la actualización y reinicia la app
//	updater_cancel   → cancela la descarga en curso
//
// La lógica vive en `internal/updater`; acá solo se despacha.

import (
	"context"

	"schooltracker/internal/updater"
)

// registerUpdater registra los comandos de actualización.
func registerUpdater(s *Service) {
	s.Register("updater_check", func(ctx context.Context, _ map[string]any) (any, error) {
		return updater.Default().Comprobar(ctx)
	})

	s.Register("updater_download", func(ctx context.Context, _ map[string]any) (any, error) {
		if err := updater.Default().Descargar(ctx); err != nil {
			return nil, err
		}
		// La descarga corre en segundo plano: el frontend espera el evento
		// `updater:listo` (o `updater:error`) para seguir.
		return updater.InicioDescarga{
			Iniciado: true,
			Mensaje:  "la descarga empezó",
		}, nil
	})

	s.Register("updater_install", func(ctx context.Context, _ map[string]any) (any, error) {
		return nil, updater.Default().Instalar(ctx)
	})

	s.Register("updater_cancel", func(_ context.Context, _ map[string]any) (any, error) {
		return nil, updater.Default().Cancelar()
	})
}
