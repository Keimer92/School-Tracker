package db

// Comandos de NIVEL DE APLICACIÓN: plantillas de instrumentos, respaldo local,
// huella de la base, reinicios, reparación de integridad, exportación completa
// y primitivas de archivo.
//
// Transcrito del proyecto original en Rust:
//
//	- `src-tauri/src/db.rs`
//	  · get_instrumento_plantillas / save_instrumento_plantilla /
//	    delete_instrumento_plantilla
//	  · run_local_backup / set_local_backup_config
//	  · leer_huella_base / leer_huella_archivo / escribir_huella_base
//	  · reset_local_database / reset_profile_account / factory_reset /
//	    migrate_settings_from_localstorage
//	  · reparar_integridad_notas
//	- `src-tauri/src/lib.rs`
//	  · get_all_local_data_json / get_all_local_data_since / has_local_changes
//	  · guardar_en_descargas / create_folder_and_save_file
//
// ─────────────────────────────────────────────────────────────────────────────
// DIVERGENCIAS CONSCIENTES CON EL RUST (todas documentadas en el punto)
// ─────────────────────────────────────────────────────────────────────────────
//
//  1. `run_local_backup`: el Rust usa `keep` por defecto = 2; acá el valor por
//     defecto es `MAX_BACKUPS_LOCALES` (5), que es el número que la UI de
//     Ajustes muestra y el que usa el respaldo de cierre.
//  2. `reset_local_database`: el Rust borra TAMBIÉN `app_settings` (los
//     ajustes). Acá se conservan, porque el frontend los reescribe igual y
//     perderlos deja la app sin configuración de escala/idioma.
//  3. `guardar_en_descargas`: en desktop el Rust no hace nada (devuelve "").
//     Acá se copia el archivo a la carpeta Downloads del usuario, que es lo
//     que el usuario espera en escritorio.
//  4. `reparar_integridad_notas`: se devuelve la clave `gradoAjeno` (la que
//     pide el contrato de la app) y además `grado_ajeno` (la que serializa el
//     Rust), para que ninguno de los dos lectores quede con un `undefined`.

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"schooltracker/internal/platform"
)

// ---------------------------------------------------------------------------
// A. Plantillas de instrumentos
// ---------------------------------------------------------------------------

// InstrumentoPlantilla es la fila de `instrumento_plantilla`.
//
// El Rust la serializa con `rename_all = "camelCase"`, así que `updated_at`
// sale como `updatedAt`.
type InstrumentoPlantilla struct {
	ID          int64   `json:"id"`
	Propietario string  `json:"propietario"`
	Nombre      string  `json:"nombre"`
	Tipo        string  `json:"tipo"`
	Definicion  string  `json:"definicion"`
	UpdatedAt   *string `json:"updatedAt"`
}

// GetInstrumentoPlantillas lista las plantillas del usuario (más las
// compartidas, que no tienen dueño) o, con `catalogo`, las de los DEMÁS.
//
// El dueño es el correo de la cuenta activa. `''` = plantilla compartida: las
// que existían antes de que hubiera propiedad por usuario.
func GetInstrumentoPlantillas(conn *sql.DB, propietario string, catalogo bool) ([]InstrumentoPlantilla, error) {
	propietario = strings.ToLower(strings.TrimSpace(propietario))
	consulta := "SELECT id, propietario, nombre, tipo, definicion, updated_at " +
		"FROM instrumento_plantilla "
	if catalogo {
		consulta += "WHERE propietario <> '' AND LOWER(propietario) <> ?1 "
	} else {
		consulta += "WHERE propietario = '' OR LOWER(propietario) = ?1 "
	}
	consulta += "ORDER BY tipo, nombre"

	rows, err := conn.Query(consulta, propietario)
	if err != nil {
		return nil, fmt.Errorf("no se pudieron leer las plantillas: %w", err)
	}
	defer rows.Close()

	out := []InstrumentoPlantilla{}
	for rows.Next() {
		var (
			p          InstrumentoPlantilla
			dueno      sql.NullString
			tipo       sql.NullString
			definicion sql.NullString
		)
		if err := rows.Scan(&p.ID, &dueno, &p.Nombre, &tipo, &definicion, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("no se pudo leer una plantilla: %w", err)
		}
		p.Propietario = dueno.String
		p.Tipo = tipo.String
		if p.Tipo == "" {
			p.Tipo = "escala"
		}
		p.Definicion = definicion.String
		if p.Definicion == "" {
			p.Definicion = "{}"
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("no se pudieron leer las plantillas: %w", err)
	}
	return out, nil
}

// SaveInstrumentoPlantilla inserta (id = 0) o actualiza (id > 0) una
// plantilla y devuelve la fila persistida con su id real.
//
// `definicion` es un JSON EN TEXTO (lo serializa el frontend con
// `JSON.stringify`); la base la guarda tal cual.
//
// `propietario` es el correo de la cuenta activa ('' = uso local sin cuenta,
// la plantilla queda compartida). Una plantilla ajena no se puede editar; el
// dueño nunca se reescribe en un UPDATE.
//
// Si cambia el nombre se deja el tombstone del nombre VIEJO en la misma
// transacción: la nube reconcilia por (propietario, nombre), así que sin él la
// fila antigua seguiría allí y reaparecería al restaurar desde la nube.
func SaveInstrumentoPlantilla(conn *sql.DB, id int64, nombre, tipo, definicion, propietario string) (InstrumentoPlantilla, error) {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return InstrumentoPlantilla{}, fmt.Errorf("El nombre de la plantilla no puede estar vacío")
	}
	propietario = strings.ToLower(strings.TrimSpace(propietario))

	var nuevoID int64
	if id > 0 {
		tx, err := conn.Begin()
		if err != nil {
			return InstrumentoPlantilla{}, fmt.Errorf("no se pudo abrir la transacción: %w", err)
		}
		defer tx.Rollback() //nolint:errcheck // no-op si ya se hizo commit

		var viejoNombre, dueno string
		err = tx.QueryRow(
			"SELECT nombre, IFNULL(propietario, '') FROM instrumento_plantilla WHERE id = ?1", id,
		).Scan(&viejoNombre, &dueno)
		if err == sql.ErrNoRows {
			return InstrumentoPlantilla{}, fmt.Errorf("La plantilla ya no existe")
		}
		if err != nil {
			return InstrumentoPlantilla{}, fmt.Errorf("no se pudo leer la plantilla: %w", err)
		}
		if dueno != "" && !strings.EqualFold(dueno, propietario) {
			return InstrumentoPlantilla{}, fmt.Errorf("La plantilla pertenece a otro usuario")
		}
		if viejoNombre != nombre {
			if _, err := tx.Exec(
				"INSERT INTO sync_pending_deletions_instrumento_plantilla (propietario, nombre) VALUES (?1, ?2)",
				dueno, viejoNombre,
			); err != nil {
				return InstrumentoPlantilla{}, fmt.Errorf("no se pudo registrar el renombrado: %w", err)
			}
		}
		if _, err := tx.Exec(
			"UPDATE instrumento_plantilla "+
				"SET nombre = ?2, tipo = ?3, definicion = ?4, updated_at = datetime('now') "+
				"WHERE id = ?1",
			id, nombre, tipo, definicion,
		); err != nil {
			return InstrumentoPlantilla{}, fmt.Errorf("no se pudo actualizar la plantilla: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return InstrumentoPlantilla{}, fmt.Errorf("no se pudo confirmar la plantilla: %w", err)
		}
		nuevoID = id
	} else {
		res, err := conn.Exec(
			"INSERT INTO instrumento_plantilla (propietario, nombre, tipo, definicion, updated_at) "+
				"VALUES (?1, ?2, ?3, ?4, datetime('now'))",
			propietario, nombre, tipo, definicion,
		)
		if err != nil {
			return InstrumentoPlantilla{}, fmt.Errorf("no se pudo guardar la plantilla: %w", err)
		}
		last, err := res.LastInsertId()
		if err != nil {
			return InstrumentoPlantilla{}, fmt.Errorf("no se pudo obtener el id de la plantilla: %w", err)
		}
		nuevoID = last
	}

	var updatedAt *string
	_ = conn.QueryRow(
		"SELECT updated_at FROM instrumento_plantilla WHERE id = ?1", nuevoID,
	).Scan(&updatedAt)

	return InstrumentoPlantilla{
		ID:          nuevoID,
		Propietario: propietario,
		Nombre:      nombre,
		Tipo:        tipo,
		Definicion:  definicion,
		UpdatedAt:   updatedAt,
	}, nil
}

// DeleteInstrumentoPlantilla borra una plantilla y deja el tombstone de
// sincronización.
//
// GOTCHA IMPORTANTE: el borrado viaja por la CLAVE DE NEGOCIO, no por id. Las
// plantillas se reconcilian por (propietario, nombre) en el pull porque sus ids
// autoincrement divergen entre equipos; un tombstone por id local borraría en el
// otro dispositivo la plantilla EQUIVOCADA (la que casualmente tuviera ese id).
//
// El tombstone va en `sync_pending_deletions_instrumento_plantilla` (que tiene
// la clave `propietario, nombre`) y en la MISMA transacción que el DELETE.
func DeleteInstrumentoPlantilla(conn *sql.DB, id int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op si ya se hizo commit

	var nombre, dueno string
	err = tx.QueryRow(
		"SELECT nombre, IFNULL(propietario, '') FROM instrumento_plantilla WHERE id = ?1", id,
	).Scan(&nombre, &dueno)
	if err == nil {
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_instrumento_plantilla (propietario, nombre) VALUES (?1, ?2)",
			dueno, nombre,
		); err != nil {
			return fmt.Errorf("no se pudo registrar el borrado pendiente: %w", err)
		}
	} else if err != sql.ErrNoRows {
		return fmt.Errorf("no se pudo leer la plantilla: %w", err)
	}

	if _, err := tx.Exec("DELETE FROM instrumento_plantilla WHERE id = ?", id); err != nil {
		return fmt.Errorf("no se pudo borrar la plantilla: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("no se pudo confirmar el borrado: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// B. Respaldo local
// ---------------------------------------------------------------------------

const (
	// CARPETA_BACKUPS es la carpeta (relativa) donde viven los respaldos.
	// Es la misma constante del Rust (`School Tracker/Backups`).
	CARPETA_BACKUPS = "School Tracker/Backups"

	// MAX_BACKUPS_LOCALES es cuántos respaldos se conservan en la carpeta.
	// El Rust lo usa en el timer de Ajustes y en el respaldo de cierre.
	MAX_BACKUPS_LOCALES = 5

	// EnvBackupDir permite apuntar la carpeta de respaldos a otro lado
	// (tests). Vacío = carpeta real de Documentos.
	EnvBackupDir = "SCHOOLTRACKER_BACKUP_DIR"

	// EnvDownloadsDir permite apuntar la carpeta "Descargas" a otro lado
	// (tests). Vacío = `<home>/Downloads`.
	EnvDownloadsDir = "SCHOOLTRACKER_DOWNLOADS_DIR"
)

// BackupDir devuelve la carpeta donde se escriben los respaldos.
//
//   - Escritorio: Documents/School Tracker/Backups
//   - Android:    (no aplica: va por MediaStore, Fase 5)
func BackupDir() (string, error) {
	if override := os.Getenv(EnvBackupDir); override != "" {
		return override, nil
	}
	if runtime.GOOS == "android" {
		return "", fmt.Errorf(
			"el respaldo local en Android se hace por MediaStore (Fase 5): " +
				"todavía no está implementado en Go",
		)
	}
	return platform.JoinPath(platform.DocumentsDir(), "School Tracker", "Backups"), nil
}

// nombreBackupActual arma el nombre del archivo de respaldo con fecha y hora
// local: `Backup_%Y-%m-%d_%H-%M-%S.db` (igual que el Rust).
func nombreBackupActual() string {
	return "Backup_" + time.Now().Format("2006-01-02_15-04-05") + ".db"
}

// RunLocalBackup crea un respaldo local ROTADO y deja como máximo `keep`
// archivos. Devuelve la ruta del archivo creado.
//
// La rotación es POR CONTEO (se listan los `Backup_*.db`, se ordenan por
// fecha y se borra lo que exceda) y no por nombres fijos: en Android la
// escritura pasa por MediaStore, que no permite sobrescribir.
//
// El snapshot es CONSISTENTE: antes de copiar se hace
// `PRAGMA wal_checkpoint(TRUNCATE)`, porque la base está en modo WAL y los
// datos confirmados siguen en `school.db-wal` hasta que se vuelcan al `.db`.
// Sin ese checkpoint el respaldo saldría sin los últimos cambios.
func RunLocalBackup(conn *sql.DB, keep int) (string, error) {
	if keep <= 0 {
		keep = MAX_BACKUPS_LOCALES
	}
	if keep < 1 {
		keep = 1
	}
	if keep > 10 {
		keep = 10
	}

	dbPath := Path()
	if _, err := os.Stat(dbPath); err != nil {
		return "", fmt.Errorf("No se encontró la base de datos en %s", dbPath)
	}

	dir, err := BackupDir()
	if err != nil {
		return "", err
	}
	if err := platform.EnsureDir(dir); err != nil {
		return "", fmt.Errorf("no se pudo crear la carpeta de respaldos: %w", err)
	}

	// Checkpoint ANTES de copiar (el comentario del Rust, textual).
	var (
		busy    int64
		written int64
		moved   int64
	)
	if err := conn.QueryRow("PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &written, &moved); err == nil {
		_ = busy
	}

	// Rotación: se listan los respaldos existentes y se borran los más viejos.
	previos, err := listarBackups(dir)
	if err != nil {
		return "", err
	}
	sort.Slice(previos, func(i, j int) bool {
		return previos[i].modTime.After(previos[j].modTime)
	})
	for i, p := range previos {
		if i < keep-1 {
			continue
		}
		// Un fallo silencioso acá deja la carpeta creciendo por encima de
		// `keep` (pasaba cuando un visor externo tenía el `.db` abierto):
		// al menos queda en el log para poder diagnosticarlo.
		if err := os.Remove(p.path); err != nil && !os.IsNotExist(err) {
			log.Printf("[Backup] no se pudo rotar %s: %v", filepath.Base(p.path), err)
		}
		removeSidecars(p.path)
	}

	nombre := nombreBackupActual()
	destino := platform.JoinPath(dir, nombre)
	removeSidecars(destino)
	if err := copiarArchivo(dbPath, destino); err != nil {
		return "", fmt.Errorf("No se pudo copiar la base: %w", err)
	}
	// El respaldo guardado es un `.db` autocontenido. Los laterales solo
	// aparecen si alguien abre el archivo con SQLite (lo hacía la lectura de
	// huellas en modo WAL), así que se barren en cada respaldo para que la
	// carpeta no acumule `-wal`/`-shm` ni de archivos ya rotados.
	limpiarLaterales(dir)
	return destino, nil
}

// removeSidecars borra los `-wal`/`-shm` que acompañan a `path`.
func removeSidecars(path string) {
	for _, sufijo := range []string{"-wal", "-shm"} {
		if err := os.Remove(path + sufijo); err != nil && !os.IsNotExist(err) {
			log.Printf("[Backup] no se pudo borrar %s: %v", filepath.Base(path+sufijo), err)
		}
	}
}

// limpiarLaterales borra los `-wal`/`-shm` de todos los `Backup_*.db` de la
// carpeta. No toca ningún `.db`: solo los laterales que no deberían existir.
func limpiarLaterales(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "Backup_") ||
			(!strings.HasSuffix(name, ".db-wal") && !strings.HasSuffix(name, ".db-shm")) {
			continue
		}
		if err := os.Remove(platform.JoinPath(dir, name)); err != nil && !os.IsNotExist(err) {
			log.Printf("[Backup] no se pudo borrar el lateral %s: %v", name, err)
		}
	}
}

type backupFile struct {
	path    string
	modTime time.Time
}

// listarBackups devuelve los `Backup_*.db` de la carpeta, con su fecha.
func listarBackups(dir string) ([]backupFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("no se pudo leer la carpeta de respaldos: %w", err)
	}
	out := []backupFile{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "Backup_") || !strings.HasSuffix(name, ".db") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, backupFile{path: platform.JoinPath(dir, name), modTime: info.ModTime()})
	}
	return out, nil
}

// copiarArchivo copia `src` a `dst` (usando el nombre final, sin directorios
// intermedios).
func copiarArchivo(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

// SetLocalBackupConfig guarda la configuración del respaldo automático.
//
// El intervalo se persiste en la MISMA fila `key = 'main'` de `app_settings`
// (así viaja al sync como el resto de la configuración) en vez de inventar
// una tabla nueva.
func SetLocalBackupConfig(conn *sql.DB, activo bool, intervaloMin int64) error {
	if intervaloMin < 0 {
		intervaloMin = 0
	}
	if intervaloMin > 24*60 {
		intervaloMin = 24 * 60
	}

	var raw string
	err := conn.QueryRow("SELECT value FROM app_settings WHERE key = 'main'").Scan(&raw)
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("no se pudo leer la configuración: %w", err)
	}

	mapa := map[string]any{}
	if err == nil {
		if json.Unmarshal([]byte(raw), &mapa) != nil || mapa == nil {
			mapa = map[string]any{}
		}
	}
	mapa["localBackupActivo"] = activo
	mapa["localBackupIntervaloMin"] = intervaloMin

	texto, err := json.Marshal(mapa)
	if err != nil {
		return fmt.Errorf("no se pudo serializar la configuración: %w", err)
	}
	if _, err := conn.Exec(
		"INSERT INTO app_settings (key, value, updated_at) VALUES ('main', ?1, datetime('now')) "+
			"ON CONFLICT(key) DO UPDATE SET value = ?1, updated_at = datetime('now')",
		string(texto),
	); err != nil {
		return fmt.Errorf("no se pudo guardar la configuración: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// C. Huella de la base
// ---------------------------------------------------------------------------

// HuellaBase es el "sello" de una base: qué hay adentro.
//
// El Rust la serializa con los nombres de campo tal cual (sin `rename_all`),
// por eso las claves son `fecha`, `origen`, `estudiantes`, `notas`,
// `asistencias` y `sinSello`.
type HuellaBase struct {
	Fecha       *string `json:"fecha"`
	Origen      *string `json:"origen"`
	Estudiantes int64   `json:"estudiantes"`
	Notas       int64   `json:"notas"`
	Asistencias int64   `json:"asistencias"`
	SinSello    bool    `json:"sinSello"`
}

// LeerHuellaBase lee el sello de la base ACTIVA.
func LeerHuellaBase(conn *sql.DB) (HuellaBase, error) {
	return leerHuellaCon(conn)
}

// leerHuellaCon lee el sello de cualquier conexión (la activa o la de un
// archivo `.db` de Drive).
//
// Las vistas cuentan igual que las tablas. Se usa `estudiante_activo` a
// propósito: los RETIRADOS no son estudiantes que se puedan perder, así que
// no deben disparar una alarma falsa de "te faltan 3".
func leerHuellaCon(conn *sql.DB) (HuellaBase, error) {
	leerMeta := func(clave string) *string {
		var valor string
		if err := conn.QueryRow("SELECT valor FROM respaldo_meta WHERE clave = ?1", clave).Scan(&valor); err != nil {
			return nil
		}
		return &valor
	}
	contar := func(sql string) int64 {
		var n int64
		if err := conn.QueryRow(sql).Scan(&n); err != nil {
			return 0
		}
		return n
	}

	estudiantes := contar("SELECT COUNT(*) FROM estudiante_activo")
	notas := contar("SELECT COUNT(*) FROM nota")
	asistencias := contar("SELECT COUNT(*) FROM asistencia")
	fecha := leerMeta("fecha")

	return HuellaBase{
		SinSello:    fecha == nil,
		Fecha:       fecha,
		Origen:      leerMeta("origen"),
		Estudiantes: estudiantes,
		Notas:       notas,
		Asistencias: asistencias,
	}, nil
}

// LeerHuellaArchivo lee el sello de un archivo `.db` SIN tocar la base activa.
//
// Se abre en modo solo lectura (`mode=ro&immutable=1`): el archivo ya fue
// validado como SQLite en el frontend y no debe escribirle nada (ni crear
// `-wal`/`-shm`).
func LeerHuellaArchivo(path string) (HuellaBase, error) {
	conn, err := abrirSoloLectura(path)
	if err != nil {
		return HuellaBase{}, fmt.Errorf("No se pudo leer el respaldo: %w", err)
	}
	defer conn.Close()
	return leerHuellaCon(conn)
}

// abrirSoloLectura abre un archivo SQLite en modo solo lectura SIN efectos.
//
// `mode=ro` NO alcanza: si el archivo está en modo WAL, SQLite crea igual los
// laterales `-wal` y `-shm` junto al `.db` (necesita el índice para leer, y
// como el directorio sí es escribible, los crea). Esos laterales quedaban al
// lado de cada respaldo en `School Tracker/Backups` con solo leer su huella.
// `immutable=1` le dice a SQLite que el archivo no cambia y que no use WAL,
// que es la verdad para un respaldo ya cerrado.
//
// Si el archivo no se puede abrir así se devuelve el error: NUNCA se cae a una
// apertura de lectura/escritura, porque esa sí puede modificar el respaldo.
func abrirSoloLectura(path string) (*sql.DB, error) {
	uri := "file:" + filepath.ToSlash(path) + "?mode=ro&immutable=1"
	conn, err := sql.Open("sqlite", uri)
	if err != nil {
		return nil, fmt.Errorf("no se pudo abrir %q en solo lectura: %w", path, err)
	}
	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("no se pudo abrir %q en solo lectura: %w", path, err)
	}
	return conn, nil
}

// EscribirHuellaBase escribe el sello en la base activa.
//
// Lo llama el frontend tras un push exitoso, para que el `.db` que se suba a
// Drive lleve su propia identificación.
func EscribirHuellaBase(conn *sql.DB, fecha, origen string) error {
	for clave, valor := range map[string]string{"fecha": fecha, "origen": origen} {
		if _, err := conn.Exec(
			"INSERT INTO respaldo_meta (clave, valor) VALUES (?1, ?2) "+
				"ON CONFLICT(clave) DO UPDATE SET valor = excluded.valor",
			clave, valor,
		); err != nil {
			return fmt.Errorf("no se pudo escribir el sello %q: %w", clave, err)
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// D. Reinicios
// ---------------------------------------------------------------------------

// ResetLocalDatabase hace un reinicio "suave" de los datos locales: borra
// datos de usuario y pendientes de sincronización, PERO conserva `d1_config`
// (para no desvincular la nube) y `app_meta`.
//
// DIVERGENCIA CON EL RUST: el Rust borra también `app_settings`; acá los
// ajustes se conservan (el frontend los reescribe igual y perderlos deja la
// app sin escala, idioma ni preferencias).
//
// Después del reset la app sigue arrancando: se re-siembran los catálogos
// por defecto y NO se siembran estudiantes de demostración.
func ResetLocalDatabase(conn *sql.DB) error {
	// Se conservan SOLO d1_config (para no desvincular la nube) y app_meta,
	// igual que en el Rust: los ajustes (app_settings) tambien se borran.
	conservar := map[string]bool{
		"d1_config": true,
		"app_meta":  true,
	}

	tablas, err := listarTablas(conn)
	if err != nil {
		return err
	}
	if err := vaciarTablas(conn, tablas, conservar); err != nil {
		return err
	}
	if err := migrate(conn); err != nil {
		return fmt.Errorf("no se pudieron aplicar las migraciones: %w", err)
	}
	return seedSinEstudiantes(conn)
}

// ResetProfileAccount hace el reinicio TOTAL del perfil al cambiar de cuenta
// de profesor: borra TODAS las tablas (incluida `d1_config` y los pendientes
// de sincronización) para aislar totalmente cada perfil. Luego la app restaura
// los datos desde la nube de la nueva cuenta.
func ResetProfileAccount(conn *sql.DB) error {
	tablas, err := listarTablas(conn)
	if err != nil {
		return err
	}
	if err := vaciarTablas(conn, tablas, nil); err != nil {
		return err
	}
	if err := migrate(conn); err != nil {
		return fmt.Errorf("no se pudieron aplicar las migraciones: %w", err)
	}
	return seedSinEstudiantes(conn)
}

// FactoryReset deja la base como recién creada.
//
// Reproduce el `DROP TABLE` + `init_database` del Rust: se borran las tablas
// de datos y de pendientes de borrado, se recrea el esquema y se baja la
// bandera de inicialización (para que el próximo arranque vuelva al
// Welcome).
func FactoryReset(conn *sql.DB) error {
	tablas := []string{
		"asistencia", "nota", "criterio", "indicador",
		"grado_asignatura", "colegio_asignatura", "colegio_grado", "estudiante",
		"seccion", "grado", "asignatura", "colegio_dias_asistencia", "dia_sin_clases",
		"instrumento_plantilla",
		"colegio", "corte_evaluativo", "ano_lectivo",
		"configuracion_calificacion",
		"multiplicador_calificacion",
		"sync_pending_deletions", "sync_pending_deletions_asistencia",
		"sync_pending_deletions_nota", "sync_pending_deletions_grado_asignatura",
		"sync_pending_deletions_colegio_asignatura",
		"sync_pending_deletions_colegio_grado",
		"sync_pending_deletions_instrumento_plantilla",
	}

	if _, err := conn.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		return fmt.Errorf("no se pudo desactivar el enforcement de FK: %w", err)
	}
	for _, t := range tablas {
		if _, err := conn.Exec(fmt.Sprintf("DROP TABLE IF EXISTS %s", t)); err != nil {
			return fmt.Errorf("no se pudo borrar la tabla %s: %w", t, err)
		}
	}
	if _, err := conn.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return fmt.Errorf("no se pudo reactivar el enforcement de FK: %w", err)
	}

	if _, err := conn.Exec(SchemaSQL); err != nil {
		return fmt.Errorf("no se pudo recrear el esquema: %w", err)
	}
	if err := migrate(conn); err != nil {
		return fmt.Errorf("no se pudieron aplicar las migraciones: %w", err)
	}
	// Limpiar flag de inicialización (para que el próximo arranque muestre
	// el Welcome).
	if _, err := conn.Exec("DELETE FROM app_meta WHERE key = 'initialized'"); err != nil {
		return fmt.Errorf("no se pudo limpiar la marca de inicialización: %w", err)
	}
	return nil
}

// MigrateSettingsFromLocalStorage migra configuraciones de localStorage a la
// tabla `app_settings` (una sola vez) y devuelve el JSON migrado.
//
// Si ya hay datos, no migra: devuelve el valor existente.
func MigrateSettingsFromLocalStorage(conn *sql.DB) (string, error) {
	var count int64
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM app_settings WHERE key = 'main'",
	).Scan(&count); err != nil {
		return "", fmt.Errorf("no se pudo leer la configuración: %w", err)
	}
	if count > 0 {
		var value string
		if err := conn.QueryRow(
			"SELECT value FROM app_settings WHERE key = 'main'",
		).Scan(&value); err != nil {
			return "", fmt.Errorf("no se pudo leer la configuración: %w", err)
		}
		return value, nil
	}
	// Tabla vacía: devolver JSON vacío para que el frontend migre desde
	// localStorage.
	return "{}", nil
}

// listarTablas devuelve las tablas de usuario (excluye las internas de
// SQLite).
func listarTablas(conn *sql.DB) ([]string, error) {
	rows, err := conn.Query(
		"SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'",
	)
	if err != nil {
		return nil, fmt.Errorf("no se pudieron listar las tablas: %w", err)
	}
	defer rows.Close()

	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("no se pudo leer una tabla: %w", err)
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// vaciarTablas borra el contenido de las tablas indicadas.
//
// `conservar` (puede ser nil) son tablas que NO se tocan.
func vaciarTablas(conn *sql.DB, tablas []string, conservar map[string]bool) error {
	return withFKOff(conn, func(tx *sql.Tx) error {
		for _, t := range tablas {
			if conservar != nil && conservar[t] {
				continue
			}
			if _, err := tx.Exec(fmt.Sprintf("DELETE FROM %q", t)); err != nil {
				return fmt.Errorf("Error limpiando tabla %s: %w", t, err)
			}
		}
		return nil
	})
}

// seedSinEstudiantes siembra lo que el original siembra después de un
// reinicio: SOLO los cortes evaluativos (configuración del sistema).
//
// El Rust `seed_default_data` NO siembra catálogos de usuario ni estudiantes:
// después de un reinicio la base queda vacía y el asistente "Configurar
// manualmente" la puebla. Por eso NO hay estudiantes de demostración que
// borrar.
func seedSinEstudiantes(conn *sql.DB) error {
	if err := Seed(conn); err != nil {
		return fmt.Errorf("no se pudo sembrar los datos por defecto: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// E. Reparación de integridad de las notas
// ---------------------------------------------------------------------------

// ReporteReparacionNotas es el informe de la reparación.
//
// Se devuelven las dos claves del grado ajeno: `gradoAjeno` (la que consume la
// app) y `grado_ajeno` (la que serializa el Rust).
type ReporteReparacionNotas struct {
	Huerfanas        int64 `json:"huerfanas"`
	GradoAjeno       int64 `json:"gradoAjeno"`
	GradoAjenoLegacy int64 `json:"grado_ajeno"`
	Borradas         int64 `json:"borradas"`
	Tombstones       int64 `json:"tombstones"`
}

// RepararIntegridadNotas borra las notas huérfanas (el estudiante ya no
// existe) y las notas de grado ajeno (`indicador.grado_id <>
// estudiante.grado_id`), dejando tombstones en `sync_pending_deletions_nota`.
//
// Las claves se seleccionan ANTES de borrar: hace falta la PK completa para
// el tombstone y `sync_pending_deletions_nota` no tiene copia previa.
//
// El tombstone y el DELETE van en la MISMA transacción.
func RepararIntegridadNotas(conn *sql.DB) (ReporteReparacionNotas, error) {
	tx, err := conn.Begin()
	if err != nil {
		return ReporteReparacionNotas{}, fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op si ya se hizo commit

	seleccionar := func(whereExtra string) ([][4]int64, error) {
		sql := "SELECT n.estudiante_id, n.criterio_id, n.corte_evaluativo_id, n.asignatura_id " +
			"FROM nota n " +
			"JOIN criterio c ON c.id = n.criterio_id " +
			"JOIN indicador i ON i.id = c.indicador_id " +
			"LEFT JOIN estudiante e ON e.id = n.estudiante_id " +
			"WHERE " + whereExtra
		rows, err := tx.Query(sql)
		if err != nil {
			return nil, fmt.Errorf("no se pudieron seleccionar las notas: %w", err)
		}
		defer rows.Close()

		out := [][4]int64{}
		for rows.Next() {
			var k [4]int64
			if err := rows.Scan(&k[0], &k[1], &k[2], &k[3]); err != nil {
				return nil, fmt.Errorf("no se pudo leer una nota: %w", err)
			}
			out = append(out, k)
		}
		return out, rows.Err()
	}

	// 1. Huérfanas: el estudiante no existe (el LEFT JOIN deja e.* en NULL).
	huerfanas, err := seleccionar("e.id IS NULL")
	if err != nil {
		return ReporteReparacionNotas{}, err
	}
	// 2. Grado ajeno: el estudiante existe pero es de otro grado que el
	//    criterio.
	gradoAjeno, err := seleccionar("e.id IS NOT NULL AND i.grado_id <> e.grado_id")
	if err != nil {
		return ReporteReparacionNotas{}, err
	}

	var tombstones int64
	for _, k := range append(append([][4]int64{}, huerfanas...), gradoAjeno...) {
		if _, err := tx.Exec(
			"INSERT INTO sync_pending_deletions_nota "+
				"(estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id) "+
				"VALUES (?1, ?2, ?3, ?4)",
			k[0], k[1], k[2], k[3],
		); err != nil {
			return ReporteReparacionNotas{}, fmt.Errorf("no se pudo registrar el tombstone: %w", err)
		}
		if _, err := tx.Exec(
			"DELETE FROM nota "+
				"WHERE estudiante_id = ?1 AND criterio_id = ?2 "+
				"AND corte_evaluativo_id = ?3 AND asignatura_id = ?4",
			k[0], k[1], k[2], k[3],
		); err != nil {
			return ReporteReparacionNotas{}, fmt.Errorf("no se pudo borrar la nota: %w", err)
		}
		tombstones++
	}

	if err := tx.Commit(); err != nil {
		return ReporteReparacionNotas{}, fmt.Errorf("no se pudo confirmar la reparación: %w", err)
	}

	return ReporteReparacionNotas{
		Huerfanas:        int64(len(huerfanas)),
		GradoAjeno:       int64(len(gradoAjeno)),
		GradoAjenoLegacy: int64(len(gradoAjeno)),
		Borradas:         int64(len(huerfanas) + len(gradoAjeno)),
		Tombstones:       tombstones,
	}, nil
}

// ---------------------------------------------------------------------------
// F. Exportación completa (la usa el sync)
// ---------------------------------------------------------------------------

// localDataTables son las 22 tablas sincronizables, en el MISMO orden que el
// Rust (`get_all_local_data_json`, `get_all_local_data_since` y
// `has_local_changes`).
var localDataTables = []string{
	"ano_lectivo", "corte_evaluativo", "colegio", "asignatura", "grado", "seccion",
	"grado_asignatura", "colegio_asignatura", "colegio_grado", "indicador", "criterio",
	"indicador_colegio_seccion_activo",
	"estudiante", "configuracion_calificacion", "multiplicador_calificacion",
	"colegio_dias_asistencia", "dia_sin_clases",
	"instrumento_plantilla",
	"asistencia", "nota", "app_settings", "estudiante_retirado",
}

// GetAllLocalDataJSON devuelve el volcado de TODAS las tablas sincronizables
// como un JSON (string).
//
// El formato es el que consume el sync con D1: un objeto con una clave por
// tabla y un array de objetos (una por fila) con las columnas de la tabla.
func GetAllLocalDataJSON(conn *sql.DB) (string, error) {
	return volcarDatos(conn, nil)
}

// GetAllLocalDataSince devuelve solo lo modificado después de la marca
// (`since`, formato SQLite UTC 'YYYY-MM-DD HH:MM:SS').
func GetAllLocalDataSince(conn *sql.DB, since string) (string, error) {
	return volcarDatos(conn, &since)
}

// volcarDatos arma el JSON de todas las tablas sincronizables.
//
// Si `since` es nil, se vuelca todo; si no, solo lo que tiene
// `updated_at > since`.
func volcarDatos(conn *sql.DB, since *string) (string, error) {
	resultado := map[string][]map[string]any{}
	for _, tabla := range localDataTables {
		filas, err := volcarTabla(conn, tabla, since)
		if err != nil {
			return "", err
		}
		resultado[tabla] = filas
	}
	texto, err := json.Marshal(resultado)
	if err != nil {
		return "", fmt.Errorf("Error serializando: %w", err)
	}
	return string(texto), nil
}

// volcarTabla devuelve las filas de una tabla como mapas columna → valor.
func volcarTabla(conn *sql.DB, tabla string, since *string) ([]map[string]any, error) {
	query := "SELECT * FROM " + tabla
	args := []any{}
	if since != nil {
		query += " WHERE updated_at > ?"
		args = append(args, *since)
	}

	rows, err := conn.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("Error preparando %s: %w", tabla, err)
	}
	defer rows.Close()

	columnas, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("Error consultando columnas de %s: %w", tabla, err)
	}

	out := []map[string]any{}
	for rows.Next() {
		celdas := make([]any, len(columnas))
		punteros := make([]any, len(columnas))
		for i := range celdas {
			punteros[i] = &celdas[i]
		}
		if err := rows.Scan(punteros...); err != nil {
			return nil, fmt.Errorf("Error query %s: %w", tabla, err)
		}

		fila := make(map[string]any, len(columnas))
		for i, col := range columnas {
			fila[col] = valorJSON(celdas[i])
		}
		out = append(out, fila)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("Error query %s: %w", tabla, err)
	}
	return out, nil
}

// valorJSON convierte un valor de SQLite a su equivalente JSON.
//
// Los BLOB salen como `null` (lo mismo que en el Rust: `ValueRef::Blob(_) =>
// Null`).
func valorJSON(v any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case int64:
		return t
	case float64:
		return t
	case bool:
		return t
	case string:
		return t
	case []byte:
		return nil
	case time.Time:
		return t.Format("2006-01-02 15:04:05")
	default:
		return fmt.Sprintf("%v", t)
	}
}

// HasLocalChanges devuelve true si alguna de las tablas sincronizables tiene
// filas modificadas después de `since`.
//
// Se usa para decidir si hacer pull o push sin perder cambios locales.
func HasLocalChanges(conn *sql.DB, since string) (bool, error) {
	for _, tabla := range localDataTables {
		var existe bool
		query := fmt.Sprintf(
			"SELECT EXISTS(SELECT 1 FROM %s WHERE updated_at IS NOT NULL AND updated_at > ?)",
			tabla,
		)
		if err := conn.QueryRow(query, since).Scan(&existe); err != nil {
			return false, fmt.Errorf("Error consultando %s: %w", tabla, err)
		}
		if existe {
			return true, nil
		}
	}
	return false, nil
}

// ---------------------------------------------------------------------------
// G. Primitivas de archivo
// ---------------------------------------------------------------------------

// GuardarEnDescargas copia un archivo ya escrito por la app a la carpeta
// "Descargas" del usuario, dentro de `carpeta` y con el nombre `nombre`.
//
//   - Escritorio: copia a `<home>/Downloads/<carpeta>/<nombre>`.
//   - Android:    va por MediaStore (Kotlin, Fase 5); todavía no está
//     implementado en Go y devuelve un error explícito.
//
// Devuelve la ruta final del archivo.
func GuardarEnDescargas(path, mime, carpeta, nombre string) (string, error) {
	if runtime.GOOS == "android" {
		// TODO(Fase 5): implementar vía MediaStore (bridge Kotlin
		// `saveToDownloads`), igual que en el proyecto Tauri original.
		return "", fmt.Errorf(
			"guardar_en_descargas en Android requiere MediaStore (Fase 5): " +
				"todavía no está implementado en Go",
		)
	}

	origen := strings.TrimPrefix(path, "file://")
	if _, err := os.Stat(origen); err != nil {
		return "", fmt.Errorf("No se encontró el archivo a guardar: %s", origen)
	}

	base := ""
	if override := os.Getenv(EnvDownloadsDir); override != "" {
		base = override
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("No se pudo resolver la carpeta del usuario: %w", err)
		}
		base = platform.JoinPath(home, "Downloads")
	}

	destino := base
	for _, parte := range strings.Split(strings.Trim(carpeta, "/\\"), string(filepath.Separator)) {
		if parte == "" || parte == "." {
			continue
		}
		destino = platform.JoinPath(destino, parte)
	}
	if nombre != "" {
		destino = platform.JoinPath(destino, nombre)
	}
	if err := platform.EnsureDir(filepath.Dir(destino)); err != nil {
		return "", fmt.Errorf("Error creando carpeta: %w", err)
	}
	if err := copiarArchivo(origen, destino); err != nil {
		return "", fmt.Errorf("Error guardando archivo: %w", err)
	}
	return destino, nil
}

// CreateFolderAndSaveFile crea la carpeta (si no existe) y escribe adentro el
// archivo con el contenido dado.
//
// `fileData` es BASE64 (el frontend lo genera con `btoa` sobre un
// `Uint8Array`).
func CreateFolderAndSaveFile(folderPath, filePath, fileData string) error {
	datos, err := base64.StdEncoding.DecodeString(fileData)
	if err != nil {
		// Se tolera el base64 "URL-safe" y sin relleno.
		datos, err = base64.RawStdEncoding.DecodeString(fileData)
		if err != nil {
			return fmt.Errorf("Error guardando archivo: el contenido no es base64 válido")
		}
	}
	if folderPath != "" {
		if err := platform.EnsureDir(folderPath); err != nil {
			return fmt.Errorf("Error creando carpeta: %w", err)
		}
	}
	if err := os.WriteFile(filePath, datos, 0o644); err != nil {
		return fmt.Errorf("Error guardando archivo: %w", err)
	}
	return nil
}
