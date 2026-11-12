package db

// Periodo del año lectivo: los meses en los que la escuela da clases.
//
// El problema que resuelve: el calendario escolar colombiano NO cubre todo el
// año (enero y diciembre son vacaciones). Sin un periodo, la app pedía
// asistencias en días que no correspondían.
//
// REGLA DE ORO (la repiten TODOS los consumidores, Go y Java):
//
//   - Las dos fechas en NULL  → el año lectivo NO restringe nada.
//   - Solo `fecha_inicio`     → desde esa fecha en adelante.
//   - Solo `fecha_fin`        → hasta esa fecha.
//   - Las dos fechas          → intervalo INCLUSIVO [inicio, fin].
//
// Las fechas se comparan como TEXTO: el formato 'YYYY-MM-DD' ordena
// lexicográficamente igual que cronológicamente, así que no hace falta
// parsearlas (ni convertir a zona horaria, que es donde estos filtros suelen
// fallar).

import (
	"database/sql"
	"fmt"
	"strings"
)

// PeriodoAnoLectivo son las fechas que delimitan un año lectivo.
type PeriodoAnoLectivo struct {
	// Inicio: primer día lectivo ('YYYY-MM-DD'). Vacío = sin límite inferior.
	Inicio string `json:"inicio"`
	// Fin: último día lectivo ('YYYY-MM-DD'). Vacío = sin límite superior.
	Fin string `json:"fin"`
}

// Vacio indica que el periodo no restringe nada.
func (p PeriodoAnoLectivo) Vacio() bool {
	return p.Inicio == "" && p.Fin == ""
}

// Contiene dice si la fecha cae dentro del periodo.
//
// La comparación es lexicográfica sobre 'YYYY-MM-DD', que es equivalente a la
// cronológica. Una fecha vacía o mal formada se considera FUERA del periodo:
// es el lado conservador (no se pide asistencia si no se sabe).
func (p PeriodoAnoLectivo) Contiene(fecha string) bool {
	if p.Vacio() {
		return true
	}
	if fecha == "" {
		return false
	}
	if p.Inicio != "" && fecha < p.Inicio {
		return false
	}
	if p.Fin != "" && fecha > p.Fin {
		return false
	}
	return true
}

// PeriodoAnoLectivoActivo devuelve el periodo del año lectivo ACTIVO.
//
// Es el año con `activo = 1` (el sistema solo deja un año activo a la vez).
// Si no hay ningún año activo, o el activo no tiene periodo, devuelve un
// periodo VACÍO: sin restricciones (comportamiento previo).
func PeriodoAnoLectivoActivo(conn *sql.DB) (PeriodoAnoLectivo, error) {
	var inicio, fin sql.NullString
	err := conn.QueryRow(
		"SELECT fecha_inicio, fecha_fin FROM ano_lectivo WHERE activo = 1 LIMIT 1",
	).Scan(&inicio, &fin)
	if err == sql.ErrNoRows {
		return PeriodoAnoLectivo{}, nil
	}
	if err != nil {
		return PeriodoAnoLectivo{}, fmt.Errorf("leyendo el periodo del año lectivo activo: %w", err)
	}
	return PeriodoAnoLectivo{
		Inicio: strings.TrimSpace(inicio.String),
		Fin:    strings.TrimSpace(fin.String),
	}, nil
}

// AnioLectivoEnPeriodo dice si la fecha cae dentro del periodo del año
// lectivo activo.
//
// Es el filtro que se aplica a TODAS las consultas de asistencia pendiente:
// si la fecha está fuera del periodo lectivo, no se pide asistencia de nadie.
//
// Si no hay año activo o el periodo está vacío → `true` (sin restricciones).
func AnioLectivoEnPeriodo(conn *sql.DB, fecha string) (bool, error) {
	periodo, err := PeriodoAnoLectivoActivo(conn)
	if err != nil {
		return false, err
	}
	return periodo.Contiene(fecha), nil
}

// ActualizarPeriodoAnoLectivo guarda el periodo de un año lectivo.
//
// Las fechas vacías se guardan como NULL (sin restricción). Se rechazan los
// pares invertidos (inicio > fin): un periodo imposible dejaría al docente
// sin poder registrar asistencias en todo el año.
func ActualizarPeriodoAnoLectivo(conn *sql.DB, id int64, inicio, fin string) error {
	inicio = strings.TrimSpace(inicio)
	fin = strings.TrimSpace(fin)
	if inicio != "" && fin != "" && inicio > fin {
		return fmt.Errorf("la fecha de inicio (%s) es posterior a la de fin (%s)", inicio, fin)
	}
	_, err := conn.Exec(
		"UPDATE ano_lectivo SET fecha_inicio = ?, fecha_fin = ?, updated_at = datetime('now') WHERE id = ?",
		nullIfEmpty(inicio), nullIfEmpty(fin), id,
	)
	if err != nil {
		return fmt.Errorf("actualizando el periodo del año lectivo %d: %w", id, err)
	}
	return nil
}

// nullIfEmpty convierte "" en NULL (para guardar "sin límite" de verdad).
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
