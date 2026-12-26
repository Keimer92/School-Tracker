package com.wails.app;

import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.os.Build;
import android.os.Environment;
import android.util.Log;

import androidx.core.content.FileProvider;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.File;
import java.lang.reflect.Field;

/**
 * Punto de entrada de las capacidades NATIVAS de Android para el lado Go.
 *
 * El lado Go llama por JNI a `SchoolTracker.call(metodo, json)` y lee el JSON
 * devuelto, que SIEMPRE tiene la forma:
 *
 *     {"ok": true|false, "value": "...", "error": "..."}
 *
 * Este archivo es el port a Java del bloque nativo del proyecto Tauri original
 * (Kotlin + JNI de Rust). Logica:
 *
 *  - `scheduleAlarm` / `cancelAlarm` / `isSilencedToday` / `setSilencedToday` /
 *    `dismissToday`  -> `AttendancePrefs` + `AttendanceScheduler`
 *  - `notifyReminder` -> `AttendanceNotifier`
 *  - `queryPendingAttendance` -> `AttendancePending` (SQLite en Java)
 *  - `getRingtone` / `pickRingtone` / `resetRingtone` -> `RingtonePicker`
 *  - `saveToDownloads` -> `DescargasSaver` (MediaStore) o copia directa
 *  - `shareFile` / `printFile` -> `ShareFile`
 *  - `startGoogleSignIn` / `takeLastGoogleResult` / `requestDriveToken`
 *    -> `GoogleSignInHelper`
 */
public class SchoolTracker {

    private static final String TAG = "SchoolTracker";

    private static Activity activity;
    private static Context appContext;
    // APK descargado que espera a que el usuario conceda "instalar apps
    // desconocidas"; al volver a la app se relanza el instalador solo.
    private static File pendingInstallApk;

    static {
        // La libreria nativa de Go ya la carga `WailsBridge`; se carga aqui
        // tambien para que `nativeInit()` funcione aunque se llame antes.
        try {
            System.loadLibrary("wails");
        } catch (Throwable t) {
            Log.w(TAG, "No se pudo cargar libwails: " + t);
        }
    }

    private SchoolTracker() {
    }

    /**
     * Contexto de la app + Activity (para startActivityForResult).
     * La llama `MainActivity.onCreate`.
     */
    public static void init(Activity act) {
        if (act == null) {
            return;
        }
        activity = act;
        appContext = act.getApplicationContext();
        // Los launchers de ActivityResult se registran sobre un ComponentActivity
        // (AppCompatActivity lo es). La firma publica sigue siendo init(Activity).
        if (act instanceof androidx.activity.ComponentActivity) {
            androidx.activity.ComponentActivity componentActivity =
                    (androidx.activity.ComponentActivity) act;
            RingtonePicker.init(componentActivity);
            GoogleSignInHelper.init(componentActivity);
            StudentScanner.init(componentActivity);
        }
        try {
            nativeInit();
        } catch (Throwable t) {
            Log.e(TAG, "nativeInit fallo: " + t);
        }
    }

    /**
     * Llamado por Go via JNI: le da a Go el JavaVM para poder llamar a Java.
     */
    public static native void nativeInit();

    // ---- Despachador -----------------------------------------------------

    /**
     * Llamado por Go via JNI. Devuelve SIEMPRE un JSON
     * `{"ok":bool,"value":string,"error":string}`.
     */
    public static String call(String method, String json) {
        try {
            JSONObject in = parseInput(json);
            switch (method == null ? "" : method) {
                case "scheduleAlarm":
                    return ok(scheduleAlarm(in));
                case "cancelAlarm":
                    return ok(cancelAlarm());
                case "isSilencedToday":
                    return ok(isSilencedToday(in));
                case "setSilencedToday":
                    return ok(setSilencedToday(in));
                case "dismissToday":
                    return ok(dismissToday());
                case "notifyReminder":
                    return ok(notifyReminder(in));
                case "queryPendingAttendance":
                    return ok(queryPendingAttendance(in));
                case "getRingtone":
                    return ok(getRingtone());
                case "pickRingtone":
                    return ok(pickRingtone(in));
                case "resetRingtone":
                    return ok(resetRingtone());
                case "saveToDownloads":
                    return ok(saveToDownloads(in));
                case "shareFile":
                    return ok(shareFile(in));
                case "printFile":
                    return ok(printFile(in));
                case "installerSource":
                    return ok(installerSource());
                case "installApk":
                    return ok(installApk(in));
                case "startGoogleSignIn":
                    return ok(startGoogleSignIn(in));
                case "takeLastGoogleResult":
                    return ok(GoogleSignInHelper.takeLastResult());
                case "takeLastDriveTokenResult":
                    return ok(GoogleSignInHelper.takeLastDriveTokenResult());
                case "requestDriveToken":
                    return ok(requestDriveToken(in));
                case "finishApp":
                    return ok(finishApp());
                case "configureD1BackgroundSync":
                    return ok(configureD1BackgroundSync(in));
                case "takeD1BackgroundSyncChanges":
                    return ok(String.valueOf(SyncOnConnectWorker.takeAppliedChanges(requireContext())));
                case "configureLocalBackup":
                    return ok(configureLocalBackup(in));
                case "requestNotificationPermission":
                    return ok(requestNotificationPermission(in));
                case "notificationPermissionStatus":
                    return ok(notificationPermissionStatus());
                case "notificationEnabled":
                    return ok(String.valueOf(notificationEnabled()));
                case "openNotificationSettings":
                    return ok(openNotificationSettings());
                case "appLockStatus":
                    return ok(AppLock.status(requireContext()));
                case "appLockSet":
                    return ok(AppLock.setEnabled(requireContext(),
                            in.optString("type", ""), in.optString("secret", ""), in.optString("current", ""), in.optString("recovery", "")));
                case "appLockVerify":
                    return ok(AppLock.verify(requireContext(), in.optString("secret", "")));
                case "appLockResetWithRecovery":
                    return ok(AppLock.resetWithRecovery(requireContext(),
                            in.optString("recovery", ""), in.optString("type", ""), in.optString("secret", "")));
                case "appLockDisable":
                    return ok(AppLock.disable(requireContext(), in.optString("secret", "")));
                case "scanStudents":
                    // La camara y el OCR son asincronos: el resultado real
                    // llega como evento "students:scan".
                    return ok(StudentScanner.start());
                default:
                    return error("metodo desconocido: " + method);
            }
        } catch (Throwable t) {
            Log.e(TAG, "Error en call(" + method + "): " + t);
            return error(messageOf(t));
        }
    }

    // ---- Metodos ----------------------------------------------------------

    /**
     * Configura el RESPALDO AUTOMATICO LOCAL (la alarma que el sistema dispara
     * aunque la app este cerrada).
     *
     * La llama Go desde el comando `set_local_backup_config`: el intervalo y el
     * estado activo se guardan en SharedPreferences (los SharedPreferences los
     * lee el receiver, que corre sin WebView) y la alarma se programa o se
     * cancela.
     */
    private static String configureLocalBackup(JSONObject in) {
        boolean activo = in.optBoolean("activo", false);
        int intervaloMin = in.optInt("intervaloMin", LocalBackupPrefs.DEFAULT_INTERVALO_MIN);
        LocalBackupScheduler.configure(requireActivity(), activo, intervaloMin);
        return "";
    }

    private static final int NOTIF_PERM_RC = 4242;
    private static final String PREFS_NOTIF = "schooltracker_notif";

    private static String requestNotificationPermission(JSONObject in) {
        if (android.os.Build.VERSION.SDK_INT < 33) {
            return "granted";
        }
        Activity act = requireActivity();
        if (act.checkSelfPermission("android.permission.POST_NOTIFICATIONS")
                == android.content.pm.PackageManager.PERMISSION_GRANTED) {
            return "granted";
        }
        act.getSharedPreferences(PREFS_NOTIF, Context.MODE_PRIVATE).edit().putBoolean("asked", true).apply();
        act.runOnUiThread(() -> {
            try {
                act.requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"}, NOTIF_PERM_RC);
            } catch (Throwable t) {
                Log.e(TAG, "requestPermissions fallo: " + t);
            }
        });
        return "prompt";
    }

    private static String notificationPermissionStatus() {
        if (android.os.Build.VERSION.SDK_INT < 33) {
            return "granted";
        }
        Context ctx = requireContext();
        if (ctx.checkSelfPermission("android.permission.POST_NOTIFICATIONS")
                == android.content.pm.PackageManager.PERMISSION_GRANTED) {
            return "granted";
        }
        boolean asked = ctx.getSharedPreferences(PREFS_NOTIF, Context.MODE_PRIVATE).getBoolean("asked", false);
        Activity act = requireActivity();
        if (asked && !act.shouldShowRequestPermissionRationale("android.permission.POST_NOTIFICATIONS")) {
            return "denied_permanently";
        }
        return asked ? "denied" : "prompt";
    }

    private static boolean notificationEnabled() {
        if (android.os.Build.VERSION.SDK_INT < 33) {
            return true;
        }
        Context ctx = requireContext();
        return ctx.checkSelfPermission("android.permission.POST_NOTIFICATIONS")
                == android.content.pm.PackageManager.PERMISSION_GRANTED;
    }

    private static String openNotificationSettings() {
        Activity act = requireActivity();
        act.runOnUiThread(() -> {
            try {
                android.content.Intent intent = new android.content.Intent();
                if (android.os.Build.VERSION.SDK_INT >= 26) {
                    intent.setAction(android.provider.Settings.ACTION_APP_NOTIFICATION_SETTINGS);
                    intent.putExtra(android.provider.Settings.EXTRA_APP_PACKAGE, act.getPackageName());
                } else {
                    intent.setAction(android.provider.Settings.ACTION_APPLICATION_DETAILS_SETTINGS);
                    intent.setData(android.net.Uri.parse("package:" + act.getPackageName()));
                }
                act.startActivity(intent);
            } catch (Throwable t) {
                Log.e(TAG, "openNotificationSettings fallo: " + t);
            }
        });
        return "";
    }

    /**
     * Cierra la app. La usa el boton "atras" cuando ya no queda nada que
     * cerrar ni pestana anterior a la que volver (ver `MainActivity.onBackPressed`
     * y el comando Go `finish_app`).
     *
     * `Application.Browser.OpenURL` etc. no sirven aca: hay que terminar la
     * Activity, y eso solo se puede hacer desde el lado Java.
     */
    private static String finishApp() {
        final Activity act = activity;
        if (act == null) {
            Log.w(TAG, "finishApp sin Activity");
            return "";
        }
        act.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.LOLLIPOP) {
                    act.finishAndRemoveTask();
                } else {
                    act.finish();
                }
            }
        });
        return "";
    }

    private static String configureD1BackgroundSync(JSONObject in) {
        SyncOnConnectWorker.configure(requireContext(), in.optBoolean("enabled", false));
        return "";
    }

    /** Configura (y programa) la alarma diaria de asistencia. */
    private static String scheduleAlarm(JSONObject in) {
        Context ctx = requireContext();
        String config = in.optString("config", "");
        String dbPath = in.optString("dbPath", "");

        JSONObject cfg;
        try {
            cfg = new JSONObject(config);
        } catch (Exception e) {
            cfg = new JSONObject();
        }
        boolean enabled = cfg.optBoolean("enabled", false);
        JSONArray colegiosArr = cfg.optJSONArray("colegios");
        if (colegiosArr == null) {
            colegiosArr = new JSONArray();
        }
        JSONArray colegioIds = new JSONArray();
        for (int i = 0; i < colegiosArr.length(); i++) {
            JSONObject obj = colegiosArr.optJSONObject(i);
            if (obj != null) {
                colegioIds.put(obj.optLong("id"));
            }
        }
        SharedPreferences prefs = AttendancePrefs.prefs(ctx);
        prefs.edit()
                .putBoolean(AttendancePrefs.KEY_ENABLED, enabled)
                .putString(AttendancePrefs.KEY_CONFIG, colegiosArr.toString())
                .putString(AttendancePrefs.KEY_COLEGIOS, colegioIds.toString())
                .putString(AttendancePrefs.KEY_DB_PATH, dbPath)
                .apply();

        if (enabled) {
            AttendanceScheduler.schedule(ctx);
        } else {
            AttendanceScheduler.cancel(ctx);
        }
        Log.i(TAG, "Attendance alarm: enabled=" + enabled
                + " colegios=" + colegiosArr.length());
        return "";
    }

    private static String cancelAlarm() {
        AttendanceScheduler.cancel(requireContext());
        return "";
    }

    private static String isSilencedToday(JSONObject in) {
        Context ctx = requireContext();
        String fecha = in.optString("fecha", "");
        return AttendancePrefs.isSilencedOn(ctx, fecha) ? "true" : "false";
    }

    private static String setSilencedToday(JSONObject in) {
        Context ctx = requireContext();
        boolean silenced = in.optBoolean("silenced", false);
        String fecha = in.optString("fecha", "");
        AttendancePrefs.setSilencedOn(ctx, silenced, fecha);
        return "";
    }

    private static String dismissToday() {
        Context ctx = requireContext();
        AttendancePrefs.setSilencedOn(ctx, true, AttendancePrefs.today());
        AttendanceNotifier.cancelReminder(ctx);
        AttendanceScheduler.rescheduleForTomorrow(ctx);
        Log.i(TAG, "Attendance silenced for today");
        return "";
    }

    private static String notifyReminder(JSONObject in) {
        Context ctx = requireContext();
        String title = in.optString("title", "Asistencia pendiente");
        String body = in.optString("body", "");
        AttendanceNotifier.notifyReminder(ctx, title, body);
        return "";
    }

    private static String queryPendingAttendance(JSONObject in) throws Exception {
        String dbPath = in.optString("dbPath", "");
        String fecha = in.optString("fecha", "");
        if (fecha.isEmpty()) {
            fecha = AttendancePrefs.today();
        }
        JSONArray colegios = in.optJSONArray("colegios");
        JSONArray grados = in.optJSONArray("grados");
        JSONArray secciones = in.optJSONArray("secciones");
        return AttendancePending.query(dbPath, fecha, colegios, grados, secciones);
    }

    private static String getRingtone() {
        return RingtonePicker.getRingtone();
    }

    private static String pickRingtone(JSONObject in) {
        String tipo = in.optString("tipo", "notificacion");
        return RingtonePicker.pick(tipo);
    }

    private static String resetRingtone() {
        RingtonePicker.reset();
        return "";
    }

    /**
     * Copia un archivo ya escrito por la app a Descargas/DE_CARPETA usando
     * MediaStore en Android 10+ (sin permisos) y copia directa en Android 9 o
     * menos. Devuelve la ruta publica donde quedo, o cadena vacia si fallo.
     */
    private static String saveToDownloads(JSONObject in) {
        Context ctx = requireContext();
        String path = in.optString("path", "");
        String mime = in.optString("mime", "application/octet-stream");
        String carpeta = in.optString("carpeta", "");
        String nombre = in.optString("nombre", "");

        File origen = new File(path);
        if (!origen.exists() || !origen.isFile()) {
            Log.e(TAG, "saveToDownloads: origen no existe: " + path);
            return "";
        }
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                return DescargasSaver.guardar(ctx.getContentResolver(), path, mime, carpeta, nombre);
            }
            // Android 9 o menos: hay WRITE_EXTERNAL_STORAGE (maxSdkVersion=28).
            File dir = new File(
                    Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS),
                    carpeta);
            if (!dir.exists()) {
                dir.mkdirs();
            }
            String finalName = nombre;
            int n = 1;
            while (new File(dir, finalName).exists()) {
                if (nombre.contains(".")) {
                    int dot = nombre.lastIndexOf('.');
                    finalName = nombre.substring(0, dot) + " (" + n + ")."
                            + nombre.substring(dot + 1);
                } else {
                    finalName = nombre + " (" + n + ")";
                }
                n++;
            }
            File destino = new File(dir, finalName);
            copy(origen, destino);
            Log.i(TAG, "saveToDownloads (legacy) OK: " + destino.getAbsolutePath());
            return destino.getAbsolutePath();
        } catch (Exception e) {
            Log.e(TAG, "saveToDownloads error: " + e.getMessage());
            return "";
        }
    }

    private static String shareFile(JSONObject in) {
        Activity act = requireActivity();
        String path = in.optString("path", "");
        String mime = in.optString("mime", "application/octet-stream");
        ShareFile.share(act, path, mime);
        return "";
    }

    private static String printFile(JSONObject in) {
        Activity act = requireActivity();
        String path = in.optString("path", "");
        ShareFile.print(act, path);
        return "";
    }

    /**
     * Quien instalo la app: "play" si vino de Google Play, "sideload" si no.
     *
     * En una copia de Play la app NO puede auto-actualizarse (politica de
     * Google), asi que el actualizador solo ofrece la descarga directa cuando
     * el origen es sideload.
     */
    private static String installerSource() {
        try {
            Context ctx = requireContext();
            android.content.pm.PackageManager pm = ctx.getPackageManager();
            String pkg = ctx.getPackageName();
            String instalador;
            if (Build.VERSION.SDK_INT >= 30) {
                instalador = pm.getInstallSourceInfo(pkg).getInstallingPackageName();
            } else {
                instalador = pm.getInstallerPackageName(pkg);
            }
            return "com.android.vending".equals(instalador) ? "play" : "sideload";
        } catch (Throwable t) {
            Log.w(TAG, "no pude leer el origen de instalacion: " + t);
            return "sideload";
        }
    }

    /**
     * Abre el instalador del sistema con el APK ya descargado por Go.
     *
     * Devuelve "started" o "needs_permission": desde Android 8 hay que
     * autorizar "instalar apps desconocidas" por app, y la primera vez se
     * abre el ajuste correspondiente y se guarda el APK pendiente para
     * relanzar el instalador en cuanto se conceda el permiso.
     */
    private static String installApk(JSONObject in) {
        String ruta = in.optString("path", "");
        if (ruta.isEmpty()) {
            throw new IllegalArgumentException("installApk sin path");
        }
        File apk = new File(ruta);
        if (!apk.exists() || apk.length() == 0) {
            throw new IllegalArgumentException("el APK no existe o esta vacio: " + ruta);
        }

        Context ctx = requireContext();
        if (Build.VERSION.SDK_INT >= 26 && !ctx.getPackageManager().canRequestPackageInstalls()) {
            pendingInstallApk = apk;
            try {
                Intent ajuste = new Intent(
                        android.provider.Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                        android.net.Uri.parse("package:" + ctx.getPackageName()));
                ajuste.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                ctx.startActivity(ajuste);
            } catch (Throwable t) {
                Log.e(TAG, "no pude abrir el ajuste de instalar apps desconocidas: " + t);
            }
            return "needs_permission";
        }

        pendingInstallApk = null;
        launchApkInstaller(ctx, apk);
        return "started";
    }

    /**
     * Llamado por `MainActivity.onResume`: si habia un APK pendiente de permiso
     * y el usuario ya lo concedio, abre el instalador automaticamente.
     */
    public static void onResume() {
        File apk = pendingInstallApk;
        if (apk == null || appContext == null) return;
        if (Build.VERSION.SDK_INT >= 26 &&
                !appContext.getPackageManager().canRequestPackageInstalls()) {
            return;
        }
        pendingInstallApk = null;
        try {
            launchApkInstaller(appContext, apk);
        } catch (Throwable t) {
            Log.e(TAG, "no pude relanzar el instalador del APK pendiente: " + t);
        }
    }

    private static void launchApkInstaller(Context ctx, File apk) {
        android.net.Uri uri = FileProvider.getUriForFile(
                ctx, ctx.getPackageName() + ".fileprovider", apk);
        Intent intent = new Intent(Intent.ACTION_VIEW);
        intent.setDataAndType(uri, "application/vnd.android.package-archive");
        intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_ACTIVITY_NEW_TASK);
        intent.setClipData(android.content.ClipData.newRawUri("apk", uri));
        ctx.startActivity(intent);
    }

    private static String startGoogleSignIn(JSONObject in) {
        String serverClientId = in.optString("serverClientId", "");
        GoogleSignInHelper.startGoogleSignIn(serverClientId);
        return "";
    }

    private static String requestDriveToken(JSONObject in) {
        GoogleSignInHelper.requestDriveToken();
        return "";
    }

    // ---- Utilidades -------------------------------------------------------

    private static void copy(File origen, File destino) throws Exception {
        java.io.InputStream in = new java.io.FileInputStream(origen);
        try {
            java.io.OutputStream out = new java.io.FileOutputStream(destino);
            try {
                byte[] buf = new byte[64 * 1024];
                int r;
                while ((r = in.read(buf)) > 0) {
                    out.write(buf, 0, r);
                }
            } finally {
                out.close();
            }
        } finally {
            in.close();
        }
    }

    private static JSONObject parseInput(String json) {
        if (json == null || json.trim().isEmpty()) {
            return new JSONObject();
        }
        try {
            return new JSONObject(json);
        } catch (Exception e) {
            Log.w(TAG, "JSON de entrada invalido: " + e.getMessage());
            return new JSONObject();
        }
    }

    private static String ok(String value) {
        try {
            JSONObject o = new JSONObject();
            o.put("ok", true);
            o.put("value", value == null ? "" : value);
            o.put("error", "");
            return o.toString();
        } catch (Exception e) {
            return "{\"ok\":true,\"value\":\"\",\"error\":\"\"}";
        }
    }

    private static String error(String message) {
        try {
            JSONObject o = new JSONObject();
            o.put("ok", false);
            o.put("value", "");
            o.put("error", message == null ? "error desconocido" : message);
            return o.toString();
        } catch (Exception e) {
            return "{\"ok\":false,\"value\":\"\",\"error\":\"error desconocido\"}";
        }
    }

    private static String messageOf(Throwable t) {
        String msg = t.getMessage();
        if (msg == null || msg.trim().isEmpty()) {
            msg = t.getClass().getSimpleName();
        }
        return msg.replace("\"", "'");
    }

    private static Context requireContext() {
        if (appContext == null) {
            throw new IllegalStateException("SchoolTracker no inicializado");
        }
        return appContext;
    }

    private static Activity requireActivity() {
        if (activity == null) {
            throw new IllegalStateException("SchoolTracker no inicializado");
        }
        return activity;
    }

    /**
     * Emite un evento a JS a traves del `WailsBridge` de la MainActivity.
     *
     * El bridge es un campo privado de `MainActivity` (archivo del template), y
     * ese archivo solo admite UN cambio (la llamada a `SchoolTracker.init`),
     * asi que se accede por reflexion en vez de agregar un getter.
     */
    static void emitToJs(Activity act, String name, String json) {
        try {
            Activity a = act != null ? act : activity;
            if (a == null) {
                return;
            }
            Field field = a.getClass().getDeclaredField("bridge");
            field.setAccessible(true);
            Object bridge = field.get(a);
            if (bridge instanceof WailsBridge) {
                ((WailsBridge) bridge).emitEvent(name, json);
            }
        } catch (Throwable t) {
            Log.w(TAG, "No se pudo emitir el evento '" + name + "': " + t);
        }
    }
}
