package api

// Handlers de REPORTES y EXPORTACIONES.
//
// Estos comandos son de SOLO LECTURA y copian el comportamiento del original
// en Rust (`src-tauri/src/db.rs`):
//
//   - `estado_base_local`: el "estado" de la base local (¿hay estudiantes? ¿cuántos?
//     ¿ya hay colegio configurado?). Lo usa la pantalla de bienvenida para
//     avisar cuando el equipo ya traía datos de otro maestro.
//   - `get_grados_config_by_colegio`: los grados configurados para un colegio,
//     con su `activo` y su `cualitativo`.
//
// ⚠️ Casing: el Rust declara `EstadoBaseLocal` SIN `rename_all`, así que sus
// campos viajan tal cual: `tieneEstudiantes`, `estudiantes`, `tieneEscuela`.
// `GradoColegioItem` sí lleva `rename_all = "camelCase"`, pero todos sus
// campos (`id`, `nombre`, `activo`, `cualitativo`) son de una sola palabra, así
// que el resultado es el mismo. El frontend NO cambia.

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"schooltracker/internal/db"
)

// ---------------------------------------------------------------------------
// Registro
// ---------------------------------------------------------------------------

// registerReports registra los comandos de reportes.
func registerReports(s *Service) {
	s.Register("estado_base_local", func(_ context.Context, _ map[string]any) (any, error) {
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return LeerEstadoBaseLocal(conn)
	})

	s.Register("get_grados_config_by_colegio", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID int64 `json:"colegioId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return GradosConfigPorColegio(conn, a.ColegioID)
	})

	// Grados y secciones con estudiantes activos en el colegio: alimenta los
	// interruptores "realistas" del modal de configuración.
	s.Register("get_colegio_uso", func(_ context.Context, args map[string]any) (any, error) {
		var a struct {
			ColegioID int64 `json:"colegioId"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		conn, err := db.Default()
		if err != nil {
			return nil, err
		}
		return UsoPorColegio(conn, a.ColegioID)
	})
}

// ---------------------------------------------------------------------------
// estado_base_local
// ---------------------------------------------------------------------------

// EstadoBaseLocal es el estado de la base local.
//
// Los nombres de campo son EXACTAMENTE los del Rust (`EstadoBaseLocal`, sin
// `rename_all`): `tieneEstudiantes`, `estudiantes`, `tieneEscuela`.
type EstadoBaseLocal struct {
	// TieneEstudiantes: hay estudiantes cargados (la base NO está en cero).
	TieneEstudiantes bool `json:"tieneEstudiantes"`
	// Estudiantes: cuántos estudiantes hay.
	Estudiantes int64 `json:"estudiantes"`
	// TieneEscuela: hay algún `schoolKey` de nube configurado (= esta base ya
	// pertenece a alguien). Es lo que distingue "instalación nueva" de
	// "equipo traspasado".
	TieneEscuela bool `json:"tieneEscuela"`
}

// EstadoBaseLocal calcula el estado de la base local.
//
// Copia el `estado_base_local` del Rust: cuenta los estudiantes de la VISTA
// `estudiante_activo` (los RETIRADOS no cuentan) y mira si hay `school_key` en
// `d1_config`.
func LeerEstadoBaseLocal(conn *sql.DB) (EstadoBaseLocal, error) {
	var estudiantes int64
	if err := conn.QueryRow("SELECT COUNT(*) FROM estudiante_activo").Scan(&estudiantes); err != nil {
		return EstadoBaseLocal{}, fmt.Errorf("Error contando estudiantes: %w", err)
	}

	var key string
	// La fila de `d1_config` puede no existir (instalación nueva): en ese caso
	// no hay escuela configurada.
	_ = conn.QueryRow("SELECT COALESCE(school_key, '') FROM d1_config LIMIT 1").Scan(&key)

	return EstadoBaseLocal{
		TieneEstudiantes: estudiantes > 0,
		Estudiantes:      estudiantes,
		TieneEscuela:     strings.TrimSpace(key) != "",
	}, nil
}

// ---------------------------------------------------------------------------
// get_grados_config_by_colegio
// ---------------------------------------------------------------------------

// GradoColegioItem es un grado configurado para un colegio.
//
// Es el `GradoColegioItem` del Rust (`rename_all = "camelCase"`); los nombres
// coinciden porque todos los campos son de una sola palabra.
type GradoColegioItem struct {
	ID          int64  `json:"id"`
	Nombre      string `json:"nombre"`
	Activo      bool   `json:"activo"`
	Cualitativo bool   `json:"cualitativo"`
}

// GradosConfigPorColegio devuelve los grados configurados para un colegio.
//
// Copia el `get_grados_config_by_colegio` del Rust: JOIN de `grado` con
// `colegio_grado`, ordenado por el número del grado (los primeros dos
// caracteres del nombre, convertidos a entero).
func GradosConfigPorColegio(conn *sql.DB, colegioID int64) ([]GradoColegioItem, error) {
	rows, err := conn.Query(
		"SELECT g.id, g.nombre, cg.activo, cg.cualitativo "+
			"FROM grado g "+
			"INNER JOIN colegio_grado cg ON g.id = cg.grado_id "+
			"WHERE cg.colegio_id = ? "+
			"ORDER BY CAST(SUBSTR(g.nombre, 1, 2) AS INTEGER)",
		colegioID,
	)
	if err != nil {
		return nil, fmt.Errorf("Error consultando los grados del colegio: %w", err)
	}
	defer rows.Close()

	items := []GradoColegioItem{}
	for rows.Next() {
		var it GradoColegioItem
		var activo, cualitativo int64
		if err := rows.Scan(&it.ID, &it.Nombre, &activo, &cualitativo); err != nil {
			return nil, fmt.Errorf("Error leyendo los grados del colegio: %w", err)
		}
		it.Activo = activo == 1
		it.Cualitativo = cualitativo == 1
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("Error leyendo los grados del colegio: %w", err)
	}
	return items, nil
}

// ---------------------------------------------------------------------------
// get_colegio_uso
// ---------------------------------------------------------------------------

// ColegioUsoItem es un grado o una sección con cuántos estudiantes activos
// tiene en un colegio.
type ColegioUsoItem struct {
	ID      int64  `json:"id"`
	Nombre  string `json:"nombre"`
	Alumnos int64  `json:"alumnos"`
}

// ColegioUso dice qué grados y secciones están REALMENTE en uso en un colegio.
//
// Lo consume `ColegioConfigModal`: los interruptores de grado y sección son un
// reflejo de los datos (encendidos solo donde hay estudiantes), no una
// preferencia guardada. `colegio_grado.activo` quedó como columna heredada: no
// la lee nadie más.
type ColegioUso struct {
	Grados    []ColegioUsoItem `json:"grados"`
	Secciones []ColegioUsoItem `json:"secciones"`
}

// UsoPorColegio cuenta estudiantes activos por grado y por sección.
//
// Los grados se devuelven todos (también los que están en cero) para que el
// modal pueda mostrarlos apagados; las secciones también, porque el catálogo
// es global y la lista completa ya la trae `get_secciones`.
func UsoPorColegio(conn *sql.DB, colegioID int64) (ColegioUso, error) {
	grados, err := queryUso(conn,
		"SELECT g.id, g.nombre, COUNT(e.id) "+
			"FROM grado g "+
			"LEFT JOIN estudiante_activo e ON e.grado_id = g.id AND e.colegio_id = ? "+
			"GROUP BY g.id, g.nombre "+
			"ORDER BY CAST(SUBSTR(g.nombre, 1, 2) AS INTEGER), g.nombre",
		colegioID,
	)
	if err != nil {
		return ColegioUso{}, fmt.Errorf("Error contando estudiantes por grado: %w", err)
	}

	secciones, err := queryUso(conn,
		"SELECT s.id, s.nombre, COUNT(e.id) "+
			"FROM seccion s "+
			"LEFT JOIN estudiante_activo e ON e.seccion_id = s.id AND e.colegio_id = ? "+
			"GROUP BY s.id, s.nombre "+
			"ORDER BY s.nombre",
		colegioID,
	)
	if err != nil {
		return ColegioUso{}, fmt.Errorf("Error contando estudiantes por sección: %w", err)
	}

	return ColegioUso{Grados: grados, Secciones: secciones}, nil
}

// queryUso ejecuta una consulta `(id, nombre, conteo)`.
func queryUso(conn *sql.DB, query string, args ...any) ([]ColegioUsoItem, error) {
	rows, err := conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []ColegioUsoItem{}
	for rows.Next() {
		var it ColegioUsoItem
		if err := rows.Scan(&it.ID, &it.Nombre, &it.Alumnos); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}
