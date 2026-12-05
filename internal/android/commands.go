// Package android implementa el puente nativo de Android (JNI) de School
// Tracker.
//
// El lado Java (la clase `com.wails.app.SchoolTracker`) expone un único
// método estático:
//
//	public static String call(String method, String json)
//
// que SIEMPRE devuelve un JSON con la forma:
//
//	{"ok": bool, "value": string, "error": string}
//
// Este paquete:
//
//   - captura el JavaVM (en `nativeInit`, que llama Java) y sabe obtener un
//     JNIEnv desde cualquier hilo de Go (`bridge_android.go`);
//   - llama al método `call` y parsea el sobre JSON (`callJavaRaw`);
//   - expone los helpers de negocio (alarmas, ringtone, share, print,
//     Downloads, Google Sign-In) que usa `internal/api`.
//
// Android-only operations fail explicitly on other platforms. Background
// sync configuration is a no-op outside Android.
package android

import (
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"
)

// envelope es el sobre que devuelve el lado Java.
type envelope struct {
	Ok    bool            `json:"ok"`
	Value json.RawMessage `json:"value"`
	Error string          `json:"error"`
}

// ErrNoAndroid identifies bridge calls made outside Android.
var ErrNoAndroid = errors.New(
	"native Android functionality is unavailable on this platform (the JNI bridge is not present)",
)

// callJavaRaw llama al método del puente y devuelve el `value` del sobre.
//
//   - si `ok` es false → devuelve el error que mandó Java;
//   - si `ok` es true  → devuelve el `value`.
//
// El `value` normalmente es un string (a veces con JSON adentro), pero si Java
// devolviera directamente un objeto o un array se devuelve tal cual (el JSON
// crudo), para no perder información.
func callJavaRaw(method, payload string) (string, error) {
	raw, err := callJava(method, payload)
	if err != nil {
		return "", err
	}

	var env envelope
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		return "", fmt.Errorf(
			"respuesta inválida del puente Android en %q: %w", method, err,
		)
	}
	if !env.Ok {
		msg := env.Error
		if msg == "" {
			msg = "error desconocido en el puente Android"
		}
		return "", errors.New(msg)
	}

	return decodeValue(env.Value)
}

// decodeValue convierte el `value` del sobre en un string.
func decodeValue(raw json.RawMessage) (string, error) {
	trimmed := trimJSONSpace(raw)
	if len(trimmed) == 0 {
		return "", nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", fmt.Errorf("valor inválido del puente Android: %w", err)
		}
		return s, nil
	}
	if string(trimmed) == "null" {
		return "", nil
	}
	// JSON crudo (array/objeto/número/booleano).
	return string(trimmed), nil
}

// trimJSONSpace quita los espacios en blanco que envuelven un RawMessage.
func trimJSONSpace(raw json.RawMessage) json.RawMessage {
	i := 0
	for i < len(raw) && (raw[i] == ' ' || raw[i] == '\t' || raw[i] == '\n' || raw[i] == '\r') {
		i++
	}
	j := len(raw)
	for j > i && (raw[j-1] == ' ' || raw[j-1] == '\t' || raw[j-1] == '\n' || raw[j-1] == '\r') {
		j--
	}
	return raw[i:j]
}

// ---------------------------------------------------------------------------
// Helpers de negocio
// ---------------------------------------------------------------------------

// Call llama al puente y devuelve el JSON crudo de la respuesta.
//
// Se usa para los casos en que el frontend espera el JSON tal cual (por
// ejemplo `takeLastGoogleResult`).
func Call(method, payload string) (string, error) {
	return callJava(method, payload)
}

// CallValue llama al puente, parsea el sobre y devuelve el `value`.
func CallValue(method, payload string) (string, error) {
	return callJavaRaw(method, payload)
}

// mustJSON serializa un payload para mandarlo al puente.
func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// ScheduleAlarm programa la alarma de asistencia en Android.
//
// `config` es el JSON de la configuración (la que armaba el frontend) y
// `dbPath` la ruta de la base SQLite (para que el receptor de la alarma
// pueda consultar las asistencias pendientes).
func ScheduleAlarm(config, dbPath string) error {
	_, err := callJavaRaw("scheduleAlarm", mustJSON(map[string]any{
		"config": config,
		"dbPath": dbPath,
	}))
	return err
}

// FinishApp cierra la actividad de Android.
//
// La usa el boton fisico "atras" cuando ya no hay modal ni pestana a la que
// volver. En Android `application.App.Quit()` NO cierra la app (`platformQuit`
// es un no-op), asi que hay que terminar la Activity desde Java.
func FinishApp() error {
	_, err := callJavaRaw("finishApp", "{}")
	return err
}

// ConfigureD1BackgroundSync enables or disables the network-constrained
// WorkManager sync.
func ConfigureD1BackgroundSync(enabled bool) error {
	_, err := callJavaRaw("configureD1BackgroundSync", mustJSON(map[string]any{
		"enabled": enabled,
	}))
	if errors.Is(err, ErrNoAndroid) {
		return nil
	}
	return err
}

// TakeD1BackgroundSyncChanges reports and clears the marker set by a
// background pull that applied local changes.
func TakeD1BackgroundSyncChanges() (bool, error) {
	value, err := callJavaRaw("takeD1BackgroundSyncChanges", "{}")
	if err != nil {
		if errors.Is(err, ErrNoAndroid) {
			return false, nil
		}
		return false, err
	}
	return value == "true", nil
}

// ConfigureLocalBackup programa (o cancela) la alarma del RESPALDO AUTOMATICO
// LOCAL.
//
// El respaldo lo hace el sistema con la app CERRADA (el receiver
// `LocalBackupAlarmReceiver` corre sin WebView), asi que la configuracion
// vive en SharedPreferences y la alarma es la que decide.
//
// En escritorio no hay alarma: ahi el respaldo lo agenda el frontend mientras
// la app esta abierta.
func ConfigureLocalBackup(activo bool, intervaloMin int) error {
	_, err := callJavaRaw("configureLocalBackup", mustJSON(map[string]any{
		"activo":       activo,
		"intervaloMin": intervaloMin,
	}))
	return err
}

// CancelAlarm cancela la alarma de asistencia.
func CancelAlarm() error {
	_, err := callJavaRaw("cancelAlarm", "{}")
	return err
}

// IsSilencedToday informa si el usuario silenció las notificaciones de
// asistencia hoy (`fecha` en formato `YYYY-MM-DD`).
func IsSilencedToday(fecha string) (bool, error) {
	value, err := callJavaRaw("isSilencedToday", mustJSON(map[string]any{
		"fecha": fecha,
	}))
	if err != nil {
		return false, err
	}
	return value == "true", nil
}

// SetSilencedToday silencia (o quita el silencio) las notificaciones de
// asistencia de hoy.
func SetSilencedToday(silenced bool) error {
	_, err := callJavaRaw("setSilencedToday", mustJSON(map[string]any{
		"silenced": silenced,
	}))
	return err
}

// DismissToday descarta el aviso de asistencia pendiente de hoy.
func DismissToday() error {
	_, err := callJavaRaw("dismissToday", "{}")
	return err
}

// NotifyReminder muestra una notificación de recordatorio de asistencia.
//
// OJO: la app usa `application.Android.Notify` para esto (Wails ya lo hace);
// este helper queda disponible por si hace falta el camino propio.
func NotifyReminder(title, body string) error {
	_, err := callJavaRaw("notifyReminder", mustJSON(map[string]any{
		"title": title,
		"body":  body,
	}))
	return err
}

// QueryPendingAttendance pregunta al lado Java por las asistencias
// pendientes de una fecha, filtrando por colegios, grados y secciones.
//
// Devuelve el JSON crudo con la lista.
func QueryPendingAttendance(dbPath, fecha string, colegios, grados, secciones []any) (string, error) {
	return callJavaRaw("queryPendingAttendance", mustJSON(map[string]any{
		"dbPath":    dbPath,
		"fecha":     fecha,
		"colegios":  schoolsOrEmpty(colegios),
		"grados":    schoolsOrEmpty(grados),
		"secciones": schoolsOrEmpty(secciones),
	}))
}

// schoolsOrEmpty normaliza una lista de filtros: nunca devuelve `null` (Java
// espera listas).
func schoolsOrEmpty(v []any) []any {
	if v == nil {
		return []any{}
	}
	return v
}

// GetRingtone devuelve el URI del ringtone configurado para la alarma de
// asistencia ("" si no hay ninguno).
func GetRingtone() (string, error) {
	return callJavaRaw("getRingtone", "{}")
}

// PickRingtone abre el selector de ringtone del sistema.
//
// `tipo` es "alarma" o "notificacion". Devuelve el URI elegido ("" si el
// usuario canceló).
func PickRingtone(tipo string) (string, error) {
	return callJavaRaw("pickRingtone", mustJSON(map[string]any{
		"tipo": tipo,
	}))
}

// ResetRingtone vuelve al ringtone por defecto del sistema.
func ResetRingtone() error {
	_, err := callJavaRaw("resetRingtone", "{}")
	return err
}

// SaveToDownloads guarda un archivo en la carpeta "Descargas" del dispositivo
// (vía MediaStore) y devuelve la ruta final.
func SaveToDownloads(path, mime, carpeta, nombre string) (string, error) {
	return callJavaRaw("saveToDownloads", mustJSON(map[string]any{
		"path":    path,
		"mime":    mime,
		"carpeta": carpeta,
		"nombre":  nombre,
	}))
}

// ShareFile abre el selector de compartir del sistema con el archivo dado.
func ShareFile(path, mime string) error {
	_, err := callJavaRaw("shareFile", mustJSON(map[string]any{
		"path": path,
		"mime": mime,
	}))
	return err
}

// PrintFile abre el diálogo de impresión del sistema con el archivo dado.
func PrintFile(path string) error {
	_, err := callJavaRaw("printFile", mustJSON(map[string]any{
		"path": path,
	}))
	return err
}

// ScanStudents abre la camara para fotografiar una lista de estudiantes y
// lanza el OCR on-device. El resultado (las lineas detectadas) NO vuelve por
// esta llamada porque la camara es asincrona: llega como evento
// "students:scan" emitido por Java. Aqui solo se confirma el arranque
// ("started"/"busy"/"unavailable").
func ScanStudents() (string, error) {
	return callJavaRaw("scanStudents", "{}")
}

// InstallerSource dice quién instaló la app: "play" cuando vino de Google Play
// y "sideload" en cualquier otro caso (APK descargado, adb, etc.).
//
// El actualizador lo usa para no ofrecer una auto-actualización en una copia
// instalada desde Play, donde la política prohíbe que la app se reemplace sola.
func InstallerSource() (string, error) {
	return callJavaRaw("installerSource", "{}")
}

// InstallApk abre el instalador de paquetes del sistema con el APK descargado.
//
// Devuelve "started" cuando el instalador ya está en pantalla, o
// "needs_permission" cuando el usuario todavía no permitió "instalar apps
// desconocidas" para School Tracker (Java abre el ajuste correspondiente).
func InstallApk(path string) (string, error) {
	return callJavaRaw("installApk", mustJSON(map[string]any{
		"path": path,
	}))
}

// StartGoogleSignIn arranca el Sign-In nativo de Google.
//
// `serverClientId` es el ID de cliente OAuth de tipo "servidor" (el que
// devuelve tokens de acceso).
func StartGoogleSignIn(serverClientId string) error {
	_, err := callJavaRaw("startGoogleSignIn", mustJSON(map[string]any{
		"serverClientId": serverClientId,
	}))
	return err
}

// TakeLastGoogleResult devuelve el resultado (JSON) del último Sign-In
// nativo de Google.
func TakeLastGoogleResult() (string, error) {
	return callJavaRaw("takeLastGoogleResult", "{}")
}

// RequestDriveToken pide una credencial de Google Drive al sistema nativo.
func RequestDriveToken(serverClientId string) error {
	_, err := callJavaRaw("requestDriveToken", mustJSON(map[string]any{
		"serverClientId": serverClientId,
	}))
	return err
}

// RequestNotificationPermission pide POST_NOTIFICATIONS (Android 13+).
// Devuelve el estado resultante ("granted", "prompt", "denied", ...).
func RequestNotificationPermission() (string, error) {
	return callJavaRaw("requestNotificationPermission", "{}")
}

// NotificationPermissionStatus informa el estado actual del permiso.
func NotificationPermissionStatus() (string, error) {
	return callJavaRaw("notificationPermissionStatus", "{}")
}

// AppLockStatus devuelve el estado del bloqueo de la app.
func AppLockStatus() (string, error) {
	return callJavaRaw("appLockStatus", "{}")
}

// AppLockSet habilita o cambia el bloqueo (tipo: "pin" o "pattern").
func AppLockSet(tipo, secret, current, recovery string) (string, error) {
	return callJavaRaw("appLockSet", mustJSON(map[string]any{
		"type":     tipo,
		"secret":   secret,
		"current":  current,
		"recovery": recovery,
	}))
}

// AppLockResetWithRecovery restablece el bloqueo usando la palabra de recuperación.
func AppLockResetWithRecovery(recovery, tipo, secret string) (string, error) {
	return callJavaRaw("appLockResetWithRecovery", mustJSON(map[string]any{
		"recovery": recovery,
		"type":     tipo,
		"secret":   secret,
	}))
}

// AppLockVerify verifica el código. Devuelve JSON con ok/attemptsLeft/lockoutSeconds.
func AppLockVerify(secret string) (string, error) {
	return callJavaRaw("appLockVerify", mustJSON(map[string]any{
		"secret": secret,
	}))
}

// AppLockDisable desactiva el bloqueo (requiere el código actual).
func AppLockDisable(secret string) (string, error) {
	return callJavaRaw("appLockDisable", mustJSON(map[string]any{
		"secret": secret,
	}))
}

// NotificationEnabled informa si las notificaciones están habilitadas.
func NotificationEnabled() (bool, error) {
	v, err := callJavaRaw("notificationEnabled", "{}")
	if err != nil {
		return false, err
	}
	return v == "true", nil
}

// OpenNotificationSettings abre los ajustes de notificaciones del sistema.
func OpenNotificationSettings() error {
	_, err := callJavaRaw("openNotificationSettings", "{}")
	return err
}

// TakeLastDriveTokenResult devuelve el resultado (JSON) de la última
// solicitud de credencial de Drive.
func TakeLastDriveTokenResult() (string, error) {
	return callJavaRaw("takeLastDriveTokenResult", "{}")
}

// ---------------------------------------------------------------------------
// UTF-8 modificado
// ---------------------------------------------------------------------------

// toModifiedUTF8 convierte un string de Go (UTF-8 estándar) al "modified
// UTF-8" que JNI usa internamente.
//
// Las diferencias con UTF-8 estándar son dos:
//
//   - el NUL (U+0000) se codifica como 0xC0 0x80 (no puede aparecer un byte
//     0x00 porque las cadenas de C son terminadas en NUL);
//   - los caracteres fuera del BMP (emojis) se codifican como un par de
//     surrogate UTF-16, cada uno en 3 bytes (CESU-8).
//
// Para el resto de caracteres (BMP, incluidos los acentos del español) el
// resultado es idéntico al UTF-8 estándar.
func toModifiedUTF8(s string) []byte {
	out := make([]byte, 0, len(s)+8)
	for _, r := range s {
		switch {
		case r == 0:
			out = append(out, 0xC0, 0x80)
		case r <= 0x7F:
			// ASCII: igual que en UTF-8 estándar.
			out = append(out, byte(r))
		case r <= 0x7FF:
			out = append(out, byte(0xC0|(r>>6)), byte(0x80|(r&0x3F)))
		case r <= 0xFFFF:
			out = append(out,
				byte(0xE0|(r>>12)),
				byte(0x80|((r>>6)&0x3F)),
				byte(0x80|(r&0x3F)),
			)
		default:
			// Fuera del BMP: par de surrogates.
			v := r - 0x10000
			hi := 0xD800 + (v >> 10)
			lo := 0xDC00 + (v & 0x3FF)
			out = append(out,
				byte(0xE0|(hi>>12)),
				byte(0x80|((hi>>6)&0x3F)),
				byte(0x80|(hi&0x3F)),
				byte(0xE0|(lo>>12)),
				byte(0x80|((lo>>6)&0x3F)),
				byte(0x80|(lo&0x3F)),
			)
		}
	}
	return out
}

// fromModifiedUTF8 convierte el "modified UTF-8" que devuelve JNI a UTF-8
// estándar (uniendo los pares de surrogates).
func fromModifiedUTF8(b []byte) string {
	out := make([]byte, 0, len(b)+8)
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c < 0x80:
			out = append(out, c)
			i++
		case c&0xE0 == 0xC0:
			if i+1 >= len(b) {
				out = utf8.AppendRune(out, utf8.RuneError)
				i = len(b)
				continue
			}
			u := rune(c&0x1F)<<6 | rune(b[i+1]&0x3F)
			out = utf8.AppendRune(out, u)
			i += 2
		case c&0xF0 == 0xE0:
			if i+2 >= len(b) {
				out = utf8.AppendRune(out, utf8.RuneError)
				i = len(b)
				continue
			}
			u := rune(c&0x0F)<<12 | rune(b[i+1]&0x3F)<<6 | rune(b[i+2]&0x3F)
			i += 3
			// ¿Es un surrogate alto seguido de uno bajo? → un solo carácter.
			if u >= 0xD800 && u <= 0xDBFF && i+2 < len(b) && b[i]&0xF0 == 0xE0 {
				lo := rune(b[i]&0x0F)<<12 | rune(b[i+1]&0x3F)<<6 | rune(b[i+2]&0x3F)
				if lo >= 0xDC00 && lo <= 0xDFFF {
					out = utf8.AppendRune(out, 0x10000+(u-0xD800)<<10+(lo-0xDC00))
					i += 3
					continue
				}
			}
			if u >= 0xD800 && u <= 0xDFFF {
				// Surrogate suelto: no es representable en UTF-8.
				out = utf8.AppendRune(out, utf8.RuneError)
				continue
			}
			out = utf8.AppendRune(out, u)
		default:
			// Byte suelto: se copia tal cual (no es UTF-8 válido, pero así
			// llegó).
			out = append(out, c)
			i++
		}
	}
	return string(out)
}
