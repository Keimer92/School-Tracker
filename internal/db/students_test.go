package db_test

// Test de los comandos de ALUMNOS (alta, edición, retiro lógico,
// reactivación y promoción).
//
// Verifica el comportamiento a través del despachador (`api.Service.Call`),
// igual que el frontend los invoca.

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"schooltracker/internal/api"
	"schooltracker/internal/db"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// alumnosSetup arma una base temporal con la semilla y devuelve el servicio
// y los ids de catálogo que hacen falta.
func alumnosSetup(t *testing.T) (*api.Service, *sql.DB) {
	t.Helper()

	conn, err := db.Open(filepath.Join(t.TempDir(), "school.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	if err := db.SeedCatalogoPorDefecto(conn); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}

	// Los handlers usan db.Default(): se les pasa la base temporal.
	db.SetDefaultConn(conn)

	return api.New(), conn
}

// alumnosID busca el id de un catálogo por su nombre.
func alumnosID(t *testing.T, conn *sql.DB, query string, args ...any) int64 {
	t.Helper()
	var id int64
	if err := conn.QueryRow(query, args...).Scan(&id); err != nil {
		t.Fatalf("consulta %q: %v", query, err)
	}
	return id
}

// alumnosCall llama a un comando y falla el test si hay error.
func alumnosCall(t *testing.T, svc *api.Service, command string, args map[string]any) any {
	t.Helper()
	out, err := svc.Call(api.Request{Command: command, Args: args})
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return out
}

// alumnosPending llama a `get_promotion_pending`: la cuenta que alimenta el
// aviso de promoción (solo lo que se puede promover de verdad).
func alumnosPending(t *testing.T, svc *api.Service, from, to int64) int64 {
	t.Helper()
	out := alumnosCall(t, svc, "get_promotion_pending", map[string]any{
		"fromAnoId": from, "toAnoId": to,
	})
	n, ok := out.(int64)
	if !ok {
		t.Fatalf("get_promotion_pending devolvió %T", out)
	}
	return n
}

// alumnosJSON serializa la respuesta del comando.
func alumnosJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(raw)
}

// alumnoNuevo crea un alumno con el comando `add_student` y devuelve su id.
func alumnoNuevo(t *testing.T, svc *api.Service, codigo, nombre string, anoID, gradoID, seccionID, colegioID int64, foto *string) int64 {
	t.Helper()
	out := alumnosCall(t, svc, "add_student", map[string]any{
		"student": map[string]any{
			"nombre":       nombre,
			"codigo":       codigo,
			"sexo":         "M",
			"anoLectivoId": anoID,
			"gradoId":      gradoID,
			"seccionId":    seccionID,
			"colegioId":    colegioID,
			"foto":         foto,
		},
	})
	id, ok := out.(int64)
	if !ok {
		t.Fatalf("add_student devolvió %T, se esperaba int64", out)
	}
	return id
}

// ---------------------------------------------------------------------------
// 1. Alta y edición
// ---------------------------------------------------------------------------

func TestAlumnosAddUpdate(t *testing.T) {
	svc, conn := alumnosSetup(t)

	anoID := alumnosID(t, conn, "SELECT id FROM ano_lectivo WHERE nombre = '2026'")
	gradoID := alumnosID(t, conn, "SELECT id FROM grado WHERE nombre = '1er grado'")
	seccionID := alumnosID(t, conn, "SELECT id FROM seccion WHERE nombre = 'A'")
	colegioID := alumnosID(t, conn, "SELECT id FROM colegio WHERE nombre = ?", db.DefaultColegio)

	foto := "data:image/png;base64,AAAA"
	id := alumnoNuevo(t, svc, "ALU-001", "Alumno Uno", anoID, gradoID, seccionID, colegioID, &foto)
	if id == 0 {
		t.Fatal("add_student no devolvió id")
	}

	// El alumno existe con su foto.
	var (
		nombre string
		fot    sql.NullString
	)
	if err := conn.QueryRow("SELECT nombre, foto FROM estudiante WHERE id = ?", id).Scan(&nombre, &fot); err != nil {
		t.Fatalf("leyendo el alumno: %v", err)
	}
	if nombre != "Alumno Uno" || !fot.Valid || fot.String != foto {
		t.Fatalf("alta incorrecta: nombre=%q foto=%v", nombre, fot)
	}

	// Edición: cambia nombre, grado y foto.
	nuevaFoto := "data:image/png;base64,BBBB"
	alumnosCall(t, svc, "update_student", map[string]any{
		"student": map[string]any{
			"id":           id,
			"nombre":       "Alumno Uno Editado",
			"codigo":       "ALU-001",
			"sexo":         "F",
			"anoLectivoId": anoID,
			"gradoId":      gradoID,
			"seccionId":    seccionID,
			"colegioId":    colegioID,
			"foto":         nuevaFoto,
		},
	})

	var (
		sexo string
	)
	if err := conn.QueryRow("SELECT nombre, sexo, foto FROM estudiante WHERE id = ?", id).Scan(&nombre, &sexo, &fot); err != nil {
		t.Fatalf("leyendo el alumno editado: %v", err)
	}
	if nombre != "Alumno Uno Editado" || sexo != "F" || fot.String != nuevaFoto {
		t.Fatalf("edición incorrecta: nombre=%q sexo=%q foto=%q", nombre, sexo, fot.String)
	}
}

// ---------------------------------------------------------------------------
// 2. El retiro es LÓGICO: la fila sigue, pero desaparece de la lista
// ---------------------------------------------------------------------------

func TestAlumnosRetiroLogicoYReactivacion(t *testing.T) {
	svc, conn := alumnosSetup(t)

	anoID := alumnosID(t, conn, "SELECT id FROM ano_lectivo WHERE nombre = '2026'")
	gradoID := alumnosID(t, conn, "SELECT id FROM grado WHERE nombre = '1er grado'")
	seccionID := alumnosID(t, conn, "SELECT id FROM seccion WHERE nombre = 'A'")
	colegioID := alumnosID(t, conn, "SELECT id FROM colegio WHERE nombre = ?", db.DefaultColegio)

	id := alumnoNuevo(t, svc, "ALU-100", "Alumno Retirable", anoID, gradoID, seccionID, colegioID, nil)

	// Un par de notas y asistencias para medir el impacto.
	asignaturaID := alumnosID(t, conn, "SELECT id FROM asignatura LIMIT 1")
	corteID := alumnosID(t, conn, "SELECT id FROM corte_evaluativo LIMIT 1")
	indID, err := conn.Exec(
		"INSERT INTO indicador (grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden, descripcion) "+
			"VALUES (?, ?, ?, ?, 1, 'Indicador test')",
		gradoID, asignaturaID, corteID, anoID,
	)
	if err != nil {
		t.Fatalf("insertando indicador: %v", err)
	}
	indLast, _ := indID.LastInsertId()
	critID, err := conn.Exec(
		"INSERT INTO criterio (indicador_id, orden, descripcion, puntaje_maximo) VALUES (?, 1, 'Criterio test', 100)",
		indLast,
	)
	if err != nil {
		t.Fatalf("insertando criterio: %v", err)
	}
	critLast, _ := critID.LastInsertId()
	crit2ID, err := conn.Exec(
		"INSERT INTO criterio (indicador_id, orden, descripcion, puntaje_maximo) VALUES (?, 2, 'Criterio test 2', 100)",
		indLast,
	)
	if err != nil {
		t.Fatalf("insertando criterio 2: %v", err)
	}
	crit2Last, _ := crit2ID.LastInsertId()

	for i, c := range []int64{critLast, crit2Last} {
		valor := 80.0 + float64(i)*10
		if _, err := conn.Exec(
			"INSERT INTO nota (estudiante_id, criterio_id, valor, corte_evaluativo_id, asignatura_id) VALUES (?, ?, ?, ?, ?)",
			id, c, valor, corteID, asignaturaID,
		); err != nil {
			t.Fatalf("insertando nota %d: %v", i, err)
		}
	}
	for _, fecha := range []string{"2026-01-05", "2026-01-06"} {
		if _, err := conn.Exec(
			"INSERT INTO asistencia (estudiante_id, fecha, estado) VALUES (?, ?, 'P')",
			id, fecha,
		); err != nil {
			t.Fatalf("insertando asistencia %q: %v", fecha, err)
		}
	}

	// ── Impacto: 2 notas y 2 asistencias ───────────────────────────────────
	impacto := alumnosCall(t, svc, "get_student_impact", map[string]any{"studentId": id})
	impactoJSON := alumnosJSON(t, impacto)
	if impactoJSON != `{"totalNotas":2,"totalAsistencias":2}` {
		t.Fatalf("get_student_impact devolvió %s", impactoJSON)
	}

	// ── Retiro ─────────────────────────────────────────────────────────────
	alumnosCall(t, svc, "delete_student", map[string]any{"id": id, "motivo": "se mudó de ciudad"})

	// La fila SIGUE en `estudiante` (la baja es lógica).
	var n int
	if err := conn.QueryRow("SELECT COUNT(*) FROM estudiante WHERE id = ?", id).Scan(&n); err != nil {
		t.Fatalf("contando el estudiante: %v", err)
	}
	if n != 1 {
		t.Fatalf("delete_student borró la fila de `estudiante` (%d filas): la baja debe ser LÓGICA", n)
	}

	// ...pero desaparece de `get_students` (vista `estudiante_activo`).
	activos := alumnosJSON(t, alumnosCall(t, svc, "get_students", nil))
	if contiene(activos, "ALU-100") {
		t.Fatalf("el alumno retirado sigue apareciendo en get_students: %s", activos)
	}

	// Y aparece en la lista de retirados, con fecha de retiro y motivo.
	retirados := alumnosCall(t, svc, "get_estudiantes_retirados", map[string]any{
		"anoLectivoId": anoID,
		"colegioId":    colegioID,
		"gradoId":      gradoID,
		"seccionId":    seccionID,
		"sexo":         "M",
	})
	retiradosJSON := alumnosJSON(t, retirados)
	if !contiene(retiradosJSON, "ALU-100") {
		t.Fatalf("el alumno retirado no aparece en get_estudiantes_retirados: %s", retiradosJSON)
	}
	if !contiene(retiradosJSON, `"fecha_retiro":"`) {
		t.Fatalf("get_estudiantes_retirados no trae `fecha_retiro`: %s", retiradosJSON)
	}
	if !contiene(retiradosJSON, `"motivo_retiro":"se mudó de ciudad"`) {
		t.Fatalf("get_estudiantes_retirados no trae el motivo: %s", retiradosJSON)
	}

	// Las notas y asistencias NO se tocan con el retiro.
	if err := conn.QueryRow("SELECT COUNT(*) FROM nota WHERE estudiante_id = ?", id).Scan(&n); err != nil {
		t.Fatalf("contando notas: %v", err)
	}
	if n != 2 {
		t.Fatalf("el retiro borró notas (%d)", n)
	}

	// ── Reactivación ───────────────────────────────────────────────────────
	alumnosCall(t, svc, "reactivar_estudiante", map[string]any{"id": id})

	activos = alumnosJSON(t, alumnosCall(t, svc, "get_students", nil))
	if !contiene(activos, "ALU-100") {
		t.Fatalf("el alumno reactivado no vuelve a get_students: %s", activos)
	}
	retirados = alumnosJSON(t, alumnosCall(t, svc, "get_estudiantes_retirados", nil))
	if contiene(retirados.(string), "ALU-100") {
		t.Fatalf("el alumno reactivado sigue en la lista de retirados: %s", retirados)
	}

	// Reactivar a uno que NO está retirado es un error (como en el original).
	if _, err := svc.Call(api.Request{Command: "reactivar_estudiante", Args: map[string]any{"id": id}}); err == nil {
		t.Fatal("reactivar_estudiante de un alumno activo debería fallar")
	}

	// ── Retiro y reactivación masivos ───────────────────────────────────────
	id2 := alumnoNuevo(t, svc, "ALU-101", "Alumno Masivo", anoID, gradoID, seccionID, colegioID, nil)
	id3 := alumnoNuevo(t, svc, "ALU-102", "Alumno Masivo 2", anoID, gradoID, seccionID, colegioID, nil)
	alumnosCall(t, svc, "delete_student_batch", map[string]any{"ids": []int64{id2, id3}})

	retirados = alumnosJSON(t, alumnosCall(t, svc, "get_estudiantes_retirados", nil))
	if !contiene(retirados.(string), "ALU-101") || !contiene(retirados.(string), "ALU-102") {
		t.Fatalf("delete_student_batch no retiró a los dos: %s", retirados)
	}

	cuantos := alumnosCall(t, svc, "reactivar_estudiantes_batch", map[string]any{"ids": []int64{id2, id3}})
	if cuantos != int64(2) {
		t.Fatalf("reactivar_estudiantes_batch devolvió %v, se esperaba 2", cuantos)
	}
}

// ---------------------------------------------------------------------------
// 3. Promoción
// ---------------------------------------------------------------------------

func TestAlumnosPromocion(t *testing.T) {
	svc, conn := alumnosSetup(t)

	// Los alumnos de demostración estorban para contar: se van.
	if _, err := conn.Exec("DELETE FROM estudiante WHERE codigo LIKE 'DEMO-%'"); err != nil {
		t.Fatalf("borrando los alumnos de demostración: %v", err)
	}

	ano2026 := alumnosID(t, conn, "SELECT id FROM ano_lectivo WHERE nombre = '2026'")
	ano2027 := alumnosID(t, conn, "SELECT id FROM ano_lectivo WHERE nombre = '2027'")
	grado1 := alumnosID(t, conn, "SELECT id FROM grado WHERE nombre = '1er grado'")
	grado2 := alumnosID(t, conn, "SELECT id FROM grado WHERE nombre = '2do grado'")
	grado6 := alumnosID(t, conn, "SELECT id FROM grado WHERE nombre = '6to grado'")
	grado7 := alumnosID(t, conn, "SELECT id FROM grado WHERE nombre = '7mo grado'")
	grado11 := alumnosID(t, conn, "SELECT id FROM grado WHERE nombre = '11mo grado'")
	seccionID := alumnosID(t, conn, "SELECT id FROM seccion WHERE nombre = 'A'")
	colegioPrim := alumnosID(t, conn, "SELECT id FROM colegio WHERE nombre = ?", db.DefaultColegio)

	// Dos colegios de tipo Secundaria (obligatorio para el caso pendiente).
	for _, nombre := range []string{"Secundaria Uno", "Secundaria Dos"} {
		if _, err := conn.Exec(
			"INSERT INTO colegio (nombre, activo, cualitativo, orden, tipo) VALUES (?, 1, 0, 2, 'Secundaria')",
			nombre,
		); err != nil {
			t.Fatalf("insertando colegio %q: %v", nombre, err)
		}
	}
	sec1 := alumnosID(t, conn, "SELECT id FROM colegio WHERE nombre = 'Secundaria Uno'")

	// ── Alumnos ────────────────────────────────────────────────────────────
	alumno1 := alumnoNuevo(t, svc, "PROM-001", "Alumno Primero", ano2026, grado1, seccionID, colegioPrim, nil)
	// El de 11mo grado: no tiene grado siguiente, así que queda graduado.
	alumnoNuevo(t, svc, "PROM-002", "Alumno Onceavo", ano2026, grado11, seccionID, colegioPrim, nil)
	alumno6 := alumnoNuevo(t, svc, "PROM-003", "Alumno Sexto", ano2026, grado6, seccionID, colegioPrim, nil)

	// Una nota y una asistencia del alumno de 1er grado.
	asignaturaID := alumnosID(t, conn, "SELECT id FROM asignatura LIMIT 1")
	corteID := alumnosID(t, conn, "SELECT id FROM corte_evaluativo LIMIT 1")
	indID, err := conn.Exec(
		"INSERT INTO indicador (grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden, descripcion) "+
			"VALUES (?, ?, ?, ?, 1, 'Indicador promo')",
		grado1, asignaturaID, corteID, ano2026,
	)
	if err != nil {
		t.Fatalf("insertando indicador: %v", err)
	}
	indLast, _ := indID.LastInsertId()
	critID, err := conn.Exec(
		"INSERT INTO criterio (indicador_id, orden, descripcion, puntaje_maximo) VALUES (?, 1, 'Criterio promo', 100)",
		indLast,
	)
	if err != nil {
		t.Fatalf("insertando criterio: %v", err)
	}
	critLast, _ := critID.LastInsertId()
	if _, err := conn.Exec(
		"INSERT INTO nota (estudiante_id, criterio_id, valor, corte_evaluativo_id, asignatura_id) VALUES (?, ?, 95, ?, ?)",
		alumno1, critLast, corteID, asignaturaID,
	); err != nil {
		t.Fatalf("insertando nota: %v", err)
	}
	if _, err := conn.Exec(
		"INSERT INTO asistencia (estudiante_id, fecha, estado) VALUES (?, '2026-01-05', 'P')",
		alumno1,
	); err != nil {
		t.Fatalf("insertando asistencia: %v", err)
	}

	// ── Primera promoción: sin destino elegido ─────────────────────────────
	res := alumnosCall(t, svc, "promote_students", map[string]any{
		"fromAnoId": ano2026,
		"toAnoId":   ano2027,
	})
	promo, ok := res.(*db.PromoteResult)
	if !ok {
		t.Fatalf("promote_students devolvió %T", res)
	}
	if promo.Promoted != 1 {
		t.Fatalf("promoted = %d, se esperaba 1 (el de 1er grado)", promo.Promoted)
	}
	if promo.Graduated != 1 {
		t.Fatalf("graduated = %d, se esperaba 1 (el de 11mo grado)", promo.Graduated)
	}
	if len(promo.PendingSixthGraders) != 1 {
		t.Fatalf("pendingSixthGraders = %d, se esperaba 1", len(promo.PendingSixthGraders))
	}
	pendiente := promo.PendingSixthGraders[0]
	if pendiente.EstudianteID != alumno6 || pendiente.ColegioOrigenID != colegioPrim {
		t.Fatalf("pendingSixthGraders inesperado: %+v", pendiente)
	}
	if pendiente.ColegioOrigenNombre != db.DefaultColegio {
		t.Fatalf("pendingSixthGraders sin nombre de colegio de origen: %+v", pendiente)
	}

	// El aviso cuenta SOLO lo que se puede promover: el 6to pendiente sí, el
	// de 11mo (graduado, sin grado siguiente) no. Si contara al graduado, el
	// aviso no desaparecería nunca.
	if n := alumnosPending(t, svc, ano2026, ano2027); n != 1 {
		t.Fatalf("pendientes 2026→2027 = %d, se esperaba 1 (el de 11mo no cuenta)", n)
	}

	// La matrícula de 1er grado SE CONSERVA en 2026 con sus notas y
	// asistencias: es el historial que el libro de notas del año anterior
	// necesita para seguir mostrando al alumno.
	var (
		idOrigen int64
		nNotas   int
		nAsist   int
		n        int
	)
	if err := conn.QueryRow(
		"SELECT id FROM estudiante WHERE codigo_base = 'PROM-001' AND ano_lectivo_id = ?", ano2026,
	).Scan(&idOrigen); err != nil {
		t.Fatalf("la matrícula de 2026 desapareció con la promoción: %v", err)
	}
	if err := conn.QueryRow("SELECT COUNT(*) FROM nota WHERE estudiante_id = ?", idOrigen).Scan(&nNotas); err != nil {
		t.Fatalf("contando notas de 2026: %v", err)
	}
	if err := conn.QueryRow("SELECT COUNT(*) FROM asistencia WHERE estudiante_id = ?", idOrigen).Scan(&nAsist); err != nil {
		t.Fatalf("contando asistencias de 2026: %v", err)
	}
	if nNotas != 1 || nAsist != 1 {
		t.Fatalf("la promoción perdió los registros de 2026: %d notas, %d asistencias", nNotas, nAsist)
	}

	// La matrícula nueva quedó en 2027/2do grado: mismo código visible,
	// identidad propia (`<base>@<año>`) y sin notas copiadas (las de 1er grado
	// pertenecen a los criterios de 1er grado).
	var (
		gradoPromo  int64
		codigoPromo string
		basePromo   string
		idPromo     int64
	)
	if err := conn.QueryRow(
		"SELECT id, grado_id, codigo, codigo_base FROM estudiante WHERE codigo_base = 'PROM-001' AND ano_lectivo_id = ?", ano2027,
	).Scan(&idPromo, &gradoPromo, &codigoPromo, &basePromo); err != nil {
		t.Fatalf("no hay matrícula de 2027 para el alumno promovido: %v", err)
	}
	if gradoPromo != grado2 {
		t.Fatalf("el alumno promovido no quedó en 2do grado: %d", gradoPromo)
	}
	if basePromo != "PROM-001" || codigoPromo != "PROM-001@2027" {
		t.Fatalf("códigos inesperados en la matrícula nueva: base=%q codigo=%q", basePromo, codigoPromo)
	}
	if err := conn.QueryRow("SELECT COUNT(*) FROM nota WHERE estudiante_id = ?", idPromo).Scan(&n); err != nil {
		t.Fatalf("contando notas de la matrícula nueva: %v", err)
	}
	if n != 0 {
		t.Fatalf("la matrícula nueva no debe copiar notas (%d)", n)
	}

	// El de 11mo grado sigue en 2026 (quedó graduado), sin matrícula nueva.
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM estudiante WHERE codigo_base = 'PROM-002' AND ano_lectivo_id = ? AND grado_id = ?",
		ano2026, grado11,
	).Scan(&n); err != nil {
		t.Fatalf("contando al alumno de 11mo: %v", err)
	}
	if n != 1 {
		t.Fatalf("el alumno de 11mo grado no quedó donde debía (%d filas)", n)
	}

	// El de 6to grado sigue en 2026 (quedó pendiente).
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM estudiante WHERE codigo_base = 'PROM-003' AND ano_lectivo_id = ?",
		ano2026,
	).Scan(&n); err != nil {
		t.Fatalf("contando al alumno de 6to: %v", err)
	}
	if n != 1 {
		t.Fatalf("el alumno de 6to grado no quedó pendiente (%d filas)", n)
	}

	// ── Segunda promoción: con el colegio destino elegido ─────────────────
	res = alumnosCall(t, svc, "promote_students", map[string]any{
		"fromAnoId": ano2026,
		"toAnoId":   ano2027,
		"colegioDestinoMap": map[string]any{
			strconv.FormatInt(colegioPrim, 10): sec1,
		},
	})
	promo, ok = res.(*db.PromoteResult)
	if !ok {
		t.Fatalf("promote_students devolvió %T", res)
	}
	if promo.Promoted != 1 {
		t.Fatalf("promoted = %d, se esperaba 1 (solo el de 6to grado)", promo.Promoted)
	}
	if len(promo.PendingSixthGraders) != 0 {
		t.Fatalf("pendingSixthGraders = %d, se esperaba 0", len(promo.PendingSixthGraders))
	}
	// Ya no queda nada que promover (el de 11mo está graduado, no pendiente).
	if n := alumnosPending(t, svc, ano2026, ano2027); n != 0 {
		t.Fatalf("después del 6to grado quedan %d pendientes (se esperaba 0)", n)
	}

	// El de 6to grado ahora está en 2027, en 7mo grado, en el colegio destino.
	var (
		gradoSexto int64
		ano6       int64
		col6       int64
	)
	if err := conn.QueryRow(
		"SELECT grado_id, ano_lectivo_id, colegio_id FROM estudiante WHERE codigo_base = 'PROM-003' AND ano_lectivo_id = ?", ano2027,
	).Scan(&gradoSexto, &ano6, &col6); err != nil {
		t.Fatalf("leyendo el alumno de 6to promovido: %v", err)
	}
	if ano6 != ano2027 || gradoSexto != grado7 || col6 != sec1 {
		t.Fatalf("el alumno de 6to no fue migrado a Secundaria: ano=%d grado=%d colegio=%d", ano6, gradoSexto, col6)
	}

	// El de 1er grado NO se promovió otra vez: sigue con DOS matrículas
	// (2026 y 2027), no tres.
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM estudiante WHERE codigo_base = 'PROM-001'",
	).Scan(&n); err != nil {
		t.Fatalf("contando al alumno de 1er: %v", err)
	}
	if n != 2 {
		t.Fatalf("el alumno de 1er grado tiene %d matrículas, se esperaban 2 (2026 y 2027)", n)
	}

	// ── Colegios de Secundaria ─────────────────────────────────────────────
	secs := alumnosJSON(t, alumnosCall(t, svc, "get_secundaria_colegios", nil))
	if !contiene(secs, "Secundaria Uno") || !contiene(secs, "Secundaria Dos") {
		t.Fatalf("get_secundaria_colegios devolvió %s", secs)
	}
}

// contiene dice si el texto tiene el fragmento.
func contiene(haystack, needle string) bool {
	return strings.Contains(haystack, needle)
}

// TestAlumnosPromocionSucesiva comprueba el flujo con TRES años: 2026→2027 y
// después 2027→2028, sin volver a ofrecer una promoción ya hecha.
func TestAlumnosPromocionSucesiva(t *testing.T) {
	svc, conn := alumnosSetup(t)
	if _, err := conn.Exec("DELETE FROM estudiante WHERE codigo LIKE 'DEMO-%'"); err != nil {
		t.Fatalf("borrando los alumnos de demostración: %v", err)
	}

	ano2026 := alumnosID(t, conn, "SELECT id FROM ano_lectivo WHERE nombre = '2026'")
	ano2027 := alumnosID(t, conn, "SELECT id FROM ano_lectivo WHERE nombre = '2027'")
	ano2028 := alumnosID(t, conn, "SELECT id FROM ano_lectivo WHERE nombre = '2028'")
	grado1 := alumnosID(t, conn, "SELECT id FROM grado WHERE nombre = '1er grado'")
	grado2 := alumnosID(t, conn, "SELECT id FROM grado WHERE nombre = '2do grado'")
	grado3 := alumnosID(t, conn, "SELECT id FROM grado WHERE nombre = '3er grado'")
	seccionID := alumnosID(t, conn, "SELECT id FROM seccion WHERE nombre = 'A'")
	colegioID := alumnosID(t, conn, "SELECT id FROM colegio WHERE nombre = ?", db.DefaultColegio)

	alumnoNuevo(t, svc, "SUC-001", "Alumno Sucesivo", ano2026, grado1, seccionID, colegioID, nil)
	// Un alumno de 11mo grado: se gradúa y NO debe mantener el aviso vivo
	// después de promover (su matrícula de 2026 se queda como historial).
	grado11 := alumnosID(t, conn, "SELECT id FROM grado WHERE nombre = '11mo grado'")
	alumnoNuevo(t, svc, "SUC-011", "Alumno Graduado", ano2026, grado11, seccionID, colegioID, nil)

	pending := func(from, to int64) int64 {
		t.Helper()
		return alumnosPending(t, svc, from, to)
	}

	if n := pending(ano2026, ano2027); n != 1 {
		t.Fatalf("pendientes 2026→2027 = %d, se esperaba 1", n)
	}

	// 2026 → 2027.
	if promo, ok := alumnosCall(t, svc, "promote_students", map[string]any{
		"fromAnoId": ano2026, "toAnoId": ano2027,
	}).(*db.PromoteResult); !ok || promo.Promoted != 1 {
		t.Fatalf("2026→2027 no promovió exactamente 1: %+v", promo)
	}
	if n := pending(ano2026, ano2027); n != 0 {
		t.Fatalf("después de promover 2026→2027 quedan %d pendientes (debería ser 0)", n)
	}
	// Volver a ejecutarlo no duplica nada.
	if promo, _ := alumnosCall(t, svc, "promote_students", map[string]any{
		"fromAnoId": ano2026, "toAnoId": ano2027,
	}).(*db.PromoteResult); promo.Promoted != 0 {
		t.Fatalf("repetir 2026→2027 promovió %d (se esperaba 0)", promo.Promoted)
	}

	// Ahora 2027 → 2028 (la matrícula nueva de 2027 es la que avanza).
	if n := pending(ano2027, ano2028); n != 1 {
		t.Fatalf("pendientes 2027→2028 = %d, se esperaba 1", n)
	}
	if promo, _ := alumnosCall(t, svc, "promote_students", map[string]any{
		"fromAnoId": ano2027, "toAnoId": ano2028,
	}).(*db.PromoteResult); promo.Promoted != 1 {
		t.Fatalf("2027→2028 promovió %d, se esperaba 1", promo.Promoted)
	}
	if n := pending(ano2027, ano2028); n != 0 {
		t.Fatalf("después de 2027→2028 quedan %d pendientes", n)
	}

	// Tres matrículas, una por año, con el grado que toca.
	var filas int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM estudiante WHERE codigo_base = 'SUC-001'",
	).Scan(&filas); err != nil {
		t.Fatalf("contando matrículas: %v", err)
	}
	if filas != 3 {
		t.Fatalf("el alumno tiene %d matrículas, se esperaban 3 (2026, 2027 y 2028)", filas)
	}
	for _, caso := range []struct {
		ano   int64
		grado int64
	}{{ano2026, grado1}, {ano2027, grado2}, {ano2028, grado3}} {
		var grado int64
		if err := conn.QueryRow(
			"SELECT grado_id FROM estudiante WHERE codigo_base = 'SUC-001' AND ano_lectivo_id = ?", caso.ano,
		).Scan(&grado); err != nil {
			t.Fatalf("leyendo la matrícula del año %d: %v", caso.ano, err)
		}
		if grado != caso.grado {
			t.Fatalf("matrícula del año %d en grado %d, se esperaba %d", caso.ano, grado, caso.grado)
		}
	}

	// Una matrícula RETIRADA en el año destino sigue contando como existente:
	// el aviso no puede ofrecer una promoción que el backend va a omitir.
	var id2027 int64
	if err := conn.QueryRow(
		"SELECT id FROM estudiante WHERE codigo_base = 'SUC-001' AND ano_lectivo_id = ?", ano2027,
	).Scan(&id2027); err != nil {
		t.Fatalf("leyendo la matrícula de 2027: %v", err)
	}
	alumnosCall(t, svc, "delete_student", map[string]any{"id": id2027, "motivo": "retiro"})
	if n := pending(ano2026, ano2027); n != 0 {
		t.Fatalf("con la matrícula de 2027 retirada, pendientes 2026→2027 = %d (se esperaba 0)", n)
	}
}

// TestAlumnosCodigoPorAnio fija la identidad de una matrícula: el mismo código
// visible convive en años distintos (una fila por año) y sigue siendo único
// dentro de un año.
func TestAlumnosCodigoPorAnio(t *testing.T) {
	svc, conn := alumnosSetup(t)

	ano2026 := alumnosID(t, conn, "SELECT id FROM ano_lectivo WHERE nombre = '2026'")
	ano2027 := alumnosID(t, conn, "SELECT id FROM ano_lectivo WHERE nombre = '2027'")
	grado1 := alumnosID(t, conn, "SELECT id FROM grado WHERE nombre = '1er grado'")
	seccionID := alumnosID(t, conn, "SELECT id FROM seccion WHERE nombre = 'A'")
	colegioID := alumnosID(t, conn, "SELECT id FROM colegio WHERE nombre = ?", db.DefaultColegio)

	idA := alumnoNuevo(t, svc, "MAT-001", "Alumno Repetido", ano2026, grado1, seccionID, colegioID, nil)
	idB := alumnoNuevo(t, svc, "MAT-001", "Alumno Repetido", ano2027, grado1, seccionID, colegioID, nil)
	if idA == idB {
		t.Fatal("el mismo código en dos años devolvió el mismo id")
	}

	// `codigo` (identidad del sync) es distinto por año; el visible se repite.
	var (
		codigoA, baseA string
		codigoB, baseB string
	)
	if err := conn.QueryRow("SELECT codigo, codigo_base FROM estudiante WHERE id = ?", idA).Scan(&codigoA, &baseA); err != nil {
		t.Fatalf("leyendo la matrícula de 2026: %v", err)
	}
	if err := conn.QueryRow("SELECT codigo, codigo_base FROM estudiante WHERE id = ?", idB).Scan(&codigoB, &baseB); err != nil {
		t.Fatalf("leyendo la matrícula de 2027: %v", err)
	}
	if baseA != "MAT-001" || baseB != "MAT-001" {
		t.Fatalf("el código visible cambió entre años: %q / %q", baseA, baseB)
	}
	if codigoA == codigoB {
		t.Fatalf("dos matrículas comparten la identidad del sync (%q)", codigoA)
	}

	// get_students devuelve el código visible, no el de sync.
	activos := alumnosJSON(t, alumnosCall(t, svc, "get_students", nil))
	if !contiene(activos, `"codigo":"MAT-001"`) {
		t.Fatalf("get_students no devuelve el código visible: %s", activos)
	}
	if contiene(activos, "@2026") || contiene(activos, "@2027") {
		t.Fatalf("get_students filtró la identidad del sync: %s", activos)
	}

	// El mismo código en el MISMO año sigue siendo un error.
	if _, err := svc.Call(api.Request{Command: "add_student", Args: map[string]any{
		"student": map[string]any{
			"nombre": "Otro", "codigo": "MAT-001", "sexo": "F",
			"anoLectivoId": ano2026, "gradoId": grado1,
			"seccionId": seccionID, "colegioId": colegioID,
		},
	}}); err == nil {
		t.Fatal("add_student aceptó un código repetido en el mismo año")
	}
}
