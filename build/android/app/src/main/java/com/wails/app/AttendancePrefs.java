package com.wails.app;

import android.content.Context;
import android.content.SharedPreferences;

import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.Locale;

/**
 * Preferencias de la alarma de asistencia.
 *
 * Port de `AttendancePrefs.kt` (proyecto Tauri original).
 *
 * Vive en SharedPreferences (y no en la base) porque la alarma la dispara un
 * BroadcastReceiver con la app CERRADA: cuando suena, todavia no hay WebView ni
 * comandos de Go, asi que la decision de "avisar o no" tiene que estar
 * disponible de forma nativa.
 */
public final class AttendancePrefs {

    public static final String NAME = "attendance_reminders";
    public static final String KEY_ENABLED = "enabled";
    public static final String KEY_CONFIG = "config";
    public static final String KEY_COLEGIOS = "colegios";
    public static final String KEY_DB_PATH = "db_path";
    public static final String KEY_SILENCED_DATE = "silenced_date";
    public static final String KEY_RINGTONE_URI = "ringtone_uri";
    public static final String KEY_RINGTONE_LABEL = "ringtone_label";
    /**
     * Firma del sonido con el que se creo el canal por ultima vez.
     *
     * `NotificationChannel.setSound()` se IGNORA si el canal ya existe: Android
     * congela el sonido en el momento de crearlo. Para cambiarlo hay que
     * BORRAR el canal y volver a crearlo. Guardamos la firma para saber si el
     * canal actual corresponde al sonido elegido y solo entonces lo destruimos
     * (borrarlo y recrearlo sin cambios reinicia las preferencias que el usuario
     * haya hecho en los ajustes del sistema: importance, vibracion, silenciado).
     */
    public static final String KEY_CHANNEL_SOUND = "channel_sound";

    private AttendancePrefs() {
    }

    public static SharedPreferences prefs(Context context) {
        return context.getSharedPreferences(NAME, Context.MODE_PRIVATE);
    }

    /** Fecha de hoy en formato "yyyy-MM-dd" (hora local). */
    public static String today() {
        return new SimpleDateFormat("yyyy-MM-dd", Locale.US).format(new Date());
    }

    /**
     * El recordatorio esta silenciado para la fecha indicada.
     * Si la fecha viene vacia se usa la de hoy (mismo criterio que el original).
     */
    public static boolean isSilencedOn(Context context, String fecha) {
        String saved = prefs(context).getString(KEY_SILENCED_DATE, "");
        if (saved == null) {
            saved = "";
        }
        String target = (fecha == null || fecha.trim().isEmpty()) ? today() : fecha.trim();
        return target.equals(saved);
    }

    /** Silencia (o des-silencia) el recordatorio de la fecha indicada. */
    public static void setSilencedOn(Context context, boolean silenced, String fecha) {
        String target = (fecha == null || fecha.trim().isEmpty()) ? today() : fecha.trim();
        prefs(context).edit()
                .putString(KEY_SILENCED_DATE, silenced ? target : "")
                .apply();
    }

    public static String getRingtoneUri(Context context) {
        String v = prefs(context).getString(KEY_RINGTONE_URI, "");
        return v == null ? "" : v;
    }

    public static String getRingtoneLabel(Context context) {
        String v = prefs(context).getString(KEY_RINGTONE_LABEL, "");
        return v == null ? "" : v;
    }

    public static void setRingtone(Context context, String uri, String label) {
        prefs(context).edit()
                .putString(KEY_RINGTONE_URI, uri == null ? "" : uri)
                .putString(KEY_RINGTONE_LABEL, label == null ? "" : label)
                .apply();
    }

    public static String getChannelSound(Context context) {
        String v = prefs(context).getString(KEY_CHANNEL_SOUND, "");
        return v == null ? "" : v;
    }

    public static void setChannelSound(Context context, String signature) {
        prefs(context).edit().putString(KEY_CHANNEL_SOUND, signature == null ? "" : signature).apply();
    }
}
