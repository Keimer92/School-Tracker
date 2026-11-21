package db_test

// Test de los comandos de NIVEL DE APLICACIÓN: plantillas de instrumentos,
// respaldo local, huella de la base, reinicios, reparación de integridad y
// exportación completa.
//
// Se invocan por el despachador (`api.Service.Call`), igual que el frontend.

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"schooltracker/internal/api"
	"schooltracker/internal/db"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// appSetup arma una base temporal con la semilla y devuelve el servicio.
func appSetup(t *testing.T) (*api.Service, *sql.DB, string) {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "school.db")

	conn, err := db.Open(path)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}

	// El seed ya NO crea estudiantes (como el original en Rust): los que
	// necesitan los tests se insertan explícitamente.
	insertarEstudiantesDemo(t, conn)

	// Los handlers usan db.Default(): se les pasa la base temporal.
	db.SetDefaultConn(conn)

	return api.New(), conn, path
}

// appCall llama a un comando y falla el test si hay error.
func appCall(t *testing.T, svc *api.Service, command string, args map[string]any) any {
	t.Helper()
	out, err := svc.Call(api.Request{Command: command, Args: args})
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return out
}

// appID busca el id de un catálogo por su nombre.
func appID(t *testing.T, conn *sql.DB, query string, args ...any) int64 {
	t.Helper()
	var id int64
	if err := conn.QueryRow(query, args...).Scan(&id); err != nil {
		t.Fatalf("consulta %q: %v", query, err)
	}
	return id
}

// appJSON serializa la respuesta del comando.
func appJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(raw)
}

// ---------------------------------------------------------------------------
// 1. Plantillas de instrumentos (con tombstone POR NOMBRE)
// ---------------------------------------------------------------------------

func TestAppPlantillasInstrumento(t *testing.T) {
	svc, conn, _ := appSetup(t)

	// --- Insert ------------------------------------------------------------
	saved := appCall(t, svc, "save_instrumento_plantilla", map[string]any{
		"plantilla": map[string]any{
			"id":         0,
			"nombre":     "  Escala Likert  ",
			"tipo":       "escala",
			"definicion": `{"items":["a","b"]}`,
		},
	})
	fila, ok := saved.(db.InstrumentoPlantilla)
	if !ok {
		t.Fatalf("save_instrumento_plantilla devolvió %T", saved)
	}
	if fila.ID <= 0 {
		t.Fatalf("la plantilla insertada no tiene id real: %+v", fila)
	}
	if fila.Nombre != "Escala Likert" {
		t.Fatalf("el nombre no se recortó: %q", fila.Nombre)
	}
	if fila.Definicion != `{"items":["a","b"]}` {
		t.Fatalf("la definición no se guardó como texto: %q", fila.Definicion)
	}

	// --- Listar ------------------------------------------------------------
	rows := appCall(t, svc, "get_instrumento_plantillas", nil)
	lista, ok := rows.([]db.InstrumentoPlantilla)
	if !ok {
		t.Fatalf("get_instrumento_plantillas devolvió %T", rows)
	}
	if len(lista) != 1 {
		t.Fatalf("se esperaba 1 plantilla, hay %d", len(lista))
	}

	// --- Update ------------------------------------------------------------
	upd := appCall(t, svc, "save_instrumento_plantilla", map[string]any{
		"plantilla": map[string]any{
			"id":         fila.ID,
			"nombre":     "Escala Likert 5",
			"tipo":       "rubrica",
			"definicion": `{"items":["c"]}`,
		},
	})
	filaUpd, ok := upd.(db.InstrumentoPlantilla)
	if !ok {
		t.Fatalf("save_instrumento_plantilla devolvió %T", upd)
	}
	if filaUpd.ID != fila.ID {
		t.Fatalf("el update cambió el id: %d != %d", filaUpd.ID, fila.ID)
	}
	if filaUpd.Nombre != "Escala Likert 5" || filaUpd.Tipo != "rubrica" {
		t.Fatalf("el update no se aplicó: %+v", filaUpd)
	}
	var total int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM instrumento_plantilla").Scan(&total); err != nil {
		t.Fatalf("conteo de plantillas: %v", err)
	}
	if total != 1 {
		t.Fatalf("el update insertó una fila nueva: %d filas", total)
	}

	// --- Renombrar deja el tombstone del nombre VIEJO -----------------------
	// La nube reconcilia por (propietario, nombre): sin este tombstone la fila
	// antigua seguiría allí y reaparecería al restaurar desde la nube.
	var renombrado string
	if err := conn.QueryRow(
		"SELECT nombre FROM sync_pending_deletions_instrumento_plantilla ORDER BY id LIMIT 1",
	).Scan(&renombrado); err != nil {
		t.Fatalf("el renombrado no dejó tombstone: %v", err)
	}
	if renombrado != "Escala Likert" {
		t.Fatalf("el tombstone del renombrado debe llevar el nombre viejo: %q", renombrado)
	}

	// --- Delete + tombstone POR CLAVE DE NEGOCIO ---------------------------
	appCall(t, svc, "delete_instrumento_plantilla", map[string]any{"id": fila.ID})

	var quedan int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM instrumento_plantilla").Scan(&quedan); err != nil {
		t.Fatalf("conteo de plantillas: %v", err)
	}
	if quedan != 0 {
		t.Fatalf("la plantilla no se borró: %d filas", quedan)
	}

	var nombre, dueno string
	err := conn.QueryRow(
		"SELECT nombre, propietario FROM sync_pending_deletions_instrumento_plantilla ORDER BY id DESC LIMIT 1",
	).Scan(&nombre, &dueno)
	if err != nil {
		t.Fatalf("no hay tombstone en sync_pending_deletions_instrumento_plantilla: %v", err)
	}
	if nombre != "Escala Likert 5" {
		t.Fatalf("el tombstone no lleva el NOMBRE de la plantilla: %q", nombre)
	}
	if dueno != "" {
		t.Fatalf("sin cuenta el dueño debe ser '' (compartida): %q", dueno)
	}

	// El tombstone viaja por la CLAVE DE NEGOCIO (propietario, nombre), no por
	// el id local: la fila guardada debe contener el nombre, no el id.
	if strings.Contains(nombre, "id") || nombre == "1" {
		t.Fatalf("el tombstone parece llevar el id en vez del nombre: %q", nombre)
	}
}

// ---------------------------------------------------------------------------
// 1b. Plantillas por usuario: mías + compartidas, catálogo y edición ajena
// ---------------------------------------------------------------------------

func TestAppPlantillasPorUsuario(t *testing.T) {
	svc, _, _ := appSetup(t)

	guardar := func(nombre, dueno string) db.InstrumentoPlantilla {
		t.Helper()
		out := appCall(t, svc, "save_instrumento_plantilla", map[string]any{
			"plantilla": map[string]any{
				"id":          0,
				"nombre":      nombre,
				"tipo":        "escala",
				"definicion":  `{"items":[]}`,
				"propietario": dueno,
			},
		})
		return out.(db.InstrumentoPlantilla)
	}
	listar := func(dueno, alcance string) []db.InstrumentoPlantilla {
		t.Helper()
		out := appCall(t, svc, "get_instrumento_plantillas", map[string]any{
			"propietario": dueno,
			"alcance":     alcance,
		})
		return out.([]db.InstrumentoPlantilla)
	}

	mia := guardar("Rúbrica A", "Ana@Escuela.EDU")
	compartida := guardar("Vieja", "")
	ajena := guardar("Rúbrica A", "beto@escuela.edu")

	if mia.Propietario != "ana@escuela.edu" {
		t.Fatalf("el dueño debe normalizarse a minúsculas: %q", mia.Propietario)
	}
	if compartida.Propietario != "" {
		t.Fatalf("sin cuenta la plantilla queda compartida: %q", compartida.Propietario)
	}
	if mia.ID == ajena.ID {
		t.Fatalf("dos usuarios no pueden compartir la fila de una plantilla")
	}

	// Ana ve la suya y la compartida; la de Beto no.
	mias := listar("ana@escuela.edu", "")
	if len(mias) != 2 {
		t.Fatalf("Ana debería ver 2 plantillas (suya + compartida), ve %d", len(mias))
	}
	for _, p := range mias {
		if p.ID == ajena.ID {
			t.Fatalf("la plantilla de otro usuario se coló en la lista propia")
		}
	}

	// El catálogo de Ana trae solo la de Beto.
	catalogo := listar("ana@escuela.edu", "catalogo")
	if len(catalogo) != 1 || catalogo[0].ID != ajena.ID {
		t.Fatalf("catálogo inesperado: %+v", catalogo)
	}

	// Editar una plantilla ajena se rechaza.
	_, err := svc.Call(api.Request{Command: "save_instrumento_plantilla", Args: map[string]any{
		"plantilla": map[string]any{
			"id":          ajena.ID,
			"nombre":      "robada",
			"tipo":        "escala",
			"definicion":  "{}",
			"propietario": "ana@escuela.edu",
		},
	}})
	if err == nil {
		t.Fatalf("debió rechazar la edición de una plantilla de otro usuario")
	}
}

// ---------------------------------------------------------------------------
// 2. Respaldo local (creación + rotación por conteo)
// ---------------------------------------------------------------------------

func TestAppRespaldoLocal(t *testing.T) {
	svc, _, dbPath := appSetup(t)

	backups := t.TempDir()
	t.Setenv(db.EnvDBPath, dbPath)
	t.Setenv(db.EnvBackupDir, backups)

	// --- Crea el archivo ----------------------------------------------------
	ruta := appCall(t, svc, "run_local_backup", map[string]any{"keep": 3}).(string)
	if !strings.HasPrefix(filepath.Base(ruta), "Backup_") || !strings.HasSuffix(ruta, ".db") {
		t.Fatalf("el nombre del respaldo no tiene el formato del original: %q", ruta)
	}
	if _, err := os.Stat(ruta); err != nil {
		t.Fatalf("no se creó el archivo de respaldo: %v", err)
	}

	// --- Rotación por conteo ------------------------------------------------
	// El nombre del respaldo lleva segundos (como el original), así que hay
	// que espaciar las llamadas para que no se pisen.
	for i := 0; i < 2; i++ {
		time.Sleep(1100 * time.Millisecond)
		ruta = appCall(t, svc, "run_local_backup", map[string]any{"keep": 3}).(string)
	}
	if n := countBackups(t, backups); n != 3 {
		t.Fatalf("se esperaban 3 respaldos, hay %d", n)
	}

	// Con keep=2 se borran los más viejos y queda el nuevo + 1 previo.
	time.Sleep(1100 * time.Millisecond)
	ruta = appCall(t, svc, "run_local_backup", map[string]any{"keep": 2}).(string)
	if n := countBackups(t, backups); n != 2 {
		t.Fatalf("la rotación no respetó keep=2: hay %d respaldos", n)
	}

	// --- Laterales huérfanos ------------------------------------------------
	// Un `-wal`/`-shm` puede quedar junto al respaldo (o junto a uno ya
	// rotado, cuyo `.db` ya no existe) si algo lo abrió con SQLite. Cada
	// respaldo barre la carpeta y deja solo los `.db`.
	huerfanos := []string{
		ruta + "-wal",
		ruta + "-shm",
		filepath.Join(backups, "Backup_2020-01-01_00-00-00.db-wal"),
		filepath.Join(backups, "Backup_2020-01-01_00-00-00.db-shm"),
	}
	for _, h := range huerfanos {
		if err := os.WriteFile(h, []byte("x"), 0o600); err != nil {
			t.Fatalf("no se pudo crear el lateral de prueba: %v", err)
		}
	}
	time.Sleep(1100 * time.Millisecond)
	ruta = appCall(t, svc, "run_local_backup", map[string]any{"keep": 2}).(string)
	for _, h := range huerfanos {
		if _, err := os.Stat(h); err == nil {
			t.Fatalf("el respaldo no barrió el lateral %s", filepath.Base(h))
		}
	}
	if n := countBackups(t, backups); n != 2 {
		t.Fatalf("el barrido alteró los respaldos: hay %d", n)
	}

	// El respaldo es una copia CONSISTENTE: tiene datos.
	var total int64
	backupConn, err := db.Open(ruta)
	if err != nil {
		t.Fatalf("no se pudo abrir el respaldo: %v", err)
	}
	defer backupConn.Close()
	if err := backupConn.QueryRow("SELECT COUNT(*) FROM ano_lectivo").Scan(&total); err != nil {
		t.Fatalf("el respaldo no tiene datos: %v", err)
	}
	if total == 0 {
		t.Fatalf("el respaldo está vacío")
	}
}

// countBackups cuenta los `Backup_*.db` de la carpeta.
func countBackups(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	n := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "Backup_") && strings.HasSuffix(e.Name(), ".db") {
			n++
		}
	}
	return n
}

// ---------------------------------------------------------------------------
// 3. Huella de la base (round-trip)
// ---------------------------------------------------------------------------

func TestAppHuellaBase(t *testing.T) {
	svc, _, dbPath := appSetup(t)

	// Sin sello todavía.
	huella := appCall(t, svc, "leer_huella_base", nil).(db.HuellaBase)
	if !huella.SinSello {
		t.Fatalf("una base nueva debería estar sin sello: %+v", huella)
	}
	if huella.Estudiantes != 3 { // los 3 alumnos de demostración
		t.Fatalf("conteo inesperado de estudiantes: %d", huella.Estudiantes)
	}

	// --- Escribir ----------------------------------------------------------
	appCall(t, svc, "escribir_huella_base", map[string]any{
		"fecha":  "2026-10-20T10:00:00",
		"origen": "Windows",
	})

	huella = appCall(t, svc, "leer_huella_base", nil).(db.HuellaBase)
	if huella.SinSello {
		t.Fatalf("la base debería tener sello: %+v", huella)
	}
	if huella.Fecha == nil || *huella.Fecha != "2026-10-20T10:00:00" {
		t.Fatalf("la fecha del sello no coincide: %+v", huella.Fecha)
	}
	if huella.Origen == nil || *huella.Origen != "Windows" {
		t.Fatalf("el origen del sello no coincide: %+v", huella.Origen)
	}

	// --- Leer de un archivo -------------------------------------------------
	// El caso real es el del sync con Drive: el respaldo se copia a un
	// archivo (con checkpoint WAL) y se lee su sello sin tocar la base viva.
	backups := t.TempDir()
	t.Setenv(db.EnvDBPath, dbPath)
	t.Setenv(db.EnvBackupDir, backups)
	rutaBackup := appCall(t, svc, "run_local_backup", map[string]any{"keep": 2}).(string)

	huellaArchivo, err := db.LeerHuellaArchivo(rutaBackup)
	if err != nil {
		t.Fatalf("leer_huella_archivo: %v", err)
	}
	if huellaArchivo.SinSello || huellaArchivo.Fecha == nil ||
		*huellaArchivo.Fecha != "2026-10-20T10:00:00" ||
		huellaArchivo.Origen == nil || *huellaArchivo.Origen != "Windows" {
		t.Fatalf("el sello del archivo no coincide: %+v", huellaArchivo)
	}
	if huellaArchivo.Estudiantes != huella.Estudiantes {
		t.Fatalf("los conteos no coinciden: %d != %d",
			huellaArchivo.Estudiantes, huella.Estudiantes)
	}

	// El comando también funciona.
	via := appCall(t, svc, "leer_huella_archivo", map[string]any{"path": rutaBackup}).(db.HuellaBase)
	if via.SinSello {
		t.Fatalf("leer_huella_archivo por comando devolvió sin sello: %+v", via)
	}

	// Leer la huella NO debe dejar laterales al lado del respaldo: el archivo
	// copiado es un `.db` autocontenido y el respaldo debe quedar limpio.
	assertSinLaterales(t, rutaBackup)
}

// assertSinLaterales falla si aparecieron `-wal`/`-shm` junto a `path`.
func assertSinLaterales(t *testing.T, path string) {
	t.Helper()
	for _, sufijo := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(path + sufijo); err == nil {
			t.Fatalf("se creó %s junto al respaldo %s", sufijo, filepath.Base(path))
		}
	}
}

// ---------------------------------------------------------------------------
// 4. Reparación de integridad de las notas
// ---------------------------------------------------------------------------

func TestAppRepararIntegridadNotas(t *testing.T) {
	svc, conn, _ := appSetup(t)

	anoID := appID(t, conn, "SELECT id FROM ano_lectivo WHERE nombre = '2026'")
	grado1 := appID(t, conn, "SELECT id FROM grado WHERE nombre = '1er grado'")
	seccionID := appID(t, conn, "SELECT id FROM seccion WHERE nombre = 'A'")
	colegioID := appID(t, conn, "SELECT id FROM colegio LIMIT 1")
	asignaturaID := appID(t, conn, "SELECT id FROM asignatura LIMIT 1")
	corteID := appID(t, conn, "SELECT id FROM corte_evaluativo LIMIT 1")

	// Un grado ajeno para el indicador.
	gradoAjeno := appID(t, conn, "SELECT id FROM grado WHERE nombre = '9no grado'")

	// Estudiante de 1er grado.
	res, err := conn.Exec(
		"INSERT INTO estudiante (nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id, updated_at) "+
			"VALUES ('Ana', 'TEST-001', 'M', ?, ?, ?, ?, datetime('now'))",
		anoID, grado1, seccionID, colegioID,
	)
	if err != nil {
		t.Fatalf("creando estudiante: %v", err)
	}
	estudianteID, _ := res.LastInsertId()

	nuevoIndicador := func(grado int64) int64 {
		t.Helper()
		r, err := conn.Exec(
			"INSERT INTO indicador (grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden, descripcion, updated_at) "+
				"VALUES (?, ?, ?, ?, 1, 'Indicador', datetime('now'))",
			grado, asignaturaID, corteID, anoID,
		)
		if err != nil {
			t.Fatalf("creando indicador: %v", err)
		}
		id, _ := r.LastInsertId()
		return id
	}
	nuevoCriterio := func(indicadorID int64) int64 {
		t.Helper()
		r, err := conn.Exec(
			"INSERT INTO criterio (indicador_id, orden, descripcion, puntaje_maximo, updated_at) "+
				"VALUES (?, 1, 'Criterio', 100, datetime('now'))",
			indicadorID,
		)
		if err != nil {
			t.Fatalf("creando criterio: %v", err)
		}
		id, _ := r.LastInsertId()
		return id
	}

	indOK := nuevoIndicador(grado1)
	critOK := nuevoCriterio(indOK)
	indAjeno := nuevoIndicador(gradoAjeno)
	critAjeno := nuevoCriterio(indAjeno)

	// Nota SANA (mismo grado): no se debe tocar.
	if _, err := conn.Exec(
		"INSERT INTO nota (estudiante_id, criterio_id, valor, corte_evaluativo_id, asignatura_id, updated_at) "+
			"VALUES (?, ?, 80, ?, ?, datetime('now'))",
		estudianteID, critOK, corteID, asignaturaID,
	); err != nil {
		t.Fatalf("creando nota sana: %v", err)
	}

	// Nota de GRADO AJENO: el estudiante es de 1er pero el indicador es de 9no.
	if _, err := conn.Exec(
		"INSERT INTO nota (estudiante_id, criterio_id, valor, corte_evaluativo_id, asignatura_id, updated_at) "+
			"VALUES (?, ?, 70, ?, ?, datetime('now'))",
		estudianteID, critAjeno, corteID, asignaturaID,
	); err != nil {
		t.Fatalf("creando nota de grado ajeno: %v", err)
	}

	// Nota HUÉRFANA: el estudiante no existe (hay que apagar las FK para
	// poder simular el resto de un borrado duro).
	if _, err := conn.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		t.Fatalf("apagando FK: %v", err)
	}
	if _, err := conn.Exec(
		"INSERT INTO nota (estudiante_id, criterio_id, valor, corte_evaluativo_id, asignatura_id, updated_at) "+
			"VALUES (999999, ?, 60, ?, ?, datetime('now'))",
		critOK, corteID, asignaturaID,
	); err != nil {
		t.Fatalf("creando nota huérfana: %v", err)
	}
	if _, err := conn.Exec("PRAGMA foreign_keys = ON"); err != nil {
		t.Fatalf("reactivando FK: %v", err)
	}

	// --- Reparar ------------------------------------------------------------
	reporte := appCall(t, svc, "reparar_integridad_notas", nil).(db.ReporteReparacionNotas)
	if reporte.Huerfanas != 1 {
		t.Fatalf("se esperaba 1 nota huérfana: %+v", reporte)
	}
	if reporte.GradoAjeno != 1 {
		t.Fatalf("se esperaba 1 nota de grado ajeno: %+v", reporte)
	}
	if reporte.Borradas != 2 {
		t.Fatalf("se esperaban 2 notas borradas: %+v", reporte)
	}
	if reporte.Tombstones != 2 {
		t.Fatalf("se esperaban 2 tombstones: %+v", reporte)
	}

	// Queda solo la nota sana.
	var notas int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM nota").Scan(&notas); err != nil {
		t.Fatalf("conteo de notas: %v", err)
	}
	if notas != 1 {
		t.Fatalf("quedan %d notas, se esperaba 1", notas)
	}

	// Y los dos tombstones en `sync_pending_deletions_nota`.
	var tombstones int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM sync_pending_deletions_nota").Scan(&tombstones); err != nil {
		t.Fatalf("conteo de tombstones: %v", err)
	}
	if tombstones != 2 {
		t.Fatalf("hay %d tombstones, se esperaban 2", tombstones)
	}
}

// ---------------------------------------------------------------------------
// 5. Reinicios
// ---------------------------------------------------------------------------

func TestAppResetLocalDatabase(t *testing.T) {
	svc, conn, _ := appSetup(t)

	// Hay estudiantes (los de demostración).
	estudiantes := appCall(t, svc, "get_students", nil)
	if !strings.Contains(appJSON(t, estudiantes), "Estudiante Demo") {
		t.Fatalf("la base de prueba no tiene estudiantes: %s", appJSON(t, estudiantes))
	}

	// Ajustes: se guardan en `app_settings`.
	if _, err := conn.Exec(
		"INSERT INTO app_settings (key, value, updated_at) VALUES ('main', '{\"escala\":\"AA\"}', datetime('now'))",
	); err != nil {
		t.Fatalf("guardando ajustes: %v", err)
	}

	appCall(t, svc, "reset_local_database", nil)

	// Los estudiantes desaparecen...
	estudiantes = appCall(t, svc, "get_students", nil)
	if !strings.Contains(appJSON(t, estudiantes), "[]") {
		t.Fatalf("get_students debería devolver una lista vacía: %s", appJSON(t, estudiantes))
	}
	var total int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM estudiante").Scan(&total); err != nil {
		t.Fatalf("conteo de estudiantes: %v", err)
	}
	if total != 0 {
		t.Fatalf("quedan %d estudiantes tras el reinicio", total)
	}

	// ... y los ajustes TAMBIEN se borran (como en el Rust: se vacian todas las
	// tablas salvo d1_config y app_meta).
	var ajustes int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM app_settings").Scan(&ajustes); err != nil {
		t.Fatalf("conteo de app_settings: %v", err)
	}
	if ajustes != 0 {
		t.Fatalf("quedan %d filas en app_settings tras el reinicio", ajustes)
	}
	// Y la app sigue arrancando: como en el Rust, tras el reinicio NO se
	// siembran los catálogos de usuario (los crea el asistente "Configurar
	// manualmente"), pero sí los cortes evaluativos (configuración del
	// sistema).
	var anos int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM ano_lectivo").Scan(&anos); err != nil {
		t.Fatalf("conteo de años lectivos: %v", err)
	}
	if anos != 0 {
		t.Fatalf("tras el reinicio hay %d años lectivos: el seed no debe sembrar catálogos", anos)
	}
	var cortes int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM corte_evaluativo").Scan(&cortes); err != nil {
		t.Fatalf("conteo de cortes evaluativos: %v", err)
	}
	if cortes != 4 {
		t.Fatalf("tras el reinicio hay %d cortes evaluativos, se esperaban 4", cortes)
	}
}

func TestAppFactoryReset(t *testing.T) {
	svc, conn, _ := appSetup(t)

	appCall(t, svc, "factory_reset", nil)

	// La base queda como recién creada (sin catálogos sembrados todavía, pero
	// con el esquema intacto).
	var total int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM ano_lectivo").Scan(&total); err != nil {
		t.Fatalf("conteo de años lectivos: %v", err)
	}
	if total != 0 {
		t.Fatalf("el factory reset dejó %d años lectivos", total)
	}

	// El esquema sigue existiendo: la app arranca.
	estudiantes := appCall(t, svc, "get_students", nil)
	if !strings.Contains(appJSON(t, estudiantes), "[]") {
		t.Fatalf("get_students debería devolver una lista vacía: %s", appJSON(t, estudiantes))
	}
}

// ---------------------------------------------------------------------------
// 6. Exportación completa
// ---------------------------------------------------------------------------

func TestAppGetAllLocalDataJSON(t *testing.T) {
	svc, conn, _ := appSetup(t)

	// Se agrega un estudiante para que la tabla no esté vacía.
	anoID := appID(t, conn, "SELECT id FROM ano_lectivo WHERE nombre = '2026'")
	gradoID := appID(t, conn, "SELECT id FROM grado WHERE nombre = '1er grado'")
	seccionID := appID(t, conn, "SELECT id FROM seccion WHERE nombre = 'A'")
	colegioID := appID(t, conn, "SELECT id FROM colegio LIMIT 1")
	if _, err := conn.Exec(
		"INSERT INTO estudiante (nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id, updated_at) "+
			"VALUES ('Ana', 'TEST-002', 'M', ?, ?, ?, ?, datetime('now'))",
		anoID, gradoID, seccionID, colegioID,
	); err != nil {
		t.Fatalf("creando estudiante: %v", err)
	}

	crudo := appCall(t, svc, "get_all_local_data_json", nil).(string)

	var datos map[string][]map[string]any
	if err := json.Unmarshal([]byte(crudo), &datos); err != nil {
		t.Fatalf("el volcado no es JSON válido: %v", err)
	}

	// Las 22 tablas sincronizables del original.
	esperadas := []string{
		"ano_lectivo", "corte_evaluativo", "colegio", "asignatura", "grado", "seccion",
		"grado_asignatura", "colegio_asignatura", "colegio_grado", "indicador", "criterio",
		"indicador_colegio_seccion_activo",
		"estudiante", "configuracion_calificacion", "multiplicador_calificacion",
		"colegio_dias_asistencia", "dia_sin_clases",
		"instrumento_plantilla",
		"asistencia", "nota", "app_settings", "estudiante_retirado",
	}
	if len(datos) != len(esperadas) {
		t.Fatalf("el volcado tiene %d tablas, se esperaban %d", len(datos), len(esperadas))
	}
	for _, tabla := range esperadas {
		if _, ok := datos[tabla]; !ok {
			t.Fatalf("falta la tabla %q en el volcado", tabla)
		}
	}

	// Las filas traen las columnas de la tabla.
	if len(datos["estudiante"]) != 4 { // 3 de demostración + 1 nuevo
		t.Fatalf("la tabla estudiante tiene %d filas", len(datos["estudiante"]))
	}
	fila := datos["estudiante"][0]
	for _, col := range []string{"id", "nombre", "codigo", "grado_id", "updated_at"} {
		if _, ok := fila[col]; !ok {
			t.Fatalf("la fila no tiene la columna %q: %v", col, fila)
		}
	}

	// La variante `since` filra por `updated_at`.
	crudoSince := appCall(t, svc, "get_all_local_data_since", map[string]any{
		"since": "2999-01-01 00:00:00",
	}).(string)
	var desde map[string][]map[string]any
	if err := json.Unmarshal([]byte(crudoSince), &desde); err != nil {
		t.Fatalf("el volcado `since` no es JSON válido: %v", err)
	}
	if len(desde) != len(esperadas) {
		t.Fatalf("el volcado `since` tiene %d tablas, se esperaban %d", len(desde), len(esperadas))
	}
	if len(desde["estudiante"]) != 0 {
		t.Fatalf("`since` con una marca futura debería devolver 0 filas: %d",
			len(desde["estudiante"]))
	}

	// Y `has_local_changes` responde en la misma dirección.
	cambios := appCall(t, svc, "has_local_changes", map[string]any{
		"since": "2999-01-01 00:00:00",
	}).(bool)
	if cambios {
		t.Fatalf("has_local_changes con una marca futura debería ser false")
	}
	cambios = appCall(t, svc, "has_local_changes", map[string]any{
		"since": "2000-01-01 00:00:00",
	}).(bool)
	if !cambios {
		t.Fatalf("has_local_changes con una marca vieja debería ser true")
	}
}

// ---------------------------------------------------------------------------
// 7. Primitivas de archivo
// ---------------------------------------------------------------------------

func TestAppCreateFolderAndSaveFile(t *testing.T) {
	svc, _, _ := appSetup(t)

	dir := t.TempDir()
	carpeta := filepath.Join(dir, "School Tracker", "Informes")
	archivo := filepath.Join(carpeta, "reporte.txt")

	// "hola" en base64.
	appCall(t, svc, "create_folder_and_save_file", map[string]any{
		"folderPath": carpeta,
		"filePath":   archivo,
		"fileData":   "aG9sYQ==",
	})

	datos, err := os.ReadFile(archivo)
	if err != nil {
		t.Fatalf("no se escribió el archivo: %v", err)
	}
	if string(datos) != "hola" {
		t.Fatalf("el contenido del archivo es %q", string(datos))
	}
}

func TestAppGuardarEnDescargas(t *testing.T) {
	svc, _, _ := appSetup(t)

	dir := t.TempDir()
	origen := filepath.Join(dir, "reporte.xlsx")
	if err := os.WriteFile(origen, []byte("xlsx"), 0o644); err != nil {
		t.Fatalf("preparando el origen: %v", err)
	}

	descargas := t.TempDir()
	t.Setenv(db.EnvDownloadsDir, descargas)

	ruta := appCall(t, svc, "guardar_en_descargas", map[string]any{
		"path":    origen,
		"mime":    "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"carpeta": "School Tracker/Informes",
		"nombre":  "reporte.xlsx",
	}).(string)

	esperada := filepath.Join(descargas, "School Tracker", "Informes", "reporte.xlsx")
	if ruta != esperada {
		t.Fatalf("la ruta final no es la esperada:\n  obtenida: %s\n  esperada: %s", ruta, esperada)
	}
	if _, err := os.Stat(ruta); err != nil {
		t.Fatalf("no se copió el archivo a Descargas: %v", err)
	}
}
