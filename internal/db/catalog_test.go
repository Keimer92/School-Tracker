package db_test

// Test del CRUD de CATÁLOGOS.
//
// Se ejercitan los comandos a través del despachador (`api.Service.Call`),
// igual que el frontend los invoca, sobre una base temporal sembrada.

import (
	"database/sql"
	"path/filepath"
	"testing"

	"schooltracker/internal/api"
	"schooltracker/internal/db"
)

// mustCallCatalog invoca un comando y falla el test si hay error.
func mustCallCatalog(t *testing.T, svc *api.Service, command string, args map[string]any) any {
	t.Helper()
	out, err := svc.Call(api.Request{Command: command, Args: args})
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return out
}

// mustCallCatalogID invoca un comando que devuelve un id.
func mustCallCatalogID(t *testing.T, svc *api.Service, command string, args map[string]any) int64 {
	t.Helper()
	out := mustCallCatalog(t, svc, command, args)
	id, ok := out.(int64)
	if !ok {
		t.Fatalf("%s: se esperaba un id (int64), se obtuvo %T (%v)", command, out, out)
	}
	return id
}

// setupCatalog abre una base temporal, la siembra y devuelve el despachador.
func setupCatalog(t *testing.T) (*api.Service, *sql.DB) {
	t.Helper()

	conn, err := db.Open(filepath.Join(t.TempDir(), "school.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}

	// El seed ya NO crea estudiantes (como el original en Rust): los tests que
	// necesitan uno lo insertan explícitamente.
	insertarEstudiantesDemo(t, conn)

	// Los handlers usan db.Default(): se les pasa la base temporal.
	db.SetDefaultConn(conn)

	return api.New(), conn
}

// queryID busca el id de una fila por su nombre.
func queryID(t *testing.T, conn *sql.DB, query string, args ...any) int64 {
	t.Helper()
	var id int64
	if err := conn.QueryRow(query, args...).Scan(&id); err != nil {
		t.Fatalf("consulta %q: %v", query, err)
	}
	return id
}

// execID ejecuta un INSERT y devuelve el id generado.
func execID(t *testing.T, conn *sql.DB, query string, args ...any) int64 {
	t.Helper()
	res, err := conn.Exec(query, args...)
	if err != nil {
		t.Fatalf("insert %q: %v", query, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("LastInsertId: %v", err)
	}
	return id
}

// ---------------------------------------------------------------------------
// 1. add_grado + update_grado (cualitativo) + delete_grado con su tombstone
// ---------------------------------------------------------------------------

func TestCatalogCRUDGrado(t *testing.T) {
	svc, conn := setupCatalog(t)

	// ── add ──────────────────────────────────────────────────────────────
	gradoID := mustCallCatalogID(t, svc, "add_grado", map[string]any{"nombre": "Grado de prueba"})

	var nombre string
	var cualitativo int64
	if err := conn.QueryRow(
		"SELECT nombre, cualitativo FROM grado WHERE id = ?", gradoID,
	).Scan(&nombre, &cualitativo); err != nil {
		t.Fatalf("leyendo el grado nuevo: %v", err)
	}
	if nombre != "Grado de prueba" {
		t.Fatalf("add_grado no guardó el nombre: %q", nombre)
	}
	if cualitativo != 0 {
		t.Fatalf("add_grado debería guardar cualitativo = 0, guardó %d", cualitativo)
	}

	// ── update (cualitativo) ─────────────────────────────────────────────
	mustCallCatalog(t, svc, "update_grado", map[string]any{
		"id":          gradoID,
		"nombre":      "Grado editado",
		"cualitativo": true,
	})

	if err := conn.QueryRow(
		"SELECT nombre, cualitativo FROM grado WHERE id = ?", gradoID,
	).Scan(&nombre, &cualitativo); err != nil {
		t.Fatalf("leyendo el grado editado: %v", err)
	}
	if nombre != "Grado editado" {
		t.Fatalf("update_grado no cambió el nombre: %q", nombre)
	}
	if cualitativo != 1 {
		t.Fatalf("update_grado debería guardar cualitativo = 1, guardó %d", cualitativo)
	}

	// ── delete (con tombstone) ───────────────────────────────────────────
	mustCallCatalog(t, svc, "delete_grado", map[string]any{"id": gradoID})

	var n int
	if err := conn.QueryRow("SELECT COUNT(*) FROM grado WHERE id = ?", gradoID).Scan(&n); err != nil {
		t.Fatalf("contando el grado borrado: %v", err)
	}
	if n != 0 {
		t.Fatalf("delete_grado no borró la fila")
	}

	// El tombstone va en `sync_pending_deletions` con el NOMBRE de la tabla.
	var tabla string
	var registroID int64
	if err := conn.QueryRow(
		"SELECT tabla, registro_id FROM sync_pending_deletions WHERE tabla = 'grado' AND registro_id = ?",
		gradoID,
	).Scan(&tabla, &registroID); err != nil {
		t.Fatalf("falta el tombstone del grado borrado: %v", err)
	}
	if tabla != "grado" || registroID != gradoID {
		t.Fatalf("tombstone incorrecto: %s/%d", tabla, registroID)
	}
}

// ---------------------------------------------------------------------------
// 2. set_active_ano deja SOLO uno activo
// ---------------------------------------------------------------------------

func TestCatalogSetActiveAno(t *testing.T) {
	svc, conn := setupCatalog(t)

	anoA := mustCallCatalogID(t, svc, "add_ano", map[string]any{"nombre": "2098"})
	anoB := mustCallCatalogID(t, svc, "add_ano", map[string]any{"nombre": "2099"})

	mustCallCatalog(t, svc, "set_active_ano", map[string]any{"id": anoA})

	var activos int
	if err := conn.QueryRow("SELECT COUNT(*) FROM ano_lectivo WHERE activo = 1").Scan(&activos); err != nil {
		t.Fatalf("contando años activos: %v", err)
	}
	if activos != 1 {
		t.Fatalf("set_active_ano debe dejar exactamente 1 año activo, hay %d", activos)
	}

	var activo int64
	if err := conn.QueryRow("SELECT activo FROM ano_lectivo WHERE id = ?", anoA).Scan(&activo); err != nil {
		t.Fatalf("leyendo el año activado: %v", err)
	}
	if activo != 1 {
		t.Fatalf("el año elegido no quedó activo")
	}
	if err := conn.QueryRow("SELECT activo FROM ano_lectivo WHERE id = ?", anoB).Scan(&activo); err != nil {
		t.Fatalf("leyendo el año desactivado: %v", err)
	}
	if activo != 0 {
		t.Fatalf("el otro año debería quedar inactivo")
	}

	// Cambiar de activo deja de nuevo un solo activo.
	mustCallCatalog(t, svc, "set_active_ano", map[string]any{"id": anoB})
	if err := conn.QueryRow("SELECT COUNT(*) FROM ano_lectivo WHERE activo = 1").Scan(&activos); err != nil {
		t.Fatalf("contando años activos: %v", err)
	}
	if activos != 1 {
		t.Fatalf("set_active_ano debe dejar exactamente 1 año activo, hay %d", activos)
	}
}

// ---------------------------------------------------------------------------
// 3. set_colegio_grado hace UPSERT y delete_colegio_grado deja tombstone
// ---------------------------------------------------------------------------

func TestCatalogColegioGrado(t *testing.T) {
	svc, conn := setupCatalog(t)

	colegioID := queryID(t, conn, "SELECT id FROM colegio LIMIT 1")
	gradoID := queryID(t, conn, "SELECT id FROM grado WHERE nombre = '1er grado'")

	// ── UPSERT: dos veces la misma relación NO duplica ───────────────────
	mustCallCatalog(t, svc, "set_colegio_grado", map[string]any{
		"colegioId":   colegioID,
		"gradoId":     gradoID,
		"activo":      true,
		"cualitativo": false,
	})
	mustCallCatalog(t, svc, "set_colegio_grado", map[string]any{
		"colegioId":   colegioID,
		"gradoId":     gradoID,
		"activo":      true,
		"cualitativo": true,
	})

	var n int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM colegio_grado WHERE colegio_id = ? AND grado_id = ?",
		colegioID, gradoID,
	).Scan(&n); err != nil {
		t.Fatalf("contando colegio_grado: %v", err)
	}
	if n != 1 {
		t.Fatalf("set_colegio_grado duplicó la relación: %d filas", n)
	}

	var cualitativo int64
	if err := conn.QueryRow(
		"SELECT cualitativo FROM colegio_grado WHERE colegio_id = ? AND grado_id = ?",
		colegioID, gradoID,
	).Scan(&cualitativo); err != nil {
		t.Fatalf("leyendo colegio_grado: %v", err)
	}
	if cualitativo != 1 {
		t.Fatalf("el UPSERT no actualizó cualitativo: %d", cualitativo)
	}

	// ── delete: borra + tombstone en sync_pending_deletions_colegio_grado ─
	mustCallCatalog(t, svc, "delete_colegio_grado", map[string]any{
		"colegioId": colegioID,
		"gradoId":   gradoID,
	})

	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM colegio_grado WHERE colegio_id = ? AND grado_id = ?",
		colegioID, gradoID,
	).Scan(&n); err != nil {
		t.Fatalf("contando colegio_grado: %v", err)
	}
	if n != 0 {
		t.Fatalf("delete_colegio_grado no borró la relación")
	}

	// El tombstone va en la tabla COMPUESTA, no en `sync_pending_deletions`.
	var tomb int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM sync_pending_deletions_colegio_grado WHERE colegio_id = ? AND grado_id = ?",
		colegioID, gradoID,
	).Scan(&tomb); err != nil {
		t.Fatalf("contando el tombstone de colegio_grado: %v", err)
	}
	if tomb != 1 {
		t.Fatalf("falta el tombstone en sync_pending_deletions_colegio_grado: %d", tomb)
	}

	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM sync_pending_deletions WHERE tabla = 'colegio_grado'",
	).Scan(&tomb); err != nil {
		t.Fatalf("contando tombstones indebidos: %v", err)
	}
	if tomb != 0 {
		t.Fatalf("el tombstone de colegio_grado no va en sync_pending_deletions (%d filas)", tomb)
	}
}

// ---------------------------------------------------------------------------
// 4. assign/unassign_subject_to_colegio con su tombstone
// ---------------------------------------------------------------------------

func TestCatalogSubjectColegio(t *testing.T) {
	svc, conn := setupCatalog(t)

	colegioID := queryID(t, conn, "SELECT id FROM colegio LIMIT 1")
	asignaturaID := queryID(t, conn, "SELECT id FROM asignatura LIMIT 1")

	mustCallCatalog(t, svc, "assign_subject_to_colegio", map[string]any{
		"colegioId":    colegioID,
		"asignaturaId": asignaturaID,
	})

	var n int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM colegio_asignatura WHERE colegio_id = ? AND asignatura_id = ?",
		colegioID, asignaturaID,
	).Scan(&n); err != nil {
		t.Fatalf("contando colegio_asignatura: %v", err)
	}
	if n != 1 {
		t.Fatalf("assign_subject_to_colegio no creó la relación: %d filas", n)
	}

	// ── unassign: borra + tombstone en sync_pending_deletions_colegio_asignatura
	mustCallCatalog(t, svc, "unassign_subject_from_colegio", map[string]any{
		"colegioId":    colegioID,
		"asignaturaId": asignaturaID,
	})

	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM colegio_asignatura WHERE colegio_id = ? AND asignatura_id = ?",
		colegioID, asignaturaID,
	).Scan(&n); err != nil {
		t.Fatalf("contando colegio_asignatura: %v", err)
	}
	if n != 0 {
		t.Fatalf("unassign_subject_from_colegio no borró la relación")
	}

	var tomb int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM sync_pending_deletions_colegio_asignatura WHERE colegio_id = ? AND asignatura_id = ?",
		colegioID, asignaturaID,
	).Scan(&tomb); err != nil {
		t.Fatalf("contando el tombstone de colegio_asignatura: %v", err)
	}
	if tomb != 1 {
		t.Fatalf("falta el tombstone en sync_pending_deletions_colegio_asignatura: %d", tomb)
	}

	// Reasignar limpia el tombstone previo (como en el original).
	mustCallCatalog(t, svc, "assign_subject_to_colegio", map[string]any{
		"colegioId":    colegioID,
		"asignaturaId": asignaturaID,
	})
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM sync_pending_deletions_colegio_asignatura WHERE colegio_id = ? AND asignatura_id = ?",
		colegioID, asignaturaID,
	).Scan(&tomb); err != nil {
		t.Fatalf("contando el tombstone de colegio_asignatura: %v", err)
	}
	if tomb != 0 {
		t.Fatalf("assign_subject_to_colegio debió limpiar el tombstone previo: %d", tomb)
	}
}

// ---------------------------------------------------------------------------
// 5. check_category_dependencies cuenta bien (con estudiantes y notas)
// ---------------------------------------------------------------------------

func TestCatalogCheckDependencies(t *testing.T) {
	svc, conn := setupCatalog(t)

	gradoID := queryID(t, conn, "SELECT id FROM grado WHERE nombre = '1er grado'")
	asignaturaID := queryID(t, conn, "SELECT id FROM asignatura LIMIT 1")
	corteID := queryID(t, conn, "SELECT id FROM corte_evaluativo LIMIT 1")
	anoID := queryID(t, conn, "SELECT id FROM ano_lectivo WHERE activo = 1")
	estudianteID := queryID(t, conn, "SELECT id FROM estudiante LIMIT 1")

	// Un indicador + un criterio (para poder colgar una nota).
	indID := execID(t, conn, `
		INSERT INTO indicador (grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden, descripcion)
		VALUES (?, ?, ?, ?, 1, 'Indicador de prueba')`,
		gradoID, asignaturaID, corteID, anoID)
	criterioID := execID(t, conn, `
		INSERT INTO criterio (indicador_id, orden, descripcion, puntaje_maximo)
		VALUES (?, 1, 'Criterio de prueba', 10)`, indID)

	if _, err := conn.Exec(
		"INSERT INTO nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id, valor) VALUES (?, ?, ?, ?, 8.5)",
		estudianteID, criterioID, corteID, asignaturaID,
	); err != nil {
		t.Fatalf("insertando nota: %v", err)
	}
	if _, err := conn.Exec(
		"INSERT INTO asistencia (estudiante_id, fecha, estado) VALUES (?, '2026-01-05', 'P')",
		estudianteID,
	); err != nil {
		t.Fatalf("insertando asistencia: %v", err)
	}

	// ── grado ────────────────────────────────────────────────────────────
	res := mustCallCatalog(t, svc, "check_category_dependencies", map[string]any{
		"table": "grado",
		"id":    gradoID,
	}).(db.DeleteCheckResponse)

	// La semilla mete 3 estudiantes de demostración en 1er grado.
	if res.StudentCount != 3 {
		t.Fatalf("studentCount de grado: %d (se esperaba 3)", res.StudentCount)
	}
	if res.NoteCount != 1 {
		t.Fatalf("noteCount de grado: %d (se esperaba 1)", res.NoteCount)
	}
	if res.AttendanceCount != 1 {
		t.Fatalf("attendanceCount de grado: %d (se esperaba 1)", res.AttendanceCount)
	}
	if !res.HasStudents || !res.HasNotes || !res.HasAttendance {
		t.Fatalf("los flags has* de grado quedaron mal: %+v", res)
	}
	// La semilla crea el producto cartesiano grado × asignatura.
	if !res.HasGrades {
		t.Fatalf("hasGrades de grado debería ser true (hay grado_asignatura)")
	}

	// ── asignatura ───────────────────────────────────────────────────────
	resAsig := mustCallCatalog(t, svc, "check_category_dependencies", map[string]any{
		"table": "asignatura",
		"id":    asignaturaID,
	}).(db.DeleteCheckResponse)

	if resAsig.NoteCount != 1 {
		t.Fatalf("noteCount de asignatura: %d (se esperaba 1)", resAsig.NoteCount)
	}
	if resAsig.StudentCount != 0 {
		t.Fatalf("studentCount de asignatura: %d (se esperaba 0)", resAsig.StudentCount)
	}
	if !resAsig.HasGrades {
		t.Fatalf("hasGrades de asignatura debería ser true (hay grado_asignatura)")
	}
	// La semilla asigna las asignaturas a los colegios existentes: eso no
	// bloquea el borrado, pero se informa (hasLinks) para que la confirmación
	// avise de que la asignatura saldrá de esos colegios.
	if !resAsig.HasLinks || resAsig.LinkCount == 0 {
		t.Fatalf("hasLinks/linkCount de asignatura quedaron mal: %+v", resAsig)
	}

	// ── corte_evaluativo: cuenta notas por corte ─────────────────────────
	resCorte := mustCallCatalog(t, svc, "check_category_dependencies", map[string]any{
		"table": "corte_evaluativo",
		"id":    corteID,
	}).(db.DeleteCheckResponse)

	if resCorte.NoteCount != 1 {
		t.Fatalf("noteCount de corte_evaluativo: %d (se esperaba 1)", resCorte.NoteCount)
	}
	if resCorte.HasStudents {
		t.Fatalf("corte_evaluativo no debe contar estudiantes")
	}

	// ── tabla desconocida ────────────────────────────────────────────────
	if _, err := svc.Call(api.Request{
		Command: "check_category_dependencies",
		Args:    map[string]any{"table": "inventada", "id": 1},
	}); err == nil {
		t.Fatalf("una tabla desconocida debería dar error")
	}
}

// ---------------------------------------------------------------------------
// Todos los comandos del CRUD de catálogos están registrados
// ---------------------------------------------------------------------------

func TestCatalogComandosRegistrados(t *testing.T) {
	svc, _ := setupCatalog(t)

	registrados := map[string]bool{}
	for _, c := range svc.Commands() {
		registrados[c] = true
	}

	esperados := []string{
		// A. CRUD simple
		"add_asignatura", "update_asignatura", "delete_asignatura",
		"add_grado", "update_grado", "delete_grado",
		"add_seccion", "update_seccion", "delete_seccion",
		// B. CRUD con `activo`
		"add_ano", "update_ano", "delete_ano", "set_active_ano",
		"add_corte", "update_corte", "delete_corte", "set_active_corte",
		// C. colegio
		"add_colegio", "update_colegio", "delete_colegio", "update_colegio_order",
		// D. relaciones
		"set_colegio_grado", "delete_colegio_grado",
		"assign_subject_to_colegio", "unassign_subject_from_colegio",
		"assign_all_subjects_to_colegio", "unassign_all_subjects_from_colegio",
		"assign_subject_to_grade", "unassign_subject_from_grade",
		"assign_all_subjects_to_grade", "unassign_all_subjects_from_grade",
		// E. dependencias
		"check_category_dependencies", "delete_category_force", "delete_category_force_batch",
	}

	for _, c := range esperados {
		if !registrados[c] {
			t.Errorf("el comando %q no está registrado", c)
		}
	}
}

// ---------------------------------------------------------------------------
// Extra: orden de colegios y borrado forzado
// ---------------------------------------------------------------------------

func TestCatalogColegioOrder(t *testing.T) {
	svc, conn := setupCatalog(t)

	colegioA := mustCallCatalogID(t, svc, "add_colegio", map[string]any{"nombre": "Colegio A"})
	colegioB := mustCallCatalogID(t, svc, "add_colegio", map[string]any{"nombre": "Colegio B"})

	// El frontend manda un array de ids sueltos.
	mustCallCatalog(t, svc, "update_colegio_order", map[string]any{
		"items": []any{colegioB, colegioA},
	})

	var ordenB, ordenA int64
	if err := conn.QueryRow("SELECT orden FROM colegio WHERE id = ?", colegioB).Scan(&ordenB); err != nil {
		t.Fatalf("leyendo orden: %v", err)
	}
	if err := conn.QueryRow("SELECT orden FROM colegio WHERE id = ?", colegioA).Scan(&ordenA); err != nil {
		t.Fatalf("leyendo orden: %v", err)
	}
	if ordenB != 0 || ordenA != 1 {
		t.Fatalf("orden incorrecto: B=%d A=%d (se esperaba 0 y 1)", ordenB, ordenA)
	}

	// Y también acepta objetos con `id` (la forma del Rust: Vec<CategoryItem>).
	mustCallCatalog(t, svc, "update_colegio_order", map[string]any{
		"items": []any{
			map[string]any{"id": colegioA},
			map[string]any{"id": colegioB},
		},
	})
	if err := conn.QueryRow("SELECT orden FROM colegio WHERE id = ?", colegioA).Scan(&ordenA); err != nil {
		t.Fatalf("leyendo orden: %v", err)
	}
	if err := conn.QueryRow("SELECT orden FROM colegio WHERE id = ?", colegioB).Scan(&ordenB); err != nil {
		t.Fatalf("leyendo orden: %v", err)
	}
	if ordenA != 0 || ordenB != 1 {
		t.Fatalf("orden incorrecto con objetos: A=%d B=%d (se esperaba 0 y 1)", ordenA, ordenB)
	}
}

func TestCatalogDeleteForce(t *testing.T) {
	svc, conn := setupCatalog(t)

	gradoID := queryID(t, conn, "SELECT id FROM grado WHERE nombre = '1er grado'")
	asignaturaID := queryID(t, conn, "SELECT id FROM asignatura LIMIT 1")
	estudianteID := queryID(t, conn, "SELECT id FROM estudiante LIMIT 1")
	colegioID := queryID(t, conn, "SELECT id FROM colegio LIMIT 1")
	corteID := queryID(t, conn, "SELECT id FROM corte_evaluativo LIMIT 1")

	// Un indicador + criterio + nota + asistencia, para que el borrado forzado
	// tenga dependencias que limpiar.
	indID := execID(t, conn, `
		INSERT INTO indicador (grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden, descripcion)
		VALUES (?, ?, ?, (SELECT id FROM ano_lectivo WHERE activo = 1), 1, 'Indicador de prueba')`,
		gradoID, asignaturaID, corteID)
	criterioID := execID(t, conn, `
		INSERT INTO criterio (indicador_id, orden, descripcion, puntaje_maximo)
		VALUES (?, 1, 'Criterio de prueba', 10)`, indID)

	if _, err := conn.Exec(
		"INSERT INTO nota (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id, valor) VALUES (?, ?, ?, ?, 8.5)",
		estudianteID, criterioID, corteID, asignaturaID,
	); err != nil {
		t.Fatalf("insertando nota: %v", err)
	}
	if _, err := conn.Exec(
		"INSERT INTO asistencia (estudiante_id, fecha, estado) VALUES (?, '2026-01-05', 'P')",
		estudianteID,
	); err != nil {
		t.Fatalf("insertando asistencia: %v", err)
	}

	mustCallCatalog(t, svc, "delete_category_force", map[string]any{
		"table": "grado",
		"id":    gradoID,
	})

	var n int
	if err := conn.QueryRow("SELECT COUNT(*) FROM grado WHERE id = ?", gradoID).Scan(&n); err != nil {
		t.Fatalf("contando el grado: %v", err)
	}
	if n != 0 {
		t.Fatalf("delete_category_force no borró el grado")
	}

	// Tombstone de la entidad principal.
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM sync_pending_deletions WHERE tabla = 'grado' AND registro_id = ?", gradoID,
	).Scan(&n); err != nil {
		t.Fatalf("contando tombstones: %v", err)
	}
	if n != 1 {
		t.Fatalf("falta el tombstone del grado: %d", n)
	}

	// Tombstones de las dependencias: notas, asistencias y estudiantes.
	for _, q := range []string{
		"SELECT COUNT(*) FROM sync_pending_deletions_nota",
		"SELECT COUNT(*) FROM sync_pending_deletions_asistencia",
		// El estudiante se tombstonea por su CODIGO (clave de negocio), no
		// por su id local: los ids divergen entre dispositivos.
		"SELECT COUNT(*) FROM sync_pending_deletions_estudiante",
		"SELECT COUNT(*) FROM sync_pending_deletions WHERE tabla = 'indicador'",
	} {
		if err := conn.QueryRow(q).Scan(&n); err != nil {
			t.Fatalf("consulta %q: %v", q, err)
		}
		if n == 0 {
			t.Fatalf("falta el tombstone de dependencia (%q)", q)
		}
	}

	// Las notas y asistencias del estudiante se borraron.
	if err := conn.QueryRow("SELECT COUNT(*) FROM nota").Scan(&n); err != nil {
		t.Fatalf("contando notas: %v", err)
	}
	if n != 0 {
		t.Fatalf("delete_category_force no borró las notas en cascada: %d", n)
	}
	if err := conn.QueryRow("SELECT COUNT(*) FROM asistencia").Scan(&n); err != nil {
		t.Fatalf("contando asistencias: %v", err)
	}
	if n != 0 {
		t.Fatalf("delete_category_force no borró las asistencias en cascada: %d", n)
	}

	// `colegio_grado` no puede quedar apuntando a un grado que ya no existe, y
	// la relación se borra con su tombstone (la purga de huérfanas no cubre
	// este caso: solo miraba `colegio_id`).
	if err := conn.QueryRow("SELECT COUNT(*) FROM colegio_grado WHERE grado_id = ?", gradoID).Scan(&n); err != nil {
		t.Fatalf("contando colegio_grado: %v", err)
	}
	if n != 0 {
		t.Fatalf("delete_category_force dejó %d filas huérfanas en colegio_grado", n)
	}
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM sync_pending_deletions_colegio_grado WHERE grado_id = ?", gradoID,
	).Scan(&n); err != nil {
		t.Fatalf("contando el tombstone de colegio_grado: %v", err)
	}
	if n == 0 {
		t.Fatalf("falta el tombstone en sync_pending_deletions_colegio_grado")
	}

	_ = colegioID // (el colegio sigue existiendo: sólo se borró el grado)
}

// Borrar una SECCIÓN no debe dejar huérfanas las tablas de configuración que
// la apuntan (`dia_sin_clases` e `indicador_colegio_seccion_activo`). Esas dos
// tablas no tienen tombstone en el protocolo, así que la limpieza es local.
func TestCatalogDeleteForceSeccion(t *testing.T) {
	svc, conn := setupCatalog(t)

	seccionID := queryID(t, conn, "SELECT id FROM seccion LIMIT 1")
	colegioID := queryID(t, conn, "SELECT id FROM colegio LIMIT 1")
	gradoID := queryID(t, conn, "SELECT id FROM grado LIMIT 1")
	asignaturaID := queryID(t, conn, "SELECT id FROM asignatura LIMIT 1")
	corteID := queryID(t, conn, "SELECT id FROM corte_evaluativo LIMIT 1")

	indID := execID(t, conn, `
		INSERT INTO indicador (grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden, descripcion)
		VALUES (?, ?, ?, (SELECT id FROM ano_lectivo WHERE activo = 1), 1, 'Indicador de prueba')`,
		gradoID, asignaturaID, corteID)

	if _, err := conn.Exec(`
		INSERT INTO dia_sin_clases (colegio_id, grado_id, seccion_id, fecha, descripcion)
		VALUES (?, ?, ?, '2026-03-02', 'Día de prueba')`,
		colegioID, gradoID, seccionID,
	); err != nil {
		t.Fatalf("insertando dia_sin_clases: %v", err)
	}
	if _, err := conn.Exec(`
		INSERT INTO indicador_colegio_seccion_activo (colegio_id, seccion_id, indicador_id, activo)
		VALUES (?, ?, ?, 1)`,
		colegioID, seccionID, indID,
	); err != nil {
		t.Fatalf("insertando indicador_colegio_seccion_activo: %v", err)
	}

	mustCallCatalog(t, svc, "delete_category_force", map[string]any{
		"table": "seccion",
		"id":    seccionID,
	})

	var n int
	for _, caso := range []struct {
		nombre string
		query  string
	}{
		{"la sección", "SELECT COUNT(*) FROM seccion WHERE id = ?"},
		{"los días sin clases", "SELECT COUNT(*) FROM dia_sin_clases WHERE seccion_id = ?"},
		{"las activaciones por sección", "SELECT COUNT(*) FROM indicador_colegio_seccion_activo WHERE seccion_id = ?"},
	} {
		if err := conn.QueryRow(caso.query, seccionID).Scan(&n); err != nil {
			t.Fatalf("contando %s: %v", caso.nombre, err)
		}
		if n != 0 {
			t.Fatalf("delete_category_force dejó %d filas de %s", n, caso.nombre)
		}
	}

	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM sync_pending_deletions WHERE tabla = 'seccion' AND registro_id = ?", seccionID,
	).Scan(&n); err != nil {
		t.Fatalf("contando tombstones: %v", err)
	}
	if n != 1 {
		t.Fatalf("falta el tombstone de la sección: %d", n)
	}

	// El indicador sigue existiendo: sólo se borró su activación por sección.
	if err := conn.QueryRow("SELECT COUNT(*) FROM indicador WHERE id = ?", indID).Scan(&n); err != nil {
		t.Fatalf("contando el indicador: %v", err)
	}
	if n != 1 {
		t.Fatalf("se borró el indicador por error: %d", n)
	}
}
