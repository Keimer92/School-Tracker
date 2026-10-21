package com.wails.app;

import android.content.ContentResolver;
import android.content.ContentValues;
import android.os.Build;
import android.os.Environment;
import android.provider.MediaStore;
import android.util.Log;

import androidx.annotation.RequiresApi;

import java.io.File;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.ArrayList;
import java.util.List;

/**
 * Escritura en Descargas mediante MediaStore (Android 10+).
 *
 * Port de `DescargasSaver.kt` (proyecto Tauri original).
 *
 * Va en su PROPIA clase a proposito: `MediaStore.Downloads` solo existe desde la
 * API 29, y el verificador de ART rechaza un metodo que reference clases
 * inexistentes en el dispositivo. Aislandolo aqui, el resto de la app sigue
 * funcionando en Android 7-9, donde se usa la copia directa.
 *
 * No requiere ningun permiso: el archivo lo crea la propia app.
 */
@RequiresApi(Build.VERSION_CODES.Q)
public final class DescargasSaver {

    private static final String TAG = "DescargasSaver";

    private DescargasSaver() {
    }

    /**
     * Copia [sourcePath] a Download/[carpeta]/[nombre] respetando el tipo MIME.
     * Si el nombre ya existe le agrega " (1)", " (2)", etc. para no sobrescribir nada.
     * Devuelve la ruta publica del archivo, o "" si fallo.
     */
    public static String guardar(ContentResolver resolver, String sourcePath, String mime,
                                 String carpeta, String nombre) {
        try {
            File origen = new File(sourcePath);
            if (!origen.exists() || !origen.isFile()) {
                Log.e(TAG, "Origen no existe: " + sourcePath);
                return "";
            }

            String relativePath = "Download/" + carpeta + "/";
            String finalName = nombre;
            int n = 1;
            while (existe(resolver, finalName, relativePath)) {
                if (nombre.contains(".")) {
                    int dot = nombre.lastIndexOf('.');
                    String base = nombre.substring(0, dot);
                    String ext = nombre.substring(dot + 1);
                    finalName = base + " (" + n + ")." + ext;
                } else {
                    finalName = nombre + " (" + n + ")";
                }
                n++;
            }

            ContentValues values = new ContentValues();
            values.put(MediaStore.MediaColumns.DISPLAY_NAME, finalName);
            values.put(MediaStore.MediaColumns.MIME_TYPE, mime);
            // Crea sola las carpetas intermedias (Download/School Tracker/2026 - ...).
            values.put(MediaStore.MediaColumns.RELATIVE_PATH, relativePath);
            values.put(MediaStore.MediaColumns.IS_PENDING, 1);

            android.net.Uri uri = resolver.insert(
                    MediaStore.Downloads.EXTERNAL_CONTENT_URI, values);
            if (uri == null) {
                Log.e(TAG, "MediaStore devolvio null al insertar");
                return "";
            }
            try {
                OutputStream salida = resolver.openOutputStream(uri);
                if (salida == null) {
                    resolver.delete(uri, null, null);
                    Log.e(TAG, "No se pudo abrir el flujo de salida");
                    return "";
                }
                InputStream in = new java.io.FileInputStream(origen);
                try {
                    byte[] buf = new byte[64 * 1024];
                    int r;
                    while ((r = in.read(buf)) > 0) {
                        salida.write(buf, 0, r);
                    }
                } finally {
                    try {
                        in.close();
                    } catch (Exception ignored) {
                    }
                    salida.close();
                }
                values.clear();
                values.put(MediaStore.MediaColumns.IS_PENDING, 0);
                resolver.update(uri, values, null, null);
            } catch (Exception e) {
                // Si algo falla, no dejamos el archivo a medias visible en Descargas.
                resolver.delete(uri, null, null);
                throw e;
            }

            String rutaPublica = downloadRoot() + "/" + carpeta + "/" + finalName;
            Log.i(TAG, "Guardado en Descargas: " + rutaPublica);
            return rutaPublica;
        } catch (Exception e) {
            Log.e(TAG, "Error al guardar en Descargas: " + e.getMessage());
            return "";
        }
    }

    private static boolean existe(ContentResolver resolver, String nombre, String relativePath) {
        try {
            android.database.Cursor cursor = resolver.query(
                    MediaStore.Downloads.EXTERNAL_CONTENT_URI,
                    new String[]{MediaStore.MediaColumns._ID},
                    MediaStore.MediaColumns.DISPLAY_NAME + " = ? AND "
                            + MediaStore.MediaColumns.RELATIVE_PATH + " = ?",
                    new String[]{nombre, relativePath},
                    null);
            if (cursor == null) {
                return false;
            }
            try {
                return cursor.getCount() > 0;
            } finally {
                cursor.close();
            }
        } catch (Exception e) {
            return false;
        }
    }

    public static String downloadRoot() {
        return Environment.getExternalStoragePublicDirectory(
                Environment.DIRECTORY_DOWNLOADS).getAbsolutePath();
    }

    /**
     * Guarda un backup ROTANDO la carpeta: deja solo [keep] archivos y borra los
     * mas antiguos. Se purga ANTES de insertar, asi que despues de la llamada la
     * carpeta tiene como maximo [keep] archivos.
     */
    public static String rotar(ContentResolver resolver, String sourcePath, String mime,
                                String carpeta, String nombre, int keep) {
        try {
            File origen = new File(sourcePath);
            if (!origen.exists() || !origen.isFile()) {
                Log.e(TAG, "Origen no existe: " + sourcePath);
                return "";
            }
            // 1) Dejar solo (keep - 1) archivos: roompara el que entra ahora.
            int borrados = purgar(resolver, carpeta, Math.max(keep - 1, 0));
            if (borrados > 0) {
                Log.i(TAG, "Rotacion: se borraron " + borrados + " backup(s) viejo(s)");
            }
            // 2) Insertar el nuevo.
            return guardar(resolver, sourcePath, mime, carpeta, nombre);
        } catch (Exception e) {
            Log.e(TAG, "Error en rotar(): " + e.getMessage());
            return "";
        }
    }

    /**
     * Borra los archivos de `Download/$carpeta/` dejando los [keep] mas recientes
     * (ordenados por fecha de adicion). Devuelve cuantos borro.
     */
    private static int purgar(ContentResolver resolver, String carpeta, int keep) {
        int borrados = 0;
        try {
            String relativePath = "Download/" + carpeta + "/";
            List<long[]> ids = new ArrayList<>();
            List<String> names = new ArrayList<>();
            android.database.Cursor cursor = resolver.query(
                    MediaStore.Downloads.EXTERNAL_CONTENT_URI,
                    new String[]{
                            MediaStore.MediaColumns._ID,
                            MediaStore.MediaColumns.DISPLAY_NAME,
                            MediaStore.MediaColumns.DATE_ADDED},
                    MediaStore.MediaColumns.RELATIVE_PATH + " = ?",
                    new String[]{relativePath},
                    null);
            if (cursor == null) {
                return 0;
            }
            try {
                int dateCol = cursor.getColumnIndexOrThrow(MediaStore.MediaColumns.DATE_ADDED);
                int nameCol = cursor.getColumnIndexOrThrow(MediaStore.MediaColumns.DISPLAY_NAME);
                while (cursor.moveToNext()) {
                    ids.add(new long[]{cursor.getLong(dateCol)});
                    names.add(cursor.getString(nameCol) == null ? "" : cursor.getString(nameCol));
                }
            } finally {
                cursor.close();
            }
            if (ids.size() <= keep) {
                return 0;
            }
            // Mas reciente primero.
            List<Integer> indices = new ArrayList<>();
            for (int i = 0; i < ids.size(); i++) {
                indices.add(i);
            }
            final List<long[]> idsFinal = ids;
            java.util.Collections.sort(indices, new java.util.Comparator<Integer>() {
                @Override
                public int compare(Integer a, Integer b) {
                    return Long.compare(idsFinal.get(b)[0], idsFinal.get(a)[0]);
                }
            });
            for (int i = keep; i < indices.size(); i++) {
                String name = names.get(indices.get(i));
                resolver.delete(
                        MediaStore.Downloads.EXTERNAL_CONTENT_URI,
                        MediaStore.MediaColumns.RELATIVE_PATH + " = ? AND "
                                + MediaStore.MediaColumns.DISPLAY_NAME + " = ?",
                        new String[]{relativePath, name});
                borrados++;
            }
        } catch (Exception e) {
            Log.e(TAG, "Error purgando backups: " + e.getMessage());
        }
        return borrados;
    }
}
