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
	case "nota":
		return []string{"estudiante_id", "criterio_id", "corte_evaluativo_id", "asignatura_id"}
	case "estudiante_retirado":
		// El retiro viaja por `estudiante_id`: es UNO por estudiante (el UNIQUE
		// de la tabla), así que esa es su identidad en la nube.
		return []string{"estudiante_id"}
	case "indicador_colegio_seccion_activo":
		return []string{"colegio_id", "seccion_id", "indicador_id"}
	case "asistencia":
		return []string{"estudiante_id", "fecha"}
	case "app_settings":
		return []string{"key"}
	default:
		return []string{"id"}
	}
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
