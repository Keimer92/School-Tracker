package com.wails.app;

import android.app.AlarmManager;
import android.app.PendingIntent;
import android.content.Context;
import android.content.Intent;
import android.os.Build;
import android.util.Log;

/**
 * Alarma REPETITIVA del respaldo automatico local.
 *
 * Port de `LocalBackupScheduler.kt` (proyecto Tauri original).
 *
 * A diferencia de un `setTimeout` de JavaScript, esta alarma la dispara el
 * sistema aunque la app este CERRADA: por eso el backup se arma con
 * `setRepeating` en vez de depender del WebView.
 *
 * Usa `setInexactRepeating` a proposito: un backup no necesita al segundo, y
 * asi no cae en las restricciones de alarmas exactas de Android 12+ (que ya se
 * piden para las notificaciones de asistencia y no hace falta exigirlas aqui).
 */
public final class LocalBackupScheduler {

    private static final String TAG = "LocalBackupScheduler";
    private static final int REQUEST_CODE = 3001;

    private LocalBackupScheduler() {
    }

    /** Programa (o cancela) la alarma segun la configuracion guardada. */
    public static void schedule(Context context) {
        int minutos = LocalBackupPrefs.intervaloMin(context);
        boolean activo = LocalBackupPrefs.isActivo(context);
        if (!activo || minutos <= 0) {
            cancel(context);
            return;
        }

        AlarmManager alarmManager =
                (AlarmManager) context.getSystemService(Context.ALARM_SERVICE);
        if (alarmManager == null) {
            Log.w(TAG, "no hay AlarmManager: no se pudo agendar el backup");
            return;
        }
        Intent intent = new Intent(context, LocalBackupAlarmReceiver.class);
        PendingIntent pendingIntent = PendingIntent.getBroadcast(
                context, REQUEST_CODE, intent,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
        long intervaloMs = (long) minutos * 60_000L;
        alarmManager.setInexactRepeating(
                AlarmManager.RTC_WAKEUP,
                System.currentTimeMillis() + intervaloMs,
                intervaloMs,
                pendingIntent);
        Log.i(TAG, "Alarma de backup cada " + minutos + " min");
    }

    public static void cancel(Context context) {
        AlarmManager alarmManager =
                (AlarmManager) context.getSystemService(Context.ALARM_SERVICE);
        if (alarmManager == null) {
            return;
        }
        Intent intent = new Intent(context, LocalBackupAlarmReceiver.class);
        PendingIntent pendingIntent = PendingIntent.getBroadcast(
                context, REQUEST_CODE, intent,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
        alarmManager.cancel(pendingIntent);
        Log.i(TAG, "Alarma de backup cancelada");
    }

    /**
     * Configura el respaldo automatico: guarda la preferencia y (re)programa la
     * alarma. La llama Go desde `set_local_backup_config`.
     */
    public static void configure(Context context, boolean activo, int intervaloMin) {
        LocalBackupPrefs.setActivo(context, activo);
        LocalBackupPrefs.setIntervaloMin(context, intervaloMin);
        if (activo) {
            schedule(context);
        } else {
            cancel(context);
        }
    }

    /** Re programa la alarma al arrancar el dispositivo (BOOT_COMPLETED). */
    public static void onBoot(Context context) {
        if (!LocalBackupPrefs.isActivo(context)) {
            return;
        }
        schedule(context);
        Log.i(TAG, "Alarma de backup re-programada tras el arranque");
    }

    /** `Build.VERSION.SDK_INT` del dispositivo (util para logs). */
    public static int sdk() {
        return Build.VERSION.SDK_INT;
    }
}
