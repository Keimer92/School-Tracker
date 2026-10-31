// Package d1 implementa el motor de sincronización bilateral con Cloudflare
// D1.
//
// Es la transcripción de `src-tauri/src/d1.rs` del proyecto original (Tauri/Rust),
// que es la referencia de verdad. El contrato HTTP lo define el worker
// (`cloudflare-sync/src/index.ts`): POST con JSON y header `X-School-Key`.
//
// La base D1 es NUEVA (la crea el usuario en el dashboard de Cloudflare), pero
// el contrato del worker no cambia: por eso este paquete habla exactamente el
// mismo protocolo que el original.
package d1

import "database/sql"

// Tablas sincronizables.
//
// Es el espejo de `TABLES` en el worker (`cloudflare-sync/src/index.ts`) y de
// las dos listas de `src-tauri/src/d1.rs` (`collect_local_data_since` y
// `contar_filas_sincronizables`), que en el Rust eran idénticas.
//
// ⚠️ El orden importa para el push: es el orden en que se arma el payload.
var Tablas = []string{
	"ano_lectivo", "corte_evaluativo", "colegio", "asignatura", "grado", "seccion",
	"grado_asignatura", "colegio_asignatura", "colegio_grado", "indicador", "criterio",
	"indicador_colegio_seccion_activo",
	"estudiante", "configuracion_calificacion", "multiplicador_calificacion",
	"colegio_dias_asistencia", "asistencia", "nota",
	"dia_sin_clases", "instrumento_plantilla", "estudiante_retirado", "app_settings",
}

// PKCols devuelve las columnas de clave primaria canónica de una tabla.
//
// Es el espejo de `pk_cols` en `d1.rs` (y de `TABLES[t].pk` en el worker).
// La PK canónica es la identidad de la fila EN LA NUBE: es la que viaja en los
// tombstones (`deletions[].pk`) y la que se usa para el anti-rebote.
func PKCols(table string) []string {
	switch table {
	case "grado_asignatura":
		return []string{"grado_id", "asignatura_id"}
	case "colegio_asignatura":
		return []string{"colegio_id", "asignatura_id"}
	case "colegio_grado":
		return []string{"colegio_id", "grado_id"}
	case "colegio_dias_asistencia":
		return []string{"colegio_id"}
	case "dia_sin_clases":
		return []string{"id"}
	case "instrumento_plantilla":
		// La plantilla es catálogo de usuario: las PKs de dos dispositivos pueden
		// divergir, por eso su identidad (para el pull, el anti-rebote y el
		// BORRADO) es `nombre`, no el id local. Su tombstone viaja por nombre.
		return []string{"nombre"}
	case "estudiante":
		// El estudiante se identifica por su `codigo` (clave de negocio), no por
		// su id local: los ids divergen entre dispositivos, asi que un tombstone
		// por id no borraba la fila remota (tenia el id del otro equipo) y el
		// alumno reaparecia en el otro dispositivo.
		return []string{"codigo"}
	case "nota":
		return []string{"estudiante_id", "criterio_id", "corte_evaluativo_id", "asignatura_id"}
	case "estudiante_retirado":
		// El retiro viaja por `estudiante_id`: es UNO por estudiante (el UNIQUE
		// de la tabla), así que esa es su identidad en la nube.
		return []string{"estudiante_id"}
	case "indicador_colegio_seccion_activo":
		return []string{"colegio_id", "seccion_id", "indicador_id"}
	case "asistencia":
		// Viaja por el `codigo` del alumno, no por el `estudiante_id` local: los
		// ids divergen entre dispositivos, así que una asistencia tomada en el
		// teléfono llegaba al PC con un id que allí era OTRO alumno (o ninguno).
		// Con el id sin estudiante, la purga de huérfanos la borraba y su
		// tombstone mataba la fila buena en todos los equipos.
		return []string{"estudiante_codigo", "fecha"}
	case "app_settings":
		return []string{"key"}
	default:
		return []string{"id"}
	}
}

// ColumnasPorTabla son las columnas que el WORKER guarda de cada tabla.
//
// Espejo de `TABLES[t].cols` en `cloudflare-sync/src/index.ts`. El cliente
// local no las necesita (hace `SELECT *`), pero documentan el contrato y
// sirven para cruzarlas contra el worker.
//
// ⚠️ `indicador` tiene además `plantilla_id` en el esquema local: el worker no
// la guarda (y no la manda de vuelta), así que un pull la deja en NULL.
var ColumnasPorTabla = map[string][]string{
	"ano_lectivo":                      {"id", "nombre", "activo", "cualitativo", "updated_at"},
	"corte_evaluativo":                 {"id", "nombre", "activo", "cualitativo", "updated_at"},
	"colegio":                          {"id", "nombre", "activo", "cualitativo", "orden", "tipo", "updated_at"},
	"asignatura":                       {"id", "nombre", "cualitativo", "updated_at"},
	"grado":                            {"id", "nombre", "cualitativo", "updated_at"},
	"seccion":                          {"id", "nombre", "cualitativo", "updated_at"},
	"grado_asignatura":                 {"grado_id", "asignatura_id", "updated_at"},
	"colegio_asignatura":               {"colegio_id", "asignatura_id", "updated_at"},
	"colegio_grado":                    {"colegio_id", "grado_id", "activo", "cualitativo", "updated_at"},
	"indicador":                        {"id", "grado_id", "asignatura_id", "corte_evaluativo_id", "ano_lectivo_id", "orden", "descripcion", "activo", "instrumento", "unidad_numero", "updated_at"},
	"criterio":                         {"id", "indicador_id", "orden", "descripcion", "puntaje_maximo", "updated_at"},
	"indicador_colegio_seccion_activo": {"colegio_id", "seccion_id", "indicador_id", "activo", "updated_at"},
	"estudiante":                       {"id", "nombre", "codigo", "sexo", "ano_lectivo_id", "grado_id", "seccion_id", "colegio_id", "foto", "updated_at"},
	"estudiante_retirado":              {"estudiante_id", "fecha_retiro", "motivo", "updated_at"},
	"configuracion_calificacion":       {"id", "nombre", "color", "minimo", "updated_at"},
	"multiplicador_calificacion":       {"id", "multiplicador", "updated_at"},
	"colegio_dias_asistencia":          {"colegio_id", "lunes", "martes", "miercoles", "jueves", "viernes", "sabado", "domingo", "updated_at"},
	"dia_sin_clases":                   {"id", "colegio_id", "grado_id", "seccion_id", "fecha", "descripcion", "updated_at"},
	"instrumento_plantilla":            {"id", "nombre", "tipo", "definicion", "updated_at"},
	"asistencia":                       {"id", "estudiante_id", "fecha", "estado", "observacion", "updated_at"},
	"nota":                             {"estudiante_id", "criterio_id", "valor", "corte_evaluativo_id", "asignatura_id", "updated_at"},
	"app_settings":                     {"key", "value", "updated_at"},
}

// ColumnasCalculadas son campos del protocolo que el worker NO guarda, sino que
// calcula al vuelo.
//
// `asistencia.estudiante_codigo` es el `codigo` del alumno al que apunta la fila:
// el worker lo resuelve en el pull (uniendo con `estudiante`) y lo usa en el push
// para re-escribir `estudiante_id` con el id canónico de la nube. Sin ese campo
// cada dispositivo estaría adivinando la identidad de una asistencia con el id
// local del dispositivo que la escribió.
var ColumnasCalculadas = map[string][]string{
	"asistencia": {"estudiante_codigo"},
}

// BusinessKeyTables: tablas catálogo/entidades reconciliadas por su clave de
// negocio (nombre/codigo) en lugar del id autoincrement, preservando el id
// local (los FK locales lo referencian).
//
// Espejo de `BUSINESS_KEY_TABLES` en `d1.rs` y de `BUSINESS_KEY` en el worker.
var BusinessKeyTables = map[string]string{
	"ano_lectivo":           "nombre",
	"corte_evaluativo":      "nombre",
	"colegio":               "nombre",
	"asignatura":            "nombre",
	"grado":                 "nombre",
	"seccion":               "nombre",
	"estudiante":            "codigo",
	"instrumento_plantilla": "nombre",
}

// ContarFilasSincronizables cuenta cuántas filas sincronizables hay ahora
// mismo en la base local.
//
// Espejo de `contar_filas_sincronizables` del Rust: solo cuenta las tablas que
// el worker guarda. Una tabla puede no existir todavía en bases viejas: se
// ignora.
func ContarFilasSincronizables(conn *sql.DB) (int64, error) {
	var total int64
	for _, t := range Tablas {
		var n int64
		if err := conn.QueryRow("SELECT COUNT(*) FROM \"" + t + "\"").Scan(&n); err != nil {
			// Una tabla puede no existir todavía: se ignora.
			continue
		}
		total += n
	}
	return total, nil
}
