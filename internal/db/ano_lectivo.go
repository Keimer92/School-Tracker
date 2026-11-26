package db

// School-year ordering rules.
//
// `ano_lectivo.nombre` is the business key (the D1 protocol reconciles by
// nombre) and must stay a four-digit calendar year. Two rules keep the catalog
// ordered and keep the per-year `app_settings` configuration meaningful:
//
//   - a new year must be GREATER than the greatest existing one;
//   - a year with data cannot be renamed, and an empty year can only be renamed
//     UPWARD (above every other year).
//
// These checks live here instead of in the generic catalog CRUD because
// `ano_lectivo` shares its handlers with `corte_evaluativo`, which has neither
// restriction.

import (
	"database/sql"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// nombreAnoLectivoRE accepts a four-digit calendar year such as 2026.
var nombreAnoLectivoRE = regexp.MustCompile(`^(19|20)[0-9]{2}$`)

// MaxAnoLectivo returns the greatest school year currently registered, or 0
// when the catalog is empty.
func MaxAnoLectivo(conn *sql.DB) (int, error) {
	var max sql.NullInt64
	if err := conn.QueryRow(
		"SELECT MAX(CAST(nombre AS INTEGER)) FROM ano_lectivo",
	).Scan(&max); err != nil {
		return 0, fmt.Errorf("reading the greatest school year: %w", err)
	}
	if !max.Valid {
		return 0, nil
	}
	return int(max.Int64), nil
}

// NombreAnoLectivo returns the current name of a school year. An empty string
// means the year does not exist.
func NombreAnoLectivo(conn *sql.DB, id int64) (string, error) {
	var nombre string
	err := conn.QueryRow("SELECT nombre FROM ano_lectivo WHERE id = ?", id).Scan(&nombre)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading school year %d: %w", id, err)
	}
	return strings.TrimSpace(nombre), nil
}

// AnoLectivoTieneDatos reports whether a school year already owns data that
// would make a rename unsafe: students, their notes/attendance, indicators, or
// per-year settings stored in `app_settings` under the year's name.
//
// The settings prefixes are the same ones the readers use:
//
//	ano_lectivo_corte_default:<nombre>
//	ano_lectivo_periodo:<nombre>
//	notas_corte_finalizado:<nombre>:<corte>
func AnoLectivoTieneDatos(conn *sql.DB, id int64) (bool, error) {
	nombre, err := NombreAnoLectivo(conn, id)
	if err != nil {
		return false, err
	}
	if nombre == "" {
		return false, nil
	}

	checks := []struct {
		query string
		args  []any
	}{
		{
			"SELECT COUNT(*) FROM estudiante WHERE ano_lectivo_id = ?",
			[]any{id},
		},
		{
			"SELECT COUNT(*) FROM nota WHERE estudiante_id IN (SELECT id FROM estudiante WHERE ano_lectivo_id = ?)",
			[]any{id},
		},
		{
			"SELECT COUNT(*) FROM asistencia WHERE estudiante_id IN (SELECT id FROM estudiante WHERE ano_lectivo_id = ?)",
			[]any{id},
		},
		{
			"SELECT COUNT(*) FROM indicador WHERE ano_lectivo_id = ?",
			[]any{id},
		},
		{
			"SELECT COUNT(*) FROM app_settings WHERE key = ? OR key = ? OR key LIKE ?",
			[]any{
				prefijoAnoCorteDefault + nombre,
				prefijoPeriodoAno + nombre,
				prefijoCorteFinalizado + nombre + ":%",
			},
		},
	}

	for _, c := range checks {
		var n int64
		if err := conn.QueryRow(c.query, c.args...).Scan(&n); err != nil {
			return false, fmt.Errorf("checking the data of school year %q: %w", nombre, err)
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

// ValidarAltaAnoLectivo checks the four-digit format and requires the new year
// to be greater than every year already registered.
func ValidarAltaAnoLectivo(conn *sql.DB, nombre string) error {
	nombre = strings.TrimSpace(nombre)
	n, err := numeroAnoLectivo(nombre)
	if err != nil {
		return err
	}
	max, err := MaxAnoLectivo(conn)
	if err != nil {
		return err
	}
	if n <= max {
		return fmt.Errorf(
			"the new school year (%s) must be greater than the last registered year (%d)",
			nombre, max,
		)
	}
	return nil
}

// ValidarRenombradoAnoLectivo allows renaming only an empty year, and only
// upward. Keeping the same name is a no-op (other fields may still be edited).
func ValidarRenombradoAnoLectivo(conn *sql.DB, id int64, nombre string) error {
	nombre = strings.TrimSpace(nombre)
	actual, err := NombreAnoLectivo(conn, id)
	if err != nil {
		return err
	}
	if actual == nombre {
		return nil
	}

	n, err := numeroAnoLectivo(nombre)
	if err != nil {
		return err
	}
	tieneDatos, err := AnoLectivoTieneDatos(conn, id)
	if err != nil {
		return err
	}
	if tieneDatos {
		return fmt.Errorf("a school year with data cannot be renamed (%s)", actual)
	}

	var max sql.NullInt64
	if err := conn.QueryRow(
		"SELECT MAX(CAST(nombre AS INTEGER)) FROM ano_lectivo WHERE id <> ?", id,
	).Scan(&max); err != nil {
		return fmt.Errorf("reading the other school years: %w", err)
	}
	if max.Valid && n <= int(max.Int64) {
		return fmt.Errorf(
			"the renamed school year (%s) must be greater than every other year (%d)",
			nombre, max.Int64,
		)
	}
	return nil
}

// numeroAnoLectivo parses a four-digit school-year name.
func numeroAnoLectivo(nombre string) (int, error) {
	if !nombreAnoLectivoRE.MatchString(nombre) {
		return 0, fmt.Errorf("the school year must be a four-digit calendar year (e.g. 2029)")
	}
	n, err := strconv.Atoi(nombre)
	if err != nil {
		return 0, fmt.Errorf("invalid school year %q: %w", nombre, err)
	}
	return n, nil
}
