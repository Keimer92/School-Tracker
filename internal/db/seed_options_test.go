package db_test

import (
	"testing"

	"schooltracker/internal/db"
)

// weekdays is the Mon-Fri class schedule used by the tests.
var weekdays = db.ColegioDias{Lunes: true, Martes: true, Miercoles: true, Jueves: true, Viernes: true}

// TestSeedSelectedDataSchoolsWithOwnGrades covers the real case of two schools
// with different levels: each one keeps exactly the grades, days and subjects
// the user gave it.
func TestSeedSelectedDataSchoolsWithOwnGrades(t *testing.T) {
	conn := abrirBD(t)

	sel := db.SeedSelections{
		Anos:      []string{"2026"},
		Secciones: []string{"A"},
		Grados: []db.SeedItem{
			{Nombre: "1er grado", Cualitativo: true},
			{Nombre: "2do grado", Cualitativo: true},
			{Nombre: "3er grado", Cualitativo: false},
			{Nombre: "7mo grado", Cualitativo: false},
			{Nombre: "8vo grado", Cualitativo: false},
			{Nombre: "9no grado", Cualitativo: false},
		},
		Asignaturas: []db.SeedItem{
			{Nombre: "Matematicas", Cualitativo: false},
			{Nombre: "Ingles", Cualitativo: false},
		},
		Colegios: []db.ColegioSeed{
			{
				Nombre:      "Colegio Norte",
				Tipo:        "Primaria",
				Dias:        db.ColegioDias{Lunes: true, Martes: true, Miercoles: true},
				Asignaturas: []string{"Matematicas"},
				Grados:      []string{"1er grado", "2do grado", "3er grado"},
			},
			{
				Nombre:      "Colegio Sur",
				Tipo:        "Secundaria",
				Dias:        weekdays,
				Asignaturas: []string{"Ingles"},
				Grados:      []string{"7mo grado", "8vo grado", "9no grado"},
			},
		},
	}

	if err := db.SeedSelectedData(conn, sel); err != nil {
		t.Fatalf("db.SeedSelectedData: %v", err)
	}

	assertFilas(t, "grados del Colegio Norte",
		[]string{"1er grado", "2do grado", "3er grado"},
		filas(t, conn,
			`SELECT g.nombre FROM colegio_grado cg
			 JOIN colegio co ON co.id = cg.colegio_id
			 JOIN grado g ON g.id = cg.grado_id
			 WHERE co.nombre = 'Colegio Norte' ORDER BY g.id`))

	assertFilas(t, "grados del Colegio Sur",
		[]string{"7mo grado", "8vo grado", "9no grado"},
		filas(t, conn,
			`SELECT g.nombre FROM colegio_grado cg
			 JOIN colegio co ON co.id = cg.colegio_id
			 JOIN grado g ON g.id = cg.grado_id
			 WHERE co.nombre = 'Colegio Sur' ORDER BY g.id`))

	assertFilas(t, "asignaturas del Colegio Norte",
		[]string{"Matematicas"},
		filas(t, conn,
			`SELECT a.nombre FROM colegio_asignatura ca
			 JOIN colegio co ON co.id = ca.colegio_id
			 JOIN asignatura a ON a.id = ca.asignatura_id
			 WHERE co.nombre = 'Colegio Norte' ORDER BY a.id`))

	assertFilas(t, "asignaturas del Colegio Sur",
		[]string{"Ingles"},
		filas(t, conn,
			`SELECT a.nombre FROM colegio_asignatura ca
			 JOIN colegio co ON co.id = ca.colegio_id
			 JOIN asignatura a ON a.id = ca.asignatura_id
			 WHERE co.nombre = 'Colegio Sur' ORDER BY a.id`))

	assertFilas(t, "grado_asignatura (union por colegio)", []string{
		"1er grado|Matematicas",
		"2do grado|Matematicas",
		"3er grado|Matematicas",
		"7mo grado|Ingles",
		"8vo grado|Ingles",
		"9no grado|Ingles",
	}, filas(t, conn,
		`SELECT g.nombre || '|' || a.nombre FROM grado_asignatura ga
		 JOIN grado g ON g.id = ga.grado_id
		 JOIN asignatura a ON a.id = ga.asignatura_id
		 ORDER BY g.id, a.id`))

	assertFilas(t, "colegio_dias_asistencia", []string{"Colegio Norte|3", "Colegio Sur|5"},
		filas(t, conn,
			`SELECT co.nombre || '|' || (d.lunes + d.martes + d.miercoles + d.jueves +
			        d.viernes + d.sabado + d.domingo)
			 FROM colegio_dias_asistencia d
			 JOIN colegio co ON co.id = d.colegio_id
			 ORDER BY co.orden`))
}

// TestSeedSelectedDataSeedsSchoolOnlyCatalogs: grades and subjects that only a
// school declares are created, with the qualitative flag derived from the
// grade number.
func TestSeedSelectedDataSeedsSchoolOnlyCatalogs(t *testing.T) {
	conn := abrirBD(t)

	sel := db.SeedSelections{
		Anos:        []string{"2026"},
		Secciones:   []string{"A"},
		Grados:      []db.SeedItem{{Nombre: "4to grado", Cualitativo: false}},
		Asignaturas: []db.SeedItem{{Nombre: "Matematicas", Cualitativo: false}},
		Colegios: []db.ColegioSeed{{
			Nombre:      "Colegio Mixto",
			Tipo:        "Primaria",
			Dias:        weekdays,
			Asignaturas: []string{"Matematicas", "TAC"},
			Grados:      []string{"2do grado", "4to grado"},
		}},
	}

	if err := db.SeedSelectedData(conn, sel); err != nil {
		t.Fatalf("db.SeedSelectedData: %v", err)
	}

	assertFilas(t, "grado",
		[]string{"4to grado|0", "2do grado|1"},
		filas(t, conn, "SELECT nombre || '|' || cualitativo FROM grado ORDER BY id"))

	assertFilas(t, "asignatura",
		[]string{"Matematicas|0", "TAC|1"},
		filas(t, conn, "SELECT nombre || '|' || cualitativo FROM asignatura ORDER BY id"))

	assertFilas(t, "colegio_grado", []string{"4to grado", "2do grado"},
		filas(t, conn,
			`SELECT g.nombre FROM colegio_grado cg
			 JOIN grado g ON g.id = cg.grado_id ORDER BY g.id`))

	assertFilas(t, "colegio_asignatura", []string{"Matematicas", "TAC"},
		filas(t, conn,
			`SELECT a.nombre FROM colegio_asignatura ca
			 JOIN asignatura a ON a.id = ca.asignatura_id ORDER BY a.id`))
}

// TestSeedSelectedDataLegacyPayload: a payload without per-school grades keeps
// the original behaviour byte for byte (grades derived from the type, global
// cross product for grado_asignatura).
func TestSeedSelectedDataLegacyPayload(t *testing.T) {
	conn := abrirBD(t)

	sel := db.SeedSelections{
		Anos:      []string{"2026"},
		Secciones: []string{"A"},
		Grados: []db.SeedItem{
			{Nombre: "1er grado", Cualitativo: true},
			{Nombre: "6to grado", Cualitativo: false},
			{Nombre: "7mo grado", Cualitativo: false},
			{Nombre: "11mo grado", Cualitativo: false},
		},
		Asignaturas: []db.SeedItem{
			{Nombre: "Matematicas", Cualitativo: false},
			{Nombre: "TAC", Cualitativo: true},
		},
		Colegios: []db.ColegioSeed{
			{
				Nombre:      "Primaria Legacy",
				Tipo:        "Primaria",
				Dias:        weekdays,
				Asignaturas: []string{"Matematicas"},
			},
			{
				Nombre:      "Secundaria Legacy",
				Tipo:        "Secundaria",
				Dias:        weekdays,
				Asignaturas: []string{"TAC"},
			},
		},
	}

	if err := db.SeedSelectedData(conn, sel); err != nil {
		t.Fatalf("db.SeedSelectedData: %v", err)
	}

	assertFilas(t, "colegio_grado derivado del tipo",
		[]string{"Primaria Legacy|1er grado", "Primaria Legacy|6to grado",
			"Secundaria Legacy|7mo grado", "Secundaria Legacy|11mo grado"},
		filas(t, conn,
			`SELECT co.nombre || '|' || g.nombre FROM colegio_grado cg
			 JOIN colegio co ON co.id = cg.colegio_id
			 JOIN grado g ON g.id = cg.grado_id
			 ORDER BY co.orden, g.id`))

	assertFilas(t, "grado_asignatura (producto global)", []string{
		"1er grado|Matematicas",
		"1er grado|TAC",
		"6to grado|Matematicas",
		"6to grado|TAC",
		"7mo grado|Matematicas",
		"7mo grado|TAC",
		"11mo grado|Matematicas",
		"11mo grado|TAC",
	}, filas(t, conn,
		`SELECT g.nombre || '|' || a.nombre FROM grado_asignatura ga
		 JOIN grado g ON g.id = ga.grado_id
		 JOIN asignatura a ON a.id = ga.asignatura_id
		 ORDER BY g.id, a.id`))
}
