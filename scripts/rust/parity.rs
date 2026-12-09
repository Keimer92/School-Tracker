//! Generador de referencia RUST para la paridad con la implementación Go.
//!
//! Este archivo se COPIA al proyecto original (que es de solo lectura) como
//! `src-tauri/src/parity.rs`, y se llama desde `src-tauri/src/bin/paridad_dump.rs`.
//!
//! Qué hace:
//!   1. Abre una base SQLite TEMPORAL (nunca la del usuario).
//!   2. Aplica el esquema (`db::init_database`), las migraciones
//!      (`db::run_migrations`) y la semilla original (`db::seed_default_data`).
//!   3. Aplica el FIXTURE compartido (`fixture.sql`), que es el mismo archivo
//!      que aplica el generador Go: las dos bases quedan con el mismo contenido.
//!   4. Invoca los comandos por el MISMO canal que usa el frontend (IPC de
//!      Tauri), con los argumentos de la especificación compartida
//!      (`comandos.json`), y vuelca las respuestas a JSON.
//!
//! La salida tiene la forma:
//!   { "comandos": { "get_anos": { "ok": true, "value": [...] }, ... } }

use serde_json::{json, Map, Value};
use std::sync::{Arc, Mutex};

/// Comandos que se comparan. Deben estar registrados en el `invoke_handler`
/// (abajo) para que el IPC los encuentre.
pub const COMANDOS: &[&str] = &[
    "get_anos",
    "get_cortes",
    "get_colegios",
    "get_grados",
    "get_grados_by_colegio",
    "get_secciones_by_grado_colegio",
    "get_all_subjects",
    "get_subjects_by_colegio",
    "get_subjects_by_grade",
    "get_students",
    "get_estudiantes_by_filters",
    "get_grade_configs",
    "get_multiplicadores",
    "get_evaluation_config",
    "get_notas_by_filters",
    "get_asistencia_estudiantes",
    "get_asistencia_estudiantes_rango",
    "get_asistencia_rango",
    "get_dashboard_stats",
    "get_dashboard_detalle",
    "get_instrumento_plantillas",
    "get_dias_sin_clases",
    "add_student",
    "update_student",
    "delete_student",
    "reactivar_estudiante",
    "save_asistencia",
    "delete_asistencia_rango",
    "save_notas_estudiantes",
    "add_colegio",
    "update_colegio",
    "delete_colegio",
    "add_grado",
    "update_grado",
    "delete_grado",
    "add_asignatura",
    "add_seccion",
    "set_colegio_grado",
    "delete_colegio_grado",
    "assign_subject_to_grade",
    "unassign_subject_from_grade",
    "update_indicador",
    "update_criterio",
    "delete_criterio",
    "set_indicador_colegio_seccion_activo",
    "reset_indicadores_colegio_seccion",
    "set_dias_sin_clases",
    "update_multiplicador",
];

/// Genera el volcado de referencia y lo devuelve como `Value`.
pub fn dump(
    db_path: &str,
    fixture_path: &str,
    spec_path: &str,
) -> Result<Value, String> {
    // ── 1. Base temporal ────────────────────────────────────────────────
    for sufijo in ["", "-wal", "-shm"] {
        let _ = std::fs::remove_file(format!("{}{}", db_path, sufijo));
    }
    let conn = rusqlite::Connection::open(db_path).map_err(|e| e.to_string())?;
    let _ = conn.pragma_update(None, "journal_mode", "WAL");
    let _ = conn.pragma_update(None, "synchronous", "FULL");

    // ── 2. Esquema + migraciones + semilla original ─────────────────────
    crate::db::init_database(&conn)?;
    crate::db::run_migrations(&conn)?;
    crate::db::seed_default_data(&conn)?;

    // ── 3. Fixture compartido (idéntico al del generador Go) ───────────
    let fixture = std::fs::read_to_string(fixture_path).map_err(|e| e.to_string())?;
    conn.execute_batch(&fixture).map_err(|e| e.to_string())?;

    // ── 4. App mock con los comandos registrados ───────────────────────
    let state = crate::db::DbState {
        conn: Arc::new(Mutex::new(conn)),
    };
    let app = tauri::test::mock_builder()
        .manage(state)
        .invoke_handler(tauri::generate_handler![
            crate::db::get_anos,
            crate::db::get_cortes,
            crate::db::get_colegios,
            crate::db::get_grados,
            crate::db::get_grados_by_colegio,
            crate::db::get_secciones_by_grado_colegio,
            crate::db::get_all_subjects,
            crate::db::get_subjects_by_colegio,
            crate::db::get_subjects_by_grade,
            crate::db::get_students,
            crate::db::get_estudiantes_by_filters,
            crate::db::get_grade_configs,
            crate::db::get_multiplicadores,
            crate::db::get_evaluation_config,
            crate::db::get_notas_by_filters,
            crate::db::get_asistencia_estudiantes,
            crate::db::get_asistencia_estudiantes_rango,
            crate::db::get_asistencia_rango,
            crate::db::get_dashboard_stats,
            crate::db::get_dashboard_detalle,
            crate::db::get_instrumento_plantillas,
            crate::db::get_dias_sin_clases,
            crate::db::add_student,
            crate::db::update_student,
            crate::db::delete_student,
            crate::db::reactivar_estudiante,
            crate::db::save_asistencia,
            crate::db::delete_asistencia_rango,
            crate::db::save_notas_estudiantes,
            crate::db::add_colegio,
            crate::db::update_colegio,
            crate::db::delete_colegio,
            crate::db::add_grado,
            crate::db::update_grado,
            crate::db::delete_grado,
            crate::db::add_asignatura,
            crate::db::add_seccion,
            crate::db::set_colegio_grado,
            crate::db::delete_colegio_grado,
            crate::db::assign_subject_to_grade,
            crate::db::unassign_subject_from_grade,
            crate::db::update_indicador,
            crate::db::update_criterio,
            crate::db::delete_criterio,
            crate::db::set_indicador_colegio_seccion_activo,
            crate::db::reset_indicadores_colegio_seccion,
            crate::db::set_dias_sin_clases,
            crate::db::update_multiplicador,
        ])
        .build(tauri::test::mock_context(tauri::test::noop_assets()))
        .map_err(|e| e.to_string())?;

    let webview = tauri::WebviewWindowBuilder::new(&app, "main", Default::default())
        .build()
        .map_err(|e| e.to_string())?;

    // ── 5. Especificación compartida ────────────────────────────────────
    let spec_raw = std::fs::read_to_string(spec_path).map_err(|e| e.to_string())?;
    let spec: Value = serde_json::from_str(&spec_raw).map_err(|e| e.to_string())?;
    let lista = spec["comandos"]
        .as_array()
        .ok_or_else(|| "la spec no tiene el array 'comandos'".to_string())?;

    // ── 6. Invocar los comandos por IPC (igual que el frontend) ────────
    let mut comandos = Map::new();
    for entrada in lista {
        let nombre = entrada["nombre"]
            .as_str()
            .ok_or_else(|| "entrada de comando sin 'nombre'".to_string())?
            .to_string();
        // La clave identifica la invocación: por defecto es el nombre del
        // comando; si el mismo comando se invoca con argumentos distintos, la
        // spec le pone una "clave" propia.
        let clave = match entrada.get("clave").and_then(|v| v.as_str()) {
            Some(c) if !c.is_empty() => c.to_string(),
            _ => nombre.clone(),
        };
        let args = entrada
            .get("args")
            .cloned()
            .unwrap_or_else(|| json!({}));

        let request = tauri::webview::InvokeRequest {
            cmd: nombre.clone(),
            callback: tauri::ipc::CallbackFn(0),
            error: tauri::ipc::CallbackFn(1),
            url: "http://tauri.localhost"
                .parse::<tauri::Url>()
                .map_err(|e| e.to_string())?,
            body: tauri::ipc::InvokeBody::Json(args),
            headers: Default::default(),
            invoke_key: tauri::test::INVOKE_KEY.to_string(),
        };

        let entrada_json = match tauri::test::get_ipc_response(&webview, request) {
            Ok(cuerpo) => {
                let valor = cuerpo
                    .deserialize::<Value>()
                    .map_err(|e| e.to_string())?;
                json!({ "ok": true, "value": valor })
            }
            Err(err) => json!({ "ok": false, "value": null, "error": err }),
        };
        comandos.insert(clave, entrada_json);
    }

    Ok(json!({ "comandos": Value::Object(comandos) }))
}
