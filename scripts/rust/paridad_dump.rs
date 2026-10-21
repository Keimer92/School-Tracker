//! Binario generador de la referencia Rust para la paridad.
//!
//! Se copia al proyecto original como `src-tauri/src/bin/paridad_dump.rs`.
//!
//! Uso:
//!   cargo run --offline --bin paridad_dump -- \
//!     --db <base.db> --fixture <fixture.sql> --spec <comandos.json> --out <salida.json>

fn main() {
    let args: Vec<String> = std::env::args().skip(1).collect();

    let mut db_path = String::new();
    let mut fixture_path = String::new();
    let mut spec_path = String::new();
    let mut out_path = String::new();

    let mut i = 0;
    while i < args.len() {
        match args[i].as_str() {
            "--db" => db_path = args.get(i + 1).cloned().unwrap_or_default(),
            "--fixture" => fixture_path = args.get(i + 1).cloned().unwrap_or_default(),
            "--spec" => spec_path = args.get(i + 1).cloned().unwrap_or_default(),
            "--out" => out_path = args.get(i + 1).cloned().unwrap_or_default(),
            otro => {
                eprintln!("[paridad] argumento desconocido: {otro}");
                std::process::exit(2);
            }
        }
        i += 2;
    }

    if db_path.is_empty() || fixture_path.is_empty() || spec_path.is_empty() || out_path.is_empty() {
        eprintln!(
            "[paridad] faltan argumentos: --db, --fixture, --spec, --out"
        );
        std::process::exit(2);
    }

    let salida = match school_tracker_lib::parity::dump(&db_path, &fixture_path, &spec_path) {
        Ok(v) => v,
        Err(e) => {
            eprintln!("[paridad] falló el generador Rust: {e}");
            std::process::exit(1);
        }
    };

    let blob = match serde_json::to_string_pretty(&salida) {
        Ok(b) => b,
        Err(e) => {
            eprintln!("[paridad] no se pudo serializar: {e}");
            std::process::exit(1);
        }
    };

    if let Err(e) = std::fs::write(&out_path, blob) {
        eprintln!("[paridad] no se pudo escribir {out_path}: {e}");
        std::process::exit(1);
    }

    let n = salida["comandos"].as_object().map(|m| m.len()).unwrap_or(0);
    println!("[paridad] Rust: {n} comandos -> {out_path}");
}
