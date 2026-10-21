package com.wails.app;

import android.app.AlarmManager;
import android.app.PendingIntent;
import android.content.Context;
import android.content.Intent;
import android.os.Build;
import android.util.Log;

import java.util.Calendar;

/**
 * Programacion de la alarma diaria de asistencia.
 *
 * Port de `AttendanceScheduler.kt` (proyecto Tauri original).
 *
 * La alarma la dispara el sistema aunque la app este CERRADA: por eso se usa
 * `setExactAndAllowWhileIdle` con `SCHEDULE_EXACT_ALARM` (permiso declarado en
 * el manifest) en lugar de depender del WebView.
 */
public final class AttendanceScheduler {

    private static final String TAG = "AttendanceScheduler";
    private static final int REQUEST_CODE = 2002;

    private AttendanceScheduler() {
    }

    private static PendingIntent pendingIntent(Context context) {
        Intent intent = new Intent(context, AttendanceAlarmReceiver.class);
        return PendingIntent.getBroadcast(
                context, REQUEST_CODE, intent,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
    }

    public static void schedule(Context context) {
        try {
            AlarmManager alarmManager =
                    (AlarmManager) context.getSystemService(Context.ALARM_SERVICE);
            PendingIntent pendingIntent = pendingIntent(context);

            Calendar calendar = Calendar.getInstance();
            calendar.set(Calendar.HOUR_OF_DAY, 8);
            calendar.set(Calendar.MINUTE, 0);
            calendar.set(Calendar.SECOND, 0);
            calendar.set(Calendar.MILLISECOND, 0);
            Calendar now = Calendar.getInstance();
            if (calendar.before(now)) {
                calendar.add(Calendar.DAY_OF_MONTH, 1);
            }

            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                if (alarmManager.canScheduleExactAlarms()) {
                    alarmManager.setExactAndAllowWhileIdle(
                            AlarmManager.RTC_WAKEUP, calendar.getTimeInMillis(), pendingIntent);
                } else {
                    alarmManager.setAndAllowWhileIdle(
                            AlarmManager.RTC_WAKEUP, calendar.getTimeInMillis(), pendingIntent);
                }
            } else {
                alarmManager.setExactAndAllowWhileIdle(
                        AlarmManager.RTC_WAKEUP, calendar.getTimeInMillis(), pendingIntent);
            }
            Log.i(TAG, "Alarma programada para " + calendar.getTime());
        } catch (Exception e) {
            Log.e(TAG, "No se pudo programar la alarma: " + e.getMessage());
        }
    }

    public static void cancel(Context context) {
        try {
            AlarmManager alarmManager =
                    (AlarmManager) context.getSystemService(Context.ALARM_SERVICE);
            alarmManager.cancel(pendingIntent(context));
            Log.i(TAG, "Alarma cancelada");
        } catch (Exception e) {
            Log.e(TAG, "No se pudo cancelar la alarma: " + e.getMessage());
        }
    }

    /** Vuelve a programar la alarma para el dia siguiente. */
    public static void rescheduleForTomorrow(Context context) {
        cancel(context);
        schedule(context);
    }
}
