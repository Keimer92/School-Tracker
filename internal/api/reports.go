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
