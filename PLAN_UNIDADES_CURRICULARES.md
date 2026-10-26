# Plan de Implementación: Unidades Curriculares y Descriptores de Mallas

Este plan describe la arquitectura y pasos para incorporar el concepto de **Unidades Curriculares** (9 unidades al año divididas en 4 cortes evaluativos) y la **auto-carga de descriptores de indicadores e instrumentos** desde las *Mallas Curriculares* (`1st & 2nd.pdf`, `3rd & 4th.pdf`, `5th & 6th.pdf`), garantizando un impacto mínimo en la base de datos y manteniendo `NotasPage` 100% compatible.

---

## 1. Análisis de Requisitos y Estructura

### 1.1 Distribución Anual de Unidades e Indicadores
- **Total de unidades al año**: 9 unidades por grado.
- **Distribución por Corte Evaluativo**:
  - **Corte 1 (3 unidades)**: Unidad I, Unidad II, Unidad III (~12-14 indicadores en total, repartidos de 4 a 5 por unidad).
  - **Corte 2 (2 unidades)**: Unidad IV, Unidad V (~8-10 indicadores en total, 4 a 5 por unidad).
  - **Corte 3 (2 unidades)**: Unidad VI, Unidad VII (~8-10 indicadores en total, 4 a 5 por unidad).
  - **Corte 4 (2 unidades)**: Unidad VIII, Unidad IX (~8-10 indicadores en total, 4 a 5 por unidad).
- **Mallas Curriculares**:
  - Ubicadas en `Mallas Curriculares/` (`1st & 2nd.pdf`, `3rd & 4th.pdf`, `5th & 6th.pdf`).
  - Cada PDF contiene las 9 unidades con sus respectivos *Performance Indicators* (descriptores de logro del estudiante) estructurados por grado.
- **Requisito de Alcance**:
  - La visualización y agrupación jerárquica de Unidades vive **únicamente en `EvaluacionesPage.svelte`**.
  - `NotasPage.svelte` no sufre cambios estructurales invasivos: sigue mostrando los indicadores por corte/asignatura/grado tal como funciona hoy, pero se beneficia de que la descripción (`indicador.descripcion`) y el tipo de instrumento sugerido (`indicador.instrumento` o plantilla) provendrán automáticamente de la malla curricular.

---

## 2. Estrategia de Base de Datos (Mínimo Impacto / Cero Agravamiento)

Para no romper el schema actual ni el motor de sincronización de Cloudflare D1:

### 2.1 Columna Opcional Aditiva en `indicador`
No es necesario crear tablas complejas ni alterar relaciones clave. Solo añadimos una columna opcional:
```sql
ALTER TABLE indicador ADD COLUMN unidad_numero INTEGER DEFAULT NULL;
```
- **Compatibilidad total**: Si `unidad_numero` es `NULL` (como en registros previos), la app opera exactamente igual que antes.
- **D1 Sync**: Al ser un campo entero simple con valor por defecto, no interfiere con las migraciones existentes.
- **Flexibilidad**: `unidad_numero` almacena el valor 1 al 9 correspondiente a la unidad pedagógica del año.

### 2.2 Asignación Mapeada (Corte ↔ Unidades)
Mapeo canónico según la normativa curricular de 9 unidades:
- **Corte 1**: Unidades 1, 2 y 3.
- **Corte 2**: Unidades 4 y 5.
- **Corte 3**: Unidades 6 y 7.
- **Corte 4**: Unidades 8 y 9.

---

## 3. Extracción de Descriptores de las Mallas Curriculares

### 3.1 Script / Utilidad de Extracción (Offline a JSON precompilado)
Dado que los archivos curriculares son PDFs estáticos oficiales (`1st & 2nd.pdf`, etc.):
1. Se procesan offline una sola vez mediante un script extractor (`pypdf` / parser estructurado) para generar un archivo liviano JSON:
   `frontend/src/lib/curriculumData.json`
2. **Estructura del JSON**:
   ```json
   {
     "1st Grade": {
       "Unit 1": {
         "nombre": "Greetings and Numbers",
         "corte": 1,
         "unidad": 1,
         "indicadores": [
           { "orden": 1, "descripcion": "Uses formal and informal greetings...", "instrumento": "escala" },
           { "orden": 2, "descripcion": "Uses vocabulary to share basic personal information...", "instrumento": "escala" }
         ]
       }
     }
   }
   ```
3. **Ventajas clave**:
   - Cero dependencias nativas de lectura de PDF en tiempo de ejecución en Android o desktop.
   - Carga instantánea en el frontend sin latencia de I/O de disco.
   - 100% portable y verificable antes de desplegar.

---

## 4. Cambios en Backend (Go / Wails)

1. **Migración en `internal/db/migrate.go`**:
   - Agregar columna `unidad_numero` a `indicador` si no existe (`ALTER TABLE indicador ADD COLUMN unidad_numero INTEGER DEFAULT NULL`).
2. **Actualizar Struct `Indicador` en `internal/db/grades.go`**:
   - Agregar `UnidadNumero *int64 ` + `json:"unidadNumero,omitempty"`.
3. **Modificar `GetEvaluationConfig` / `UpdateIndicador`**:
   - Preservar y persistir `unidad_numero` al guardar o consultar indicadores.
4. **Comando `wails3 generate bindings`**:
   - Actualizar los contratos TypeScript automáticamente.

---

## 5. Cambios en Frontend

### 5.1 `EvaluacionesPage.svelte`
1. **Agrupación Visual por Unidades**:
   - En lugar de renderizar una lista plana de 8 indicadores, la vista detecta el `selectedCorte`:
     - Si es Corte 1: Muestra 3 tarjetas de unidad colapsables (Unidad I, Unidad II, Unidad III).
     - Si es Cortes 2-4: Muestra 2 tarjetas de unidad colapsables.
   - Cada unidad muestra sus indicadores correspondientes (ej. Unidad I con 4-5 indicadores).
2. **Botón "Importar Descriptores de Malla Curricular"**:
   - Un botón en la barra superior de acciones con estilo macOS (botón secundario con icono de catálogo).
   - Al pulsar, abre un diálogo de confirmación: *"¿Deseas autocompletar las descripciones e instrumentos sugeridos según la Malla Curricular oficial para [Grado]?"*.
   - Al aceptar, rellena los descriptores vacíos o actualiza los indicadores con el texto pedagógico oficial del MINED extraído de las mallas y asigna el instrumento por defecto (escala / rúbrica / lista de cotejo).
3. **Totales de Evaluación Preservados**:
   - Mantiene la lógica de máximo 5 indicadores evaluables por corte para alcanzar los 100 puntos (o el cálculo de puntos según los criterios configurados), permitiendo seleccionar qué indicadores de qué unidades suman a la calificación oficial.

### 5.2 Integración con `NotasPage.svelte`
- `NotasPage` **no requiere cambios en su grilla**:
  - `NotasPage` ya lee `indicador.descripcion` e `indicador.instrumento` directamente de la BD.
  - Al estar los descriptores ya guardados desde la malla, los instrumentos generados (PDF y Excel de escalas/rúbricas) saldrán automáticamente con:
    - La redacción precisa del indicador oficial de la unidad.
    - El tipo de instrumento idóneo preseleccionado.

---

## 6. Fases de Ejecución

1. **Fase 1: Extracción y Consolidación Curricular**
   - Ejecutar script de parseo de las mallas PDF (`1st & 2nd.pdf`, `3rd & 4th.pdf`, `5th & 6th.pdf`) para generar `curriculumData.json`.
2. **Fase 2: Base de Datos & Bindings**
   - Añadir `unidad_numero` en `schema.go`, `migrate.go` y `grades.go`.
   - Ejecutar `wails3 generate bindings`.
3. **Fase 3: UI en EvaluacionesPage**
   - Adaptar `EvaluacionesPage.svelte` para renderizar el acordeón/grupos por Unidades Curriculares.
   - Implementar la función de auto-llenado desde `curriculumData.json`.
4. **Fase 4: Verificación y Pruebas**
   - Comprobar que en `EvaluacionesPage` se visualizan las unidades (3 en corte 1, 2 en cortes 2-4).
   - Comprobar que al importar la malla se llenan los descriptores.
   - Abrir `NotasPage` y verificar que la matriz de notas y la exportación de instrumentos en PDF/Excel reflejan de inmediato los descriptores sin ninguna regresión.
