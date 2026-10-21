package com.wails.app;

import android.app.Activity;
import android.content.Intent;
import android.media.RingtoneManager;
import android.net.Uri;
import android.os.Looper;
import android.provider.OpenableColumns;
import android.util.Log;

import androidx.activity.ComponentActivity;
import androidx.activity.result.ActivityResultLauncher;
import androidx.activity.result.contract.ActivityResultContracts;

import org.json.JSONObject;

import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

/**
 * Selector de sonido del recordatorio de asistencia.
 *
 * Port de la parte de ringtone de `MainActivity.kt` (proyecto Tauri original):
 * `pickAttendanceRingtone`, `handleRingtoneResult`, `resetAttendanceRingtone`
 * y `getAttendanceRingtone`.
 *
 * Se usa `ACTION_RINGTONE_PICKER` y no `ACTION_GET_CONTENT` para el sistema:
 * muestra los ringtones ya instalados sin que la app tenga que enumerarlos
 * (Android no expone una API publica para listarlos).
 */
public final class RingtonePicker {

    private static final String TAG = "RingtonePicker";
    private static final long TIMEOUT_SEGUNDOS = 120;

    private static ComponentActivity activity;
    private static ActivityResultLauncher<Intent> launcher;

    // Resultado del selector en curso (lo espera el hilo que llamo a `pick`).
    private static volatile CountDownLatch latch;
    private static volatile String pendingResult;

    private RingtonePicker() {
    }

    /**
     * Registra el launcher. Debe llamarse antes de que la Activity llegue a
     * STARTED (o sea, desde `onCreate`).
     */
    public static synchronized void init(ComponentActivity act) {
        if (launcher != null) {
            return;
        }
        activity = act;
        launcher = act.registerForActivityResult(
                new ActivityResultContracts.StartActivityForResult(),
                new androidx.activity.result.ActivityResultCallback<
                        androidx.activity.result.ActivityResult>() {
                    @Override
                    public void onActivityResult(androidx.activity.result.ActivityResult result) {
                        handleResult(result == null ? null : result.getData());
                    }
                });
    }

    /** URI del sonido elegido ("" si es el del sistema). */
    public static String getRingtone() {
        ComponentActivity act = activity;
        if (act == null) {
            return "";
        }
        return AttendancePrefs.getRingtoneUri(act);
    }

    /** Vuelve al sonido por defecto del sistema. */
    public static String reset() {
        ComponentActivity act = activity;
        if (act == null) {
            return "";
        }
        AttendancePrefs.setRingtone(act, "", "");
        AttendanceNotifier.ensureChannel(act, true);
        emitResult(act, true, "", "Sonido por defecto del sistema", null);
        return "";
    }

    /**
     * Abre el selector y devuelve el URI elegido.
     *
     * `tipo` = "alarma" | "notificacion" (ringtones del sistema) o
     * "archivo" (cualquier mp/wav/ogg del almacenamiento).
     *
     * La llamada bloquea hasta que el usuario elige (o cancela) cuando se
     * invoca desde un hilo que no es el principal: el resultado de un
     * ActivityResult llega asincrono, y el contrato con Go espera el valor de
     * vuelta. Si se invoca desde el hilo principal NO se bloquea (seria un
     * deadlock): en ese caso se devuelve el sonido actual.
     */
    public static String pick(String tipo) {
        final ComponentActivity act = activity;
        if (act == null || launcher == null) {
            Log.e(TAG, "El selector no esta inicializado");
            return "";
        }
        final CountDownLatch myLatch = new CountDownLatch(1);
        latch = myLatch;
        pendingResult = null;

        final Intent intent = buildIntent(tipo);
        act.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                try {
                    launcher.launch(intent);
                } catch (Exception e) {
                    Log.e(TAG, "No se pudo abrir el selector: " + e.getMessage());
                    pendingResult = "";
                    myLatch.countDown();
                }
            }
        });

        if (Looper.myLooper() == Looper.getMainLooper()) {
            // Hilo principal: no se puede esperar aca (deadlock).
            return AttendancePrefs.getRingtoneUri(act);
        }
        try {
            myLatch.await(TIMEOUT_SEGUNDOS, TimeUnit.SECONDS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
        String result = pendingResult;
        pendingResult = null;
        latch = null;
        return result == null ? "" : result;
    }

    private static Intent buildIntent(String tipo) {
        if ("archivo".equals(tipo) || "documento".equals(tipo)) {
            Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT);
            intent.addCategory(Intent.CATEGORY_OPENABLE);
            // `*/*` y no `audio/*`: muchos exploradores de archivos de Android
            // clasifican un .mp como `application/octet-stream`, y con `audio/*`
            // el archivo sencillamente no aparece en la lista.
            intent.setType("*/*");
            intent.putExtra(Intent.EXTRA_MIME_TYPES,
                    new String[]{"audio/*", "application/octet-stream", "*/*"});
            intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
            intent.addFlags(Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION);
            return intent;
        }
        int ringtoneType = RingtoneManager.TYPE_NOTIFICATION;
        if ("alarma".equals(tipo)) {
            ringtoneType = RingtoneManager.TYPE_ALARM;
        }
        // Las constantes del selector estan en `RingtoneManager`, NO en `Intent`.
        Intent intent = new Intent(RingtoneManager.ACTION_RINGTONE_PICKER);
        intent.putExtra(RingtoneManager.EXTRA_RINGTONE_TYPE, ringtoneType);
        intent.putExtra(RingtoneManager.EXTRA_RINGTONE_SHOW_SILENT, false);
        return intent;
    }

    private static void handleResult(Intent data) {
        ComponentActivity act = activity;
        if (act == null) {
            return;
        }
        if (data == null || data.getData() == null) {
            emitResult(act, false, "", "", null);
            release("");
            return;
        }
        Uri uri = data.getData();
        try {
            // Sin permiso persistente, el URI deja de servir tras un reinicio y
            // la alarma sonara con el default (o en silencio). Es la diferencia
            // entre "funciona hoy" y "funciona siempre".
            try {
                act.getContentResolver().takePersistableUriPermission(
                        uri, Intent.FLAG_GRANT_READ_URI_PERMISSION);
            } catch (Exception e) {
                // Los ringtones del sistema no pasan por SAF: no tienen permiso
                // persistente y no lo necesitan. Se ignora el fallo a proposito.
                Log.d(TAG, "Sin permiso persistente (URI del sistema): " + e.getMessage());
            }
            String label = resolveLabel(act, uri);
            AttendancePrefs.setRingtone(act, uri.toString(), label);
            AttendanceNotifier.ensureChannel(act, true);
            emitResult(act, true, uri.toString(), label, null);
            release(uri.toString());
        } catch (Exception e) {
            emitResult(act, false, "", "", e.getMessage());
            release("");
        }
    }

    private static void release(String value) {
        pendingResult = value;
        CountDownLatch l = latch;
        if (l != null) {
            l.countDown();
        }
    }

    private static String resolveLabel(ComponentActivity act, Uri uri) {
        try {
            android.database.Cursor cursor =
                    act.getContentResolver().query(uri, null, null, null, null);
            if (cursor != null) {
                try {
                    if (cursor.moveToFirst()) {
                        int idx = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME);
                        if (idx >= 0) {
                            String name = cursor.getString(idx);
                            if (name != null && !name.trim().isEmpty()) {
                                return name;
                            }
                        }
                    }
                } finally {
                    cursor.close();
                }
            }
        } catch (Exception e) {
            Log.d(TAG, "No se pudo resolver el nombre del sonido: " + e.getMessage());
        }
        String last = uri.getLastPathSegment();
        return last == null ? uri.toString() : last;
    }

    private static void emitResult(ComponentActivity act, boolean ok, String uri, String label,
                                   String error) {
        try {
            JSONObject o = new JSONObject();
            o.put("ok", ok);
            o.put("uri", uri == null ? "" : uri);
            o.put("label", label == null ? "" : label);
            if (error != null) {
                o.put("error", error);
            }
            SchoolTracker.emitToJs(act, "android-ringtone-result", o.toString());
        } catch (Exception e) {
            Log.e(TAG, "No se pudo emitir el resultado: " + e.getMessage());
        }
    }
}
