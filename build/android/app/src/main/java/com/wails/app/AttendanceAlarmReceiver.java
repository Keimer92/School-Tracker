package com.wails.app;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.util.Log;

import org.json.JSONArray;
import org.json.JSONObject;

/**
 * Receiver que dispara el recordatorio de asistencia.
 *
 * Port de `AttendanceAlarmReceiver.kt` (proyecto Tauri original).
 *
 * Corre con la app CERRADA: por eso toda la configuracion vive en
 * SharedPreferences y la consulta de pendientes se hace en Java
 * (`AttendancePending`), sin necesitar el WebView ni el runtime de Go.
 */
public class AttendanceAlarmReceiver extends BroadcastReceiver {

    private static final String TAG = "AttendanceAlarmReceiver";

    @Override
    public void onReceive(Context context, Intent intent) {
        Log.i(TAG, "Alarma de asistencia recibida");

        if (AttendancePrefs.isSilencedOn(context, AttendancePrefs.today())) {
            Log.i(TAG, "Silenciado hoy, ignorando");
            AttendanceScheduler.rescheduleForTomorrow(context);
            return;
        }

        SharedPreferences prefs = AttendancePrefs.prefs(context);
        boolean enabled = prefs.getBoolean(AttendancePrefs.KEY_ENABLED, false);
        if (!enabled) {
            Log.i(TAG, "Desactivado en prefs");
            return;
        }

        String config = prefs.getString(AttendancePrefs.KEY_CONFIG, null);
        String dbPath = prefs.getString(AttendancePrefs.KEY_DB_PATH, null);
        if (config == null || dbPath == null) {
            Log.w(TAG, "Config o dbPath null");
            return;
        }

        try {
            JSONArray pendientes = queryPendientes(config, dbPath);
            if (pendientes.length() > 0) {
                StringBuilder body = new StringBuilder();
                for (int i = 0; i < pendientes.length(); i++) {
                    JSONObject item = pendientes.optJSONObject(i);
                    if (item == null) {
                        continue;
                    }
                    if (body.length() > 0) {
                        body.append("\n");
                    }
                    body.append(item.optString("grado", "")).append(" - ")
                            .append(item.optString("seccion", ""));
                }
                notifyAttendance(context, "Asistencia pendiente", body.toString());
            } else {
                Log.i(TAG, "Sin pendientes");
            }
        } catch (Exception e) {
            Log.e(TAG, "Error: " + e.getMessage());
        }

        AttendanceScheduler.rescheduleForTomorrow(context);
    }

    /** Consulta los pendientes usando los colegios guardados en la config. */
    private JSONArray queryPendientes(String config, String dbPath) throws Exception {
        JSONArray colegios = new JSONArray();
        JSONArray arr = new JSONArray(config);
        for (int i = 0; i < arr.length(); i++) {
            JSONObject obj = arr.optJSONObject(i);
            if (obj != null && obj.has("id")) {
                colegios.put(obj.optLong("id"));
            }
        }
        String json = AttendancePending.query(
                dbPath, AttendancePrefs.today(), colegios, new JSONArray(), new JSONArray());
        return new JSONArray(json);
    }

    private void notifyAttendance(Context context, String title, String body) {
        try {
            Intent mainIntent = new Intent(context, MainActivity.class);
            mainIntent.setFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_CLEAR_TOP);
            context.startActivity(mainIntent);
        } catch (Exception e) {
            Log.w(TAG, "No se pudo traer la app al frente: " + e.getMessage());
        }
        try {
            AttendanceNotifier.notifyReminder(context, title, body);
        } catch (Exception e) {
            Log.e(TAG, "Error notificacion: " + e.getMessage());
        }
    }
}
