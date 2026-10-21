package com.wails.app;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.util.Log;

/**
 * "Descartar" el recordatorio: silencia la asistencia por hoy.
 *
 * Port de `AttendanceDismissReceiver.kt` (proyecto Tauri original).
 */
public class AttendanceDismissReceiver extends BroadcastReceiver {

    private static final String TAG = "AttendanceDismissReceiver";

    @Override
    public void onReceive(Context context, Intent intent) {
        AttendancePrefs.setSilencedOn(context, true, AttendancePrefs.today());
        AttendanceNotifier.cancelReminder(context);
        AttendanceScheduler.rescheduleForTomorrow(context);
        Log.i(TAG, "Asistencia silenciada para hoy");
    }
}
