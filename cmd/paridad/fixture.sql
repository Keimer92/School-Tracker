-- ===========================================================================
-- FIXTURE DE PARIDAD (compartido por el generador Rust y el generador Go)
-- ===========================================================================
--
-- Este archivo es la ÚNICA fuente de datos de prueba. Se aplica, IDENTICO,
-- sobre la base temporal de cada implementación (después del esquema y de las
-- migraciones). Por eso las dos bases quedan con exactamente el mismo
-- contenido y cualquier diferencia en la salida de un comando es una
-- diferencia REAL de implementación, no del fixture.
--
-- Reglas:
--   - Todo con `INSERT OR IGNORE` (idempotente).
--   - IDs explícitos y fijos: el orden de las filas es parte del contrato
--     (el frontend asume el orden de la consulta).
--   - Sin `datetime('now')` en los datos: los `updated_at` se fijan para que
--     las dos bases sean byte a byte iguales.
--
-- Los catálogos se completan con TODOS los valores que la app necesita para
-- que los comandos con datos no devuelvan listas vacías (si una lista está
-- vacía en un lado y no en el otro, la comparación no dice nada útil).
-- ===========================================================================

-- ── Años lectivos ──────────────────────────────────────────────────────────
INSERT OR IGNORE INTO ano_lectivo (id, nombre, activo, cualitativo, updated_at)
VALUES (1, '2026', 1, 0, '2026-01-01 00:00:00'),
       (2, '2027', 0, 0, '2026-01-01 00:00:00');

-- ── Cortes evaluativos (el Rust ya los siembra; acá se fijan los ids) ─────
INSERT OR IGNORE INTO corte_evaluativo (id, nombre, activo, cualitativo, updated_at)
VALUES (1, '1er corte evaluativo', 0, 0, '2026-01-01 00:00:00'),
       (2, '2do corte evaluativo', 0, 0, '2026-01-01 00:00:00'),
       (3, '3er corte evaluativo', 0, 0, '2026-01-01 00:00:00'),
       (4, '4to corte evaluativo', 0, 0, '2026-01-01 00:00:00');

-- ── Grados (1er y 2do cualitativos, como en el original) ──────────────────
INSERT OR IGNORE INTO grado (id, nombre, cualitativo, updated_at)
VALUES (1, '1er grado', 1, '2026-01-01 00:00:00'),
       (2, '2do grado', 1, '2026-01-01 00:00:00'),
       (3, '3er grado', 0, '2026-01-01 00:00:00'),
       (4, '4to grado', 0, '2026-01-01 00:00:00');

-- ── Secciones ─────────────────────────────────────────────────────────────
INSERT OR IGNORE INTO seccion (id, nombre, cualitativo, updated_at)
VALUES (1, 'A', 0, '2026-01-01 00:00:00'),
       (2, 'B', 0, '2026-01-01 00:00:00'),
       (3, 'C', 0, '2026-01-01 00:00:00');

-- ── Asignaturas (2 cuantitativas + 2 cualitativas) ────────────────────────
INSERT OR IGNORE INTO asignatura (id, nombre, cualitativo, updated_at)
VALUES (1, 'Matematicas', 0, '2026-01-01 00:00:00'),
       (2, 'Ingles', 0, '2026-01-01 00:00:00'),
       (3, 'TAC', 1, '2026-01-01 00:00:00'),
       (4, 'AEP', 1, '2026-01-01 00:00:00');

-- ── Colegios ──────────────────────────────────────────────────────────────
INSERT OR IGNORE INTO colegio (id, nombre, activo, cualitativo, orden, tipo, updated_at)
VALUES (1, 'Colegio Paridad', 1, 0, 1, 'Primaria', '2026-01-01 00:00:00'),
       (2, 'Colegio Secundario', 0, 0, 2, 'Secundaria', '2026-01-01 00:00:00');

-- ── Escala cualitativa y multiplicadores ──────────────────────────────────
INSERT OR IGNORE INTO configuracion_calificacion (id, nombre, color, minimo, updated_at)
VALUES ('AA', 'Aprendizaje Avanzado', '#22c55e', 90, '2026-01-01 00:00:00'),
       ('AS', 'Aprendizaje Satisfactorio', '#3b82f6', 70, '2026-01-01 00:00:00'),
       ('AF', 'Aprendizaje Fundamental', '#eab308', 50, '2026-01-01 00:00:00'),
       ('AI', 'Aprendizaje Inicial', '#ef4444', 0, '2026-01-01 00:00:00');

INSERT OR IGNORE INTO multiplicador_calificacion (id, multiplicador, updated_at)
VALUES ('AA', 1.0, '2026-01-01 00:00:00'),
       ('AS', 0.85, '2026-01-01 00:00:00'),
       ('AF', 0.65, '2026-01-01 00:00:00'),
       ('AI', 0.40, '2026-01-01 00:00:00');

-- ── Relaciones colegio ↔ grado / asignatura ───────────────────────────────
INSERT OR IGNORE INTO colegio_grado (colegio_id, grado_id, activo, cualitativo, updated_at)
VALUES (1, 1, 1, 1, '2026-01-01 00:00:00'),
       (1, 2, 1, 1, '2026-01-01 00:00:00'),
       (1, 3, 1, 0, '2026-01-01 00:00:00'),
       (1, 4, 1, 0, '2026-01-01 00:00:00'),
       (2, 3, 1, 0, '2026-01-01 00:00:00'),
       (2, 4, 1, 0, '2026-01-01 00:00:00');

INSERT OR IGNORE INTO colegio_asignatura (colegio_id, asignatura_id, updated_at)
VALUES (1, 1, '2026-01-01 00:00:00'),
       (1, 2, '2026-01-01 00:00:00'),
       (1, 3, '2026-01-01 00:00:00'),
       (1, 4, '2026-01-01 00:00:00'),
       (2, 1, '2026-01-01 00:00:00'),
       (2, 2, '2026-01-01 00:00:00');

-- Solo algunas asignaturas están asignadas a los grados: `get_subjects_by_grade`
-- usa un LEFT JOIN y devuelve TODAS las asignaturas (las no asignadas vienen
-- con `ga.grado_id IS NULL`), así que el fixture tiene que tener una mezcla.
INSERT OR IGNORE INTO grado_asignatura (grado_id, asignatura_id, updated_at)
VALUES (1, 1, '2026-01-01 00:00:00'),
       (1, 3, '2026-01-01 00:00:00'),
       (2, 1, '2026-01-01 00:00:00'),
       (2, 3, '2026-01-01 00:00:00'),
       (3, 1, '2026-01-01 00:00:00'),
       (3, 2, '2026-01-01 00:00:00'),
       (4, 1, '2026-01-01 00:00:00'),
       (4, 2, '2026-01-01 00:00:00');

INSERT OR IGNORE INTO colegio_dias_asistencia
    (colegio_id, lunes, martes, miercoles, jueves, viernes, sabado, domingo, updated_at)
VALUES (1, 1, 1, 1, 1, 1, 0, 0, '2026-01-01 00:00:00');

-- ── Estudiantes ───────────────────────────────────────────────────────────
-- 5 estudiantes activos (uno de ellos en el año lectivo 2027, para que el
-- filtro por año lectivo se note) + 1 retirado (que no aparece en la vista
-- `estudiante_activo`).
INSERT OR IGNORE INTO estudiante
    (id, nombre, codigo, sexo, ano_lectivo_id, grado_id, seccion_id, colegio_id, foto, updated_at)
VALUES (1, 'Estudiante Alfa',   'PAR-001', 'M', 1, 1, 1, 1, NULL,        '2026-02-01 00:00:00'),
       (2, 'Estudiante Beta',   'PAR-002', 'F', 1, 1, 1, 1, NULL,        '2026-02-01 00:00:00'),
       (3, 'Estudiante Gamma',  'PAR-003', 'M', 1, 1, 2, 1, NULL,        '2026-02-01 00:00:00'),
       (4, 'Estudiante Delta',  'PAR-004', 'F', 1, 2, 1, 1, NULL,        '2026-02-01 00:00:00'),
       (5, 'Estudiante Epsilon','PAR-005', 'M', 2, 3, 1, 1, NULL,        '2026-02-01 00:00:00'),
       (6, 'Estudiante Retirado','PAR-006','F', 1, 1, 1, 1, NULL,        '2026-02-01 00:00:00');

INSERT OR IGNORE INTO estudiante_retirado (id, estudiante_id, fecha_retiro, motivo, updated_at)
VALUES (1, 6, '2026-02-15', 'traslado de colegio', '2026-02-15 00:00:00');

-- ── Indicadores y criterios ───────────────────────────────────────────────
-- Para (grado 1, asignatura 1, corte 1, año 1) hay UN indicador activo: así
-- `get_evaluation_config` no dispara su auto-siembra (que mutaría la base) y
-- la comparación queda sobre datos estables.
INSERT OR IGNORE INTO indicador
    (id, grado_id, asignatura_id, corte_evaluativo_id, ano_lectivo_id, orden, descripcion, activo, instrumento, plantilla_id, updated_at)
VALUES (1, 1, 1, 1, 1, 1, 'Indicador Alpha', 1, 'escala', NULL, '2026-02-01 00:00:00'),
       (2, 1, 3, 1, 1, 2, 'Indicador Beta',  1, 'escala', NULL, '2026-02-01 00:00:00'),
       (3, 2, 1, 1, 1, 1, 'Indicador Gamma', 0, 'escala', NULL, '2026-02-01 00:00:00');

INSERT OR IGNORE INTO criterio (id, indicador_id, orden, descripcion, puntaje_maximo, updated_at)
VALUES (1, 1, 1, 'Criterio A1', 10, '2026-02-01 00:00:00'),
       (2, 1, 2, 'Criterio A2', 20, '2026-02-01 00:00:00'),
       (3, 2, 1, 'Criterio B1', 30, '2026-02-01 00:00:00'),
       (4, 3, 1, 'Criterio G1', 40, '2026-02-01 00:00:00');

INSERT OR IGNORE INTO indicador_colegio_seccion_activo
    (colegio_id, seccion_id, indicador_id, activo, updated_at)
VALUES (1, 1, 1, 1, '2026-02-01 00:00:00'),
       (1, 2, 1, 0, '2026-02-01 00:00:00');

-- ── Notas ─────────────────────────────────────────────────────────────────
INSERT OR IGNORE INTO nota
    (estudiante_id, criterio_id, valor, corte_evaluativo_id, asignatura_id, updated_at)
VALUES (1, 1, 85.0, 1, 1, '2026-03-01 00:00:00'),
       (1, 2, 90.0, 1, 1, '2026-03-01 00:00:00'),
       (2, 1, 70.0, 1, 1, '2026-03-01 00:00:00'),
       (2, 2, 55.0, 1, 1, '2026-03-01 00:00:00'),
       (3, 3, 95.0, 1, 3, '2026-03-01 00:00:00'),
       (4, 4, 60.0, 1, 1, '2026-03-01 00:00:00');

-- ── Asistencia ───────────────────────────────────────────────────────────
INSERT OR IGNORE INTO asistencia (id, estudiante_id, fecha, estado, observacion, updated_at)
VALUES (1, 1, '2026-03-02', 'P', NULL,         '2026-03-02 00:00:00'),
       (2, 2, '2026-03-02', 'A', 'enfermedad',  '2026-03-02 00:00:00'),
       (3, 1, '2026-03-03', 'J', '',            '2026-03-03 00:00:00'),
       (4, 3, '2026-03-02', 'P', NULL,         '2026-03-02 00:00:00'),
       (5, 4, '2026-03-03', 'P', NULL,         '2026-03-03 00:00:00');

-- ── Días sin clases (uno a nivel colegio y otro a nivel grado+sección) ────
INSERT OR IGNORE INTO dia_sin_clases (id, colegio_id, grado_id, seccion_id, fecha, descripcion, updated_at)
VALUES (1, 1, NULL, NULL, '2026-03-04', 'Feriado nacional', '2026-03-01 00:00:00'),
       (2, 1, 1,    1,    '2026-03-05', 'Evento escolar',  '2026-03-01 00:00:00');

-- ── Plantillas de instrumento ─────────────────────────────────────────────
INSERT OR IGNORE INTO instrumento_plantilla (id, nombre, tipo, definicion, updated_at)
VALUES (1, 'Plantilla Escala', 'escala', '{"opciones":["AA","AS","AF","AI"]}', '2026-03-01 00:00:00'),
       (2, 'Plantilla Rúbrica', 'rubrica', '{"filas":3}', '2026-03-01 00:00:00');
