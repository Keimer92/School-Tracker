// Package db maneja la base SQLite local de School Tracker.
//
// Driver: `modernc.org/sqlite` (Go puro, sin CGO) para que el mismo binario
// compile para Windows, macOS, Linux y Android.
//
// El esquema, las migraciones y la semilla están transcritos del proyecto
// original en Rust (`src-tauri/src/db.rs`), que es la referencia de verdad.
package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"schooltracker/internal/platform"

	// Driver SQLite en Go puro: sin CGO → compila para Android.
	_ "modernc.org/sqlite"
)

// FileName es el nombre del archivo de base dentro del AppDataDir.
const FileName = "school.db"

// EnvDBPath permite apontar a otra base (tests, perfiles, portable).
const EnvDBPath = "SCHOOLTRACKER_DB_PATH"

// Path devuelve la ruta de la base de datos de la app.
func Path() string {
	if override := os.Getenv(EnvDBPath); override != "" {
		return override
	}
	return platform.JoinPath(platform.AppDataDir(), FileName)
}

// Open abre (o crea) la base en `path`, aplica el esquema y corre las
// migraciones idempotentes.
//
// PRAGMAs (los mismos que pedía el original):
//   - journal_mode = WAL  → lecturas concurrentes sin bloquear;
//   - synchronous  = FULL  → no se pierden escrituras ante un corte de luz.
func Open(path string) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("no se pudo crear el directorio %q: %w", dir, err)
		}
	}

	conn, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("no se pudo abrir la base %q: %w", path, err)
	}

	// Una sola conexión: los PRAGMAs y las migraciones se aplican una vez y
	// SQLite en WAL con un solo escritor evita los "database is locked".
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	conn.SetConnMaxLifetime(0)

	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("no se pudo conectar con la base %q: %w", path, err)
	}

	for _, pragma := range []string{
		// busy_timeout primero: si otra conexión tiene un lock, SQLite espera
		// en vez de fallar de inmediato.
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
		"PRAGMA synchronous = FULL",
		"PRAGMA foreign_keys = ON",
	} {
		if _, err := conn.Exec(pragma); err != nil {
			conn.Close()
			return nil, fmt.Errorf("no se pudo aplicar %q: %w", pragma, err)
		}
	}

	if _, err := conn.Exec(SchemaSQL); err != nil {
		conn.Close()
		return nil, fmt.Errorf("no se pudo crear el esquema: %w", err)
	}

	if err := migrate(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("no se pudieron aplicar las migraciones: %w", err)
	}

	// Self-heal de criterios: la secuencia canónica de un indicador es 1,2,3.
	// Es el `deduplicate_criteria` del original: se ejecuta al abrir la base.
	if _, err := RepairCriteria(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("no se pudieron reparar los criterios: %w", err)
	}

	return conn, nil
}

// Default devuelve (y memoiza) la conexión a la base de la app.
func Default() (*sql.DB, error) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultConn != nil {
		return defaultConn, defaultErr
	}
	defaultConn, defaultErr = Open(Path())
	return defaultConn, defaultErr
}

// SetDefaultConn reemplaza la conexión que usa Default().
//
// Lo usa la suite de tests para apuntar a una base temporal sin tocar el
// AppDataDir del usuario.
func SetDefaultConn(conn *sql.DB) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultConn = conn
	defaultErr = nil
}

var (
	defaultMu   sync.Mutex
	defaultConn *sql.DB
	defaultErr  error
)
