package com.wails.app;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.util.Log;

/**
 * Reprograma la alarma de asistencia tras un reinicio del dispositivo.
 *
 * Port de `AttendanceBootReceiver.kt` (proyecto Tauri original).
 */
public class AttendanceBootReceiver extends BroadcastReceiver {

    private static final String TAG = "AttendanceBootReceiver";

    @Override
    public void onReceive(Context context, Intent intent) {
        String action = intent != null ? intent.getAction() : null;
        if (!Intent.ACTION_BOOT_COMPLETED.equals(action)
                && !"android.intent.action.QUICKBOOT_POWERON".equals(action)) {
            return;
        }
        boolean enabled = AttendancePrefs.prefs(context)
                .getBoolean(AttendancePrefs.KEY_ENABLED, false);
        if (enabled) {
            AttendanceScheduler.schedule(context);
            Log.i(TAG, "Alarma reprogramada tras boot");
        }
        // El respaldo automatico local tambien es una alarma del sistema: sin
        // reprogramarla, el respaldo automatico dejaria de correr para siempre
        // en el primer reinicio del dispositivo.
        LocalBackupScheduler.onBoot(context);
    }
}
