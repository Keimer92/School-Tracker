# Curriculum criteria workbooks

Teachers fill the criteria of every indicator in an Excel workbook; a Node script
merges the result back into the curriculum JSON. No programming knowledge is
needed to fill the workbook (it ships with an **Instrucciones** sheet in
Spanish).

## Workflow

```bash
# 1. Generate one workbook per grade (pre-filled with units/indicators).
node scripts/curriculum-criteria.mjs export --all

# 2. Send the workbooks to the teachers; they fill Criterio 1..3 + Pts 1..3.
#    They must keep the file name and the read-only columns untouched.

# 3. Merge a returned workbook into the curriculum JSON.
node scripts/curriculum-criteria.mjs import curriculum-criteria/English/1st-Grade.xlsx

# Validate only (no writes):
node scripts/curriculum-criteria.mjs import curriculum-criteria/English/1st-Grade.xlsx --dry-run

# Automatic mode: watch the folder and import every save.
node scripts/curriculum-criteria.mjs watch
```

On Windows the easiest option is to double-click **`curriculum-criteria.bat`** at
the repository root. It checks Node/dependencies, generates the workbooks if the
folder does not exist, applies any workbook saved while the window was closed,
and then keeps watching until you press Ctrl+C.

`watch` applies pending workbooks on startup before watching (`--no-initial` to
skip that). A workbook is considered pending when its `.xlsx` is newer than the
matching `.json`; an older workbook is never re-applied, so it cannot revert
criteria that are already in the JSON.

Generated/returned workbooks live in `curriculum-criteria/<Subject>/` (ignored by
git). The script uses `exceljs` from `frontend/node_modules`; run it from the
repository root with Node 20+.

## Does saving the Excel apply the changes?

Saving the workbook does **not** modify the JSON by itself: the app never reads
`.xlsx` files. Something must read the workbook and rewrite the JSON:

- **Manual**: run `import <file>.xlsx` after the teacher returns the workbook.
- **Automatic (during preparation)**: keep `watch` running in a terminal. Every
  save is imported; `wails3 task dev` / Vite then hot-reloads the JSON, so the
  Evaluaciones view shows the new criteria immediately.
- **Installed app**: the curriculum JSON is bundled at build time, so even with
  `watch` the `.exe`/APK only sees the criteria after `wails3 build` and a new
  release. Runtime import inside the app would need a separate import button
  that writes criteria to the database.

## Workbook layout

One row per indicator, ordered by unit and `orden`:

| Corte | Unidad | Nombre de la unidad | Indicador | Descriptor (solo lectura) | Instrumento | Criterio 1 | Pts 1 | Criterio 2 | Pts 2 | Criterio 3 | Pts 3 |
|---|---|---|---|---|---|---|---|---|---|---|---|

- The first five columns are read-only (official study plan).
- `Instrumento` is a dropdown: `general`, `escala`, `rubrica`, `cotejo`.
- Criteria are matched by column position (`Criterio N` → `orden: N`), max 3.
- Points are whole numbers 0–20 and the three criteria must add up to ≤ 20.
- Empty points default to 7/7/6 (the app's default).
- If all three criteria are blank the indicator is left untouched, so partial
  workbooks are safe.
- A criterion with points but no description is ignored (the default points stay
  in the template, so leaving criteria blank is normal).

## Resulting JSON

Only the touched indicators gain a `criterios` array (and `instrumento` when
selected). Everything else in the JSON is preserved byte-for-byte by key order:

```json
{
  "orden": 1,
  "descripcion": "Uses formal and informal greetings...",
  "instrumento": "escala",
  "criterios": [
    { "orden": 1, "descripcion": "Greets classmates...", "puntajeMaximo": 8 },
    { "orden": 2, "descripcion": "Introduces himself/herself...", "puntajeMaximo": 7 },
    { "orden": 3, "descripcion": "Counts from 1 to 10...", "puntajeMaximo": 5 }
  ]
}
```

## Runtime behaviour

`EvaluacionesPage.svelte` loads the official JSON when grade/subject/period
change. Besides descriptor and unit number, it now matches official
`criterios[].orden` against the DB criteria of each indicator and updates
`descripcion`/`puntajeMaximo` when they differ. Official criteria are applied
only when their description is non-empty, so a partially filled workbook never
wipes criteria already configured in the app. Changes are marked through
`onDataChange("criterio")` so the D1 sync sees them.

The `instrumento` value is stored in the JSON but is not auto-applied to the
database: the app still lets each teacher pick the template in Notas.
