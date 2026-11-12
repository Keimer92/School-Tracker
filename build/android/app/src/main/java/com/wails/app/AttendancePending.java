package com.wails.app;

import android.database.Cursor;
import android.database.sqlite.SQLiteDatabase;
import android.util.Log;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.File;
import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Calendar;
import java.util.List;
import java.util.Locale;

/**
 * Consulta de grados/secciones SIN asistencia para una fecha.
 *
 * En el proyecto Tauri original esto era JNI de Rust
 * (`AttendanceNative.nativeQueryAttendancePending` -> `db::grados_secciones_sin_asistencia`)
 * porque el receiver de la alarma corre con la app CERRADA. En Wails no hay JNI
 * de Rust, asi que la consulta se reimplementa aqui en Java con
 * `android.database.sqlite.SQLiteDatabase` contra el archivo `school.db`.
 *
 * La consulta es una TRADUCCION LITERAL de la de Rust (`src-tauri/src/db.rs`,
 * funcion `grados_secciones_sin_asistencia`), con la misma semantica:
 *
 *  - dias laborables del colegio (`colegio_dias_asistencia`, columnas
 *    lunes..domingo); si no hay fila, `COALESCE(col, 1) = 1` (laborable).
 *  - filtros de colegio / grado / seccion (listas vacias = todos).
 *  - el `ano_lectivo_id` activo.
 *  - el PERIODO DEL ANO LECTIVO (`app_settings`, clave
 *    `ano_lectivo_periodo:<nombre del ano>`): fuera de ese rango la fecha no es
 *    lectiva y la alarma no avisa nada. Misma regla que el Go
 *    (`AnioLectivoEnPeriodo`): sin fila o con las dos fechas vacias = sin
 *    restriccion (fail-open).
 *  - exclusion de `dia_sin_clases`, a nivel colegio (grado_id y seccion_id NULL)
 *    Y a nivel grado+seccion, mediante `NOT EXISTS`.
 *  - `HAVING SUM(existe asistencia) < COUNT(*)` por (grado, seccion).
 *
 * El `NOT EXISTS` de dias sin clases NO se puede omitir: sin el, marcar una
 * seccion como "sin clases" seguia avisando "no se tomo asistencia".
 */
public final class AttendancePending {

    private static final String TAG = "AttendancePending";

    private AttendancePending() {
    }

    /**
     * Devuelve un JSON array con los pendientes:
     * `[{"grado":"1er grado","seccion":"A"}, ...]`
     */
    public static String query(String dbPath, String fecha,
                               JSONArray colegios, JSONArray grados, JSONArray secciones)
            throws Exception {
        JSONArray out = new JSONArray();
        if (dbPath == null || dbPath.trim().isEmpty()) {
            throw new IllegalArgumentException("dbPath vacio");
        }
        File dbFile = new File(dbPath);
        if (!dbFile.exists()) {
            throw new IllegalStateException("no existe la base de datos: " + dbPath);
        }
        String column = weekdayColumn(fecha);
        if (column == null) {
            // Fecha invalida: no hay dia de la semana del que hablar.
            return out.toString();
        }
        JSONArray colArr = colegios != null ? colegios : new JSONArray();
        JSONArray gradoArr = grados != null ? grados : new JSONArray();
        JSONArray seccionArr = secciones != null ? secciones : new JSONArray();

        SQLiteDatabase db = null;
        try {
            try {
                db = SQLiteDatabase.openDatabase(
                        dbPath, null, SQLiteDatabase.OPEN_READONLY);
            } catch (Exception e) {
                // Si la base esta en WAL y no se puede crear el -shm en modo
                // lectura, se reintenta con lectura-escritura (la base es de la
                // propia app).
                Log.w(TAG, "Reabriendo en modo lectura-escritura: " + e.getMessage());
                db = SQLiteDatabase.openDatabase(
                        dbPath, null, SQLiteDatabase.OPEN_READWRITE);
            }
            List<Long> laborables = laborablesColegios(db, column, colArr);
            if (laborables.isEmpty()) {
                return out.toString();
            }
            // Fuera del periodo lectivo (enero, diciembre, vacaciones) no se
            // pide asistencia de nadie. Es el mismo filtro que aplica el Go en
            // `GradosSeccionesSinAsistencia`.
            if (!enPeriodoLectivo(db, fecha)) {
                return out.toString();
            }

            StringBuilder where = new StringBuilder();
            List<String> args = new ArrayList<>();

            where.append("e.colegio_id IN (").append(placeholders(laborables.size())).append(")");
            for (Long v : laborables) {
                args.add(String.valueOf(v));
            }

            if (gradoArr.length() > 0) {
                where.append(" AND e.grado_id IN (").append(placeholders(gradoArr.length())).append(")");
                for (int i = 0; i < gradoArr.length(); i++) {
                    args.add(String.valueOf(idOf(gradoArr, i)));
                }
            }
            if (seccionArr.length() > 0) {
                where.append(" AND e.seccion_id IN (").append(placeholders(seccionArr.length())).append(")");
                for (int i = 0; i < seccionArr.length(); i++) {
                    args.add(String.valueOf(idOf(seccionArr, i)));
                }
            }

            where.append(" AND e.ano_lectivo_id = (SELECT id FROM ano_lectivo WHERE activo = 1)");

            // Dias sin clases: una marca a nivel colegio cubre todas sus
            // secciones; una marca con grado+seccion cubre SOLO esa seccion
            // (las secciones son un catalogo compartido, por eso se exige
            // tambien el grado).
            where.append(" AND NOT EXISTS (")
                    .append("SELECT 1 FROM dia_sin_clases dsc ")
                    .append("WHERE dsc.colegio_id = e.colegio_id ")
                    .append("AND dsc.fecha = ? ")
                    .append("AND ( (dsc.grado_id IS NULL AND dsc.seccion_id IS NULL) ")
                    .append("OR (dsc.grado_id = e.grado_id AND dsc.seccion_id = e.seccion_id) ) )");
            args.add(fecha);

            String sql = "SELECT g.nombre, s.nombre "
                    + "FROM estudiante_activo e "
                    + "INNER JOIN grado g ON g.id = e.grado_id "
                    + "INNER JOIN seccion s ON s.id = e.seccion_id "
                    + "WHERE " + where
                    + " GROUP BY e.grado_id, e.seccion_id "
                    + "HAVING SUM(CASE WHEN EXISTS ("
                    + "SELECT 1 FROM asistencia a WHERE a.estudiante_id = e.id AND a.fecha = ?"
                    + ") THEN 1 ELSE 0 END) < COUNT(*) "
                    + "ORDER BY g.nombre, s.nombre";

            // Dos `?` con la misma fecha: el del NOT EXISTS (WHERE) y el del HAVING.
            args.add(fecha);

            Cursor cursor = db.rawQuery(sql, args.toArray(new String[0]));
            try {
                while (cursor.moveToNext()) {
                    JSONObject item = new JSONObject();
                    item.put("grado", cursor.getString(0));
                    item.put("seccion", cursor.getString(1));
                    out.put(item);
                }
            } finally {
                cursor.close();
            }
        } finally {
            try {
                db.close();
            } catch (Exception ignored) {
            }
        }
        return out.toString();
    }

    /**
     * Colegios laborables el dia de la fecha.
     * Si la lista viene vacia se toman TODOS los colegios con
     * `COALESCE(dia, 1) = 1` (mismo criterio que el Rust).
     */
    private static List<Long> laborablesColegios(SQLiteDatabase db, String column,
                                                 JSONArray colegios) throws Exception {
        List<Long> out = new ArrayList<>();
        if (colegios == null || colegios.length() == 0) {
            String sql = "SELECT c.id FROM colegio c "
                    + "LEFT JOIN colegio_dias_asistencia d ON d.colegio_id = c.id "
                    + "WHERE COALESCE(d." + column + ", 1) = 1";
            Cursor cursor = db.rawQuery(sql, null);
            try {
                while (cursor.moveToNext()) {
                    out.add(cursor.getLong(0));
                }
            } finally {
                cursor.close();
            }
            return out;
        }
        for (int i = 0; i < colegios.length(); i++) {
            long cid = idOf(colegios, i);
            if (cid < 0) {
                continue;
            }
            long laborable = 1;
            Cursor cursor = db.rawQuery(
                    "SELECT COALESCE(" + column + ", 1) FROM colegio_dias_asistencia WHERE colegio_id = ?",
                    new String[]{String.valueOf(cid)});
            try {
                if (cursor.moveToFirst()) {
                    laborable = cursor.getLong(0);
                }
            } finally {
                cursor.close();
            }
            if (laborable != 0) {
                out.add(cid);
            }
        }
        return out;
    }

    /**
     * Id de un elemento del array de filtros.
     * Acepta las dos formas que llegan desde Go: `[1, 2]` (numeros) o
     * `[{"id": 1}]` (objetos, como la config de colegios).
     */
    private static long idOf(JSONArray arr, int index) {
        JSONObject obj = arr.optJSONObject(index);
        if (obj != null) {
            return obj.optLong("id", -1);
        }
        return arr.optLong(index, -1);
    }

    private static String placeholders(int n) {
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < n; i++) {
            if (i > 0) {
                sb.append(',');
            }
            sb.append('?');
        }
        return sb.toString();
    }

    /**
     * Periodo del ano lectivo (TRADUCCION de `AnioLectivoEnPeriodo` en Go).
     *
     * El periodo vive en `app_settings`, con una fila por ano lectivo:
     * clave = `ano_lectivo_periodo:<nombre>` y valor = `{"inicio":"...","fin":"..."}`.
     * Se busca por NOMBRE (el ano calendario de la fecha), nunca por id: los ids
     * locales divergen entre dispositivos y el protocolo reconcilia `ano_lectivo`
     * por nombre.
     *
     *  - sin fila, o con las dos fechas vacias -> dia lectivo (sin restriccion);
     *  - solo `inicio` -> desde esa fecha; solo `fin` -> hasta esa fecha;
     *  - las dos -> intervalo INCLUSIVO [inicio, fin].
     *
     * Las fechas son 'YYYY-MM-DD', asi que comparar como texto es equivalente a
     * comparar cronologicamente.
     */
    private static boolean enPeriodoLectivo(SQLiteDatabase db, String fecha) {
        if (fecha == null || fecha.length() < 4) {
            return true;
        }
        String anio = fecha.substring(0, 4);
        String raw = null;
        Cursor cursor = db.rawQuery(
                "SELECT s.value FROM ano_lectivo a "
                        + "JOIN app_settings s ON s.key = 'ano_lectivo_periodo:' || a.nombre "
                        + "WHERE a.nombre = ?",
                new String[]{anio});
        try {
            if (cursor.moveToFirst()) {
                raw = cursor.getString(0);
            }
        } finally {
            cursor.close();
        }
        if (raw == null) {
            return true;
        }
        try {
            JSONObject p = new JSONObject(raw);
            String inicio = p.optString("inicio", "").trim();
            String fin = p.optString("fin", "").trim();
            if (inicio.isEmpty() && fin.isEmpty()) {
                return true;
            }
            if (!inicio.isEmpty() && fecha.compareTo(inicio) < 0) {
                return false;
            }
            if (!fin.isEmpty() && fecha.compareTo(fin) > 0) {
                return false;
            }
            return true;
        } catch (Exception e) {
            // Fail-open: una fila corrupta no puede silenciar la alarma.
            Log.w(TAG, "Periodo lectivo ilegible para " + anio + ": " + e.getMessage());
            return true;
        }
    }

    /**
     * Columna del dia de la semana en `colegio_dias_asistencia`.
     * Devuelve null si la fecha no se puede parsear.
     */
    static String weekdayColumn(String fecha) {
        if (fecha == null || fecha.trim().isEmpty()) {
            return null;
        }
        SimpleDateFormat fmt = new SimpleDateFormat("yyyy-MM-dd", Locale.US);
        fmt.setLenient(false);
        java.util.Date parsed;
        try {
            parsed = fmt.parse(fecha.trim());
        } catch (Exception e) {
            Log.w(TAG, "Fecha invalida: " + fecha);
            return null;
        }
        Calendar cal = Calendar.getInstance();
        cal.setTime(parsed);
        switch (cal.get(Calendar.DAY_OF_WEEK)) {
            case Calendar.MONDAY:
                return "lunes";
            case Calendar.TUESDAY:
                return "martes";
            case Calendar.WEDNESDAY:
                return "miercoles";
            case Calendar.THURSDAY:
                return "jueves";
            case Calendar.FRIDAY:
                return "viernes";
            case Calendar.SATURDAY:
                return "sabado";
            case Calendar.SUNDAY:
                return "domingo";
            default:
                return null;
        }
    }
}
