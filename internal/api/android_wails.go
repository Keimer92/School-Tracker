//go:build android && !server

// Comandos que se resuelven con la API de Wails (`application.Android`) en
// lugar del puente JNI propio.
//
// Wails v3 ya trae la implementación nativa de estas cosas (y su contraparte
// Java en `com.wails.app.WailsBridge`), así que no tiene sentido reimplementar
// el JNI: se usa su API directamente.
//
// La versión de escritorio (no-ops) está en `android_wails_other.go`.

package api

import (
	"context"
	"encoding/json"
	"log"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// registerAndroidWails registra los comandos que usan `application.Android`.
func registerAndroidWails(s *Service) {
	// set_orientation fija la orientación de la pantalla.
	//
	// `orientation` es "portrait", "landscape" o "auto".
	s.Register("set_orientation", func(_ context.Context, args map[string]any) (any, error) {
		orientation, err := StringArg(args, "orientation")
		if err != nil {
			return nil, err
		}
		application.Android.SetOrientation(orientation)
		return nil, nil
	})

	// set_keep_screen_awake mantiene la pantalla encendida.
	s.Register("set_keep_screen_awake", func(_ context.Context, args map[string]any) (any, error) {
		enabled, err := BoolArg(args, "enabled")
		if err != nil {
			return nil, err
		}
		application.Android.SetKeepAwake(enabled)
		return nil, nil
	})

	// gd_battery_status informa el estado de la batería.
	//
	// Wails devuelve `{"level":0-1,"charging":bool,"lowPower":bool}`; el
	// frontend espera `{charging, level, source}`.
	s.Register("gd_battery_status", func(_ context.Context, _ map[string]any) (any, error) {
		return batteryStatus(application.Android.PowerJSON()), nil
	})

	// notify_attendance_reminder muestra la notificación del recordatorio de
	// asistencia.
	s.Register("notify_attendance_reminder", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Title string `json:"title"`
			Body  string `json:"body"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		payload, err := json.Marshal(map[string]any{
			"title": a.Title,
			"body":  a.Body,
		})
		if err != nil {
			return nil, err
		}
		application.Android.Notify(string(payload))
		return nil, nil
	})
}

// batteryStatus traduce el JSON de Wails al formato que espera el frontend.
func batteryStatus(powerJSON string) map[string]any {
	out := map[string]any{
		"charging": false,
		"level":    1.0,
		"source":   "battery",
	}
	if powerJSON == "" {
		return out
	}

	var raw struct {
		Level    *float64 `json:"level"`
		Charging *bool    `json:"charging"`
		LowPower *bool    `json:"lowPower"`
		// Algunas versiones exponen el estado como texto.
		State string `json:"state"`
	}
	if err := json.Unmarshal([]byte(powerJSON), &raw); err != nil {
		log.Printf("[Android] no se pudo interpretar PowerJSON (%q): %v", powerJSON, err)
		return out
	}

	if raw.Level != nil {
		out["level"] = *raw.Level
	}
	charging := false
	if raw.Charging != nil {
		charging = *raw.Charging
	} else if raw.State != "" {
		charging = strings.Contains(strings.ToLower(raw.State), "charg")
	}
	out["charging"] = charging
	if charging {
		out["source"] = "ac"
	}
	return out
}
