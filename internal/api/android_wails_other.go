//go:build !android || server

// Versión de escritorio de los comandos que en Android usan
// `application.Android`.
//
// En escritorio no hay pantalla que orientar, ni pantalla que mantener
// encendida, ni notificaciones nativas, ni batería: son no-ops que devuelven
// un valor por defecto para no romper el flujo del frontend.

package api

import (
	"context"
	"log"
)

// registerAndroidWails registra los no-ops de escritorio.
func registerAndroidWails(s *Service) {
	// set_orientation: no-op en escritorio.
	s.Register("set_orientation", func(_ context.Context, args map[string]any) (any, error) {
		orientation, err := StringArg(args, "orientation")
		if err != nil {
			return nil, err
		}
		log.Printf("[Android] set_orientation(%q): no-op en escritorio", orientation)
		return nil, nil
	})

	// set_keep_screen_awake: no-op en escritorio.
	s.Register("set_keep_screen_awake", func(_ context.Context, args map[string]any) (any, error) {
		enabled, err := BoolArg(args, "enabled")
		if err != nil {
			return nil, err
		}
		log.Printf("[Android] set_keep_screen_awake(%v): no-op en escritorio", enabled)
		return nil, nil
	})

	// gd_battery_status: valor por defecto (escritorio: siempre cargando).
	s.Register("gd_battery_status", func(_ context.Context, _ map[string]any) (any, error) {
		return map[string]any{
			"charging": true,
			"level":    1.0,
			"source":   "ac",
		}, nil
	})

	// notify_attendance_reminder: Wails v3 no expone notificaciones de
	// escritorio, así que queda como log.
	s.Register("notify_attendance_reminder", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Title string `json:"title"`
			Body  string `json:"body"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		log.Printf("[Notificación] %s: %s (escritorio: no-op)", a.Title, a.Body)
		return nil, nil
	})
}
