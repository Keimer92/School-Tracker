package api

import (
	"strings"
	"testing"
)

// TestComandosAndroidRegistrados comprueba que todos los comandos de
// Android que usa el frontend estén registrados (si falta alguno, el
// frontend falla con "comando no implementado todavía").
func TestComandosAndroidRegistrados(t *testing.T) {
	s := New()

	esperados := []string{
		"schedule_attendance_alarm",
		"cancel_attendance_alarm",
		"get_attendance_silenced_today",
		"set_attendance_silenced_today",
		"dismiss_attendance_today",
		"notify_attendance_reminder",
		"attendance_get_ringtone",
		"attendance_pick_ringtone",
		"attendance_reset_ringtone",
		"share_file",
		"share_pdf",
		"print_pdf",
		"scan_students",
		"save_file_android",
		"gd_start_native_signin",
		"gd_take_last_native_result",
		"gd_request_drive_token",
		"gd_take_drive_token_result",
		"set_orientation",
		"set_keep_screen_awake",
		"gd_battery_status",
	}

	registrados := map[string]bool{}
	for _, c := range s.Commands() {
		registrados[c] = true
	}
	for _, c := range esperados {
		if !registrados[c] {
			t.Errorf("falta el comando %q", c)
		}
	}
}

// TestComandosAndroidEnEscritorio comprueba el comportamiento en una
// plataforma sin Android: los que dependen del puente JNI devuelven un error
// explícito (no un panic ni un "comando no implementado"), y los que usan la
// API de Wails son no-ops con un valor por defecto.
func TestComandosAndroidEnEscritorio(t *testing.T) {
	s := New()

	// Puente JNI: error explícito.
	_, err := s.Call(Request{Command: "gd_start_native_signin", Args: map[string]any{
		"serverClientId": "abc",
	}})
	if err == nil {
		t.Fatal("gd_start_native_signin debería fallar fuera de Android")
	}
	if !strings.Contains(err.Error(), "Android") {
		t.Fatalf("el error debería mencionar Android: %v", err)
	}

	_, err = s.Call(Request{Command: "cancel_attendance_alarm"})
	if err == nil {
		t.Fatal("cancel_attendance_alarm debería fallar fuera de Android")
	}

	// API de Wails: no-op con valor por defecto.
	v, err := s.Call(Request{Command: "set_orientation", Args: map[string]any{
		"orientation": "portrait",
	}})
	if err != nil {
		t.Fatalf("set_orientation no debería fallar en escritorio: %v", err)
	}
	if v != nil {
		t.Fatalf("set_orientation debería devolver null, devolvió %v", v)
	}

	v, err = s.Call(Request{Command: "gd_battery_status"})
	if err != nil {
		t.Fatalf("gd_battery_status no debería fallar en escritorio: %v", err)
	}
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("gd_battery_status debería devolver un mapa, devolvió %T", v)
	}
	for _, k := range []string{"charging", "level", "source"} {
		if _, ok := m[k]; !ok {
			t.Errorf("gd_battery_status no tiene la clave %q", k)
		}
	}
}
