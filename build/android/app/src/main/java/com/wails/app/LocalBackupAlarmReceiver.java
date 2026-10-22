package com.wails.app;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.database.sqlite.SQLiteDatabase;
import android.os.Build;
import android.os.Environment;
import android.util.Log;

import java.io.File;
import java.text.SimpleDateFormat;
import java.util.Arrays;
import java.util.Comparator;
import java.util.Date;
import java.util.Locale;

/**
 * Recibe la alarma del respaldo automatico local y escribe la copia ROTADA.
 *
 * Port de `LocalBackupAlarmReceiver.kt` (proyecto Tauri original).
 *
 * Corre en el proceso de la app aunque el WebView este destruido (app
 * cerrada), por eso hace el trabajo en Java y no llamando a un comando de Go.
 */
public final class LocalBackupAlarmReceiver extends BroadcastReceiver {

    private static final String TAG = "LocalBackup";

    /** Carpeta publica donde quedan los respaldos. */
    private static final String CARPETA = "School Tracker/Backups";

    /**
     * Cuantos respaldos se conservan. Es el mismo limite que el resto de los
     * caminos de backup (`MAX_BACKUPS_LOCALES` en Go y el boton de Ajustes).
     * Este camino corre sin WebView y no puede leer la constante de Go: queda
     * escrito en los tres lugares.
     */
    private static final int KEEP = 5;

    @Override
    public void onReceive(Context context, Intent intent) {
        // Re-programar primero: si el proceso muere durante la copia, la
        // alarma siguiente ya quedo agendada.
        LocalBackupScheduler.schedule(context);
        try {
            hacerBackup(context);
        } catch (Exception e) {
            Log.e(TAG, "Error en backup automatico: " + e.getMessage());
        }
    }

    private void hacerBackup(Context context) {
        if (!LocalBackupPrefs.isActivo(context)) {
            Log.i(TAG, "Backup automatico desactivado, se omite");
            return;
        }
        File db = locateDb(context);
        if (db == null) {
            Log.w(TAG, "No se encontro la base de datos, se omite");
            return;
        }

        // Checkpoint WAL ANTES de copiar: la base esta en modo WAL, asi que los
        // datos confirmados siguen en `school.db-wal` hasta que se vuelcan al
        // `.db`. Sin esto la copia saldria sin los ultimos cambios.
        // (El original Rust no lo hacia; el `.db` podia quedar desactualizado.)
        checkpoint(db);

        String nombre = "Backup_" +
                new SimpleDateFormat("yyyy-MM-dd_HH-mm-ss", Locale.US).format(new Date()) +
                ".db";
        String mime = "application/vnd.sqlite3";

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            String ruta = DescargasSaver.rotar(
                    context.getContentResolver(), db.getAbsolutePath(), mime, CARPETA, nombre, KEEP);
            if (ruta == null || ruta.isEmpty()) {
                Log.e(TAG, "rotar() devolvio vacio");
            } else {
                Log.i(TAG, "Backup automatico guardado: " + ruta);
            }
        } else {
            // Android anterior a 10: sin MediaStore, se escribe a mano en la
            // carpeta publica de Descargas.
            File dir = new File(
                    Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS),
                    CARPETA);
            if (!dir.exists() && !dir.mkdirs()) {
                Log.e(TAG, "No se pudo crear " + dir.getAbsolutePath());
                return;
            }
            File[] archivos = dir.listFiles();
            if (archivos != null) {
                Arrays.sort(archivos, new Comparator<File>() {
                    @Override
                    public int compare(File a, File b) {
                        return Long.compare(b.lastModified(), a.lastModified());
                    }
                });
                int quedan = 0;
                for (File f : archivos) {
                    if (!f.isFile() || !f.getName().endsWith(".db")) {
                        continue;
                    }
                    quedan++;
                    if (quedan > KEEP - 1) {
                        if (!f.delete()) {
                            Log.w(TAG, "No se pudo borrar " + f.getName());
                        }
                    }
                }
            }
            File destino = new File(dir, nombre);
            copiar(db, destino);
            Log.i(TAG, "Backup automatico (legacy): " + destino.getAbsolutePath());
        }
        LocalBackupPrefs.marcarAhora(context);
    }

    /**
     * Busca el archivo de la BD activa.
     *
     * En esta migracion hay UNA sola base por instalacion (`school.db` en el
     * sandbox de la app), asi que no hace falta leer el marcador de cuenta
     * como en el original.
     */
    private File locateDb(Context context) {
        File db = new File(context.getFilesDir(), "school.db");
        return db.exists() ? db : null;
    }

    /** Vuelca el WAL al `.db` para que la copia este completa. */
    private void checkpoint(File db) {
        SQLiteDatabase conn = null;
        try {
            conn = SQLiteDatabase.openDatabase(
                    db.getAbsolutePath(), null, SQLiteDatabase.OPEN_READWRITE);
            conn.execSQL("PRAGMA wal_checkpoint(TRUNCATE)");
        } catch (Exception e) {
            // No es fatal: si el checkpoint falla (la base esta en uso), se
            // copia igual, aunque puede faltar lo ultimo.
            Log.w(TAG, "sin checkpoint WAL: " + e.getMessage());
        } finally {
            if (conn != null) {
                try {
                    conn.close();
                } catch (Exception ignored) {
                }
            }
        }
    }

    private void copiar(File origen, File destino) {
        try {
            java.io.FileInputStream in = new java.io.FileInputStream(origen);
            try {
                java.io.FileOutputStream out = new java.io.FileOutputStream(destino);
                try {
                    byte[] buffer = new byte[64 * 1024];
                    int n;
                    while ((n = in.read(buffer)) > 0) {
                        out.write(buffer, 0, n);
                    }
                    out.flush();
                } finally {
                    out.close();
                }
            } finally {
                in.close();
            }
        } catch (Exception e) {
            Log.e(TAG, "Error copiando el respaldo: " + e.getMessage());
        }
    }
}
