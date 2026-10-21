CREATE INDEX idx_ano_lectivo_sk ON "ano_lectivo"(sk, updated_at);

CREATE INDEX idx_ano_lectivo_updated ON "ano_lectivo"(updated_at);

CREATE INDEX idx_app_settings_sk ON app_settings(sk, updated_at);

CREATE INDEX idx_asignatura_sk ON "asignatura"(sk, updated_at);

CREATE INDEX idx_asignatura_updated ON "asignatura"(updated_at);

CREATE INDEX idx_asistencia_sk ON asistencia(sk, updated_at);

CREATE INDEX idx_asistencia_updated ON asistencia(updated_at);

CREATE INDEX idx_colegio_asignatura_sk ON colegio_asignatura(sk, updated_at);

CREATE INDEX idx_colegio_asignatura_updated ON colegio_asignatura(updated_at);

CREATE INDEX idx_colegio_dias_asistencia_sk ON colegio_dias_asistencia(sk, updated_at);

CREATE INDEX idx_colegio_dias_updated ON colegio_dias_asistencia(updated_at);

CREATE INDEX idx_colegio_grado_sk ON colegio_grado(sk, updated_at);

CREATE INDEX idx_colegio_sk ON "colegio"(sk, updated_at);

CREATE INDEX idx_colegio_updated ON "colegio"(updated_at);

CREATE INDEX idx_config_calif_updated ON configuracion_calificacion(updated_at);

CREATE INDEX idx_configuracion_calificacion_sk ON configuracion_calificacion(sk, updated_at);

CREATE INDEX idx_corte_evaluativo_sk ON "corte_evaluativo"(sk, updated_at);

CREATE INDEX idx_corte_updated ON "corte_evaluativo"(updated_at);

CREATE UNIQUE INDEX idx_criterio_indicador_orden ON criterio(indicador_id, orden);

CREATE INDEX idx_criterio_sk ON criterio(sk, updated_at);

CREATE INDEX idx_criterio_updated ON criterio(updated_at);

CREATE INDEX idx_dia_sin_clases_sk ON dia_sin_clases(sk, updated_at);

CREATE UNIQUE INDEX idx_dia_sin_clases_unica ON dia_sin_clases(colegio_id, IFNULL(grado_id, 0), IFNULL(seccion_id, 0), fecha);

CREATE INDEX idx_estudiante_retirado_sk ON estudiante_retirado(sk, updated_at);

CREATE INDEX idx_estudiante_sk ON "estudiante"(sk, updated_at);

CREATE INDEX idx_estudiante_updated ON "estudiante"(updated_at);

CREATE INDEX idx_grado_asignatura_sk ON grado_asignatura(sk, updated_at);

CREATE INDEX idx_grado_asignatura_updated ON grado_asignatura(updated_at);

CREATE INDEX idx_grado_sk ON "grado"(sk, updated_at);

CREATE INDEX idx_grado_updated ON "grado"(updated_at);

CREATE INDEX idx_indicador_colegio_seccion_activo_sk ON indicador_colegio_seccion_activo(sk, updated_at);

CREATE INDEX idx_indicador_sk ON indicador(sk, updated_at);

CREATE INDEX idx_indicador_updated ON indicador(updated_at);

CREATE UNIQUE INDEX idx_instrumento_plantilla_nombre ON instrumento_plantilla(nombre);

CREATE INDEX idx_instrumento_plantilla_sk ON instrumento_plantilla(sk, updated_at);

CREATE INDEX idx_mult_calif_updated ON multiplicador_calificacion(updated_at);

CREATE INDEX idx_multiplicador_calificacion_sk ON multiplicador_calificacion(sk, updated_at);

CREATE INDEX idx_nota_sk ON nota(sk, updated_at);

CREATE INDEX idx_nota_updated ON nota(updated_at);

CREATE INDEX idx_seccion_sk ON "seccion"(sk, updated_at);

CREATE INDEX idx_seccion_updated ON "seccion"(updated_at);

CREATE INDEX idx_tombstone_updated ON "sync_tombstone_old"(updated_at);