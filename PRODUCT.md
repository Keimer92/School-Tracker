# Product

<!-- impeccable:product-schema 1 -->

## Platform

adaptive

One product, shipped natively to Windows, macOS, Linux and Android (Wails v3
desktop window + Wails Android). It adapts affordances per platform — Android
back button, notification permission, native Google sign-in, app lock and touch
shield; desktop system-browser OAuth and maximized window — but keeps one visual
language across all of them (see Brand Commitments).

## Users

A single teacher (*maestro*) who manages their own students, grades and
attendance, and who works across more than one device (a desktop PC and an
Android phone).

Evidence in the product: the onboarding flow warns that the machine already holds
"datos de otro maestro" and offers to start clean; the scope is one teacher's
roster, one academic year at a time, one or more schools, several grades,
sections and 12 subjects.

Open decision: whether installs are meant to be shared with colleagues or with a
whole school's staff. Nothing in the app models shared teaching of a class, so
this is recorded as undecided rather than assumed. **Inferred, unconfirmed.**

## Product Purpose

School Tracker is the teacher's private, local record book: academic years,
schools, grades, sections, subjects, students, evaluation criteria, grades,
attendance and the reports built from them.

It exists because that record keeping otherwise lives on paper or in a loose
spreadsheet that cannot be queried, exported cleanly or carried between devices.
Success is a teacher entering grades and attendance in the margins of a teaching
day, offline, and producing a correct report without touching a spreadsheet.

## Positioning

The database on the device is the real product, not a cache of a server. Every
page reads and writes a local SQLite file that works with no network at all; the
cloud is a pairing-and-convergence layer (Google Drive backups + a Cloudflare D1
sync worker) that lets one teacher's PC and phone meet without an account system,
a login screen in the classroom, or a server that can be down during class.

A hosted gradebook cannot truthfully copy that: it cannot promise "this works
in a room with no signal, and your data is still there next week."

## Operating Context

- The classroom: intermittent or nonexistent internet, a phone in hand, a
  desktop later at home or in the staff room.
- The Colombian school year: *año lectivo*, 4 evaluation terms (*cortes*),
  grades `1er grado`–`11mo grado`, sections A–D, 12 subjects (6 quantitative,
  6 qualitative; the qualitative scale applies only in 1st and 2nd grade).
- The official grading scale: Aprendizaje Avanzado / Satisfactorio /
  Fundamental / Inicial, with per-scale minimums and multipliers.
- One indicator can carry up to 3 criteria with maximum points (typically
  7/7/6, summing to 20).
- Attendance is taken daily, with justified absences and days without class
  (*día sin clases*); an alarm reminds the teacher to take it.
- Reports leave the app as PDF and Excel for parents and coordination; the
  teacher criteria workbooks are filled in Excel by non-programmers.
- Device handover uses a QR code pointing at a `schooltracker://conectar` deep
  link, because phone cameras cannot open custom schemes directly.

## Capabilities and Constraints

Confirmed functionality (all five top-level surfaces are Operate-mode screens):

- Dashboard (roster stats, today's attendance, missing-attendance warnings),
  Notas (grades by period/subject), Asistencia (daily attendance), Estudiantes
  (roster with student code, photo/sexo coloring), Ajustes (catalogs and
  configuration).
- Catalogs: academic years, evaluation terms, schools, grades, sections,
  subjects, per-grade subject mapping, students, evaluation instruments and
  templates.
- Onboarding wizard that seeds only the catalogs the teacher ticks; the seed
  never invents data.
- Backups: local, snapshot, scheduled, Google Drive (OAuth), plus a manual
  export/import of the `.db` file.
- Bilateral sync with a Cloudflare D1 worker; offline edits queue and reconcile
  by business key, with tombstones for deletions.
- Auto-updater (Windows), app lock (PIN/pattern, PBKDF2), touch shield,
  curriculum-criteria import, Spanish/English UI.

Technical constraints that shape product decisions:

- Offline-first is non-negotiable; sync must never block or gate a screen.
- The D1 free plan caps ~100k rows/day against a ~8k-row full push, so full
  pushes are rationed and a retry brake downgrades sync to pull-only.
- Local ids diverge between devices; `nota` reconciliation is validate-only,
  which is a known limitation rather than a supported workflow.
- `modernc.org/sqlite` (pure Go, no CGO), Wails v3 beta, Svelte 5.
- Reports are generated entirely in the frontend; the Go side never renders.
- Terminology is domain Spanish (año lectivo, corte, asignatura, grado,
  sección, estudiante, criterio); these words are not translated as user data.

## Brand Commitments

- **Name:** School Tracker.
- **The macOS design system is mandatory on every platform**, Android and
  Windows included: CSS tokens only, translucent surfaces, `SelectMac`-style
  selectors, inline SVG icons, no native `<select>`, no bouncy hover transforms.
  This is a binding constraint, not an aesthetic suggestion.
- **Spanish is the primary UI language**, with English kept in exact parity by
  the type system.
- No emojis as icons; iconography is inline stroked SVG.

## Evidence on Hand

- The official curriculum JSON bundled with the app: units, indicators and
  descriptors per grade/subject, with teacher-authored criteria.
- Teacher criteria workbooks (`curriculum-criteria/<Subject>/<Grade>.xlsx`,
  git-ignored) and the tooling that merges them.
- Real default catalogs asserted by `internal/db/defaults_test.go`.
- **Absences future work must not fabricate:** no testimonials, customer names,
  usage statistics, benchmarks, pricing, or press coverage exist. This is not a
  marketed product; do not invent proof or social evidence for it.

## Product Principles

1. **The classroom wins.** Any feature that requires a network connection,
   an account, or a modal blocking the current task is wrong by default.
2. **The teacher's data is theirs.** Destructive actions state exactly what is
   erased and what survives in the cloud; nothing is deleted as a side effect.
3. **Two devices, one roster.** A PC and a phone for the same teacher must
   converge without the teacher reasoning about ids, clocks or conflicts.
4. **Generated documents must be trustworthy.** A PDF or Excel file that leaves
   the app is what a parent or coordinator will judge the teacher by; it is
   never approximate.
5. **Precision over expression on Operate screens.** Brand lives in exact
   spacing, correct focus states and a consistent control vocabulary, not in
   decoration layered over the data.

## Accessibility & Inclusion

Open decision: no product-specific accessibility standard has been established.
The codebase ships light and dark themes, a UI scale setting and an opacity
setting, but no documented target (e.g. WCAG level) and no screen-reader testing
record exists. **Inferred, unconfirmed** — do not claim compliance.
