package com.wails.app;

import android.content.Context;
import android.content.SharedPreferences;

/**
 * Preferencias del respaldo automatico local.
 *
 * Port de `LocalBackupPrefs.kt` (proyecto Tauri original).
 *
 * Vive en SharedPreferences (y no en la base) porque la alarma la dispara un
 * BroadcastReceiver con la app CERRADA: cuando suena no hay WebView ni
 * comandos de Go, asi que la decision de "hacer backup o no" tiene que estar
 * disponible de forma nativa.
 */
public final class LocalBackupPrefs {

    public static final String NAME = "local_backup";
    public static final String KEY_ACTIVO = "activo";
    public static final String KEY_INTERVALO_MIN = "intervalo_min";
    public static final String KEY_ULTIMO = "ultimo";

    /** Intervalo por defecto (en minutos) si el usuario no configuro nada. */
    public static final int DEFAULT_INTERVALO_MIN = 120;

    private LocalBackupPrefs() {
    }

    public static SharedPreferences prefs(Context context) {
        return context.getSharedPreferences(NAME, Context.MODE_PRIVATE);
    }

    public static boolean isActivo(Context context) {
        return prefs(context).getBoolean(KEY_ACTIVO, false);
    }

    public static void setActivo(Context context, boolean activo) {
        prefs(context).edit().putBoolean(KEY_ACTIVO, activo).apply();
    }

    public static int intervaloMin(Context context) {
        int v = prefs(context).getInt(KEY_INTERVALO_MIN, DEFAULT_INTERVALO_MIN);
        return v > 0 ? v : DEFAULT_INTERVALO_MIN;
    }

    public static void setIntervaloMin(Context context, int minutos) {
        prefs(context).edit().putInt(KEY_INTERVALO_MIN, Math.max(0, minutos)).apply();
    }

    /** Marca de tiempo (ms) de la ultima corrida. */
    public static long ultimo(Context context) {
        return prefs(context).getLong(KEY_ULTIMO, 0L);
    }

    public static void marcarAhora(Context context) {
        prefs(context).edit().putLong(KEY_ULTIMO, System.currentTimeMillis()).apply();
    }
}
