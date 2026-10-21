package com.wails.app;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.content.Context;
import android.content.pm.PackageManager;
import android.media.AudioAttributes;
import android.media.RingtoneManager;
import android.net.Uri;
import android.os.Build;
import android.util.Log;

/**
 * Canal de notificaciones del recordatorio de asistencia + emision de la
 * notificacion.
 *
 * Port de las partes de `MainActivity.kt` (canal, sonido, `notifyAttendanceReminder`)
 * del proyecto Tauri original.
 *
 * En Android 8+ el sonido de una notificacion se fija en el NotificationChannel
 * y Android CONGELA ese valor: `setSound()` sobre un canal existente se ignora.
 * La unica forma de cambiarlo es borrar el canal y recrearlo, y eso reinicia
 * lo que el usuario haya configurado a mano en los ajustes del sistema. Por eso
 * `ensureChannel` solo borra cuando la firma del sonido cambia de verdad.
 */
public final class AttendanceNotifier {

    private static final String TAG = "AttendanceNotifier";

    /** Id del canal de la alarma de asistencia. */
    public static final String CHANNEL_ID = "attendance_reminders";
    /** Id de la notificacion del recordatorio (el "descartar" la cancela). */
    public static final int NOTIFICATION_ID = 2001;

    private AttendanceNotifier() {
    }

    /**
     * Crea (o recrea) el canal de la alarma con el sonido elegido.
     *
     * @param force recrear aunque la firma no haya cambiado (lo usa la app al
     *              arrancar despues de que el usuario haya podido cambiar el
     *              canal desde los ajustes del sistema).
     */
    public static synchronized void ensureChannel(Context context, boolean force) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) {
            return;
        }
        NotificationManager notificationManager =
                (NotificationManager) context.getSystemService(Context.NOTIFICATION_SERVICE);
        if (notificationManager == null) {
            return;
        }
        String uriStr = AttendancePrefs.getRingtoneUri(context);
        Uri soundUri;
        if (uriStr == null || uriStr.trim().isEmpty()) {
            soundUri = RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION);
        } else {
            soundUri = Uri.parse(uriStr);
        }
        String firma = soundUri.toString();

        NotificationChannel existing = notificationManager.getNotificationChannel(CHANNEL_ID);
        if (!force && existing != null && firma.equals(AttendancePrefs.getChannelSound(context))) {
            return;
        }
        try {
            if (existing != null) {
                notificationManager.deleteNotificationChannel(CHANNEL_ID);
                Log.i(TAG, "Canal recreado por cambio de sonido -> " + firma);
            }
            NotificationChannel channel = new NotificationChannel(
                    CHANNEL_ID, "Recordatorio de asistencia", NotificationManager.IMPORTANCE_HIGH);
            channel.setDescription("Grados/secciones sin asistencia del dia");
            channel.enableVibration(true);
            channel.setSound(soundUri, new AudioAttributes.Builder()
                    .setUsage(AudioAttributes.USAGE_NOTIFICATION)
                    .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
                    .build());
            notificationManager.createNotificationChannel(channel);
            AttendancePrefs.setChannelSound(context, firma);
        } catch (Exception e) {
            Log.e(TAG, "No se pudo crear el canal: " + e.getMessage());
        }
    }

    public static void ensureChannel(Context context) {
        ensureChannel(context, false);
    }

    /** Muestra la notificacion del recordatorio. */
    public static void notifyReminder(Context context, String title, String body) {
        try {
            ensureChannel(context, false);

            NotificationManager notificationManager =
                    (NotificationManager) context.getSystemService(Context.NOTIFICATION_SERVICE);
            if (notificationManager == null) {
                return;
            }

            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU
                    && context.checkSelfPermission("android.permission.POST_NOTIFICATIONS")
                    != PackageManager.PERMISSION_GRANTED) {
                Log.w(TAG, "Sin permiso POST_NOTIFICATIONS, no se muestra la notificacion");
                return;
            }

            Notification.Builder builder;
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                builder = new Notification.Builder(context, CHANNEL_ID);
            } else {
                builder = new Notification.Builder(context);
            }
            Notification notification = builder
                    .setSmallIcon(com.wails.app.R.mipmap.ic_launcher)
                    .setContentTitle(title)
                    .setContentText(body)
                    .setAutoCancel(true)
                    .setPriority(Notification.PRIORITY_HIGH)
                    .build();
            notificationManager.notify(NOTIFICATION_ID, notification);
            Log.i(TAG, "Notification sent: " + title);
        } catch (Exception e) {
            Log.e(TAG, "Error sending notification: " + e.getMessage());
        }
    }

    /** Cancela la notificacion del recordatorio. */
    public static void cancelReminder(Context context) {
        try {
            NotificationManager notificationManager =
                    (NotificationManager) context.getSystemService(Context.NOTIFICATION_SERVICE);
            if (notificationManager != null) {
                notificationManager.cancel(NOTIFICATION_ID);
            }
        } catch (Exception e) {
            Log.e(TAG, "Error cancelando la notificacion: " + e.getMessage());
        }
    }
}
