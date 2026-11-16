#!/usr/bin/env node
/**
 * Curriculum criteria workbook tool.
 *
 * Teachers fill an Excel workbook (one row per indicator, three criteria per
 * indicator). This script:
 *
 *   export   JSON -> .xlsx  (pre-filled so teachers only type the criteria)
 *   import   .xlsx -> JSON  (merges criteria back into the curriculum file)
 *
 * The JSON is the source of truth for units/indicators; the workbook only adds
 * `criterios` (and optionally `instrumento`) to each indicator. Descriptions and
 * unit numbers in the workbook are read-only on purpose: they are extracted from
 * the official study plans, not written by teachers.
 *
 * Usage (from the repository root):
 *   node scripts/curriculum-criteria.mjs export --all
 *   node scripts/curriculum-criteria.mjs export --grade 1
 *   node scripts/curriculum-criteria.mjs import curriculum-criteria/English/1st-Grade.xlsx
 *
 * Options:
 *   --subject <name>   Curriculum folder (default: English)
 *   --grade <n>        Grade number for export
 *   --all              Export every grade found in the folder
 *   --force            Overwrite an existing workbook on export
 *   --dry-run          Parse and validate without writing the JSON
 */
import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const SCRIPT_DIR = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(SCRIPT_DIR, "..");
const require = createRequire(path.join(REPO_ROOT, "frontend", "package.json"));
const ExcelJS = require("exceljs");

const CURRICULUM_ROOT = path.join(REPO_ROOT, "frontend", "src", "lib", "curriculum");
const WORKBOOK_ROOT = path.join(REPO_ROOT, "curriculum-criteria");

/** Business rules mirrored from internal/db/grades.go. */
const MAX_CRITERIA = 3;
const DEFAULT_CRITERIA_SCORES = [7, 7, 6];
const MAX_INDICATOR_POINTS = 20;
const INSTRUMENTS = ["general", "escala", "rubrica", "cotejo"];

const COLUMNS = [
  { key: "corte", header: "Corte", width: 8 },
  { key: "unidad", header: "Unidad", width: 9 },
  { key: "unidadNombre", header: "Nombre de la unidad", width: 26 },
  { key: "orden", header: "Indicador", width: 10 },
  { key: "descriptor", header: "Descriptor (solo lectura)", width: 62 },
  { key: "instrumento", header: "Instrumento", width: 14 },
  { key: "crit1", header: "Criterio 1", width: 34 },
  { key: "pts1", header: "Pts 1", width: 8 },
  { key: "crit2", header: "Criterio 2", width: 34 },
  { key: "pts2", header: "Pts 2", width: 8 },
  { key: "crit3", header: "Criterio 3", width: 34 },
  { key: "pts3", header: "Pts 3", width: 8 },
];

const HEADER_FILL = "FF1F4E79";
const READONLY_FILL = "FFF2F2F7";
const HEADER_FONT = { bold: true, color: { argb: "FFFFFFFF" }, size: 11 };
const THIN_BORDER = {
  top: { style: "thin", color: { argb: "FFD0D0D5" } },
  left: { style: "thin", color: { argb: "FFD0D0D5" } },
  bottom: { style: "thin", color: { argb: "FFD0D0D5" } },
  right: { style: "thin", color: { argb: "FFD0D0D5" } },
};

// ---------------------------------------------------------------------------
// CLI parsing
// ---------------------------------------------------------------------------
function parseArgs(argv) {
  const opts = { command: "", file: "", subject: "English", subjectSet: false, grade: 0, all: false, force: false, dryRun: false, initial: true };
  opts.command = (argv[0] || "").toLowerCase();
  for (let i = 1; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--all") opts.all = true;
    else if (a === "--force") opts.force = true;
    else if (a === "--dry-run") opts.dryRun = true;
    else if (a === "--no-initial") opts.initial = false;
    else if (a === "--subject") {
      opts.subject = argv[++i] || opts.subject;
      opts.subjectSet = true;
    } else if (a === "--grade") opts.grade = Number(argv[++i] || 0);
    else if (!a.startsWith("--") && !opts.file) opts.file = a;
  }
  return opts;
}

function fail(message) {
  console.error(`Error: ${message}`);
  process.exit(1);
}

const delay = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function usage() {
  console.log(`Usage:
  node scripts/curriculum-criteria.mjs export --all [--subject English] [--force]
  node scripts/curriculum-criteria.mjs export --grade 1 [--subject English] [--force]
  node scripts/curriculum-criteria.mjs import <workbook.xlsx> [--dry-run]
  node scripts/curriculum-criteria.mjs watch [--dry-run] [--no-initial]

Exports a teacher-friendly Excel workbook from the curriculum JSON, imports a
filled workbook and merges its criteria back into the JSON, or watches the
workbook folder and imports every save automatically.`);
}

// ---------------------------------------------------------------------------
// Grade helpers
// ---------------------------------------------------------------------------
const ORDINAL_SUFFIX = (n) => (n === 1 ? "st" : n === 2 ? "nd" : n === 3 ? "rd" : "th");

function gradeFileName(n) {
  return `${n}${ORDINAL_SUFFIX(n)}-Grade.json`;
}

function gradeLabelFromFile(file) {
  return path.basename(file, ".json");
}

function gradeFromFile(file) {
  const m = path.basename(file).match(/(\d+)/);
  return m ? Number(m[1]) : 0;
}

function curriculumDir(subject) {
  return path.join(CURRICULUM_ROOT, subject);
}

function workbookDir(subject) {
  return path.join(WORKBOOK_ROOT, subject);
}

/** Subject inferred from `<repo>/curriculum-criteria/<Subject>/<grade>.xlsx`. */
function subjectFromWorkbook(file) {
  const rel = path.relative(WORKBOOK_ROOT, path.resolve(file));
  if (!rel || rel.startsWith("..") || path.isAbsolute(rel)) return "";
  const parts = rel.split(path.sep);
  return parts.length >= 2 ? parts[0] : "";
}

function listGradeFiles(subject) {
  const dir = curriculumDir(subject);
  if (!fs.existsSync(dir)) fail(`curriculum folder not found: ${dir}`);
  return fs
    .readdirSync(dir)
    .filter((f) => /^\d+[a-z]{2}-Grade\.json$/i.test(f))
    .sort((a, b) => gradeFromFile(a) - gradeFromFile(b));
}

function readCurriculum(subject, file) {
  const full = path.join(curriculumDir(subject), file);
  return { full, data: JSON.parse(fs.readFileSync(full, "utf8")) };
}

/** Curriculum JSON that a workbook maps to, plus the subject inferred from its path. */
function resolveCurriculumForWorkbook(file, opts) {
  const grade = gradeFromFile(file);
  if (!grade) return null;
  const subject = opts.subjectSet ? opts.subject : (subjectFromWorkbook(file) || opts.subject);
  let jsonFile = "";
  try {
    jsonFile = listGradeFiles(subject).find((f) => gradeFromFile(f) === grade) || "";
  } catch {
    jsonFile = "";
  }
  if (!jsonFile) return null;
  return { subject, jsonFile, full: path.join(curriculumDir(subject), jsonFile) };
}

// ---------------------------------------------------------------------------
// Workbook generation
// ---------------------------------------------------------------------------
function cellText(value) {
  if (value == null) return "";
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean") return String(value);
  if (value.richText) return value.richText.map((r) => r.text).join("");
  if (value.text != null) return String(value.text);
  if (value.result != null) return String(value.result);
  return "";
}

function addInstructionsSheet(wb, subject, gradeLabel) {
  const sheet = wb.addWorksheet("Instrucciones");
  sheet.columns = [{ width: 112 }];
  sheet.getCell("A1").value = `Criterios por indicador · ${subject} · ${gradeLabel}`;
  sheet.getCell("A1").font = { bold: true, size: 16, color: { argb: "FF1F4E79" } };
  sheet.getRow(1).height = 26;

  const lines = [
    "",
    "Para qué sirve",
    "Este archivo completa los indicadores de la malla curricular con sus criterios de evaluación.",
    "No cambies las columnas de la izquierda (Corte, Unidad, Nombre de la unidad, Indicador y Descriptor):",
    "vienen de la malla oficial y son de solo lectura.",
    "",
    "Qué debes llenar",
    "• Criterio 1, Criterio 2 y Criterio 3: escribe el criterio tal como lo evaluarás. Puedes dejar en blanco los que no uses.",
    "• Pts 1, Pts 2 y Pts 3: puntos de cada criterio. La suma de los tres no puede pasar de 20.",
    "  Si dejas el puntaje vacío se usarán 7, 7 y 6.",
    "• Instrumento (opcional): elige escala, rubrica, cotejo o general.",
    "",
    "Reglas",
    "• Máximo 3 criterios por indicador.",
    "• Si escribes un criterio pero dejas sus puntos vacíos, se completan 7/7/6.",
    "• Si dejas los tres criterios en blanco, ese indicador no se modifica.",
    "• No agregues ni borres filas ni columnas: cada fila es un indicador.",
    "• Guarda el archivo en formato .xlsx (Excel) sin cambiarle el nombre.",
    "",
    "Entrega",
    "Devuelve este mismo archivo. La persona encargada lo importará con:",
    "  node scripts/curriculum-criteria.mjs import <archivo.xlsx>",
  ];

  lines.forEach((text, i) => {
    const cell = sheet.getCell(`A${i + 2}`);
    cell.value = text;
    cell.alignment = { wrapText: true, vertical: "top" };
    if (["Para qué sirve", "Qué debes llenar", "Reglas", "Entrega"].includes(text)) {
      cell.font = { bold: true, size: 12, color: { argb: "FF1F4E79" } };
    }
  });
}

function styleHeader(sheet) {
  const header = sheet.getRow(1);
  header.height = 30;
  header.eachCell((cell, col) => {
    cell.fill = { type: "pattern", pattern: "solid", fgColor: { argb: HEADER_FILL } };
    cell.font = HEADER_FONT;
    cell.alignment = { vertical: "middle", horizontal: "center", wrapText: true };
    cell.border = THIN_BORDER;
    const colDef = COLUMNS[col - 1];
    if (colDef) sheet.getColumn(col).width = colDef.width;
  });
}

function criteriaForIndicator(indicator) {
  const byOrder = new Map();
  for (const crit of indicator.criterios || []) {
    const order = Number(crit.orden);
    if (order >= 1 && order <= MAX_CRITERIA) byOrder.set(order, crit);
  }
  return Array.from({ length: MAX_CRITERIA }, (_, i) => byOrder.get(i + 1) || null);
}

async function exportWorkbook(subject, file, opts) {
  const gradeLabel = gradeLabelFromFile(file);
  const { data } = readCurriculum(subject, file);

  const wb = new ExcelJS.Workbook();
  wb.creator = "School Tracker";
  wb.title = `${subject} ${gradeLabel} criteria`;

  addInstructionsSheet(wb, subject, gradeLabel);
  const sheet = wb.addWorksheet("Criterios");
  sheet.columns = COLUMNS.map((c) => ({ header: c.header, key: c.key, width: c.width }));
  styleHeader(sheet);

  const units = Object.values(data)
    .filter((u) => u && Array.isArray(u.indicadores))
    .sort((a, b) => Number(a.unidad) - Number(b.unidad));

  for (const unit of units) {
    const indicators = [...unit.indicadores].sort((a, b) => Number(a.orden) - Number(b.orden));
    for (const indicator of indicators) {
      const existing = criteriaForIndicator(indicator);
      const values = {
        corte: Number(unit.corte) || "",
        unidad: Number(unit.unidad) || "",
        unidadNombre: unit.descripcion || "",
        orden: Number(indicator.orden) || "",
        descriptor: indicator.descripcion || "",
        instrumento: indicator.instrumento || "",
      };
      existing.forEach((crit, i) => {
        values[`crit${i + 1}`] = crit?.descripcion || "";
        values[`pts${i + 1}`] = crit ? Number(crit.puntajeMaximo ?? DEFAULT_CRITERIA_SCORES[i]) : DEFAULT_CRITERIA_SCORES[i];
      });

      const row = sheet.addRow(values);
      row.height = Math.max(34, Math.min(90, Math.ceil(String(values.descriptor).length / 60) * 18 + 22));
      row.eachCell({ includeEmpty: true }, (cell, col) => {
        cell.border = THIN_BORDER;
        cell.alignment = { vertical: "top", wrapText: true };
        if (col <= 5) {
          cell.fill = { type: "pattern", pattern: "solid", fgColor: { argb: READONLY_FILL } };
        }
        if (col >= 8 && col <= 12) {
          cell.alignment = { vertical: "top", horizontal: "center" };
        }
      });

      const instrumentCell = row.getCell(6);
      instrumentCell.dataValidation = {
        type: "list",
        allowBlank: true,
        formulae: [`"${INSTRUMENTS.join(",")}"`],
        showErrorMessage: true,
        errorTitle: "Instrumento no válido",
        error: `Elige uno de: ${INSTRUMENTS.join(", ")}.`,
      };
      for (const c of [8, 10, 12]) {
        row.getCell(c).dataValidation = {
          type: "whole",
          operator: "between",
          allowBlank: true,
          formulae: [0, MAX_INDICATOR_POINTS],
          showErrorMessage: true,
          errorTitle: "Puntaje no válido",
          error: `Usa un número entero entre 0 y ${MAX_INDICATOR_POINTS}.`,
        };
      }
    }
  }

  sheet.views = [{ state: "frozen", xSplit: 5, ySplit: 1 }];

  const outDir = workbookDir(subject);
  fs.mkdirSync(outDir, { recursive: true });
  const outFile = path.join(outDir, `${gradeLabel}.xlsx`);
  if (fs.existsSync(outFile) && !opts.force) {
    console.error(`Skipped ${path.relative(REPO_ROOT, outFile)} (already exists; use --force to overwrite)`);
    return false;
  }
  await wb.xlsx.writeFile(outFile);
  const indicators = units.reduce((sum, u) => sum + u.indicadores.length, 0);
  console.log(`Exported ${path.relative(REPO_ROOT, outFile)} (${indicators} indicators)`);
  return true;
}

// ---------------------------------------------------------------------------
// Workbook import
// ---------------------------------------------------------------------------
function parseWorkbookSheet(sheet) {
  const headerRow = sheet.getRow(1);
  const headers = new Map();
  headerRow.eachCell({ includeEmpty: false }, (cell, col) => {
    const text = cellText(cell.value).trim();
    if (text) headers.set(text, col);
  });

  const required = ["Unidad", "Indicador", "Descriptor (solo lectura)"];
  for (const h of required) {
    if (!headers.has(h)) throw new Error(`the workbook is missing the "${h}" column. Use the official template.`);
  }

  const col = (name) => headers.get(name) || 0;
  const rows = [];
  for (let r = 2; r <= sheet.rowCount; r++) {
    const row = sheet.getRow(r);
    const unidad = Number(cellText(row.getCell(col("Unidad")).value));
    const orden = Number(cellText(row.getCell(col("Indicador")).value));
    if (!unidad && !orden) continue;
    rows.push({
      row: r,
      unidad,
      orden,
      descriptor: cellText(row.getCell(col("Descriptor (solo lectura)")).value).trim(),
      instrumento: cellText(row.getCell(col("Instrumento")).value).trim().toLowerCase(),
      criterios: Array.from({ length: MAX_CRITERIA }, (_, i) => ({
        orden: i + 1,
        descripcion: cellText(row.getCell(col(`Criterio ${i + 1}`)).value).trim(),
        puntaje: cellText(row.getCell(col(`Pts ${i + 1}`)).value).trim(),
      })),
    });
  }
  return rows;
}

async function importWorkbook(file, opts) {
  if (!fs.existsSync(file)) throw new Error(`workbook not found: ${file}`);
  const grade = gradeFromFile(file);
  if (!grade) throw new Error("cannot infer the grade from the file name (expected e.g. 1st-Grade.xlsx).");

  // Prefer the subject folder the workbook lives in (curriculum-criteria/English/...)
  // so importing the wrong grade/subject by accident is much harder.
  const subject = opts.subjectSet ? opts.subject : (subjectFromWorkbook(file) || opts.subject);
  const curriculumFolder = curriculumDir(subject);
  let jsonFile = "";
  try {
    jsonFile = listGradeFiles(subject).find((f) => gradeFromFile(f) === grade) || "";
  } catch {
    jsonFile = "";
  }
  if (!jsonFile) throw new Error(`no curriculum JSON for grade ${grade} in ${curriculumFolder}`);
  const { full, data } = readCurriculum(subject, jsonFile);
  const serializedBefore = `${JSON.stringify(data, null, 2)}\n`;
  const wb = new ExcelJS.Workbook();
  await wb.xlsx.readFile(file);
  const sheet = wb.getWorksheet("Criterios") || wb.worksheets.find((s) => s.name !== "Instrucciones");
  if (!sheet) throw new Error("the workbook has no data sheet.");

  const rows = parseWorkbookSheet(sheet);
  if (rows.length === 0) throw new Error("the workbook has no indicator rows.");

  const errors = [];
  const warnings = [];
  let indicatorsUpdated = 0;
  let criteriaWritten = 0;

  for (const row of rows) {
    const unitKey = `unidad_${row.unidad}`;
    const unit = data[unitKey];
    const indicator = unit?.indicadores?.find((i) => Number(i.orden) === row.orden);
    if (!indicator) {
      errors.push(`row ${row.row}: indicator ${row.orden} of unit ${row.unidad} is not in ${jsonFile}`);
      continue;
    }
    if (row.descriptor && row.descriptor !== String(indicator.descripcion || "").trim()) {
      warnings.push(`row ${row.row}: descriptor changed in the workbook; it is read-only and was ignored`);
    }
    if (row.instrumento && !INSTRUMENTS.includes(row.instrumento)) {
      errors.push(`row ${row.row}: invalid instrument "${row.instrumento}" (allowed: ${INSTRUMENTS.join(", ")})`);
      continue;
    }

    const filled = row.criterios.filter((c) => c.descripcion);
    if (filled.length === 0) continue; // nothing typed: keep the current JSON

    let sum = 0;
    const criterios = [];
    let rowError = false;
    for (const crit of row.criterios) {
      if (!crit.descripcion) continue; // no description -> nothing to apply
      const points = crit.puntaje === "" ? DEFAULT_CRITERIA_SCORES[crit.orden - 1] : Number(crit.puntaje);
      if (!Number.isInteger(points) || points < 0 || points > MAX_INDICATOR_POINTS) {
        errors.push(`row ${row.row}: criterion ${crit.orden} has an invalid score "${crit.puntaje}"`);
        rowError = true;
        continue;
      }
      sum += points;
      criterios.push({ orden: crit.orden, descripcion: crit.descripcion, puntajeMaximo: points });
    }
    if (rowError) continue;
    if (sum > MAX_INDICATOR_POINTS) {
      errors.push(`row ${row.row}: criteria add up to ${sum} points (max ${MAX_INDICATOR_POINTS})`);
      continue;
    }

    indicator.criterios = criterios;
    if (row.instrumento) indicator.instrumento = row.instrumento;
    indicatorsUpdated++;
    criteriaWritten += criterios.length;
  }

  for (const w of warnings) console.warn(`Warning: ${w}`);
  if (errors.length > 0) {
    for (const e of errors) console.error(`Error: ${e}`);
    throw new Error(`import aborted, ${errors.length} problem(s) found; the JSON was not modified.`);
  }

  const serializedAfter = `${JSON.stringify(data, null, 2)}\n`;
  console.log(
    `${opts.dryRun ? "Validated" : "Imported"} ${path.relative(REPO_ROOT, file)} -> ${path.relative(REPO_ROOT, full)}`,
  );
  console.log(`  indicators updated: ${indicatorsUpdated}`);
  console.log(`  criteria written:   ${criteriaWritten}`);

  if (opts.dryRun) return true;
  if (serializedAfter === serializedBefore) {
    console.log("  no changes to write");
    return false;
  }
  fs.writeFileSync(full, serializedAfter, "utf8");
  console.log("Done. Run the frontend build or reload the dev server to pick up the new JSON.");
  warnIfBuildIsStale();
  return true;
}

/**
 * The curriculum JSON is bundled into the binary at build time, so a JSON newer
 * than the last build never reaches the installed app. Say it once per run
 * instead of letting the criteria look "lost".
 */
const BUILD_ARTIFACTS = [
  "bin/school-tracker.exe",
  "bin/school-tracker",
  "build/bin/school-tracker.exe",
  "build/bin/school-tracker",
];
let buildNoteShown = false;

function warnIfBuildIsStale() {
  if (buildNoteShown) return;
  const binary = BUILD_ARTIFACTS.map((p) => path.join(REPO_ROOT, p)).find((p) => fs.existsSync(p));
  if (!binary) return; // never built here: nothing to compare against
  const builtAt = fs.statSync(binary).mtimeMs;
  const jsonAt = newestCurriculumMtime();
  if (jsonAt <= builtAt) return;
  buildNoteShown = true;
  console.log(`\nNote: the curriculum JSON is newer than ${path.relative(REPO_ROOT, binary)}.`);
  console.log("      The installed app keeps the criteria it was built with until you run: wails3 build");
}

function newestCurriculumMtime() {
  let newest = 0;
  const walk = (dir) => {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) walk(full);
      else if (entry.name.toLowerCase().endsWith(".json")) newest = Math.max(newest, fs.statSync(full).mtimeMs);
    }
  };
  if (fs.existsSync(CURRICULUM_ROOT)) walk(CURRICULUM_ROOT);
  return newest;
}

// ---------------------------------------------------------------------------
// Watch mode
// ---------------------------------------------------------------------------
async function importWithRetry(file, opts, attempts = 6) {  for (let i = 0; i < attempts; i++) {
    try {
      const changed = await importWorkbook(file, opts);
      return changed;
    } catch (err) {
      const msg = err?.message || String(err);
      // Excel (and antivirus/indexers) keep a short lock on the file right
      // after saving, so transient read errors are retried before giving up.
      const retriable = /EBUSY|EPERM|EACCES|zip|central directory|end of central|invalid|corrupt/i.test(msg);
      if (i < attempts - 1 && retriable) {
        await delay(800);
        continue;
      }
      console.error(`Import failed: ${path.relative(REPO_ROOT, file)}: ${msg}`);
      return false;
    }
  }
  return false;
}

function listWorkbookFiles(dir) {
  const out = [];
  if (!fs.existsSync(dir)) return out;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...listWorkbookFiles(full));
    else if (!entry.name.startsWith("~$") && entry.name.toLowerCase().endsWith(".xlsx")) out.push(full);
  }
  return out;
}

/**
 * On startup, apply workbooks that were saved while the watcher was closed.
 * A workbook older than its JSON is skipped: it was already merged (or was
 * regenerated by `export`), so re-importing it could revert newer criteria.
 */
async function syncPendingWorkbooks(opts) {
  const workbooks = listWorkbookFiles(WORKBOOK_ROOT);
  let applied = 0;
  for (const file of workbooks) {
    const target = resolveCurriculumForWorkbook(file, opts);
    if (!target) {
      console.warn(`Skipped ${path.relative(REPO_ROOT, file)}: no matching curriculum JSON.`);
      continue;
    }
    if (fs.existsSync(target.full)) {
      const jsonMtime = fs.statSync(target.full).mtimeMs;
      const workbookMtime = fs.statSync(file).mtimeMs;
      if (workbookMtime <= jsonMtime) continue;
    }
    console.log(`\nApplying changes saved earlier: ${path.relative(REPO_ROOT, file)}`);
    if (await importWithRetry(file, opts)) applied++;
  }
  console.log(applied > 0 ? `\n${applied} workbook(s) applied.` : "\nNo pending workbook changes.");
}

async function watchWorkbooks(opts) {
  if (!fs.existsSync(WORKBOOK_ROOT)) {
    fail(`folder not found: ${path.relative(REPO_ROOT, WORKBOOK_ROOT)}. Run "export --all" first.`);
  }
  if (opts.initial) await syncPendingWorkbooks(opts);
  console.log(`\nWatching ${path.relative(REPO_ROOT, WORKBOOK_ROOT)} for .xlsx saves (Ctrl+C to stop)...`);
  console.log("Every save is imported into the curriculum JSON; the dev server reloads it on its own.");

  const timers = new Map();
  const schedule = (file) => {
    clearTimeout(timers.get(file));
    timers.set(
      file,
      setTimeout(async () => {
        timers.delete(file);
        console.log(`\nChange detected: ${path.relative(REPO_ROOT, file)}`);
        await importWithRetry(file, opts);
      }, 700),
    );
  };

  fs.watch(WORKBOOK_ROOT, { recursive: true }, (_event, filename) => {
    if (!filename) return;
    const relative = String(filename);
    const base = path.basename(relative);
    // Excel lock files (~$book.xlsx) are noise; only real workbooks matter.
    if (base.startsWith("~$") || !base.toLowerCase().endsWith(".xlsx")) return;
    const full = path.join(WORKBOOK_ROOT, relative);
    if (!fs.existsSync(full)) return;
    schedule(full);
  });

  // Keep the process alive until the user stops it.
  await new Promise(() => {});
}

// ---------------------------------------------------------------------------
// Main
// ---------------------------------------------------------------------------
async function main() {
  const opts = parseArgs(process.argv.slice(2));
  if (opts.command === "export") {
    if (!opts.all && !opts.grade) fail("use --all or --grade <n>.");
    const files = listGradeFiles(opts.subject);
    const targets = opts.all
      ? files
      : files.filter((f) => gradeFromFile(f) === opts.grade);
    if (targets.length === 0) fail(`no curriculum JSON found for grade ${opts.grade} in ${curriculumDir(opts.subject)}.`);
    for (const file of targets) {
      await exportWorkbook(opts.subject, file, opts);
    }
    return;
  }
  if (opts.command === "import") {
    if (!opts.file) fail("pass the .xlsx file to import.");
    await importWorkbook(path.resolve(REPO_ROOT, opts.file), opts);
    return;
  }
  if (opts.command === "watch") {
    await watchWorkbooks(opts);
    return;
  }
  usage();
  process.exit(opts.command ? 1 : 0);
}

main().catch((err) => fail(err?.message || String(err)));
