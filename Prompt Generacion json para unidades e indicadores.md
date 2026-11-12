El Prompt Maestro (Copia y Pega)



Carga los PDFs en la IA y envía este prompt:



Rol: Actúa como un Experto en Análisis de Datos y Especialista en Extracción de Información Estructurada (ETL) desde documentos PDF complejos.



Objetivo: Extraer la malla curricular de los PDFs adjuntos y convertirla en un archivo JSON estrictamente formateado para ser consumido por una aplicación de gestión escolar.



Reglas de Extracción Críticas:

1\. Análisis de Columnas: El documento presenta información para múltiples grados en paralelo. NO mezcles el texto de la columna izquierda con la derecha. Analiza cada columna como una entidad separada.

2\. Jerarquía de Datos: Debes extraer la información siguiendo estrictamente este orden:

&#x20;  - Grado $\\rightarrow$ Unidad Curricular $\\rightarrow$ Indicador.

3\. Mapeo de Cortes: Asigna la unidad a un corte evaluativo según esta regla:

&#x20;  - Unidades 1, 2 y 3 $\\rightarrow$ Corte 1

&#x20;  - Unidades 4 y 5 $\\rightarrow$ Corte 2

&#x20;  - Unidades 6 y 7 $\\rightarrow$ Corte 3

&#x20;  - Unidades 8 y 9 $\\rightarrow$ Corte 4



Esquema del JSON Requerido:

El resultado debe ser un único objeto JSON donde las llaves sean el nombre del grado en inglés (ej: "1st Grade", "2nd Grade", etc.).



Estructura interna:

{

&#x20; 1st Grade: {

&#x20;   unidad\_1: {

&#x20;     unidad: 1,

&#x20;     descripcion: Nombre de la unidad,

&#x20;     corte: 1,

&#x20;     indicadores: \[

&#x20;       {

&#x20;         orden: 1,

&#x20;         descripcion: Texto completo del indicador,

&#x20;         instrumento: Tipo de instrumento si se menciona, sino null

&#x20;       },

&#x20;       ...

&#x20;     ]

&#x20;   },

&#x20;   ...

&#x20; }

}



Instrucciones de Calidad:

\- No resumas el texto. Copia la descripción del indicador literalmente.

\- Si un indicador no tiene número de orden explícito, asígnalo secuencialmente según aparezca en el documento.

\- Asegúrate de que todas las unidades (1 a 9) estén presentes para cada grado. Si una unidad está vacía, pon el array de indicadores vacío.

\- Entrega el resultado exclusivamente en un bloque de código JSON válido.

3\. Tips adicionales para el éxito:

Carga por partes: Si tienes muchos grados (del 1 al 11), no le pidas todos a la vez. La IA tiene una "ventana de contexto" y puede empezar a alucinar o saltarse datos al final. Dile: "Primero extrae solo del 1er al 4to grado", y luego continúa.

Verificación de Muestras: Antes de que haga todo el libro, dile: "Extrae solo la Unidad 1 del 1er Grado para validar que el formato es correcto". Si falla, ajustas el prompt antes de que gaste tiempo en todo el documento.

Uso de Python (Si la IA tiene Code Interpreter): Si usas ChatGPT Plus o Claude, la IA puede escribir un script de Python internamente para extraer el texto. Es mucho más preciso que la lectura visual. El prompt anterior ya induce a que use ese razonamiento.

¿Por qué esto funciona para tu código?

Este prompt genera exactamente la estructura que espera la app:

El JSON resultante se guarda en `frontend/src/lib/curriculum/<Asignatura>/<Grado>.json`
(por ejemplo `English/1st-Grade.json`) y lo lee `EvaluacionesPage.svelte` con
un `import.meta.glob` sobre `../lib/curriculum/*/*.json`.

Usa gradeKey (1st Grade).

Filtra por corte (1-4).

Mapea unidadNumero y descripcion.

Mantiene el orden para que el cursor de la base de datos no se pierda.

Los criterios los agrega después el maestro en los workbooks `.xlsx` y los
fusiona `scripts/curriculum-criteria.mjs` (ver `docs/curriculum-criteria.md`).

