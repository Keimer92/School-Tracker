package db

import (
	"database/sql"
	"fmt"
)

// ---------------------------------------------------------------------------
// Opciones del asistente de bienvenida ("Configurar manualmente")
//
// Este archivo es la transcripción de `get_seed_options` y `seed_selected_data`
// del original en Rust (`src-tauri/src/db.rs`).
//
// El frontend (`frontend/src/svelte/WelcomePage.svelte`) llama a
// `seed_selected_data` con esta forma EXACTA:
//
//	bridge.invoke('seed_selected_data', {
//	  selections: {
//	    anos:       ['2026'],
//	    colegios:   [{ nombre, tipo, dias: {lunes..domingo}, asignaturas: [] }],
//	    grados:     [{ nombre, cualitativo }],
//	    secciones:  ['A'],
//	    asignaturas:[{ nombre, cualitativo }],
//	  }
//	})
// ---------------------------------------------------------------------------

// CatalogSeed es una fila de catálogo con su bandera `cualitativo`.
//
// El nombre y la bandera son EXACTAMENTE los del catálogo por defecto del
// proyecto original en Rust (`get_seed_options` en `db.rs`).
type CatalogSeed struct {
	Nombre      string
	Cualitativo bool
}

// DefaultAnos son los años lectivos que ofrece el asistente.
//
// Original (`get_seed_options`): "2026", "2027", "2028".
var DefaultAnos = []string{"2026", "2027", "2028"}

// DefaultGrados son los grados que ofrece el asistente, con su flag
// `cualitativo`.
//
// Original (`get_seed_options`): "1er grado" … "11mo grado", con 1er y 2do
// grado cualitativos (los de 3er en adelante son cuantitativos).
var DefaultGrados = []CatalogSeed{
	{"1er grado", true},
	{"2do grado", true},
	{"3er grado", false},
	{"4to grado", false},
	{"5to grado", false},
	{"6to grado", false},
	{"7mo grado", false},
	{"8vo grado", false},
	{"9no grado", false},
	{"10mo grado", false},
	{"11mo grado", false},
}

// DefaultSecciones son las secciones que ofrece el asistente.
//
// Original (`get_seed_options`): "A", "B", "C", "D".
var DefaultSecciones = []string{"A", "B", "C", "D"}

// DefaultAsignaturas son las asignaturas que ofrece el asistente, con su flag
// `cualitativo`.
//
// Original (`get_seed_options`): 6 cuantitativas + 6 cualitativas.
var DefaultAsignaturas = []CatalogSeed{
	{"Ingles", false},
	{"Matematicas", false},
	{"Fisica", false},
	{"Biologia", false},
	{"Ciencias Naturales", false},
	{"Ciencias Sociales", false},
	{"TAC", true},
	{"AEP", true},
	{"Convivencia & Civismo", true},
	{"Creciendo en Valores", true},
	{"Derecho & Dignidad de la Mujer", true},
	{"Educación Física", true},
}

// DefaultCortes son los cortes evaluativos que se siembran.
//
// Es la ÚNICA cosa que siembra `Seed` (ver `seed.go`): son configuración del
// sistema, no datos del usuario.
var DefaultCortes = []string{
	"1er corte evaluativo",
	"2do corte evaluativo",
	"3er corte evaluativo",
	"4to corte evaluativo",
}

// DefaultColegio es el colegio de ejemplo que usan los tests y la siembra de
// catálogo de demostración.
//
// ⚠️ El seed (`Seed`) NO lo siembra: el original en Rust tampoco siembra
// ningún colegio (los crea el asistente con los datos del usuario).
const DefaultColegio = "Colegio Ejemplo"

// ---------------------------------------------------------------------------
// Tipos del comando (espejo de los `struct` de `db.rs`)
// ---------------------------------------------------------------------------

// SeedOptionItem es una opción simple (solo nombre).
type SeedOptionItem struct {
	Nombre string `json:"nombre"`
}

// SeedOptionConOrden es una opción con su posición.
type SeedOptionConOrden struct {
	Nombre string `json:"nombre"`
	Orden  int64  `json:"orden"`
}

// SeedOptionCualitativo es una opción con su flag `cualitativo`.
type SeedOptionCualitativo struct {
	Nombre      string `json:"nombre"`
	Cualitativo bool   `json:"cualitativo"`
}

// SeedOptions son las opciones que ofrece el asistente.
//
// Original (`get_seed_options`).
type SeedOptions struct {
	Anos        []SeedOptionItem        `json:"anos"`
	Colegios    []SeedOptionConOrden    `json:"colegios"`
	Grados      []SeedOptionCualitativo `json:"grados"`
	Secciones   []SeedOptionItem        `json:"secciones"`
	Asignaturas []SeedOptionCualitativo `json:"asignaturas"`
}

// SeedItem es un elemento de catálogo elegido por el usuario.
type SeedItem struct {
	Nombre      string `json:"nombre"`
	Cualitativo bool   `json:"cualitativo"`
}

// ColegioDias son los días de clase de un colegio.
//
// Original (`ColegioDias`).
type ColegioDias struct {
	Lunes     bool `json:"lunes"`
	Martes    bool `json:"martes"`
	Miercoles bool `json:"miercoles"`
	Jueves    bool `json:"jueves"`
	Viernes   bool `json:"viernes"`
	Sabado    bool `json:"sabado"`
	Domingo   bool `json:"domingo"`
}

// ColegioSeed es un colegio elegido por el usuario.
//
// Original (`ColegioSeed`): `tipo` es opcional y por defecto "Primaria".
type ColegioSeed struct {
	Nombre      string      `json:"nombre"`
	Tipo        string      `json:"tipo"`
	Dias        ColegioDias `json:"dias"`
	Asignaturas []string    `json:"asignaturas"`
}

// SeedSelections es lo que el usuario eligió en el asistente.
//
// Original (`SeedSelections`).
type SeedSelections struct {
	Anos        []string      `json:"anos"`
	Colegios    []ColegioSeed `json:"colegios"`
	Grados      []SeedItem    `json:"grados"`
	Secciones   []string      `json:"secciones"`
	Asignaturas []SeedItem    `json:"asignaturas"`
}

// GetSeedOptions devuelve las opciones por defecto del asistente.
//
// Réplica exacta de `get_seed_options` del original en Rust.
func GetSeedOptions() SeedOptions {
	anos := make([]SeedOptionItem, 0, len(DefaultAnos))
	for _, a := range DefaultAnos {
		anos = append(anos, SeedOptionItem{Nombre: a})
	}
	secciones := make([]SeedOptionItem, 0, len(DefaultSecciones))
	for _, s := range DefaultSecciones {
		secciones = append(secciones, SeedOptionItem{Nombre: s})
	}
	grados := make([]SeedOptionCualitativo, 0, len(DefaultGrados))
	for _, g := range DefaultGrados {
		grados = append(grados, SeedOptionCualitativo{Nombre: g.Nombre, Cualitativo: g.Cualitativo})
	}
	asignaturas := make([]SeedOptionCualitativo, 0, len(DefaultAsignaturas))
	for _, a := range DefaultAsignaturas {
		asignaturas = append(asignaturas, SeedOptionCualitativo{Nombre: a.Nombre, Cualitativo: a.Cualitativo})
	}

	return SeedOptions{
		Anos: anos,
		// Los colegios por defecto del original son los del usuario: el
		// asistente manual los pide uno por uno.
		Colegios: []SeedOptionConOrden{
			{Nombre: "Candelario Sotelo", Orden: 1},
			{Nombre: "Manuel Ignacio Pereira Quintana", Orden: 2},
		},
		Grados:      grados,
		Secciones:   secciones,
		Asignaturas: asignaturas,
	}
}

// tipoDeColegio normaliza el tipo del colegio: solo "Secundaria" o "Primaria".
//
// Original (`seed_selected_data` en Rust):
//
//	let tipo = if c.tipo == "Secundaria" { "Secundaria" } else { "Primaria" };
func tipoDeColegio(tipo string) string {
	if tipo == "Secundaria" {
		return "Secundaria"
	}
	return "Primaria"
}

// SeedSelectedData siembra lo que el usuario eligió en el asistente.
//
// Réplica exacta de `seed_selected_data` del original en Rust, INCLUDING el
// orden de los pasos (importa: `colegio_grado` se puebla DESPUÉS de los
// grados, si no la relación queda vacía).
//
// NO borra nada de lo que ya estaba: solo agrega (`INSERT OR IGNORE`).
func SeedSelectedData(conn *sql.DB, sel SeedSelections) error {
	return withFKOff(conn, func(tx *sql.Tx) error {
		// 1. Años lectivos seleccionados.
		for _, nombre := range sel.Anos {
			if _, err := tx.Exec(
				"INSERT OR IGNORE INTO ano_lectivo (nombre) VALUES (?)", nombre,
			); err != nil {
				return fmt.Errorf("sembrando año lectivo %q: %w", nombre, err)
			}
		}

		// 2. Cortes evaluativos (siempre todos: son configuración del sistema).
		for _, nombre := range DefaultCortes {
			if _, err := tx.Exec(
				"INSERT OR IGNORE INTO corte_evaluativo (nombre) VALUES (?)", nombre,
			); err != nil {
				return fmt.Errorf("sembrando corte %q: %w", nombre, err)
			}
		}

		// 3. Colegios seleccionados (el `orden` es el orden de captura, para
		//    respetar el orden en que el usuario los introdujo).
		for idx, c := range sel.Colegios {
			if _, err := tx.Exec(
				"INSERT OR IGNORE INTO colegio (nombre, tipo, orden) VALUES (?, ?, ?)",
				c.Nombre, tipoDeColegio(c.Tipo), int64(idx+1),
			); err != nil {
				return fmt.Errorf("sembrando colegio %q: %w", c.Nombre, err)
			}
		}

		// 4. Asignaturas seleccionadas (el flag `cualitativo` lo define el
		//    usuario en el asistente).
		for _, a := range sel.Asignaturas {
			if _, err := tx.Exec(
				"INSERT OR IGNORE INTO asignatura (nombre, cualitativo) VALUES (?, ?)",
				a.Nombre, boolInt(a.Cualitativo),
			); err != nil {
				return fmt.Errorf("sembrando asignatura %q: %w", a.Nombre, err)
			}
		}

		// 5. Grados seleccionados (el flag `cualitativo` lo define el usuario).
		for _, g := range sel.Grados {
			if _, err := tx.Exec(
				"INSERT OR IGNORE INTO grado (nombre, cualitativo) VALUES (?, ?)",
				g.Nombre, boolInt(g.Cualitativo),
			); err != nil {
				return fmt.Errorf("sembrando grado %q: %w", g.Nombre, err)
			}
		}

		// 5b-bis. Grados por colegio según su tipo (Primaria → 1-6,
		//         Secundaria → 7-11).
		//
		//         DEBE ir DESPUÉS del paso 5: se inserta una fila por cada
		//         grado que YA exista en `grado` y que corresponda al tipo del
		//         colegio. Con este bloque antes de los grados, la relación
		//         quedaba vacía y el colegio no ofrecía ningún grado.
		for _, c := range sel.Colegios {
			if err := seedColegioGradosTx(tx, c.Nombre, tipoDeColegio(c.Tipo)); err != nil {
				return err
			}
		}

		// 5b. Días de clase y asignaturas por colegio.
		for _, c := range sel.Colegios {
			if _, err := tx.Exec(
				"INSERT OR IGNORE INTO colegio_dias_asistencia "+
					"(colegio_id, lunes, martes, miercoles, jueves, viernes, sabado, domingo) "+
					"SELECT id, ?, ?, ?, ?, ?, ?, ? FROM colegio WHERE nombre = ?",
				boolInt(c.Dias.Lunes), boolInt(c.Dias.Martes), boolInt(c.Dias.Miercoles),
				boolInt(c.Dias.Jueves), boolInt(c.Dias.Viernes), boolInt(c.Dias.Sabado),
				boolInt(c.Dias.Domingo), c.Nombre,
			); err != nil {
				return fmt.Errorf("sembrando los días de asistencia de %q: %w", c.Nombre, err)
			}
			for _, a := range c.Asignaturas {
				if _, err := tx.Exec(
					"INSERT OR IGNORE INTO colegio_asignatura (colegio_id, asignatura_id) "+
						"SELECT co.id, a.id FROM colegio co, asignatura a "+
						"WHERE co.nombre = ? AND a.nombre = ?",
					c.Nombre, a,
				); err != nil {
					return fmt.Errorf("sembrando la relación colegio/asignatura %q-%q: %w", c.Nombre, a, err)
				}
			}
		}

		// 6. Secciones seleccionadas.
		for _, nombre := range sel.Secciones {
			if _, err := tx.Exec(
				"INSERT OR IGNORE INTO seccion (nombre) VALUES (?)", nombre,
			); err != nil {
				return fmt.Errorf("sembrando sección %q: %w", nombre, err)
			}
		}

		// 7. Producto cartesiano grado × asignatura (solo de los elegidos).
		if len(sel.Grados) > 0 && len(sel.Asignaturas) > 0 {
			phG := placeholders(len(sel.Grados))
			phA := placeholders(len(sel.Asignaturas))
			args := make([]any, 0, len(sel.Grados)+len(sel.Asignaturas))
			for _, g := range sel.Grados {
				args = append(args, g.Nombre)
			}
			for _, a := range sel.Asignaturas {
				args = append(args, a.Nombre)
			}
			sql := "INSERT OR IGNORE INTO grado_asignatura (grado_id, asignatura_id) " +
				"SELECT g.id, a.id FROM grado g CROSS JOIN asignatura a " +
				"WHERE g.nombre IN (" + phG + ") AND a.nombre IN (" + phA + ")"
			if _, err := tx.Exec(sql, args...); err != nil {
				return fmt.Errorf("sembrando grado_asignatura: %w", err)
			}
		}

		// 8. Si no hay ningún año lectivo activo, se activa el primero de los
		//    seleccionados (si no, la app no muestra nada: casi todo lo que
		//    consulta la asistencia filtra por el año activo).
		if err := activarPrimerAnoSiHaceFalta(tx); err != nil {
			return err
		}

		return nil
	})
}

// seedColegioGradosTx puebla `colegio_grado` para un colegio según su tipo.
//
// Es la versión transaccional de `seedColegioGradosFor` (que usa la conexión
// directa): dentro de una transacción hay que usar el mismo `tx` porque la
// base abre UNA sola conexión (`MaxOpenConns(1)`).
func seedColegioGradosTx(tx *sql.Tx, colegioNombre, tipo string) error {
	minGrado, maxGrado := 1, 6
	if tipo == "Secundaria" {
		minGrado, maxGrado = 7, 11
	}

	var colegioID int64
	if err := tx.QueryRow("SELECT id FROM colegio WHERE nombre = ?", colegioNombre).Scan(&colegioID); err != nil {
		// El colegio no existe (p. ej. ya estaba con otro nombre): no hay
		// nada que relacionar.
		return nil
	}

	rows, err := tx.Query("SELECT id, nombre, cualitativo FROM grado")
	if err != nil {
		return fmt.Errorf("leyendo los grados: %w", err)
	}
	type gradoRow struct {
		id          int64
		nombre      string
		cualitativo int64
	}
	var grados []gradoRow
	for rows.Next() {
		var g gradoRow
		if err := rows.Scan(&g.id, &g.nombre, &g.cualitativo); err != nil {
			rows.Close()
			return fmt.Errorf("leyendo los grados: %w", err)
		}
		grados = append(grados, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("leyendo los grados: %w", err)
	}

	for _, g := range grados {
		num, ok := parseGradeNumber(g.nombre)
		if !ok || num < minGrado || num > maxGrado {
			continue
		}
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO colegio_grado (colegio_id, grado_id, activo, cualitativo, updated_at) "+
				"VALUES (?, ?, 1, ?, datetime('now'))",
			colegioID, g.id, g.cualitativo,
		); err != nil {
			return fmt.Errorf("sembrando colegio_grado de %q: %w", colegioNombre, err)
		}
	}
	return nil
}

// activarPrimerAnoSiHaceFalta deja un año lectivo activo.
//
// El original en Rust no lo hace (su `seed_selected_data` inserta el año sin
// `activo`), pero sin año activo la app no muestra estudiantes ni asistencia
// (todo filtra por `ano_lectivo.activo = 1`). Es un no-op si ya hay uno.
func activarPrimerAnoSiHaceFalta(tx *sql.Tx) error {
	if _, err := tx.Exec(
		"UPDATE ano_lectivo SET activo = 1, updated_at = datetime('now') " +
			"WHERE id = (SELECT MIN(id) FROM ano_lectivo) " +
			"AND NOT EXISTS (SELECT 1 FROM ano_lectivo WHERE activo = 1)",
	); err != nil {
		return fmt.Errorf("activando el año lectivo: %w", err)
	}
	return nil
}

// SeedCatalogoPorDefecto siembra el catálogo por defecto (años, grados,
// secciones, asignaturas y un colegio de ejemplo).
//
// Es el equivalente de lo que hace el asistente "Configurar manualmente" con
// las opciones por defecto. NO lo usa `Seed` (el seed solo siembra cortes
// evaluativos): lo usan los tests y las situaciones en las que hace falta una
// base con catálogos.
func SeedCatalogoPorDefecto(conn *sql.DB) error {
	asignaturas := make([]string, 0, len(DefaultAsignaturas))
	for _, a := range DefaultAsignaturas {
		asignaturas = append(asignaturas, a.Nombre)
	}
	sel := SeedSelections{
		Anos: DefaultAnos,
		Colegios: []ColegioSeed{{
			Nombre:      DefaultColegio,
			Tipo:        "Primaria",
			Dias:        ColegioDias{Lunes: true, Martes: true, Miercoles: true, Jueves: true, Viernes: true},
			Asignaturas: asignaturas,
		}},
		Grados:      toSeedItems(DefaultGrados),
		Secciones:   DefaultSecciones,
		Asignaturas: toSeedItems(DefaultAsignaturas),
	}
	return SeedSelectedData(conn, sel)
}

// toSeedItems convierte `[]CatalogSeed` en `[]SeedItem`.
func toSeedItems(cats []CatalogSeed) []SeedItem {
	out := make([]SeedItem, 0, len(cats))
	for _, c := range cats {
		out = append(out, SeedItem{Nombre: c.Nombre, Cualitativo: c.Cualitativo})
	}
	return out
}
