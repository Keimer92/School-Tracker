package api

import (
	"context"
	"database/sql"
	"fmt"
	"sort"

	"schooltracker/internal/db"
)

// ---------------------------------------------------------------------------
// Dashboard
// ---------------------------------------------------------------------------

// gradoCount es el total de estudiantes de un grado.
type gradoCount struct {
	Grado string `json:"grado"`
	Count int64  `json:"count"`
}

// gradoSeccionCount es el total de estudiantes de una combinación real
// (colegio, grado, sección).
type gradoSeccionCount struct {
	Grado   string `json:"grado"`
	Seccion string `json:"seccion"`
	Colegio string `json:"colegio"`
	Count   int64  `json:"count"`
}

// dashboardStats es la respuesta de `get_dashboard_stats`.
//
// Los nombres replican el struct `DashboardStats` de Rust, que serializa con
// `rename_all = "camelCase"`.
type dashboardStats struct {
	TotalEstudiantes           int64               `json:"totalEstudiantes"`
	TotalNotas                 int64               `json:"totalNotas"`
	TotalAsistencias           int64               `json:"totalAsistencias"`
	TotalGrados                int64               `json:"totalGrados"`
	TotalColegios              int64               `json:"totalColegios"`
	TotalSecciones             int64               `json:"totalSecciones"`
	TotalAsignaturas           int64               `json:"totalAsignaturas"`
	AnoActivo                  string              `json:"anoActivo"`
	ColegioActivo              string              `json:"colegioActivo"`
	EstudiantesHoy             int64               `json:"estudiantesHoy"`
	PresentesHoy               int64               `json:"presentesHoy"`
	AusentesHoy                int64               `json:"ausentesHoy"`
	JustificadosHoy            int64               `json:"justificadosHoy"`
	EstudiantesPorGrado        []gradoCount        `json:"estudiantesPorGrado"`
	EstudiantesPorGradoSeccion []gradoSeccionCount `json:"estudiantesPorGradoSeccion"`
}

// detalleItem es un ítem de las cards del dashboard.
type detalleItem struct {
	Nombre      string  `json:"nombre"`
	Colegio     *string `json:"colegio"`
	Actualizado string  `json:"actualizado"`
}

func registerDashboard(s *Service) {
	s.Register("get_dashboard_stats", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			FechaHoy  string `json:"fechaHoy"`
			ColegioID *int64 `json:"colegioId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return dashboardStatsOf(a.FechaHoy, a.ColegioID)
	})

	s.Register("get_dashboard_detalle", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			Tipo      string `json:"tipo"`
			ColegioID *int64 `json:"colegioId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		return dashboardDetalle(a.Tipo, a.ColegioID)
	})
}

func dashboardStatsOf(fechaHoy string, colegioID *int64) (dashboardStats, error) {
	conn, err := db.Default()
	if err != nil {
		return dashboardStats{}, err
	}

	stats := dashboardStats{
		EstudiantesPorGrado:        []gradoCount{},
		EstudiantesPorGradoSeccion: []gradoSeccionCount{},
	}

	// --- contadores ---
	counters := []struct {
		sql  string
		dest *int64
	}{
		{"SELECT COUNT(*) FROM estudiante_activo", &stats.TotalEstudiantes},
		{"SELECT COUNT(*) FROM nota", &stats.TotalNotas},
		{"SELECT COUNT(*) FROM asistencia", &stats.TotalAsistencias},
		{"SELECT COUNT(*) FROM colegio", &stats.TotalColegios},
		{"SELECT COUNT(*) FROM asignatura", &stats.TotalAsignaturas},
	}
	for _, c := range counters {
		if err := conn.QueryRow(c.sql).Scan(c.dest); err != nil {
			return dashboardStats{}, err
		}
	}

	// Con colegio seleccionado, los totales se filtran por colegio.
	if colegioID != nil {
		if err := conn.QueryRow(
			"SELECT COUNT(*) FROM estudiante_activo WHERE colegio_id = ?", *colegioID,
		).Scan(&stats.TotalEstudiantes); err != nil {
			return dashboardStats{}, err
		}
		if err := conn.QueryRow(
			"SELECT COUNT(n.estudiante_id) FROM nota n JOIN estudiante e ON n.estudiante_id = e.id WHERE e.colegio_id = ?",
			*colegioID,
		).Scan(&stats.TotalNotas); err != nil {
			return dashboardStats{}, err
		}
		if err := conn.QueryRow(
			"SELECT COUNT(a.id) FROM asistencia a JOIN estudiante e ON a.estudiante_id = e.id WHERE e.colegio_id = ?",
			*colegioID,
		).Scan(&stats.TotalAsistencias); err != nil {
			return dashboardStats{}, err
		}
	}

	// Grados y secciones REALES: los catálogos grado/seccion son genéricos y
	// compartidos entre colegios, así que la unidad real es la COMBINACIÓN
	// (colegio, grado) / (colegio, sección) que existe entre los estudiantes.
	if err := conn.QueryRow(
		`SELECT COALESCE(COUNT(*), 0) FROM (
			SELECT DISTINCT colegio_id, grado_id FROM estudiante_activo
			WHERE grado_id IS NOT NULL AND (? IS NULL OR colegio_id = ?)
		)`, colegioID, colegioID,
	).Scan(&stats.TotalGrados); err != nil {
		return dashboardStats{}, err
	}

	if err := conn.QueryRow(
		`SELECT COALESCE(COUNT(*), 0) FROM (
			SELECT DISTINCT colegio_id, seccion_id FROM estudiante_activo
			WHERE seccion_id IS NOT NULL AND (? IS NULL OR colegio_id = ?)
		)`, colegioID, colegioID,
	).Scan(&stats.TotalSecciones); err != nil {
		return dashboardStats{}, err
	}

	// --- año y colegio activos ---
	_ = conn.QueryRow("SELECT COALESCE(nombre, '') FROM ano_lectivo WHERE activo = 1 LIMIT 1").
		Scan(&stats.AnoActivo)

	if colegioID != nil {
		_ = conn.QueryRow("SELECT COALESCE(nombre, '') FROM colegio WHERE id = ?", *colegioID).
			Scan(&stats.ColegioActivo)
	} else {
		_ = conn.QueryRow("SELECT COALESCE(nombre, '') FROM colegio WHERE activo = 1 LIMIT 1").
			Scan(&stats.ColegioActivo)
	}

	// --- asistencia de hoy ---
	if colegioID != nil {
		err = conn.QueryRow(
			`SELECT COUNT(a.id) FROM asistencia a JOIN estudiante e ON a.estudiante_id = e.id
			 WHERE a.fecha = ? AND e.colegio_id = ?`, fechaHoy, *colegioID,
		).Scan(&stats.EstudiantesHoy)
	} else {
		err = conn.QueryRow("SELECT COUNT(*) FROM asistencia WHERE fecha = ?", fechaHoy).
			Scan(&stats.EstudiantesHoy)
	}
	if err != nil {
		return dashboardStats{}, err
	}

	if colegioID != nil {
		err = conn.QueryRow(
			`SELECT COALESCE(SUM(CASE WHEN a.estado = 'P' THEN 1 ELSE 0 END), 0),
			        COALESCE(SUM(CASE WHEN a.estado = 'A' THEN 1 ELSE 0 END), 0),
			        COALESCE(SUM(CASE WHEN a.estado = 'J' THEN 1 ELSE 0 END), 0)
			 FROM asistencia a JOIN estudiante e ON a.estudiante_id = e.id
			 WHERE a.fecha = ? AND e.colegio_id = ?`, fechaHoy, *colegioID,
		).Scan(&stats.PresentesHoy, &stats.AusentesHoy, &stats.JustificadosHoy)
	} else {
		err = conn.QueryRow(
			`SELECT COALESCE(SUM(CASE WHEN estado = 'P' THEN 1 ELSE 0 END), 0),
			        COALESCE(SUM(CASE WHEN estado = 'A' THEN 1 ELSE 0 END), 0),
			        COALESCE(SUM(CASE WHEN estado = 'J' THEN 1 ELSE 0 END), 0)
			 FROM asistencia WHERE fecha = ?`, fechaHoy,
		).Scan(&stats.PresentesHoy, &stats.AusentesHoy, &stats.JustificadosHoy)
	}
	if err != nil {
		return dashboardStats{}, err
	}

	// --- estudiantes por grado y sección ---
	rows, err := conn.Query(
		`SELECT g.nombre, s.nombre, c.nombre, COUNT(e.id)
		 FROM estudiante_activo e
		 JOIN grado g ON e.grado_id = g.id
		 JOIN seccion s ON e.seccion_id = s.id
		 JOIN colegio c ON e.colegio_id = c.id
		 WHERE (? IS NULL OR e.colegio_id = ?)
		 GROUP BY e.colegio_id, e.grado_id, e.seccion_id
		 ORDER BY c.nombre, g.nombre, s.nombre`, colegioID, colegioID)
	if err != nil {
		return dashboardStats{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var gs gradoSeccionCount
		if err := rows.Scan(&gs.Grado, &gs.Seccion, &gs.Colegio, &gs.Count); err != nil {
			return dashboardStats{}, err
		}
		stats.EstudiantesPorGradoSeccion = append(stats.EstudiantesPorGradoSeccion, gs)
	}
	if err := rows.Err(); err != nil {
		return dashboardStats{}, err
	}

	// Resumen por grado (sumando todas las secciones), ordenado alfabéticamente.
	porGrado := map[string]int64{}
	for _, gs := range stats.EstudiantesPorGradoSeccion {
		porGrado[gs.Grado] += gs.Count
	}
	nombres := make([]string, 0, len(porGrado))
	for g := range porGrado {
		nombres = append(nombres, g)
	}
	sort.Strings(nombres)
	for _, g := range nombres {
		stats.EstudiantesPorGrado = append(stats.EstudiantesPorGrado, gradoCount{Grado: g, Count: porGrado[g]})
	}

	return stats, nil
}

func dashboardDetalle(tipo string, colegioID *int64) ([]detalleItem, error) {
	conn, err := db.Default()
	if err != nil {
		return nil, err
	}

	items := []detalleItem{}

	switch tipo {
	case "colegio":
		rows, err := conn.Query("SELECT nombre, COALESCE(updated_at, '') FROM colegio ORDER BY nombre")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var it detalleItem
			if err := rows.Scan(&it.Nombre, &it.Actualizado); err != nil {
				return nil, err
			}
			items = append(items, it)
		}
		return items, rows.Err()

	case "grado", "seccion":
		// La columna de la tabla cambia por tipo: se construye la consulta de
		// forma segura porque `tabla`/`col` son constantes internas, no entrada
		// del usuario.
		//
		// `colEstudiante` es la columna del ALUMNO (`estudiante_activo`):
		// `e.grado_id` o `e.seccion_id`. Antes se pasaba `col` ("g"/"s") y la
		// consulta quedaba `e.g_id` / `e.s_id` → error de SQL en TODAS las
		// llamadas con tipo "grado" y "seccion" (bug real detectado por el
		// script de paridad contra la referencia Rust).
		tabla, col, colEstudiante := "grado", "g", "grado_id"
		if tipo == "seccion" {
			tabla, col, colEstudiante = "seccion", "s", "seccion_id"
		}
		query := fmt.Sprintf(
			`SELECT DISTINCT c.nombre, %s.nombre, COALESCE(%s.updated_at, '')
			 FROM estudiante_activo e
			 JOIN %s %s ON e.%s = %s.id
			 JOIN colegio c ON e.colegio_id = c.id
			 WHERE (? IS NULL OR e.colegio_id = ?)
			 ORDER BY c.nombre, %s.nombre`,
			col, col, tabla, col, colEstudiante, col, col,
		)
		rows, err := conn.Query(query, colegioID, colegioID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var colegio, nombre, actualizado string
			if err := rows.Scan(&colegio, &nombre, &actualizado); err != nil {
				return nil, err
			}
			c := colegio
			items = append(items, detalleItem{Nombre: nombre, Colegio: &c, Actualizado: actualizado})
		}
		return items, rows.Err()

	case "asignatura":
		// Catálogo global de asignaturas (sin desglose por colegio), igual
		// que en el original en Rust.
		rows, err := conn.Query("SELECT nombre, COALESCE(updated_at, '') FROM asignatura ORDER BY nombre")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var nombre, actualizado string
			if err := rows.Scan(&nombre, &actualizado); err != nil {
				return nil, err
			}
			items = append(items, detalleItem{Nombre: nombre, Actualizado: actualizado})
		}
		return items, rows.Err()
	}

	return nil, fmt.Errorf("tipo desconocido: %q", tipo)
}

// unused evita que el compilador marque `sql` como importado sin usar cuando
// se compila con build tags que excluyen partes del archivo.
var _ = sql.ErrNoRows
