package drive

// Primitivas de archivo de la sincronización con Drive.
//
// PORTADO DE: `gd_snapshot_db`, `gd_write_temp_db`, `gd_write_file_base64`,
// `gd_read_file_base64`, `gd_delete_backup`, `gd_create_backup`,
// `gd_get_backups`, `gd_import_db_from_file`, `gd_reload_database`,
// `open_account_db` y `desvincular_cuenta` de `src-tauri/src/lib.rs`.

import (
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"schooltracker/internal/db"
	"schooltracker/internal/platform"
)

// backupTimeFormat es el formato del timestamp de los respaldos (el del
// original: `2026-10-20_14-03-11`).
const backupTimeFormat = "2006-01-02_15-04-05"

// createdAtFormat es el formato de `created_at` en el listado de respaldos.
const createdAtFormat = "2006-01-02 15:04:05"

// BackupInfo describe un respaldo en la carpeta `backups`.
type BackupInfo struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	CreatedAt string `json:"created_at"`
}

// ---------------------------------------------------------------------------
// Lectura / escritura
// ---------------------------------------------------------------------------

// ReadFileBase64 lee un archivo y lo devuelve en base64 estándar.
func ReadFileBase64(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("Error leyendo archivo: %w", err)
	}
	return base64.StdEncoding.EncodeToString(data), nil
}

// WriteFileBase64 escribe un archivo a partir de su contenido en base64.
//
// ⚠️ IMPORTANTE: antes de sobrescribir se borran los laterales `-wal`/`-shm`.
//
// Si la base está en WAL, esos archivos pertenecen a la base ANTERIOR. Si se
// dejan, SQLite los reproduce sobre el archivo recién escrito y lo corrompe
// (el síntoma: la base restaurada aparece con datos viejos o "database disk
// image is malformed").
func WriteFileBase64(path, contentBase64 string) error {
	data, err := base64.StdEncoding.DecodeString(contentBase64)
	if err != nil {
		return fmt.Errorf("Error decodificando base64: %w", err)
	}
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("Error escribiendo archivo: %w", err)
		}
	}
	RemoveSidecars(path)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("Error escribiendo archivo: %w", err)
	}
	return nil
}

// RemoveSidecars borra los archivos `-wal` y `-shm` que acompañan a `path`.
func RemoveSidecars(path string) {
	for _, suffix := range []string{"-wal", "-shm"} {
		lateral := path + suffix
		if _, err := os.Stat(lateral); err == nil {
			_ = os.Remove(lateral)
		}
	}
}

// ---------------------------------------------------------------------------
// Snapshot de la base activa
// ---------------------------------------------------------------------------

// tempDir es la carpeta temporal de la app (`%TEMP%\schooltracker`).
func tempDir() string {
	return filepath.Join(os.TempDir(), "schooltracker")
}

// SnapshotDB hace un snapshot CONSISTENTE de la base activa y devuelve la ruta
// del archivo.
//
// El nombre es fijo (`snapshot.db`) y vive en TEMP: no se acumula nada en la
// carpeta de la app (el `gd_create_backup` original creaba un archivo POR
// CADA push o restore).
//
// La consistencia viene del checkpoint WAL: sin él, en modo WAL los datos
// confirmados siguen en `school.db-wal` y la copia del `.db` saldría
// incompleta (el respaldo a Drive perdería los últimos cambios sin avisar).
func SnapshotDB() (string, error) {
	conn, err := db.Default()
	if err != nil {
		return "", err
	}

	dbPath := db.Path()
	if _, err := os.Stat(dbPath); err != nil {
		return "", fmt.Errorf("Database file not found")
	}

	// El checkpoint va con la conexión viva: si se hace fuera, otro escritor
	// podría estar escribiendo al mismo tiempo.
	if _, err := conn.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		// No es fatal: la base puede no estar en WAL.
		log.Printf("[Snapshot] sin checkpoint (la base no está en WAL): %v", err)
	} else {
		log.Printf("[Snapshot] WAL checkpoint hecho")
	}

	dir := tempDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("Failed to create temp dir: %w", err)
	}
	snap := filepath.Join(dir, "snapshot.db")

	// El snapshot NO debe tener laterales sueltos: si un `snapshot.db-wal`
	// quedó de una corrida anterior, SQLite lo reproduciría sobre el snapshot
	// nuevo y lo dejaría inconsistente.
	RemoveSidecars(snap)

	if err := copyFile(dbPath, snap); err != nil {
		return "", fmt.Errorf("Failed to copy database: %w", err)
	}
	RemoveSidecars(snap)

	return snap, nil
}

// WriteTempDB escribe la base descargada de Drive en TEMP y devuelve su ruta,
// para poder leer su huella SIN tocar la base activa.
//
// Va a un archivo de nombre único (y NO a `snapshot.db`): la comparación del
// freno de retroceso puede solaparse con un snapshot de `SnapshotDB`, y dos
// escrituras sobre el mismo path se pisarían.
func WriteTempDB(contentBase64 string) (string, error) {
	dir := tempDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("Failed to create temp dir: %w", err)
	}
	tmp := filepath.Join(dir, fmt.Sprintf("restore_check_%s.db", uniqueSuffix()))

	data, err := base64.StdEncoding.DecodeString(contentBase64)
	if err != nil {
		return "", fmt.Errorf("Error decodificando base64: %w", err)
	}
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return "", fmt.Errorf("Failed to write temp db: %w", err)
	}
	return tmp, nil
}

// uniqueSuffix genera un sufijo pseudoaleatorio para nombres de temporales.
//
// No necesita ser criptográfico: solo tiene que evitar que dos escrituras
// simultáneas elijan el mismo archivo.
func uniqueSuffix() string {
	return fmt.Sprintf("%x-%d", time.Now().UnixNano(), os.Getpid())
}

// ---------------------------------------------------------------------------
// Respaldos manuales
// ---------------------------------------------------------------------------

// backupsDir es la carpeta de respaldos de la app.
func backupsDir() string {
	return filepath.Join(platform.AppDataDir(), "backups")
}

// CreateBackup copia la base activa a `backups/backup_<timestamp>.db`.
//
// Ya NO se usa para el ciclo de sincronización (ver `SnapshotDB`); queda como
// utilidad manual para dejar una copia explícita antes de tocar la base.
func CreateBackup() (string, error) {
	dbPath := db.Path()
	if _, err := os.Stat(dbPath); err != nil {
		return "", fmt.Errorf("Database file not found")
	}

	dir := backupsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("Failed to create backups dir: %w", err)
	}

	dest := filepath.Join(dir, fmt.Sprintf("backup_%s.db", time.Now().Format(backupTimeFormat)))
	if err := copyFile(dbPath, dest); err != nil {
		return "", fmt.Errorf("Failed to copy database: %w", err)
	}
	return dest, nil
}

// ListBackups lista los respaldos `backups/*.db`, del más nuevo al más viejo.
func ListBackups() ([]BackupInfo, error) {
	out := []BackupInfo{}
	dir := backupsDir()

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.ToLower(filepath.Ext(entry.Name())) != ".db" {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		out = append(out, BackupInfo{
			Name:      entry.Name(),
			Path:      path,
			Size:      info.Size(),
			CreatedAt: info.ModTime().Format(createdAtFormat),
		})
	}

	// Orden por fecha descendente (el formato `YYYY-MM-DD HH:MM:SS` ordena
	// lexicográficamente igual que cronológicamente).
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].CreatedAt > out[j-1].CreatedAt; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}

	return out, nil
}

// DeleteBackup borra un respaldo. Si el archivo no existe, no es un error.
func DeleteBackup(path string) error {
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("Failed to delete backup: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Importación / recarga de la base
// ---------------------------------------------------------------------------

// ImportDBFromFile reemplaza la base activa por el archivo `.db` indicado.
//
//  1. valida la extensión `.db`;
//  2. deja una copia de seguridad `backups/safety_before_import_<ts>.db`;
//  3. sobrescribe la base activa (borrando sus laterales `-wal`/`-shm`);
//  4. hace `DROP TABLE IF EXISTS d1_config` (la identidad de nube del origen
//     NO debe viajar: school_key / device_id del otro dispositivo);
//  5. reabre la conexión y aplica las migraciones.
func ImportDBFromFile(sourcePath string) (string, error) {
	info, err := os.Stat(sourcePath)
	if err != nil {
		return "", fmt.Errorf("El archivo especificado no existe")
	}
	if info.IsDir() {
		return "", fmt.Errorf("La ruta especificada no es un archivo")
	}
	if strings.ToLower(filepath.Ext(sourcePath)) != ".db" {
		return "", fmt.Errorf("El archivo debe tener extensión .db")
	}

	dbPath := db.Path()

	// Red de seguridad: una copia de la base actual antes de pisarla.
	dir := backupsDir()
	if err := os.MkdirAll(dir, 0o755); err == nil {
		safety := filepath.Join(dir, fmt.Sprintf("safety_before_import_%s.db", time.Now().Format(backupTimeFormat)))
		if err := copyFile(dbPath, safety); err != nil {
			log.Printf("[Import] no se pudo dejar la copia de seguridad: %v", err)
		}
	}

	// Se cierra la conexión viva antes de pisar el archivo (en Windows el
	// archivo abierto impide sobrescribirlo).
	closeActiveConn()
	RemoveSidecars(dbPath)

	if err := copyFile(sourcePath, dbPath); err != nil {
		return "", fmt.Errorf("Failed to import database: %w", err)
	}

	conn, err := db.Open(dbPath)
	if err != nil {
		return "", fmt.Errorf("Failed to reopen imported database: %w", err)
	}

	// La identidad de nube del archivo importado no debe viajar: `school_key`
	// y `device_id` son del dispositivo de origen y contaminarían este.
	//
	// Se borra la tabla DESPUÉS de abrir (para que el `DROP` sea válido) y
	// después se reabre: `db.Open` vuelve a crear `d1_config` vacía por el
	// `CREATE TABLE IF NOT EXISTS` del esquema. Es el mismo orden que el
	// original (`DROP TABLE IF EXISTS d1_config` y después `init_database`).
	if _, err := conn.Exec("DROP TABLE IF EXISTS d1_config"); err != nil {
		log.Printf("[Import] no se pudo excluir d1_config: %v", err)
	}
	_ = conn.Close()

	// `db.Open` aplica esquema + migraciones: el archivo importado puede
	// venir de una versión anterior de la app (sin colegio_grado,
	// dia_sin_clases, columna tipo, etc.).
	conn, err = db.Open(dbPath)
	if err != nil {
		return "", fmt.Errorf("Failed to migrate imported database: %w", err)
	}
	db.SetDefaultConn(conn)

	return dbPath, nil
}

// ReloadDatabase reabre la base activa y la re-migra.
func ReloadDatabase() error {
	dbPath := db.Path()
	closeActiveConn()

	conn, err := db.Open(dbPath)
	if err != nil {
		return fmt.Errorf("Failed to reopen database: %w", err)
	}
	db.SetDefaultConn(conn)
	return nil
}

// closeActiveConn cierra la conexión viva (si la hay) y deja `db.Default()`
// sin memoizar, para que la próxima llamada reabra el archivo (que es
// justamente lo que se quiere tras importar o recargar la base).
func closeActiveConn() {
	if conn, err := db.Default(); err == nil && conn != nil {
		_ = conn.Close()
	}
	db.SetDefaultConn(nil)
}

// ---------------------------------------------------------------------------
// Multi-cuenta
// ---------------------------------------------------------------------------

// activeAccountMarker es el archivo que marca con qué cuenta se inició sesión.
func activeAccountMarker() string {
	return filepath.Join(platform.AppDataDir(), "active_account.txt")
}

// OpenAccountDB abre la base de la cuenta `email` y deja el marcador de
// cuenta activa.
//
// En este proyecto hay UNA sola base por instalación (`school.db`), así que la
// base de la cuenta ES la base activa; lo que cambia es el marcador, que otros
// flujos (el traspaso de dispositivo, por ejemplo) leen para saber con qué
// cuenta se inició sesión.
//
// `migrateFromDefault` se acepta por compatibilidad con el frontend: en esta
// migración no hay bases por cuenta separadas que migrar.
func OpenAccountDB(email string, migrateFromDefault bool) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return "", fmt.Errorf("email de cuenta vacío")
	}

	// Abre (o crea) la base activa: si fallara, no tiene sentido escribir el
	// marcador de una cuenta cuya base no existe.
	if _, err := db.Default(); err != nil {
		return "", fmt.Errorf("No se pudo abrir la base de datos: %w", err)
	}

	if err := os.MkdirAll(platform.AppDataDir(), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(activeAccountMarker(), []byte(email), 0o644); err != nil {
		return "", err
	}
	log.Printf("[Cuenta] base abierta para %q (migrateFromDefault=%v)", email, migrateFromDefault)

	return db.Path(), nil
}

// UnlinkAccount desvincula la cuenta de Google activa.
//
// Borra el marcador de cuenta, limpia la configuración de nube (`d1_config`)
// y deja la base activa como `school.db`.
//
// Se usa en "Empezar de cero" del Welcome: si el usuario intentó la opción de
// Drive/Cloudflare, quedó con la cuenta enlazada. Empezar de cero debe dejarla
// sin nube, no seguir subiendo la base nueva al namespace de la cuenta
// anterior.
func UnlinkAccount() (string, error) {
	// 1) Quitar el marcador de cuenta activa.
	if err := os.Remove(activeAccountMarker()); err != nil && !os.IsNotExist(err) {
		return "", err
	}

	// 2) Limpiar la configuración de nube guardada en la base.
	conn, err := db.Default()
	if err != nil {
		return "", err
	}
	if _, err := conn.Exec("DELETE FROM d1_config"); err != nil {
		return "", err
	}

	return db.Path(), nil
}

// ActiveAccountEmail devuelve el email de la cuenta activa (o "" si no hay).
func ActiveAccountEmail() string {
	data, err := os.ReadFile(activeAccountMarker())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// ---------------------------------------------------------------------------
// Utilidades
// ---------------------------------------------------------------------------

// copyFile copia un archivo (con streaming, para archivos grandes).
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()

	if dir := filepath.Dir(to); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	out, err := os.Create(to)
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}
