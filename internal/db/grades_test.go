package db_test

// Test de los comandos de EVALUACIÓN (indicadores, criterios y notas).
//
// Verifica el comportamiento que el original en Rust garantiza:
//   1. la auto-siembra de `get_evaluation_config` (8 indicadores, 5 activos,
//      3 criterios con puntajes [7,7,6]);
//   2. el guardado y la lectura de notas;
//   3. el borrado de notas con su tombstone en `sync_pending_deletions_nota`
//      (si el tombstone no está, el borrado nunca viaja a D1);
//   4. la reparación automática de criterios (secuencia canónica 1,2,3).
//
// Es autónomo: crea sus propios catálogos y estudiantes (no depende de la
// semilla ni de los tests de asistencia).

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"schooltracker/internal/api"
	"schooltracker/internal/db"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// gradesSetup crea una base temporal con catálogos y estudiantes propios.
func gradesSetup(t *testing.T) (*api.Service, *sql.DB) {
	t.Helper()

	conn, err := db.Open(filepath.Join(t.TempDir(), "school.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	// Los handlers usan db.Default(): se les pasa la base temporal.
	db.SetDefaultConn(conn)

	ins := func(query string, args ...any) int64 {
		t.Helper()
		res, err := conn.Exec(query, args...)
		if err != nil {
			t.Fatalf("insert %q: %v", query, err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			t.Fatalf("last id: %v", err)
		}
		return id
	}

	anoID := ins("INSERT INTO ano_lectivo (nombre, activo) VALUES ('AÑO TEST', 1)")
	colegioID := ins("INSERT INTO colegio (nombre, activo) VALUES ('COLEGIO TEST', 1)")
	gradoID := ins("INSERT INTO grado (nombre) VALUES ('GRADO TEST')")
	seccionID := ins("INSERT INTO seccion (nombre) VALUES ('SECCION TEST')")
	asignaturaID := ins("INSERT INTO asignatura (nombre) VALUES ('ASIGNATURA TEST')")
	corteID := ins("INSERT INTO corte_evaluativo (nombre, activo) VALUES ('CORTE TEST', 1)")

	for _, e := range []struct{ codigo, nombre string }{
		{"GT-001", "Estudiante Test Uno"},
		{"GT-002", "Estudiante Test Dos"},
	} {
		ins(`INSERT INTO estudiante (nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id)
		     VALUES (?, ?, 'M', ?, ?, ?, ?)`,
			e.nombre, e.codigo, anoID, gradoID, seccionID, colegioID)
	}

	// Los ids se guardan en variables de package-level para que los tests los
	// usen sin pasarlos por parámetro.
	gradesIDs = struct {
		ano, colegio, grado, seccion, asignatura, corte int64
		est1, est2                                      int64
	}{anoID, colegioID, gradoID, seccionID, asignaturaID, corteID, 0, 0}

	rows, err := conn.Query("SELECT id FROM estudiante ORDER BY id")
	if err != nil {
		t.Fatalf("listando estudiantes: %v", err)
	}
	i := 0
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatalf("leyendo estudiante: %v", err)
		}
		if i == 0 {
			gradesIDs.est1 = id
		} else if i == 1 {
			gradesIDs.est2 = id
		}
		i++
	}
	rows.Close()

	return api.New(), conn
}

// gradesIDs guarda los ids de los catálogos del test actual.
var gradesIDs struct {
	ano, colegio, grado, seccion, asignatura, corte int64
	est1, est2                                      int64
}

// gradesCall invoca un comando del servicio (como el frontend).
func gradesCall(t *testing.T, svc *api.Service, command string, args map[string]any) any {
	t.Helper()
	out, err := svc.Call(api.Request{Command: command, Args: args})
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return out
}

// gradesJSON serializa para los mensajes de error.
func gradesJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(raw)
}

// ---------------------------------------------------------------------------
// 1. Auto-siembra de la configuración de evaluación
// ---------------------------------------------------------------------------

func TestGetEvaluationConfigAutoSiembra(t *testing.T) {
	svc, conn := gradesSetup(t)

	// No hay indicadores todavía.
	var n int
	if err := conn.QueryRow("SELECT COUNT(*) FROM indicador").Scan(&n); err != nil {
		t.Fatalf("contando indicadores: %v", err)
	}
	if n != 0 {
		t.Fatalf("la base debía arrancar sin indicadores, tiene %d", n)
	}

	out := gradesCall(t, svc, "get_evaluation_config", map[string]any{
		"gradoId":           gradesIDs.grado,
		"asignaturaId":      gradesIDs.asignatura,
		"corteEvaluativoId": gradesIDs.corte,
		"anoLectivoId":      gradesIDs.ano,
	})

	indicadores := out.([]db.Indicador)
	if len(indicadores) != 8 {
		t.Fatalf("la auto-siembra debía crear 8 indicadores, creó %d: %s",
			len(indicadores), gradesJSON(t, out))
	}

	activos := 0
	for i, ind := range indicadores {
		if ind.GradoID != gradesIDs.grado || ind.AsignaturaID != gradesIDs.asignatura ||
			ind.CorteEvaluativoID != gradesIDs.corte || ind.AnoLectivoID != gradesIDs.ano {
			t.Errorf("indicador %d con los ids equivocados: %s", i, gradesJSON(t, ind))
		}
		if ind.Orden != int64(i+1) {
			t.Errorf("indicador %d con orden %d (esperado %d)", i, ind.Orden, i+1)
		}
		if ind.Activo {
			activos++
			if i >= 5 {
				t.Errorf("el indicador %d (orden %d) no debía estar activo", i, ind.Orden)
			}
		}
		if len(ind.Criterios) != 3 {
			t.Fatalf("el indicador %d tiene %d criterios (esperado 3): %s",
				i, len(ind.Criterios), gradesJSON(t, ind))
		}
		for j, crit := range ind.Criterios {
			if crit.Orden != int64(j+1) {
				t.Errorf("indicador %d: criterio %d con orden %d (esperado %d)",
					i, j, crit.Orden, j+1)
			}
			esperado := []int64{7, 7, 6}[j]
			if crit.PuntajeMaximo != esperado {
				t.Errorf("indicador %d: criterio %d con puntaje %d (esperado %d)",
					i, j, crit.PuntajeMaximo, esperado)
			}
		}
	}
	if activos != 5 {
		t.Fatalf("debían quedar 5 indicadores activos, quedaron %d", activos)
	}

	// La configuración ya sembrada no se duplica al pedirla de nuevo.
	out2 := gradesCall(t, svc, "get_evaluation_config", map[string]any{
		"gradoId":           gradesIDs.grado,
		"asignaturaId":      gradesIDs.asignatura,
		"corteEvaluativoId": gradesIDs.corte,
		"anoLectivoId":      gradesIDs.ano,
	})
	if len(out2.([]db.Indicador)) != 8 {
		t.Fatalf("la segunda llamada creó indicadores de más: %s", gradesJSON(t, out2))
	}

	// Los nombres de campo son EXACTAMENTE los de Rust (camelCase).
	raw := gradesJSON(t, out)
	for _, clave := range []string{
		`"id"`, `"gradoId"`, `"asignaturaId"`, `"corteEvaluativoId"`, `"anoLectivoId"`,
		`"orden"`, `"descripcion"`, `"activo"`, `"instrumento"`, `"plantillaId"`, `"criterios"`,
		`"indicadorId"`, `"puntajeMaximo"`,
	} {
		if !strings.Contains(raw, clave) {
			t.Errorf("la respuesta no tiene la clave %s: %s", clave, raw)
		}
	}
}

func TestEnsureEvaluationIndicatorCountAddsMissingIndicators(t *testing.T) {
	svc, _ := gradesSetup(t)
	args := map[string]any{
		"gradoId":           gradesIDs.grado,
		"asignaturaId":      gradesIDs.asignatura,
		"corteEvaluativoId": gradesIDs.corte,
		"anoLectivoId":      gradesIDs.ano,
	}
	gradesCall(t, svc, "get_evaluation_config", args)

	args["desiredCount"] = 13
	created := gradesCall(t, svc, "ensure_evaluation_indicator_count", args)
	if created != true {
		t.Fatalf("expected to create indicators, got %v", created)
	}
	args["desiredCount"] = 9
	created = gradesCall(t, svc, "ensure_evaluation_indicator_count", args)
	if created != false {
		t.Fatalf("expected an idempotent no-op, got %v", created)
	}

	out := gradesCall(t, svc, "get_evaluation_config", map[string]any{
		"gradoId":           gradesIDs.grado,
		"asignaturaId":      gradesIDs.asignatura,
		"corteEvaluativoId": gradesIDs.corte,
		"anoLectivoId":      gradesIDs.ano,
	})
	indicators := out.([]db.Indicador)
	if len(indicators) != 13 {
		t.Fatalf("expected 13 indicators, got %d", len(indicators))
	}
	for _, indicator := range indicators[8:] {
		if indicator.Activo {
			t.Errorf("new indicator order %d must remain inactive", indicator.Orden)
		}
		if len(indicator.Criterios) != 3 {
			t.Errorf("new indicator order %d has %d criteria, expected 3", indicator.Orden, len(indicator.Criterios))
		}
	}
}

// ---------------------------------------------------------------------------
// 2. Guardar y leer notas
// ---------------------------------------------------------------------------

func TestSaveYGetNotas(t *testing.T) {
	svc, _ := gradesSetup(t)

	// Indicadores (auto-siembra) para tener criterios.
	inds := gradesCall(t, svc, "get_evaluation_config", map[string]any{
		"gradoId":           gradesIDs.grado,
		"asignaturaId":      gradesIDs.asignatura,
		"corteEvaluativoId": gradesIDs.corte,
		"anoLectivoId":      gradesIDs.ano,
	}).([]db.Indicador)

	crit1 := *inds[0].Criterios[0].ID
	crit2 := *inds[0].Criterios[1].ID

	// Forma original del frontend: [{estudianteId, notas:[{criterioId, valor}], borrados:[]}]
	gradesCall(t, svc, "save_notas_estudiantes", map[string]any{
		"notas": []map[string]any{
			{
				"estudianteId": gradesIDs.est1,
				"notas":        []map[string]any{{"criterioId": crit1, "valor": 7.0}},
				"borrados":     []int64{},
			},
		},
		"corteId":      gradesIDs.corte,
		"asignaturaId": gradesIDs.asignatura,
	})

	// Forma plana: [{estudianteId, criterioId, valor}]
	gradesCall(t, svc, "save_notas_estudiantes", map[string]any{
		"notas": []map[string]any{
			{"estudianteId": gradesIDs.est2, "criterioId": crit2, "valor": 5.5},
		},
		"corteId":      gradesIDs.corte,
		"asignaturaId": gradesIDs.asignatura,
	})

	out := gradesCall(t, svc, "get_notas_by_filters", map[string]any{
		"gradoId":      gradesIDs.grado,
		"seccionId":    gradesIDs.seccion,
		"corteId":      gradesIDs.corte,
		"asignaturaId": gradesIDs.asignatura,
		"anoLectivoId": gradesIDs.ano,
	})

	notas := out.([]db.NotaResponse)
	if len(notas) != 2 {
		t.Fatalf("debía devolver 2 notas, devolvió %d: %s", len(notas), gradesJSON(t, out))
	}

	valores := map[int64]float64{}
	for _, nota := range notas {
		valores[nota.EstudianteID] = nota.Valor
		if nota.CorteEvaluativoID == nil || *nota.CorteEvaluativoID != gradesIDs.corte {
			t.Errorf("nota sin corte evaluativo: %s", gradesJSON(t, nota))
		}
		if nota.AsignaturaID == nil || *nota.AsignaturaID != gradesIDs.asignatura {
			t.Errorf("nota sin asignatura: %s", gradesJSON(t, nota))
		}
	}
	if valores[gradesIDs.est1] != 7.0 {
		t.Errorf("la nota del estudiante 1 es %v (esperado 7)", valores[gradesIDs.est1])
	}
	if valores[gradesIDs.est2] != 5.5 {
		t.Errorf("la nota del estudiante 2 es %v (esperado 5.5)", valores[gradesIDs.est2])
	}

	// Los conteos también deben cuadrar.
	n := gradesCall(t, svc, "get_notas_count", map[string]any{
		"gradoId":      gradesIDs.grado,
		"seccionId":    gradesIDs.seccion,
		"corteId":      gradesIDs.corte,
		"asignaturaId": gradesIDs.asignatura,
	}).(int64)
	if n != 2 {
		t.Errorf("get_notas_count devolvió %d (esperado 2)", n)
	}
	nAll := gradesCall(t, svc, "get_notas_count_all", nil).(int64)
	if nAll != 2 {
		t.Errorf("get_notas_count_all devolvió %d (esperado 2)", nAll)
	}
}

// ---------------------------------------------------------------------------
// 3. Borrado de notas con tombstone
// ---------------------------------------------------------------------------

func TestDeleteNotasDejaTombstone(t *testing.T) {
	svc, conn := gradesSetup(t)

	inds := gradesCall(t, svc, "get_evaluation_config", map[string]any{
		"gradoId":           gradesIDs.grado,
		"asignaturaId":      gradesIDs.asignatura,
		"corteEvaluativoId": gradesIDs.corte,
		"anoLectivoId":      gradesIDs.ano,
	}).([]db.Indicador)

	crit1 := *inds[0].Criterios[0].ID
	crit2 := *inds[0].Criterios[1].ID

	gradesCall(t, svc, "save_notas_estudiantes", map[string]any{
		"notas": []map[string]any{
			{
				"estudianteId": gradesIDs.est1,
				"notas": []map[string]any{
					{"criterioId": crit1, "valor": 7.0},
					{"criterioId": crit2, "valor": 6.0},
				},
				"borrados": []int64{},
			},
			{
				"estudianteId": gradesIDs.est2,
				"notas":        []map[string]any{{"criterioId": crit1, "valor": 5.0}},
				"borrados":     []int64{},
			},
		},
		"corteId":      gradesIDs.corte,
		"asignaturaId": gradesIDs.asignatura,
	})

	// Se borra UNA nota: la del estudiante 1 en el criterio 1.
	borradas := gradesCall(t, svc, "delete_notas", map[string]any{
		"corteEvaluativoId": gradesIDs.corte,
		"asignaturaId":      gradesIDs.asignatura,
		"estudianteId":      gradesIDs.est1,
		"criterioId":        crit1,
	}).(int64)
	if borradas != 1 {
		t.Fatalf("delete_notas borró %d notas (esperado 1)", borradas)
	}

	// La nota ya no está.
	var n int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM nota WHERE estudiante_id = ? AND criterio_id = ?",
		gradesIDs.est1, crit1).Scan(&n); err != nil {
		t.Fatalf("contando notas: %v", err)
	}
	if n != 0 {
		t.Fatalf("la nota no se borró: %d filas", n)
	}

	// Pero el tombstone SÍ quedó, con la PK completa.
	var (
		tEst, tCrit, tCorte, tAsig int64
	)
	err := conn.QueryRow(
		"SELECT estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id "+
			"FROM sync_pending_deletions_nota WHERE estudiante_id = ? AND criterio_id = ?",
		gradesIDs.est1, crit1).Scan(&tEst, &tCrit, &tCorte, &tAsig)
	if err != nil {
		t.Fatalf("no quedó el tombstone de la nota borrada: %v", err)
	}
	if tEst != gradesIDs.est1 || tCrit != crit1 ||
		tCorte != gradesIDs.corte || tAsig != gradesIDs.asignatura {
		t.Fatalf("el tombstone tiene la PK equivocada: %d/%d/%d/%d", tEst, tCrit, tCorte, tAsig)
	}

	// Y las otras notas siguen ahí.
	var restantes int
	if err := conn.QueryRow("SELECT COUNT(*) FROM nota").Scan(&restantes); err != nil {
		t.Fatalf("contando notas: %v", err)
	}
	if restantes != 2 {
		t.Fatalf("quedaron %d notas (esperado 2)", restantes)
	}
}

// ---------------------------------------------------------------------------
// 4. Reparación de criterios (self-heal)
// ---------------------------------------------------------------------------

func TestReparacionDeCriterios(t *testing.T) {
	svc, conn := gradesSetup(t)

	inds := gradesCall(t, svc, "get_evaluation_config", map[string]any{
		"gradoId":           gradesIDs.grado,
		"asignaturaId":      gradesIDs.asignatura,
		"corteEvaluativoId": gradesIDs.corte,
		"anoLectivoId":      gradesIDs.ano,
	}).([]db.Indicador)

	indicadorID := *inds[0].ID
	ordenes := []int64{}
	for _, c := range inds[0].Criterios {
		ordenes = append(ordenes, c.Orden)
	}
	if len(ordenes) != 3 || ordenes[0] != 1 || ordenes[1] != 2 || ordenes[2] != 3 {
		t.Fatalf("la auto-siembra no dejó la secuencia 1,2,3: %v", ordenes)
	}

	// Se rompe la secuencia: se borran los órdenes 2 y 3 y se agrega uno fuera
	// de rango (orden 7).
	if _, err := conn.Exec(
		"DELETE FROM criterio WHERE indicador_id = ? AND orden IN (2, 3)", indicadorID); err != nil {
		t.Fatalf("rompiendo los criterios: %v", err)
	}
	if _, err := conn.Exec(
		"INSERT INTO criterio (indicador_id, orden, descripcion, puntaje_maximo) VALUES (?, 7, 'basura', 5)",
		indicadorID); err != nil {
		t.Fatalf("insertando el criterio basura: %v", err)
	}

	// El self-heal de get_evaluation_config repara la secuencia.
	out := gradesCall(t, svc, "get_evaluation_config", map[string]any{
		"gradoId":           gradesIDs.grado,
		"asignaturaId":      gradesIDs.asignatura,
		"corteEvaluativoId": gradesIDs.corte,
		"anoLectivoId":      gradesIDs.ano,
	})

	reparados := out.([]db.Indicador)[0].Criterios
	if len(reparados) != 3 {
		t.Fatalf("tras la reparación hay %d criterios (esperado 3): %s",
			len(reparados), gradesJSON(t, reparados))
	}
	for i, c := range reparados {
		if c.Orden != int64(i+1) {
			t.Fatalf("tras la reparación la secuencia no es 1,2,3: %s", gradesJSON(t, reparados))
		}
	}
	// El hueco (orden 2) se rellena con 7 y el basura (orden 7) se borra.
	if reparados[1].PuntajeMaximo != 7 {
		t.Errorf("el criterio rellenado quedó con puntaje %d (esperado 7)", reparados[1].PuntajeMaximo)
	}
	if reparados[2].PuntajeMaximo != 6 {
		t.Errorf("el orden 3 quedó con puntaje %d (esperado 6)", reparados[2].PuntajeMaximo)
	}

	// El criterio basura se borró de verdad y dejó su tombstone.
	var enBase int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM criterio WHERE indicador_id = ? AND orden = 7",
		indicadorID).Scan(&enBase); err != nil {
		t.Fatalf("contando criterios: %v", err)
	}
	if enBase != 0 {
		t.Fatalf("el criterio fuera de rango no se borró: %d filas", enBase)
	}

	var tombstones int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM sync_pending_deletions WHERE tabla = 'criterio'").Scan(&tombstones); err != nil {
		t.Fatalf("contando tombstones: %v", err)
	}
	if tombstones == 0 {
		t.Fatal("el criterio borrado no dejó tombstone en sync_pending_deletions")
	}
}
