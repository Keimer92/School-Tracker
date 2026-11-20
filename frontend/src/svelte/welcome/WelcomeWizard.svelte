<script lang="ts">
  /**
   * "Start from scratch" wizard.
   *
   * Five steps: school years, subjects, sections, schools (each one with its
   * own grades, class days and subjects) and a summary. It is a pure view: the
   * parent persists the selections and drives `saving` / `errorMsg`.
   */
  import { onMount } from "svelte";
  import { t } from "../../lib/i18n.svelte";
  import { bridge } from "../../lib/bridge";
  import AvatarPickerModal from "../modales/AvatarPickerModal.svelte";
  import { getUserAvatarSrc } from "../../lib/userAvatar";
  import { ICONS } from "./icons";
  import {
    DAY_KEYS,
    GRADES,
    SECTION_SUGGESTIONS,
    SUBJECT_CATALOG,
    buildSelections,
    gradeRangeLabel,
    gradesForLevel,
    newSchool,
    toggleInList,
    type ClassDays,
    type DayKey,
    type SchoolDraft,
    type SchoolLevel,
    type SubjectSeed,
    type WizardSelections,
  } from "./wizardCatalog";

  let {
    saving = false,
    errorMsg = "",
    email = "",
    onBack,
    onComplete,
  }: {
    saving?: boolean;
    errorMsg?: string;
    email?: string;
    onBack: () => void;
    onComplete: (selections: WizardSelections) => void | Promise<void>;
  } = $props();

  type StepKey = "years" | "subjects" | "sections" | "schools" | "summary";

  const TOTAL_STEPS = 5;

  let step = $state(1);
  let avatarModalAbierto = $state(false);
  /** Miniatura del punto de entrada: el avatar guardado para este correo. */
  let avatarActual = $state<string | null>(getUserAvatarSrc(email));
  const refrescarAvatar = () => { avatarActual = getUserAvatarSrc(email); };
  let years = $state<string[]>([]);
  let yearInput = $state("");
  let chosenSubjects = $state<string[]>([]);
  let customSubjects = $state<SubjectSeed[]>([]);
  let subjectInput = $state("");
  let sections = $state<string[]>([]);
  let sectionInput = $state("");
  let schools = $state<SchoolDraft[]>([]);
  let schoolInput = $state("");
  /** Subjects that existed when the school cards were last synced. */
  let syncedSubjects: string[] = [];
  /**
   * Catalog defaults come from Go (`get_seed_options`); the bundled lists are
   * only the initial value so the first paint is never empty.
   */
  let seedSubjects = $state<SubjectSeed[]>([...SUBJECT_CATALOG]);
  let seedSections = $state<string[]>([...SECTION_SUGGESTIONS]);

  let headingEl = $state<HTMLHeadingElement | null>(null);

  const steps = $derived<{ key: StepKey; icon: string; title: string; hint: string }[]>([
    { key: "years", icon: "calendar", title: t("welcome.wizard.stepAnios"), hint: t("welcome.wizard.hintAnos") },
    { key: "subjects", icon: "book", title: t("welcome.wizard.stepAsignaturas"), hint: t("welcome.wizard.hintAsignaturas") },
    { key: "sections", icon: "users", title: t("welcome.wizard.stepSecciones"), hint: t("welcome.wizard.hintSecciones") },
    { key: "schools", icon: "school", title: t("welcome.wizard.stepColegios"), hint: t("welcome.wizard.hintColegios") },
    { key: "summary", icon: "check", title: t("welcome.wizard.stepResumen"), hint: t("welcome.wizard.hintResumen") },
  ]);
  const current = $derived(steps[step - 1]);

  const dayLabels = $derived<Record<DayKey, string>>({
    lunes: t("welcome.wizard.diaLunes"),
    martes: t("welcome.wizard.diaMartes"),
    miercoles: t("welcome.wizard.diaMiercoles"),
    jueves: t("welcome.wizard.diaJueves"),
    viernes: t("welcome.wizard.diaViernes"),
  });

  const allSubjects = $derived<SubjectSeed[]>([...seedSubjects, ...customSubjects]);
  const selectedSubjects = $derived(allSubjects.filter((s) => chosenSubjects.includes(s.nombre)));
  const subjectGroups = $derived([
    { title: t("welcome.wizard.grupoCuantitativas"), list: allSubjects.filter((s) => !s.cualitativo) },
    { title: t("welcome.wizard.grupoCualitativas"), list: allSubjects.filter((s) => s.cualitativo) },
  ]);
  const schoolGrades = (school: SchoolDraft) => GRADES.filter((g) => g.level === school.tipo);

  // ── Default catalogs (single source: Go) ────────────────────────────────
  onMount(async () => {
    try {
      const opts = await bridge.invoke<{
        asignaturas: SubjectSeed[];
        secciones: { nombre: string }[];
      }>("get_seed_options");
      if (opts.asignaturas?.length) seedSubjects = opts.asignaturas;
      if (opts.secciones?.length) seedSections = opts.secciones.map((s) => s.nombre);
    } catch {
      /* the bundled defaults stay in place */
    }
  });

  // ── Validation ──────────────────────────────────────────────────────────
  const canAddYear = $derived(
    /^\d{4}$/.test(yearInput) &&
      Number(yearInput) >= 2000 &&
      Number(yearInput) <= 2100 &&
      !years.includes(yearInput),
  );
  const yearsProblem = $derived(years.length === 0 ? t("welcome.wizard.validAnos") : "");
  const subjectsProblem = $derived(
    selectedSubjects.length === 0 ? t("welcome.wizard.validAsignaturasCatalogo") : "",
  );
  const sectionsProblem = $derived(sections.length === 0 ? t("welcome.wizard.validSecciones") : "");
  const schoolsProblem = $derived.by(() => {
    if (schools.length === 0) return t("welcome.wizard.validColegios");
    return schools.map((s) => schoolError(s)).find((e) => e) ?? "";
  });
  const stepProblem = $derived(
    [yearsProblem, subjectsProblem, sectionsProblem, schoolsProblem, ""][step - 1],
  );
  const canAdvance = $derived(stepProblem === "");

  function schoolError(school: SchoolDraft): string {
    if (school.grados.length === 0) return t("welcome.wizard.validGrados");
    if (!DAY_KEYS.some((k) => school.dias[k])) return t("welcome.wizard.validDias");
    if (school.asignaturas.length === 0) return t("welcome.wizard.validAsignaturas");
    return "";
  }

  // ── Navigation ──────────────────────────────────────────────────────────
  function focusHeading() {
    headingEl?.focus({ preventScroll: true });
    headingEl?.scrollIntoView({ block: "nearest" });
  }

  function goNext() {
    if (!canAdvance || step >= TOTAL_STEPS) return;
    if (step === 2) syncSchoolSubjects();
    step += 1;
    focusHeading();
  }

  function goBack() {
    if (step === 1) return;
    step -= 1;
    focusHeading();
  }

  /** Keeps each school's subject list inside the catalog chosen in step 2. */
  function syncSchoolSubjects() {
    const next = selectedSubjects.map((s) => s.nombre);
    const added = next.filter((n) => !syncedSubjects.includes(n));
    schools = schools.map((s) => ({
      ...s,
      asignaturas: [
        ...s.asignaturas.filter((n) => next.includes(n)),
        ...added.filter((n) => !s.asignaturas.includes(n)),
      ],
    }));
    syncedSubjects = next;
  }

  async function submit() {
    if (saving || !canAdvance) return;
    await onComplete(buildSelections(years, sections, selectedSubjects, schools));
  }

  // ── Years ───────────────────────────────────────────────────────────────
  function addYear() {
    if (!canAddYear) return;
    years = [...years, yearInput].sort();
    yearInput = "";
  }

  function removeYear(value: string) {
    years = years.filter((y) => y !== value);
  }

  // ── Subjects ────────────────────────────────────────────────────────────
  function toggleSubject(name: string) {
    chosenSubjects = toggleInList(chosenSubjects, name);
  }

  function setGroup(names: string[], selected: boolean) {
    chosenSubjects = selected
      ? Array.from(new Set([...chosenSubjects, ...names]))
      : chosenSubjects.filter((n) => !names.includes(n));
  }

  function isCustomSubject(name: string): boolean {
    return customSubjects.some((s) => s.nombre === name);
  }

  function addSubject() {
    const value = subjectInput.trim();
    if (!value) return;
    const existing = allSubjects.find((s) => s.nombre.toLowerCase() === value.toLowerCase());
    if (existing) {
      chosenSubjects = Array.from(new Set([...chosenSubjects, existing.nombre]));
    } else {
      customSubjects = [...customSubjects, { nombre: value, cualitativo: false }];
      chosenSubjects = [...chosenSubjects, value];
    }
    subjectInput = "";
  }

  function toggleCustomQualitative(name: string) {
    customSubjects = customSubjects.map((s) =>
      s.nombre === name ? { ...s, cualitativo: !s.cualitativo } : s,
    );
  }

  function removeCustomSubject(name: string) {
    customSubjects = customSubjects.filter((s) => s.nombre !== name);
    chosenSubjects = chosenSubjects.filter((n) => n !== name);
  }

  // ── Sections ────────────────────────────────────────────────────────────
  function toggleSection(name: string) {
    sections = toggleInList(sections, name);
  }

  function addSection() {
    const value = sectionInput.trim();
    if (!value || sections.includes(value)) return;
    sections = [...sections, value];
    sectionInput = "";
  }

  // ── Schools ─────────────────────────────────────────────────────────────
  const canAddSchool = $derived(
    schoolInput.trim() !== "" &&
      !schools.some((s) => s.nombre.toLowerCase() === schoolInput.trim().toLowerCase()),
  );

  function addSchool() {
    const name = schoolInput.trim();
    if (!canAddSchool) return;
    schools = [...schools, newSchool(name, selectedSubjects.map((s) => s.nombre))];
    schoolInput = "";
  }

  function removeSchool(index: number) {
    schools = schools.filter((_, i) => i !== index);
  }

  function updateSchool(index: number, patch: Partial<SchoolDraft>) {
    schools = schools.map((s, i) => (i === index ? { ...s, ...patch } : s));
  }

  function sameSet(a: string[], b: string[]): boolean {
    return a.length === b.length && b.every((v) => a.includes(v));
  }

  /** Shortcuts behave as a toggle: pressing the active one clears the set. */
  function setGrades(index: number, grades: string[]) {
    updateSchool(index, { grados: sameSet(schools[index].grados, grades) ? [] : [...grades] });
  }

  /**
   * Switching level keeps the grades of the new level that were already
   * chosen; if none survive, the whole level is selected.
   */
  function setSchoolLevel(index: number, level: SchoolLevel) {
    const school = schools[index];
    if (school.tipo === level) return;
    const names = gradesForLevel(level);
    const kept = school.grados.filter((g) => names.includes(g));
    updateSchool(index, { tipo: level, grados: kept.length > 0 ? kept : names });
  }

  function toggleGrade(index: number, grade: string) {
    updateSchool(index, { grados: toggleInList(schools[index].grados, grade) });
  }

  function toggleDay(index: number, day: DayKey) {
    const dias: ClassDays = { ...schools[index].dias };
    dias[day] = !dias[day];
    updateSchool(index, { dias });
  }

  function toggleSchoolSubject(index: number, name: string) {
    updateSchool(index, { asignaturas: toggleInList(schools[index].asignaturas, name) });
  }

  function applyToAll(index: number) {
    const source = schools[index];
    schools = schools.map((s, i) =>
      i === index
        ? s
        : {
            ...s,
            tipo: source.tipo,
            grados: [...source.grados],
            dias: { ...source.dias },
            asignaturas: [...source.asignaturas],
          },
    );
  }

  function schoolSummary(school: SchoolDraft): string {
    return t("welcome.wizard.resumenColegio", {
      grados: gradeRangeLabel(school.grados),
      dias: DAY_KEYS.filter((k) => school.dias[k]).map((k) => dayLabels[k]).join(", "),
      asignaturas: school.asignaturas.join(", "),
    });
  }

  function levelLabel(school: SchoolDraft): string {
    return school.tipo === "Secundaria"
      ? t("welcome.wizard.secundaria")
      : t("welcome.wizard.primaria");
  }

  const summaryRows = $derived([
    { key: "years", icon: "calendar", label: t("welcome.wizard.stepAnios"), value: years.join(", ") },
    { key: "sections", icon: "users", label: t("welcome.wizard.stepSecciones"), value: sections.join(", ") },
    {
      key: "subjects",
      icon: "book",
      label: t("welcome.wizard.stepAsignaturas"),
      value: selectedSubjects.map((s) => s.nombre).join(", "),
    },
  ]);
</script>

{#snippet ic(name: string, size = 16)}
  <svg
    class="ic"
    width={size}
    height={size}
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.7"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
    focusable="false">{@html ICONS[name] ?? ""}</svg>
{/snippet}

<div class="wizard" aria-busy={saving}>
  <header class="wiz-head">
    <div class="wiz-topbar">
      <button class="btn-mac btn-ghost wiz-back" onclick={onBack} disabled={saving}>
        {@render ic("chevronLeft", 15)}
        <span>{t("welcome.wizard.volverBoton")}</span>
      </button>
      <span class="wiz-counter">{t("welcome.wizard.pasoDe", { n: step, total: TOTAL_STEPS })}</span>
    </div>
    <div
      class="wiz-rail"
      role="progressbar"
      aria-valuemin={1}
      aria-valuemax={TOTAL_STEPS}
      aria-valuenow={step}
      aria-label={t("welcome.wizard.pasoDe", { n: step, total: TOTAL_STEPS })}>
      <span class="wiz-rail-fill" style="width: {Math.round((step / TOTAL_STEPS) * 100)}%"></span>
    </div>
    <div class="wiz-title-row">
      <span class="wiz-icon">{@render ic(current.icon, 20)}</span>
      <div class="wiz-title-text">
        <h2 class="wiz-title" tabindex="-1" bind:this={headingEl}>{current.title}</h2>
        <p class="wiz-hint">{current.hint}</p>
      </div>
    </div>
  </header>

  <div class="wiz-body">
    {#if errorMsg}
      <div class="wiz-error" role="alert">
        {@render ic("warning", 16)}
        <span>{errorMsg}</span>
      </div>
    {/if}

    {#if current.key === "years"}
      {#if years.length === 0}
        <p class="empty">{t("welcome.wizard.sinAnos")}</p>
      {:else}
        <ul class="inset-list">
          {#each years as year (year)}
            <li class="inset-row">
              <span class="row-ic">{@render ic("calendar", 16)}</span>
              <span class="row-name">{year}</span>
              <button
                class="row-action"
                onclick={() => removeYear(year)}
                aria-label="{t('welcome.wizard.eliminar')} {year}">
                {@render ic("trash", 13)}
                <span>{t("welcome.wizard.eliminar")}</span>
              </button>
            </li>
          {/each}
        </ul>
      {/if}
      <form
        class="add-row"
        onsubmit={(e) => {
          e.preventDefault();
          addYear();
        }}>
        <input
          class="input-field"
          type="text"
          inputmode="numeric"
          maxlength="4"
          autocomplete="off"
          placeholder={t("welcome.wizard.phAno")}
          aria-label={t("welcome.wizard.stepAnios")}
          value={yearInput}
          oninput={(e) => {
            yearInput = e.currentTarget.value.replace(/\D/g, "").slice(0, 4);
          }} />
        <button class="btn-mac btn-primary add-btn" type="submit" disabled={!canAddYear || saving}>
          {t("welcome.wizard.agregar")}
        </button>
      </form>
    {:else if current.key === "subjects"}
      {#each subjectGroups as group (group.title)}
        {@const selectedCount = group.list.filter((s) => chosenSubjects.includes(s.nombre)).length}
        {@const allSelected = group.list.length > 0 && selectedCount === group.list.length}
        <section class="group">
          <div class="group-head">
            <span class="group-title">{group.title}</span>
            <span class="group-count">{selectedCount}/{group.list.length}</span>
            <button
              class="mini-btn"
              class:on={allSelected}
              onclick={() => setGroup(group.list.map((s) => s.nombre), !allSelected)}>
              {allSelected ? t("welcome.wizard.quitarTodos") : t("welcome.wizard.todos")}
            </button>
          </div>
          <ul class="inset-list">
            {#each group.list as subject (subject.nombre)}
              {@const chosen = chosenSubjects.includes(subject.nombre)}
              <li class="inset-row" class:on={chosen}>
                <button
                  class="toggle-row"
                  aria-pressed={chosen}
                  onclick={() => toggleSubject(subject.nombre)}>
                  <span class="check">{#if chosen}{@render ic("check", 12)}{/if}</span>
                  <span class="row-name">{subject.nombre}</span>
                </button>
                {#if isCustomSubject(subject.nombre)}
                  <button
                    class="flag"
                    class:on={subject.cualitativo}
                    title={t("welcome.wizard.cualitativa")}
                    aria-pressed={subject.cualitativo}
                    onclick={() => toggleCustomQualitative(subject.nombre)}>
                    C
                  </button>
                  <button
                    class="row-action"
                    onclick={() => removeCustomSubject(subject.nombre)}
                    aria-label="{t('welcome.wizard.eliminar')} {subject.nombre}">
                    {@render ic("trash", 13)}
                    <span>{t("welcome.wizard.eliminar")}</span>
                  </button>
                {/if}
              </li>
            {/each}
          </ul>
        </section>
      {/each}

      {#if customSubjects.length === 0}
        <p class="note">{t("welcome.wizard.agregadasHint")}</p>
      {/if}

      <form
        class="add-row"
        onsubmit={(e) => {
          e.preventDefault();
          addSubject();
        }}>
        <input
          class="input-field"
          type="text"
          autocomplete="off"
          placeholder={t("welcome.wizard.phAsignatura")}
          aria-label={t("welcome.wizard.stepAsignaturas")}
          bind:value={subjectInput} />
        <button class="btn-mac btn-primary add-btn" type="submit" disabled={!subjectInput.trim() || saving}>
          {t("welcome.wizard.agregar")}
        </button>
      </form>
    {:else if current.key === "sections"}
      <section class="group">
        <div class="group-head">
          <span class="group-title">{t("welcome.wizard.sugerencias")}</span>
        </div>
        <div class="tile-grid suggestions">
          {#each seedSections as section (section)}
            <button
              class="tile tile-center"
              class:on={sections.includes(section)}
              aria-pressed={sections.includes(section)}
              title={t("welcome.wizard.seccionTitle", { s: section })}
              onclick={() => toggleSection(section)}>
              <span class="check">{#if sections.includes(section)}{@render ic("check", 12)}{/if}</span>
              <span>{section}</span>
            </button>
          {/each}
        </div>
      </section>

      {#if sections.length === 0}
        <p class="empty">{t("welcome.wizard.ninguno")}</p>
      {:else}
        <ul class="inset-list">
          {#each sections as section (section)}
            <li class="inset-row">
              <span class="row-ic">{@render ic("users", 16)}</span>
              <span class="row-name">{section}</span>
              <button
                class="row-action"
                onclick={() => toggleSection(section)}
                aria-label="{t('welcome.wizard.eliminar')} {section}">
                {@render ic("trash", 13)}
                <span>{t("welcome.wizard.eliminar")}</span>
              </button>
            </li>
          {/each}
        </ul>
      {/if}

      <form
        class="add-row"
        onsubmit={(e) => {
          e.preventDefault();
          addSection();
        }}>
        <input
          class="input-field"
          type="text"
          autocomplete="off"
          placeholder={t("welcome.wizard.phSeccion")}
          aria-label={t("welcome.wizard.stepSecciones")}
          value={sectionInput}
          oninput={(e) => {
            sectionInput = e.currentTarget.value.toUpperCase();
          }} />
        <button class="btn-mac btn-primary add-btn" type="submit" disabled={!sectionInput.trim() || saving}>
          {t("welcome.wizard.agregar")}
        </button>
      </form>
    {:else if current.key === "schools"}
      <form
        class="add-row"
        onsubmit={(e) => {
          e.preventDefault();
          addSchool();
        }}>
        <input
          class="input-field"
          type="text"
          autocomplete="off"
          placeholder={t("welcome.wizard.phColegio")}
          aria-label={t("welcome.wizard.stepColegios")}
          bind:value={schoolInput} />
        <button class="btn-mac btn-primary add-btn" type="submit" disabled={!canAddSchool || saving}>
          {t("welcome.wizard.agregar")}
        </button>
      </form>

      {#if schools.length === 0}
        <p class="empty">{t("welcome.wizard.sinColegios")}</p>
      {:else}
        <div class="school-list">
          {#each schools as school, index (school.nombre)}
            {@const problem = schoolError(school)}
            <article class="school-card">
              <header class="school-head">
                <span class="school-name">{school.nombre}</span>
                <span class="type-tag">{levelLabel(school)}</span>
                <button
                  class="row-action"
                  onclick={() => removeSchool(index)}
                  aria-label="{t('welcome.wizard.eliminar')} {school.nombre}">
                  {@render ic("trash", 13)}
                  <span>{t("welcome.wizard.eliminar")}</span>
                </button>
              </header>

              <div class="field">
                <div class="field-head">
                  <span class="field-label">{t("welcome.wizard.nivelColegio")}</span>
                </div>
                <div class="segmented" role="group" aria-label={t("welcome.wizard.nivelColegio")}>
                  {#each ["Primaria", "Secundaria"] as level (level)}
                    <button
                      class="segment"
                      class:on={school.tipo === level}
                      aria-pressed={school.tipo === level}
                      onclick={() => setSchoolLevel(index, level as SchoolLevel)}>
                      {level === "Primaria" ? t("welcome.wizard.primaria") : t("welcome.wizard.secundaria")}
                    </button>
                  {/each}
                </div>
              </div>

              <div class="field">
                <div class="field-head">
                  <span class="field-label">{t("welcome.wizard.gradosColegio")}</span>
                  <span class="field-count">{school.grados.length}/{gradesForLevel(school.tipo).length}</span>
                </div>
                <div class="shortcuts">
                  <button
                    class="mini-btn"
                    class:on={sameSet(school.grados, gradesForLevel(school.tipo))}
                    onclick={() => setGrades(index, gradesForLevel(school.tipo))}>
                    {t("welcome.wizard.todosGrados")}
                  </button>
                </div>
                <div class="grade-grid">
                  {#each schoolGrades(school) as grade (grade.nombre)}
                    <button
                      class="tile tile-center tile-compact"
                      class:on={school.grados.includes(grade.nombre)}
                      aria-pressed={school.grados.includes(grade.nombre)}
                      title={grade.nombre}
                      onclick={() => toggleGrade(index, grade.nombre)}>
                      {grade.short}
                    </button>
                  {/each}
                </div>
              </div>

              <div class="field">
                <div class="field-head">
                  <span class="field-label">{t("welcome.wizard.diasColegio")}</span>
                  <span class="field-count">{DAY_KEYS.filter((k) => school.dias[k]).length}/{DAY_KEYS.length}</span>
                </div>
                <div
                  class="segmented"
                  role="group"
                  aria-label={t("welcome.wizard.diasColegio")}
                  onclick={(e) => {
                    if (e.target !== e.currentTarget) return;
                    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
                    if (rect.width <= 0) return;
                    const idx = Math.min(
                      DAY_KEYS.length - 1,
                      Math.max(0, Math.floor(((e.clientX - rect.left) / rect.width) * DAY_KEYS.length)),
                    );
                    toggleDay(index, DAY_KEYS[idx]);
                  }}
                >
                  {#each DAY_KEYS as day (day)}
                    <button
                      class="segment"
                      class:on={school.dias[day]}
                      aria-pressed={school.dias[day]}
                      onclick={() => toggleDay(index, day)}>
                      {dayLabels[day]}
                    </button>
                  {/each}
                </div>
              </div>

              <div class="field">
                <div class="field-head">
                  <span class="field-label">{t("welcome.wizard.asignaturasColegio")}</span>
                  <span class="field-count">{school.asignaturas.length}/{selectedSubjects.length}</span>
                </div>
                <div class="subject-scroll">
                  <div class="tile-grid subject-tiles">
                    {#each selectedSubjects as subject (subject.nombre)}
                      <button
                        class="tile"
                        class:on={school.asignaturas.includes(subject.nombre)}
                        aria-pressed={school.asignaturas.includes(subject.nombre)}
                        onclick={() => toggleSchoolSubject(index, subject.nombre)}>
                        <span class="check">{#if school.asignaturas.includes(subject.nombre)}{@render ic("check", 12)}{/if}</span>
                        <span class="tile-name">{subject.nombre}</span>
                      </button>
                    {/each}
                  </div>
                </div>
              </div>

              <footer class="school-foot">
                {#if problem}
                  <span class="card-error">{@render ic("warning", 14)}<span>{problem}</span></span>
                {/if}
                <button class="mini-btn" onclick={() => applyToAll(index)} disabled={schools.length < 2}>
                  {t("welcome.wizard.aplicarATodos")}
                </button>
              </footer>
            </article>
          {/each}
        </div>
      {/if}
    {:else}
      <div class="wizard-avatar-card">
        <span class="wizard-avatar-preview" class:con-foto={!!avatarActual}>
          {#if avatarActual}
            <img src={avatarActual} alt="" />
          {:else}
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="8" r="3.3" /><path d="M5 20a7 7 0 0 1 14 0" /></svg>
          {/if}
        </span>
        <div class="wizard-avatar-copy">
          <span class="wizard-avatar-title">{t("avatar.choose")}</span>
          <button type="button" class="wizard-avatar-btn" onclick={() => avatarModalAbierto = true}>
            {t("avatar.change")}
          </button>
        </div>
      </div>
      <AvatarPickerModal
        abierto={avatarModalAbierto}
        {email}
        onCerrar={() => avatarModalAbierto = false}
        onPick={() => refrescarAvatar()}
      />
      <ul class="inset-list summary-list">
        {#each summaryRows as row (row.key)}
          <li class="summary-row">
            <span class="row-ic">{@render ic(row.icon, 16)}</span>
            <div class="summary-body">
              <span class="summary-label">{row.label}</span>
              <span class="summary-value">{row.value}</span>
            </div>
          </li>
        {/each}
        {#each schools as school (school.nombre)}
          <li class="summary-row">
            <span class="row-ic">{@render ic("school", 16)}</span>
            <div class="summary-body">
              <span class="summary-label">{school.nombre} · {levelLabel(school)}</span>
              <span class="summary-value">{schoolSummary(school)}</span>
            </div>
          </li>
        {/each}
      </ul>
      <p class="note">{t("welcome.wizard.resumenNota")}</p>
    {/if}

    {#if stepProblem && step < TOTAL_STEPS}
      <p class="requirement">{@render ic("warning", 14)}<span>{stepProblem}</span></p>
    {/if}
  </div>

  <footer class="wiz-foot">
    <button class="btn-mac" onclick={goBack} disabled={step === 1 || saving}>
      {@render ic("chevronLeft", 15)}
      <span>{t("welcome.wizard.anterior")}</span>
    </button>
    {#if step < TOTAL_STEPS}
      <button
        class="btn-mac"
        class:btn-primary={!canAdvance}
        class:btn-success={canAdvance}
        onclick={goNext}
        disabled={!canAdvance || saving}>
        <span>{t("welcome.wizard.siguiente")}</span>
        {@render ic("chevronRight", 15)}
      </button>
    {:else}
      <button class="btn-mac btn-success" onclick={submit} disabled={saving}>
        <span>{saving ? t("welcome.wizard.guardando") : t("welcome.wizard.comenzar")}</span>
        {@render ic("chevronRight", 15)}
      </button>
    {/if}
  </footer>
</div>

<style>
  .wizard {
    width: 100%;
    max-width: 660px;
    margin: 0 auto;
    display: flex;
    flex-direction: column;
    border-radius: var(--radius-lg);
    border: 1px solid var(--card-border);
    background: var(--card-bg);
    box-shadow: var(--shadow);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    overflow: hidden;
    font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", "Segoe UI", sans-serif;
    color: var(--text-primary);
  }

  .ic {
    display: block;
    flex-shrink: 0;
  }

  button {
    font-family: inherit;
    -webkit-tap-highlight-color: transparent;
  }
  button:focus-visible,
  input:focus-visible {
    outline: none;
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }

  /* ── Header ── */
  .wiz-head {
    display: flex;
    flex-direction: column;
    gap: 0.7rem;
    padding: 0.9rem 1.15rem 0.85rem;
    border-bottom: 1px solid var(--border-light);
  }
  .wiz-topbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
  }
  .wiz-back {
    height: 30px;
    padding: 0 0.55rem 0 0.35rem;
    margin-left: -0.35rem;
    font-size: 0.76rem;
    gap: 0.25rem;
  }
  .wiz-counter {
    font-size: 0.72rem;
    font-weight: 600;
    color: var(--text-muted);
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .wiz-rail {
    height: 4px;
    border-radius: 2px;
    background: var(--bg-tertiary);
    overflow: hidden;
  }
  .wiz-rail-fill {
    display: block;
    height: 100%;
    border-radius: 2px;
    background: var(--primary-color);
    transition: width 0.25s ease;
  }
  .wiz-title-row {
    display: flex;
    align-items: flex-start;
    gap: 0.65rem;
  }
  .wiz-icon {
    width: 34px;
    height: 34px;
    flex-shrink: 0;
    display: grid;
    place-items: center;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--primary-color);
  }
  .wiz-title-text {
    min-width: 0;
  }
  .wiz-title {
    margin: 0.1rem 0 0;
    font-size: 1.02rem;
    font-weight: 700;
    letter-spacing: -0.01em;
    line-height: 1.25;
  }
  .wiz-title:focus {
    outline: none;
  }
  .wiz-hint {
    margin: 0.15rem 0 0;
    font-size: 0.77rem;
    line-height: 1.45;
    color: var(--text-secondary);
  }

  /* ── Body ── */
  .wiz-body {
    display: flex;
    flex-direction: column;
    gap: 0.85rem;
    padding: 0.95rem 1.15rem 1.05rem;
  }
  .group {
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
  }
  .group-head,
  .field-head {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .group-title,
  .field-label {
    font-size: 0.68rem;
    font-weight: 700;
    letter-spacing: 0.5px;
    text-transform: uppercase;
    color: var(--text-muted);
  }
  .group-count,
  .field-count {
    font-size: 0.68rem;
    font-weight: 700;
    color: var(--text-muted);
    font-variant-numeric: tabular-nums;
  }
  .field-count {
    margin-left: auto;
  }
  .mini-btn {
    margin-left: auto;
    height: 26px;
    padding: 0 0.55rem;
    border-radius: 6px;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    font-size: 0.7rem;
    font-weight: 700;
    cursor: pointer;
    transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease;
  }
  .mini-btn:hover:not(:disabled) {
    background: var(--bg-hover);
    border-color: var(--border-hover);
    color: var(--text-primary);
  }
  .mini-btn:active:not(:disabled) {
    transform: translateY(1px);
  }
  .mini-btn.on {
    background: var(--primary-light);
    border-color: var(--primary-color);
    color: var(--text-primary);
  }
  .mini-btn:disabled {
    opacity: 0.45;
    cursor: default;
  }
  .shortcuts {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
    margin: 0.15rem 0 0.35rem;
  }
  .shortcuts .mini-btn {
    margin-left: 0;
    height: 24px;
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
  }

  /* ── Rows ── */
  .inset-list {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--input-bg);
    overflow: hidden;
  }
  .inset-row {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    padding: 0 0.35rem 0 0.65rem;
    min-height: 40px;
    transition: background 0.15s ease;
  }
  .inset-row + .inset-row {
    border-top: 1px solid var(--border-light);
  }
  .inset-row.on {
    background: var(--primary-light);
  }
  .row-ic {
    color: var(--text-muted);
    display: grid;
    place-items: center;
  }
  .row-name {
    flex: 1;
    min-width: 0;
    font-size: 0.83rem;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .toggle-row {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 0.55rem;
    padding: 0.5rem 0;
    border: 0;
    background: transparent;
    color: inherit;
    font-size: 0.83rem;
    font-weight: 600;
    text-align: left;
    cursor: pointer;
  }
  .row-action {
    min-height: 32px;
    padding: 0 0.6rem;
    flex-shrink: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.35rem;
    margin-left: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    font: inherit;
    font-size: 0.72rem;
    font-weight: 600;
    cursor: pointer;
    transition:
      background 0.15s ease,
      border-color 0.15s ease,
      color 0.15s ease,
      box-shadow 0.15s ease;
  }
  .row-action:focus-visible {
    outline: 2px solid var(--input-focus-border);
    outline-offset: 2px;
  }
  .row-action:hover {
    background: color-mix(in srgb, var(--danger) 14%, var(--bg-tertiary));
    border-color: color-mix(in srgb, var(--danger) 45%, transparent);
    color: var(--danger);
  }
  .row-action:active {
    transform: translateY(1px);
    box-shadow: none;
  }
  .inset-row .row-action {
    margin-left: 0;
  }
  .flag {
    width: 24px;
    height: 24px;
    flex-shrink: 0;
    border-radius: 6px;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-muted);
    font-size: 0.6rem;
    font-weight: 800;
    cursor: pointer;
  }
  .flag.on {
    border-color: var(--primary-color);
    background: var(--primary-light);
    color: var(--primary-color);
  }
  .check {
    width: 18px;
    height: 18px;
    flex-shrink: 0;
    display: grid;
    place-items: center;
    border-radius: 6px;
    border: 1.5px solid var(--border-hover);
    color: transparent;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .on .check,
  .tile.on .check {
    background: var(--primary-color);
    border-color: var(--primary-color);
    color: var(--text-on-accent);
  }

  /* ── Tiles ── */
  .tile-grid {
    display: grid;
    gap: 0.4rem;
    grid-template-columns: repeat(auto-fill, minmax(104px, 1fr));
  }
  .tile-grid.suggestions {
    grid-template-columns: repeat(auto-fill, minmax(64px, 1fr));
  }
  .grade-grid {
    display: grid;
    gap: 0.35rem;
    grid-template-columns: repeat(auto-fill, minmax(48px, 1fr));
  }
  .tile {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    min-height: 36px;
    padding: 0.3rem 0.5rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--card-bg);
    color: var(--text-secondary);
    font-size: 0.78rem;
    font-weight: 600;
    text-align: left;
    cursor: pointer;
    transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease;
  }
  .tile:hover {
    border-color: var(--border-hover);
    color: var(--text-primary);
  }
  .tile:active {
    transform: translateY(1px);
  }
  .tile.on {
    background: var(--primary-light);
    border-color: var(--primary-color);
    color: var(--text-primary);
  }
  .tile-center {
    justify-content: center;
    padding: 0.3rem 0.35rem;
  }
  .tile-compact {
    min-height: 34px;
    font-size: 0.8rem;
    font-variant-numeric: tabular-nums;
  }
  .tile-name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .subject-scroll {
    max-height: 172px;
    overflow-y: auto;
    overscroll-behavior: contain;
    padding-right: 2px;
    border-radius: var(--radius-sm);
  }
  .subject-tiles {
    grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
  }

  /* ── Sections / field inputs ── */
  .add-row {
    display: flex;
    gap: 0.5rem;
  }
  .input-field {
    flex: 1;
    min-width: 0;
    height: 38px;
    padding: 0 0.7rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--input-border);
    background: var(--input-bg);
    color: var(--text-primary);
    font-size: 0.84rem;
    font-family: inherit;
  }
  .input-field::placeholder {
    color: var(--text-muted);
  }
  .input-field:focus {
    outline: none;
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }
  .add-btn {
    height: 38px;
    flex-shrink: 0;
  }
  .empty {
    margin: 0;
    padding: 1rem;
    text-align: center;
    color: var(--text-muted);
    font-size: 0.8rem;
    border: 1px dashed var(--border);
    border-radius: var(--radius-sm);
  }
  .wizard-avatar-card {
    display: flex;
    align-items: center;
    gap: 0.85rem;
    padding: 0.75rem 1rem;
    margin-bottom: 0.75rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
  }
  .wizard-avatar-preview {
    display: grid;
    flex: 0 0 52px;
    width: 52px;
    height: 52px;
    place-items: center;
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: 50%;
    background: var(--primary-light);
    color: var(--primary-color);
  }
  .wizard-avatar-preview.con-foto { border-color: var(--primary-color); }
  .wizard-avatar-preview svg { width: 28px; height: 28px; }
  .wizard-avatar-preview img { width: 100%; height: 100%; object-fit: cover; }
  .wizard-avatar-copy { display: flex; flex-direction: column; gap: 0.3rem; min-width: 0; }
  .wizard-avatar-title { font-size: 0.78rem; font-weight: 600; color: var(--text-secondary); }
  .wizard-avatar-btn {
    align-self: flex-start;
    padding: 0.34rem 0.7rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-secondary);
    color: var(--text-primary);
    font: inherit;
    font-size: 0.75rem;
    font-weight: 600;
    cursor: pointer;
    transition: border-color 0.15s ease, color 0.15s ease;
  }
  .wizard-avatar-btn:hover { border-color: var(--primary-color); color: var(--primary-color); }
  .note {
    margin: 0;
    font-size: 0.74rem;
    line-height: 1.5;
    color: var(--text-muted);
  }
  .requirement {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    margin: 0;
    font-size: 0.75rem;
    font-weight: 600;
    color: var(--warning);
  }

  /* ── School cards ── */
  .school-list {
    display: flex;
    flex-direction: column;
    gap: 0.7rem;
  }
  .school-card {
    display: flex;
    flex-direction: column;
    gap: 0.8rem;
    padding: 0.8rem 0.85rem;
    border-radius: var(--radius);
    border: 1px solid var(--card-border);
    background: var(--bg-elevated);
    box-shadow: var(--shadow-sm);
  }
  .school-head {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .school-name {
    min-width: 0;
    font-size: 0.9rem;
    font-weight: 700;
    overflow-wrap: anywhere;
  }
  .type-tag {
    flex-shrink: 0;
    padding: 0.1rem 0.45rem;
    border-radius: 6px;
    border: 1px solid var(--border);
    font-size: 0.62rem;
    font-weight: 700;
    letter-spacing: 0.3px;
    text-transform: uppercase;
    color: var(--text-secondary);
  }
  .school-head .row-action {
    margin-left: auto;
  }
  .segmented {
    display: flex;
    gap: 2px;
    padding: 2px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    touch-action: manipulation;
  }
  .segment {
    flex: 1 1 0;
    min-width: 0;
    height: 30px;
    padding: 0 0.15rem;
    border: 0;
    border-radius: calc(var(--radius-sm) - 2px);
    background: transparent;
    color: var(--text-secondary);
    font-size: 0.7rem;
    font-weight: 600;
    cursor: pointer;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    transition: background 0.15s ease, color 0.15s ease, box-shadow 0.15s ease;
    touch-action: manipulation;
    -webkit-tap-highlight-color: transparent;
  }
  .segment:hover {
    color: var(--text-primary);
  }
  /* Nivel de cada colegio y días de clase: mismo azul que los tiles activos. */
  .segment.on {
    background: var(--primary-light);
    color: var(--primary-color);
    box-shadow: inset 0 0 0 1px var(--primary-color);
  }
  .segment:active {
    transform: translateY(1px);
  }
  .school-foot {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .card-error {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    font-size: 0.73rem;
    font-weight: 600;
    color: var(--warning);
  }
  .school-foot .mini-btn {
    margin-left: auto;
  }

  /* ── Summary ── */
  .summary-row {
    display: flex;
    align-items: flex-start;
    gap: 0.6rem;
    padding: 0.55rem 0.7rem;
  }
  .summary-row + .summary-row {
    border-top: 1px solid var(--border-light);
  }
  .summary-row .row-ic {
    margin-top: 0.15rem;
  }
  .summary-body {
    display: flex;
    flex-direction: column;
    gap: 0.1rem;
    min-width: 0;
  }
  .summary-label {
    font-size: 0.66rem;
    font-weight: 700;
    letter-spacing: 0.4px;
    text-transform: uppercase;
    color: var(--text-muted);
  }
  .summary-value {
    font-size: 0.83rem;
    font-weight: 600;
    color: var(--text-primary);
    overflow-wrap: anywhere;
  }

  /* ── Error / footer ── */
  .wiz-error {
    display: flex;
    align-items: flex-start;
    gap: 0.5rem;
    padding: 0.6rem 0.7rem;
    border-radius: var(--radius-sm);
    border: 1px solid color-mix(in srgb, var(--danger) 35%, transparent);
    background: color-mix(in srgb, var(--danger) 10%, transparent);
    color: var(--danger);
    font-size: 0.78rem;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .wiz-foot {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.6rem;
    padding: 0.75rem 1.15rem;
    border-top: 1px solid var(--border-light);
    background: var(--bg-tertiary);
  }

  /* ── Mobile ── */
  @media (max-width: 600px) {
    .wizard {
      border-radius: var(--radius);
    }
    .wiz-head {
      padding: 0.75rem 0.9rem 0.7rem;
    }
    .wiz-body {
      padding: 0.8rem 0.9rem 0.9rem;
      gap: 0.75rem;
    }
    .wiz-foot {
      padding: 0.65rem 0.9rem calc(0.65rem + env(safe-area-inset-bottom, 0px));
    }
    .tile-grid,
    .subject-tiles {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
    .grade-grid {
      grid-template-columns: repeat(6, minmax(0, 1fr));
    }
    .tile {
      min-height: 44px;
    }
    .tile-compact {
      min-height: 40px;
    }
    .segment {
      font-size: 0.64rem;
    }
    .add-row {
      flex-wrap: wrap;
    }
    .add-row .input-field {
      flex: 1 1 100%;
    }
    .add-btn {
      flex: 1;
    }
    .wiz-back span {
      display: none;
    }
    .wiz-back {
      width: 30px;
      padding: 0;
      justify-content: center;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    * {
      transition: none !important;
    }
    .tile:active,
    .segment:active,
    .mini-btn:active,
    .row-action:active {
      transform: none;
    }
  }
</style>
