package api

// Handlers de las funciones NATIVAS de Android (Fase 5).
//
// Hay dos caminos:
//
//  1. El PUENTE PROPIO (JNI): `internal/android` habla con la clase Java
//     `com.wails.app.SchoolTracker` (alarmas, ringtone, share, print,
//     Downloads, Google Sign-In nativo). El método de Java devuelve siempre
//     un sobre `{"ok","value","error"}` que `internal/android` parsea.
//
//  2. La API DE WAILS: `application.Android.*` (orientación, pantalla
//     encendida, batería, notificaciones). Wails ya lo hace, así que no se
//     reimplementa. Esas piezas viven en `android_wails.go` (build `android`)
//     y `android_wails_other.go` (build `!android`, no-ops).
//
// Los nombres de los comandos y de los argumentos son EXACTAMENTE los que usa
// el frontend: no se toca `frontend/`.

import (
	"context"
	"fmt"

	native "schooltracker/internal/android"
)

// registerAndroid registra los comandos de la plataforma Android.
func registerAndroid(s *Service) {
	// --- 1. Puente JNI propio ------------------------------------------------

	s.Register("d1_configure_background_sync", func(_ context.Context, args map[string]any) (any, error) {
		enabled, err := BoolArg(args, "enabled")
		if err != nil {
			return nil, err
		}
		if err := native.ConfigureD1BackgroundSync(enabled); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("d1_take_background_sync_changes", func(_ context.Context, _ map[string]any) (any, error) {
		return native.TakeD1BackgroundSyncChanges()
	})

	// schedule_attendance_alarm programa la alarma de asistencia.
	//
	// `config` es el JSON de la configuración de la alarma y `dbPath` la ruta
	// de la base SQLite (el receptor de la alarma consulta las asistencias
	// pendientes).
	s.Register("schedule_attendance_alarm", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Config string `json:"config"`
			DBPath string `json:"dbPath"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		if err := native.ScheduleAlarm(a.Config, a.DBPath); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// finish_app cierra la app (boton fisico "atras" en la raiz de la
	// navegacion). En Android esta es la unica via real: `App.Quit()` es un
	// no-op en esa plataforma.
	s.Register("finish_app", func(_ context.Context, _ map[string]any) (any, error) {
		if err := native.FinishApp(); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// cancel_attendance_alarm cancela la alarma de asistencia.
	s.Register("cancel_attendance_alarm", func(_ context.Context, _ map[string]any) (any, error) {
		if err := native.CancelAlarm(); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// get_attendance_silenced_today informa si el día está silenciado.
	s.Register("get_attendance_silenced_today", func(_ context.Context, args map[string]any) (any, error) {
		fecha, err := StringArg(args, "fecha")
		if err != nil {
			return nil, err
		}
		return native.IsSilencedToday(fecha)
	})

	// set_attendance_silenced_today silencia (o quita el silencio) el día.
	s.Register("set_attendance_silenced_today", func(_ context.Context, args map[string]any) (any, error) {
		silenced, err := BoolArg(args, "silenced")
		if err != nil {
			return nil, err
		}
		if err := native.SetSilencedToday(silenced); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// dismiss_attendance_today descarta el aviso pendiente de hoy.
	s.Register("dismiss_attendance_today", func(_ context.Context, _ map[string]any) (any, error) {
		if err := native.DismissToday(); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// attendance_get_ringtone devuelve el URI del ringtone configurado.
	s.Register("attendance_get_ringtone", func(_ context.Context, _ map[string]any) (any, error) {
		return native.GetRingtone()
	})

	// attendance_pick_ringtone abre el selector de ringtone del sistema.
	//
	// `tipo` es "alarma" o "notificacion".
	s.Register("attendance_pick_ringtone", func(_ context.Context, args map[string]any) (any, error) {
		tipo, err := StringArg(args, "tipo")
		if err != nil {
			return nil, err
		}
		return native.PickRingtone(tipo)
	})

	// attendance_reset_ringtone vuelve al ringtone por defecto.
	s.Register("attendance_reset_ringtone", func(_ context.Context, _ map[string]any) (any, error) {
		if err := native.ResetRingtone(); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// share_file abre el selector de compartir del sistema.
	s.Register("share_file", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Path string `json:"path"`
			Mime string `json:"mime"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		if err := native.ShareFile(a.Path, a.Mime); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// share_pdf comparte un PDF (MIME `application/pdf`).
	s.Register("share_pdf", func(_ context.Context, args map[string]any) (any, error) {
		path, err := StringArg(args, "path")
		if err != nil {
			return nil, err
		}
		if err := native.ShareFile(path, "application/pdf"); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// print_pdf abre el diálogo de impresión del sistema.
	s.Register("print_pdf", func(_ context.Context, args map[string]any) (any, error) {
		path, err := StringArg(args, "path")
		if err != nil {
			return nil, err
		}
		if err := native.PrintFile(path); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// scan_students abre la camara para fotografiar una lista de estudiantes y
	// lanza el OCR on-device. La camara es asincrona, asi que el comando solo
	// confirma el arranque ("started"/"busy"/"unavailable"); las lineas
	// detectadas llegan por el evento "students:scan".
	s.Register("scan_students", func(_ context.Context, _ map[string]any) (any, error) {
		return native.ScanStudents()
	})

	// save_file_android guarda un archivo en "Descargas" (MediaStore).
	//
	// Devuelve la ruta final.
	s.Register("save_file_android", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Path string `json:"path"`
			Mime string `json:"mime"`
			Name string `json:"name"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return native.SaveToDownloads(a.Path, a.Mime, "", a.Name)
	})

	// --- 2. Google nativo (Android) -----------------------------------------

	// gd_start_native_signin arranca el Sign-In nativo de Google.
	//
	// El resultado NO se devuelve acá: el frontend lo recoge con
	// `gd_take_last_native_result` (el Sign-In es asíncrono: abre la UI del
	// sistema).
	s.Register("gd_start_native_signin", func(_ context.Context, args map[string]any) (any, error) {
		serverClientID, err := optionalStringArg(args, "serverClientId")
		if err != nil {
			return nil, err
		}
		if err := native.StartGoogleSignIn(serverClientID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// gd_take_last_native_result devuelve el JSON del último Sign-In nativo.
	s.Register("gd_take_last_native_result", func(_ context.Context, _ map[string]any) (any, error) {
		return native.TakeLastGoogleResult()
	})

	// gd_request_drive_token pide la credencial de dispositivo de Drive.
	s.Register("gd_request_drive_token", func(_ context.Context, args map[string]any) (any, error) {
		serverClientID, err := optionalStringArg(args, "serverClientId")
		if err != nil {
			return nil, err
		}
		if err := native.RequestDriveToken(serverClientID); err != nil {
			return nil, err
		}
		return nil, nil
	})

	// gd_take_drive_token_result devuelve el JSON de la última credencial de
	// Drive pedida.
	s.Register("gd_take_drive_token_result", func(_ context.Context, _ map[string]any) (any, error) {
		return native.TakeLastDriveTokenResult()
	})

	// --- 3b. Permisos de notificaciones y bloqueo de la app (Android) --------
	//
	// `gd_request_notification_permission` se registra en `drive.go` (no-op en
	// escritorio); acá sumamos el estado y el bloqueo de la app, que solo
	// tienen sentido en Android.

	s.Register("notification_permission_status", func(_ context.Context, _ map[string]any) (any, error) {
		return native.NotificationPermissionStatus()
	})

	s.Register("notification_enabled", func(_ context.Context, _ map[string]any) (any, error) {
		return native.NotificationEnabled()
	})

	s.Register("open_notification_settings", func(_ context.Context, _ map[string]any) (any, error) {
		if err := native.OpenNotificationSettings(); err != nil {
			return nil, err
		}
		return nil, nil
	})

	s.Register("applock_status", func(_ context.Context, _ map[string]any) (any, error) {
		return native.AppLockStatus()
	})

	s.Register("applock_set", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Type     string `json:"type"`
			Secret   string `json:"secret"`
			Current  string `json:"current"`
			Recovery string `json:"recovery"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return native.AppLockSet(a.Type, a.Secret, a.Current, a.Recovery)
	})

	s.Register("applock_reset_with_recovery", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Recovery string `json:"recovery"`
			Type     string `json:"type"`
			Secret   string `json:"secret"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return native.AppLockResetWithRecovery(a.Recovery, a.Type, a.Secret)
	})

	s.Register("applock_verify", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Secret string `json:"secret"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return native.AppLockVerify(a.Secret)
	})

	s.Register("applock_disable", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Secret string `json:"secret"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return native.AppLockDisable(a.Secret)
	})

	// --- 3. Comandos que usan la API de Wails --------------------------------

	// set_orientation, set_keep_screen_awake, gd_battery_status y
	// notify_attendance_reminder los provee `application.Android` (Wails ya
	// tiene la implementación nativa); en escritorio son no-ops.
	registerAndroidWails(s)
}

// optionalStringArg devuelve un argumento string opcional ("" si no viene).
func optionalStringArg(args map[string]any, key string) (string, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("el argumento %q debe ser texto", key)
	}
	return s, nil
}
