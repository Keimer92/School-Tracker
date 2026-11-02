<script lang="ts">
  import { onMount } from "svelte";
import SelectChip from "./SelectChip.svelte";
import FilterSelect from "./FilterSelect.svelte";
  import { bridge } from "../lib/bridge";
  import { registerBackHandler } from "../lib/androidBack";
  import { portalToBody } from "../lib/portalToBody";
  import { t, fmtFecha, fmtFechaHora } from "../lib/i18n.svelte";
  import { getLocalDateISOString } from "../lib/dateUtils";

  import type { Tab } from "../lib/types";

  /** Allows the "no students yet" warning to send the user to that page. */
  let { onNavigate }: { onNavigate?: (tab: Tab) => void } = $props();

  interface DashboardStats {
    totalEstudiantes: number;
    totalNotas: number;
    totalAsistencias: number;
    totalGrados: number;
    totalColegios: number;
    totalSecciones: number;
    totalAsignaturas: number;
    anoActivo: string;
    colegioActivo: string;
    estudiantesHoy: number;
    presentesHoy: number;
    ausentesHoy: number;
    justificadosHoy: number;
    estudiantesPorGrado: { grado: string; count: number }[];
    estudiantesPorGradoSeccion: { grado: string; seccion: string; colegio: string; count: number }[];
  }

  interface AttendanceGap {
    colegioId: number;
    colegio: string;
    grado: string;
    seccion: string;
  }

  interface AttendanceReport {
    hasWorkingDay: boolean;
    gaps: AttendanceGap[];
  }

  interface Colegio {
    id: number;
    nombre: string;
  }

  let colegios = $state<Colegio[]>([]);
  let selectedColegio = $state<number | null>(null);
  let grados = $state<{ id: number; nombre: string }[]>([]);
  let secciones = $state<{ id: number; nombre: string }[]>([]);
  let allGrados = $state<{ id: number; nombre: string }[]>([]);
  let allSecciones = $state<{ id: number; nombre: string }[]>([]);
  let searchColegio = $state(0);
  let searchGrado = $state(0);
  let searchSeccion = $state(0);
  let searchSexo = $state('');

  let stats = $state<DashboardStats | null>(null);
  let attendanceReport = $state<AttendanceReport | null>(null);
  let attendanceReportError = $state("");
  let loading = $state(true);
  let error = $state("");

  const quickActions: { tab: Tab; label: string; icon: string }[] = [
    { tab: 'estudiantes', label: 'dash.qa.estudiantes', icon: '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="9" cy="8" r="3"/><path d="M3 20a6 6 0 0 1 12 0"/><path d="M17 11a3 3 0 0 1 0 6"/></svg>' },
    { tab: 'asistencia', label: 'dash.qa.asistencia', icon: '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M3 10h18"/></svg>' },
    { tab: 'notas', label: 'dash.qa.notas', icon: '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 4h12v16H6z"/><path d="M9 8h6M9 12h6M9 16h4"/></svg>' },
    { tab: 'ajustes', label: 'dash.qa.ajustes', icon: '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>' },
  ];

  interface KpiCard { label: string; value: number; icon: string; accent: string; }
  let kpis = $derived.by<KpiCard[]>(() => stats ? [
    { label: 'dash.card.estudiantes', value: stats.totalEstudiantes, icon: 'estudiantes', accent: 'var(--primary-color)' },
    { label: 'dash.card.notas', value: stats.totalNotas, icon: 'notas', accent: 'var(--danger)' },
    { label: 'dash.card.asistencias', value: stats.totalAsistencias, icon: 'asistencias', accent: 'var(--success)' },
    { label: 'dash.card.grados', value: stats.totalGrados, icon: 'grados', accent: 'var(--info)' },
    { label: 'dash.card.secciones', value: stats.totalSecciones, icon: 'secciones', accent: 'var(--warning)' },
    { label: 'dash.card.colegios', value: stats.totalColegios, icon: 'colegios', accent: 'var(--purple)' },
  ] : []);

  let pendingWork = $derived.by(() => {
    const out: { texto: string; color: string; tab?: Tab }[] = [];
    if (stats && stats.totalEstudiantes === 0) {
      out.push({ texto: t('dash.pending.sinEstudiantes'), color: 'var(--primary-color)', tab: 'estudiantes' });
    }
    if (attendanceReportError) {
      out.push({ texto: t('dash.pending.reportError'), color: 'var(--danger)', tab: 'asistencia' });
    } else if (attendanceReport && !attendanceReport.hasWorkingDay) {
      out.push({ texto: t('dash.pending.noSchoolDay'), color: 'var(--info)' });
    } else if (attendanceReport) {
      for (const gap of attendanceReport.gaps) {
        out.push({
          texto: `${gap.colegio} · ${gap.grado} · ${gap.seccion}`,
          color: 'var(--warning)',
          tab: 'asistencia',
        });
      }
    }
    return out;
  });

  let maxGradoSeccionCount = $derived(
    stats ? Math.max(...stats.estudiantesPorGradoSeccion.map(g => g.count), 1) : 1
  );

  /* ------------------------------------------------------------------ *
   * Recent activity
   *
   * Every synchronizable table carries `updated_at`, so the backend can
   * summarize what changed in a window without an extra audit table. The
   * cards give the overview; the feed shows the latest changes in order and
   * clicking a card opens the full detail for that category.
   * ------------------------------------------------------------------ */
  interface ActivityCard {
    tipo: string;
    total: number;
    hoy: number;
    semana: number;
    ultima: string;
  }

  interface ActivityItem {
    categoria: string;
    titulo: string;
    detalle: string;
    colegio: string | null;
    estado?: string;
    fecha: string;
  }

  interface ActivityData {
    desde: string;
    dias: number;
    cards: ActivityCard[];
    items: Record<string, ActivityItem[]>;
  }

  type ActivityTipo = 'estudiantes' | 'notas' | 'asistencias' | 'retirados' | 'configuracion';

  interface TrendDay { fecha: string; asistencias: number; presentes: number; ausentes: number; justificados: number; notas: number; }
  interface GradeSectionPerf { colegio: string; grado: string; seccion: string; promedio: number; totalEstudiantes: number; totalNotas: number; }
  interface Performer { estudianteId: number; nombre: string; colegio: string; grado: string; seccion: string; promedio: number; }
  interface PerformersData { gradeSections: GradeSectionPerf[]; top: Performer[]; bottom: Performer[]; }
  interface PerformerGroup { key: string; label: string; students: Performer[]; }
  interface NotificationItem { id: number; titulo: string; fecha: string; tipo: string; }
  interface StudentSearchItem { id: number | null; nombre: string; codigo: string; sexo?: string; colegioId?: number; gradoId?: number; seccionId?: number; anoLectivoId?: number; }
  interface StudentSubjectStats { asignatura: string; promedio: number; totalNotas: number; }
  interface StudentAttendance { fecha: string; estado: 'P' | 'A' | 'J'; }
  interface StudentFinalGrade { nombre: string; nota: number; maximo: number; totalNotas: number; disponible: boolean; }
  interface DashboardStudentStats {
    estudianteId: number;
    nombre: string;
    codigo: string;
    sexo: string;
    colegio: string;
    grado: string;
    seccion: string;
    anoLectivo: string;
    totalNotas: number;
    promedio: number;
    totalAsistencias: number;
    presentes: number;
    ausentes: number;
    justificados: number;
    porcentajeAsistencia: number;
    notasPorAsignatura: StudentSubjectStats[];
    asistenciasRecientes: StudentAttendance[];
    notasFinalesPorCorte: StudentFinalGrade[];
    notasFinalesPorPeriodo: StudentFinalGrade[];
  }

  let actividad = $state<ActivityData | null>(null);
  let trends = $state<TrendDay[]>([]);
  let performers = $state<PerformersData>({ gradeSections: [], top: [], bottom: [] });
  let performersExpanded = $state(false);
  let performerLimit = $state(5);
  let notifications = $state<NotificationItem[]>([]);
  let notificationsError = $state("");
  let studentSearchItems = $state<StudentSearchItem[]>([]);
  let studentSearchQuery = $state('');
  let studentSearchFocused = $state(false);
  let studentSearchError = $state('');
  let studentStats = $state<DashboardStudentStats | null>(null);
  let studentStatsLoading = $state(false);
  let studentStatsError = $state('');
  let studentStatsRequest = 0;
  let actividadTipo = $state<ActivityTipo | null>(null);

  let studentSearchResults = $derived.by(() => {
    const query = studentSearchQuery.trim().toLocaleLowerCase();
    if (!query) return [];
    return studentSearchItems
      .filter((student) => {
        if (searchColegio && (student.colegioId ?? 0) !== searchColegio) return false;
        if (searchGrado && (student.gradoId ?? 0) !== searchGrado) return false;
        if (searchSeccion && (student.seccionId ?? 0) !== searchSeccion) return false;
        if (searchSexo && (student.sexo ?? '') !== searchSexo) return false;
        return (
          student.nombre.toLocaleLowerCase().includes(query) ||
          student.codigo.toLocaleLowerCase().includes(query)
        );
      })
      .slice(0, 8);
  });

  let attendanceStateLabel = $derived<Record<StudentAttendance['estado'], string>>({
    P: t('dash.act.estado.presente'),
    A: t('dash.act.estado.ausente'),
    J: t('dash.act.estado.justificado'),
  });

  function attendanceOf(day: TrendDay) {
    const count = (value: number) => Number.isFinite(value) ? Math.max(0, value) : 0;
    const presentes = count(day.presentes);
    const ausentes = count(day.ausentes);
    const justificados = count(day.justificados);
    return { presentes, ausentes, justificados, total: presentes + ausentes + justificados };
  }

  let attendanceSummary = $derived.by(() => {
    const totals = trends.reduce((result, day) => {
      const counts = attendanceOf(day);
      result.presentes += counts.presentes;
      result.ausentes += counts.ausentes;
      result.justificados += counts.justificados;
      return result;
    }, { presentes: 0, ausentes: 0, justificados: 0 });
    const total = totals.presentes + totals.ausentes + totals.justificados;
    return {
      ...totals,
      total,
      rate: total > 0 ? Math.round((totals.presentes / total) * 100) : 0,
      maxDayTotal: Math.max(...trends.map((day) => attendanceOf(day).total), 0),
    };
  });

  let performerGroups = $derived.by(() => {
    const group = (students: Performer[]): PerformerGroup[] => {
      const groups = new Map<string, PerformerGroup>();
      for (const student of students) {
        if (!Number.isFinite(student.promedio)) continue;
        const key = JSON.stringify([student.colegio, student.grado, student.seccion]);
        let section = groups.get(key);
        if (!section) {
          section = {
            key,
            label: [student.colegio, student.grado, student.seccion].filter(Boolean).join(' · '),
            students: [],
          };
          groups.set(key, section);
        }
        section.students.push(student);
      }
      return [...groups.values()];
    };
    return {
      top: group(performers.top),
      bottom: group(performers.bottom),
    };
  });

  let maxSectionAverage = $derived(
    Math.max(...performers.gradeSections.map((section) =>
      Number.isFinite(section.promedio) ? Math.max(0, section.promedio) : 0
    ), 0)
  );

  function sectionAverageWidth(value: number): number {
    if (!Number.isFinite(value) || maxSectionAverage <= 0) return 0;
    return Math.min(100, Math.max(0, (value / maxSectionAverage) * 100));
  }

  const ACTIVITY_CARDS: { tipo: ActivityTipo; label: string; accent: string; icon: string }[] = [
    { tipo: 'asistencias', label: 'dash.act.asistencias', accent: 'var(--success)', icon: 'asistencias' },
    { tipo: 'notas', label: 'dash.act.notas', accent: 'var(--info)', icon: 'notas' },
    { tipo: 'estudiantes', label: 'dash.act.estudiantes', accent: 'var(--primary-color)', icon: 'estudiantes' },
    { tipo: 'retirados', label: 'dash.act.retirados', accent: 'var(--danger)', icon: 'retirados' },
    { tipo: 'configuracion', label: 'dash.act.configuracion', accent: 'var(--warning)', icon: 'config' },
  ];

  const ACTIVITY_CATEGORY_KEYS: Record<string, string> = {
    estudiante: 'dash.act.cat.estudiante',
    colegio: 'dash.act.cat.colegio',
    grado: 'dash.act.cat.grado',
    seccion: 'dash.act.cat.seccion',
    asignatura: 'dash.act.cat.asignatura',
    ano_lectivo: 'dash.act.cat.anoLectivo',
    corte_evaluativo: 'dash.act.cat.corte',
    escala: 'dash.act.cat.escala',
    multiplicador: 'dash.act.cat.multiplicador',
    dias_asistencia: 'dash.act.cat.diasAsistencia',
    dia_sin_clases: 'dash.act.cat.diaSinClases',
    plantilla: 'dash.act.cat.plantilla',
    ajustes: 'dash.act.cat.ajustes',
  };

  function activityCardOf(tipo: ActivityTipo): ActivityCard | undefined {
    return actividad?.cards.find((c) => c.tipo === tipo);
  }

  let actividadItems = $derived(
    actividadTipo && actividad ? (actividad.items[actividadTipo] ?? []) : []
  );

  let actividadTitulo = $derived.by(() => {
    const card = ACTIVITY_CARDS.find((c) => c.tipo === actividadTipo);
    return card ? t(card.label as Parameters<typeof t>[0]) : '';
  });

  /** Latest changes across every category, newest first (the feed). */
  let activityFeed = $derived.by(() => {
    if (!actividad) return [] as ActivityItem[];
    return Object.values(actividad.items)
      .flat()
      .sort((a, b) => (a.fecha < b.fecha ? 1 : a.fecha > b.fecha ? -1 : 0))
      .slice(0, 8);
  });

  /**
   * `updated_at` is stored in UTC by SQLite (`datetime('now')`). The shared
   * formatter parses bare `YYYY-MM-DD HH:mm:ss` as local time, so the string
   * is tagged as UTC first; otherwise the times would be off by the offset.
   */
  function actividadFecha(iso: string): string {
    if (!iso) return '—';
    return fmtFechaHora(iso.includes('T') ? iso : iso.replace(' ', 'T') + 'Z') || '—';
  }

  function categoriaLabel(cat: string): string {
    const key = ACTIVITY_CATEGORY_KEYS[cat];
    return key ? t(key as Parameters<typeof t>[0]) : '';
  }

  /** True for items that come from the configuration detail union. */
  function esConfigItem(it: ActivityItem): boolean {
    return ACTIVITY_CATEGORY_KEYS[it.categoria] !== undefined;
  }

  /** One-line description for a feed/detail row. */
  function activityDetalle(it: ActivityItem): string {
    if (it.estado) {
      const estado = it.estado === 'P'
        ? t('dash.act.estado.presente')
        : it.estado === 'A'
          ? t('dash.act.estado.ausente')
          : t('dash.act.estado.justificado');
      return `${estado} · ${fmtFecha(it.detalle) || it.detalle}`;
    }
    if (esConfigItem(it)) return categoriaLabel(it.categoria);
    return it.detalle;
  }

  async function loadActividad() {
    try {
      actividad = await bridge.invoke<ActivityData>('get_dashboard_recent_activity', {
        colegioId: selectedColegio,
        dias: 30,
        limite: 50,
      });
    } catch (e) {
      console.error('Error cargando la actividad reciente:', e);
    }
  }

  async function loadTrends() {
    try {
      trends = await bridge.invoke<TrendDay[]>('get_dashboard_trends', {});
    } catch (e) {
      console.error('Error cargando tendencias:', e);
      trends = [];
    }
  }

  async function loadPerformers() {
    try {
      performers = await bridge.invoke<PerformersData>('get_top_performers', { limite: performerLimit });
    } catch (e) {
      console.error('Error cargando rendimiento:', e);
      performers = { gradeSections: [], top: [], bottom: [] };
    }
  }

  function togglePerformers() {
    performersExpanded = !performersExpanded;
    if (performersExpanded) void loadPerformers();
  }

  async function loadNotifications() {
    notificationsError = "";
    try {
      notifications = await bridge.invoke<NotificationItem[]>('get_recent_notifications', {
        fechaHoy: getLocalDateISOString(),
        colegioId: selectedColegio,
      });
    } catch (e) {
      console.error('Error cargando notificaciones:', e);
      notifications = [];
      notificationsError = String(e);
    }
  }

  async function loadAttendanceReport(fechaHoy: string) {
    attendanceReportError = "";
    try {
      attendanceReport = await bridge.invoke<AttendanceReport>('get_dashboard_attendance_report', {
        fechaHoy,
        colegioId: selectedColegio,
      });
    } catch (e) {
      console.error('Error loading attendance report:', e);
      attendanceReport = null;
      attendanceReportError = String(e);
    }
  }

  interface DetalleItem { nombre: string; colegio: string | null; actualizado: string; }
  type DetalleTipo = 'colegio' | 'grado' | 'seccion' | 'asignatura';
  // En $state va SOLO el id: si guardáramos el título ya traducido, el modal
  // conservaría el idioma viejo al cambiar el idioma de la app.
  let detalle = $state<{ tipo: DetalleTipo; items: DetalleItem[] } | null>(null);
  const TITULOS_DETALLE = $derived<Record<DetalleTipo, string>>({
    colegio: t('dash.detalle.colegio'),
    grado: t('dash.detalle.grado'),
    seccion: t('dash.detalle.seccion'),
    asignatura: t('dash.detalle.asignatura'),
  });
  let detalleTitulo = $derived(detalle ? TITULOS_DETALLE[detalle.tipo] : '');

  /* ------------------------------------------------------------------ *
   * Iconos SVG (nada de emojis).
   *
   * Todos los glifos comparten la caja 24×24 y se dibujan con trazo
   * (`stroke: currentColor`, 1.7) para que hereden el color del
   * contexto: el de la tarjeta o el del botón.
   * ------------------------------------------------------------------ */
  const SVG = (paths: string, size = 22) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${size}" height="${size}" aria-hidden="true">${paths}</svg>`;

  const ICONO_CARD: Record<string, string> = {
    estudiantes: SVG('<circle cx="9.3" cy="8.2" r="3.1"/><path d="M3.6 19.6a5.7 5.7 0 0 1 11.4 0"/><path d="M16.1 5.6a3.1 3.1 0 0 1 0 5.9M17.6 19.6a5.6 5.6 0 0 0-2.3-4.5"/>'),
    notas: SVG('<rect x="5" y="4.2" width="14" height="16.3" rx="2.6"/><path d="M9 4.2h6v3.1H9z"/><path d="M8.8 12h6.4M8.8 15.6h4.4"/>'),
    asistencias: SVG('<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M3.5 9.8h17M8.2 3.2v3.4M15.8 3.2v3.4"/>'),
    grados: SVG('<path d="M4 3.5v16.5h16"/><path d="M8.5 16.5v-5M12.5 16.5V7.5M16.5 16.5v-8"/>'),
    secciones: SVG('<path d="M20.4 13.1 12.9 20.6a2 2 0 0 1-2.8 0l-5.7-5.7a2 2 0 0 1-.6-1.5l.3-7a2 2 0 0 1 1.9-1.9l7-.3a2 2 0 0 1 1.5.6l5.9 5.5a2 2 0 0 1 0 2.8z"/><path d="M7.6 7.6h.01"/>'),
    colegios: SVG('<path d="M3.5 10.6 12 4l8.5 6.6"/><path d="M5.6 9.4V19h12.8V9.4"/><path d="M9.8 19v-5.2h4.4V19"/>'),
    asignaturas: SVG('<path d="M4.5 19.2A2.7 2.7 0 0 1 7.2 16.5h12.3"/><path d="M7.2 3.5h12.3v17H7.2a2.7 2.7 0 0 1-2.7-2.7V6.2a2.7 2.7 0 0 1 2.7-2.7z"/>'),
    vacio: SVG('<circle cx="9.3" cy="8.2" r="3.1"/><path d="M3.6 19.6a5.7 5.7 0 0 1 11.4 0"/><path d="M16.1 5.6a3.1 3.1 0 0 1 0 5.9M17.6 19.6a5.6 5.6 0 0 0-2.3-4.5"/>', 24),
    correo: SVG('<rect x="3" y="5.5" width="18" height="13" rx="2.6"/><path d="m3.8 7.4 7.3 5a1.5 1.5 0 0 0 1.8 0l7.3-5"/>', 24),
    alerta: SVG('<path d="M12 4.6 21 19.4H3z"/><path d="M12 10v4"/><path d="M12 16.8h.01"/>', 24),
    retirados: SVG('<circle cx="9.3" cy="8.2" r="3.1"/><path d="M3.6 19.6a5.7 5.7 0 0 1 11.4 0"/><path d="M16 9.5h5"/>'),
    config: SVG('<path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2.1"/><circle cx="9" cy="17" r="2.1"/>'),
    actividad: SVG('<path d="M3.5 12h4l2.2-6 4.1 12 2.2-6h4.5"/>', 18),
  };

  $effect(() => {
    if (!detalle) return;
    return registerBackHandler(() => { detalle = null; return true; });
  });

  $effect(() => {
    if (!actividadTipo) return;
    return registerBackHandler(() => { actividadTipo = null; return true; });
  });

  $effect(() => {
    if (!studentStatsLoading && !studentStats && !studentStatsError) return;
    return registerBackHandler(() => { closeStudentStats(); return true; });
  });

  function closeStudentStats() {
    studentStatsRequest++;
    studentStats = null;
    studentStatsLoading = false;
    studentStatsError = '';
  }

  async function loadStudentSearchItems() {
    try {
      studentSearchItems = await bridge.invoke<StudentSearchItem[]>('get_students', {});
    } catch (e) {
      console.error('Dashboard student search failed:', e);
      studentSearchError = String(e);
    }
  }

  async function openStudentStats(student: StudentSearchItem) {
    if (!student.id) return;
    const request = ++studentStatsRequest;
    // Cierra el teclado ANTES de abrir el modal: al cambiar el foco a un
    // elemento que no es el input, Android sigue mostrando el teclado sobre
    // el modal (el input se monta en el mismo documento y el foco no se
    // pierde solo al limpiar el valor).
    (document.activeElement as HTMLElement | null)?.blur?.();
    studentSearchFocused = false;
    studentSearchQuery = '';
    studentStats = null;
    studentStatsError = '';
    studentStatsLoading = true;
    try {
      const result = await bridge.invoke<DashboardStudentStats>('get_dashboard_student_stats', {
        studentId: student.id,
      });
      if (request === studentStatsRequest) studentStats = result;
    } catch (e) {
      console.error('Could not load dashboard student statistics:', e);
      if (request === studentStatsRequest) studentStatsError = String(e);
    } finally {
      if (request === studentStatsRequest) studentStatsLoading = false;
    }
  }

  function handleStudentSearchKeydown(event: KeyboardEvent) {
    if (event.key === 'Escape') {
      studentSearchFocused = false;
      (document.activeElement as HTMLElement | null)?.blur?.();
      return;
    }
    if (event.key === 'Enter' && studentSearchResults.length > 0) {
      event.preventDefault();
      // Cierra el teclado antes de abrir el modal: al cambiar el foco a un
      // elemento que no es el input, Android sigue mostrándolo sobre el modal.
      (event.currentTarget as HTMLElement | null)?.blur?.();
      void openStudentStats(studentSearchResults[0]);
    }
  }

  function studentAttendanceLabel(state: StudentAttendance['estado']): string {
    return attendanceStateLabel[state];
  }

  function studentGradePeriodLabel(key: string): string {
    if (key === 'semester1') return t('dash.student.semester1');
    if (key === 'semester2') return t('dash.student.semester2');
    return t('dash.student.yearFinal');
  }

  async function verDetalle(tipo: DetalleTipo) {
    try {
      const items = await bridge.invoke<DetalleItem[]>('get_dashboard_detalle', { tipo, colegioId: selectedColegio });
      detalle = { tipo, items };
    } catch (e) {
      console.error('Error cargando detalle:', e);
    }
  }

  async function loadColegios() {
    try {
      const data = await bridge.invoke<Colegio[]>("get_colegios");
      colegios = data || [];
    } catch (e) {
      console.error("Error loading colegios:", e);
    }
  }

  async function loadStats(silent = false) {
    try {
      if (!silent) {
        loading = true;
        error = "";
      }
      const fecha = getLocalDateISOString();
      const data = await bridge.invoke<DashboardStats>("get_dashboard_stats", { 
        fechaHoy: fecha,
        colegioId: selectedColegio
      });
      stats = data;
      void loadAttendanceReport(fecha);
      void loadActividad();
      void loadTrends();
      if (performersExpanded) void loadPerformers();
      void loadNotifications();
    } catch (e) {
      error = String(e);
      console.error("Dashboard error:", e);
    } finally {
      if (!silent) {
        loading = false;
      }
    }
  }

  function goTo(tab: Tab) {
    if (onNavigate) onNavigate(tab);
  }

  $effect(() => {
    const c = searchColegio;
    if (!c) { grados = []; secciones = []; searchGrado = 0; searchSeccion = 0; return; }
    void (async () => {
      try {
        const data = await bridge.invoke<{ id: number; nombre: string }[]>('get_grados_by_colegio', { colegioId: c, anoLectivoId: 0 });
        grados = data || [];
        if (grados.length > 0 && !grados.some(g => g.id === searchGrado)) searchGrado = grados[0].id;
      } catch (e) { console.error(e); }
    })();
  });

  $effect(() => {
    const g = searchGrado;
    if (!g) { secciones = []; searchSeccion = 0; return; }
    void (async () => {
      try {
        const data = await bridge.invoke<{ id: number; nombre: string }[]>('get_secciones_by_grado_colegio', { gradoId: g, colegioId: searchColegio, anoLectivoId: 0 });
        secciones = data || [];
        if (secciones.length > 0 && !secciones.some(s => s.id === searchSeccion)) searchSeccion = secciones[0].id;
      } catch (e) { console.error(e); }
    })();
  });

  onMount(() => {
    const dismissStudentSearch = (event: PointerEvent) => {
      const target = event.target;
      if (target instanceof Element && !target.closest('.search-shortcut')) {
        studentSearchFocused = false;
      }
    };
    window.addEventListener('pointerdown', dismissStudentSearch);
    
    const handleEvent = () => loadStats(true);
    window.addEventListener("schooltracker-sync", handleEvent);
    
    loadColegios().then(() => loadStats());
    void loadStudentSearchItems();
    void (async () => {
      try { allGrados = await bridge.invoke<{ id: number; nombre: string }[]>('get_grados') || []; } catch (e) { console.error(e); }
      try { allSecciones = await bridge.invoke<{ id: number; nombre: string }[]>('get_secciones') || []; } catch (e) { console.error(e); }
    })();

    const unsubs: (() => void)[] = [];
    
    Promise.all([
      bridge.on("notas-updated", handleEvent),
      bridge.on("asistencia-updated", handleEvent),
      bridge.on("student-updated", handleEvent),
      bridge.on("catalog-updated", handleEvent)
    ]).then((fns) => {
      unsubs.push(...fns);
    });

    return () => {
      window.removeEventListener('pointerdown', dismissStudentSearch);
      window.removeEventListener("schooltracker-sync", handleEvent);
      unsubs.forEach((unsub) => unsub());
    };
  });
</script>

<div class="dashboard">
  {#if loading}
    <div class="loading-container">
      <div class="loading-spinner"></div>
      <span>{t('dash.cargando')}</span>
    </div>
  {:else if error}
    <div class="error-container">
      <span class="error-icon" aria-hidden="true">{@html ICONO_CARD.alerta}</span>
      <span>{t('dash.error', { e: error })}</span>
      <button class="retry-btn" onclick={() => loadStats()}>{t('dash.reintentar')}</button>
    </div>
  {:else if stats}
    <div class="dashboard-header">
      <div class="header-left">
        <h1 class="dashboard-title">{t('dash.titulo')}</h1>
        <p class="dashboard-subtitle">
          {t('dash.anoLectivo')} <strong>{stats.anoActivo || "—"}</strong>
          · {t('dash.colegioLabel')} <strong>{stats.colegioActivo || t('dash.todos')}</strong>
        </p>
      </div>
      <div class="header-right">
        <SelectChip
          clase="dashboard-select"
          value={selectedColegio}
          onchange={(v) => { selectedColegio = v === null ? null : Number(v); loadStats(); }}
          options={[
            { value: null, label: t('rep.subtitulo.todosColegios') },
            ...colegios.map(c => ({ value: c.id as string | number | null, label: c.nombre })),
          ]} />
      </div>
    </div>

    <!-- Aviso de base recién creada: sin estudiantes, los contadores de grados
         y secciones dan 0 (miden combinaciones en uso sobre la tabla
         `estudiante`, no el catálogo) y los desplegables de las demás páginas
         no tienen con qué llenarse. -->
    {#if stats.totalEstudiantes === 0}
      <div class="empty-hint">
        <div class="empty-hint-icon" aria-hidden="true">{@html ICONO_CARD.vacio}</div>
        <div class="empty-hint-body">
          <div class="empty-hint-title">{t('dash.vacio.titulo')}</div>
          <p class="empty-hint-text">
            {t('dash.vacio.a')}
            <strong>{t('dash.vacio.grados')}</strong> {t('dash.vacio.y')} <strong>{t('dash.vacio.secciones')}</strong>
            {t('dash.vacio.b')}
            <em>{t('dash.vacio.enUso')}</em>{t('dash.vacio.c')}
          </p>
          <button class="empty-hint-btn" onclick={() => onNavigate?.('estudiantes')}>
            {t('dash.vacio.ir')}
          </button>
        </div>
      </div>
    {/if}

    <!-- Summary KPIs: parallel cards on desktop, 2 per row on phones -->
    <div class="dash-kpis">
      {#each kpis as kpi (kpi.label)}
        <div class="kpi-card" style="--card-accent: {kpi.accent};">
          <span class="kpi-icon" aria-hidden="true">{@html ICONO_CARD[kpi.icon]}</span>
          <div class="kpi-body">
            <span class="kpi-value">{kpi.value.toLocaleString()}</span>
            <span class="kpi-label">{t(kpi.label as Parameters<typeof t>[0])}</span>
          </div>
        </div>
      {/each}
    </div>

    <!-- Quick actions + student search -->
    <div class="dash-toolbar">
      <div class="quick-actions">
        {#each quickActions as qa}
          <button class="qa-btn" onclick={() => onNavigate?.(qa.tab)} type="button">
            <span class="qa-ico" aria-hidden="true">{@html qa.icon}</span>
            <span class="qa-label">{t(qa.label as any)}</span>
          </button>
        {/each}
      </div>

      <!-- Search shortcut -->
      <div class="search-shortcut">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>
        <input
          type="search"
          bind:value={studentSearchQuery}
          placeholder={t('dash.search.placeholder')}
          onfocus={() => studentSearchFocused = true}
          onkeydown={handleStudentSearchKeydown}
          autocomplete="off"
          role="combobox"
          aria-autocomplete="list"
          aria-controls="student-search-options"
          aria-expanded={studentSearchFocused && studentSearchQuery.trim().length > 0}
        />
        {#if studentSearchQuery}
          <button
            class="search-clear"
            type="button"
            aria-label={t('dash.search.clear')}
            onclick={() => { studentSearchQuery = ''; studentSearchFocused = true; }}
          >
            <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg>
          </button>
        {/if}
        {#if studentSearchFocused && studentSearchQuery.trim()}
          <div id="student-search-options" class="student-search-results" role="listbox" aria-label={t('dash.search.results')}>
            {#if studentSearchError}
              <div class="student-search-empty">{t('dash.search.error', { e: studentSearchError })}</div>
            {:else if studentSearchResults.length > 0}
              {#each studentSearchResults as student (student.id)}
                <button
                  class="student-search-result"
                  type="button"
                  role="option"
                  aria-selected="false"
                  onpointerdown={(event) => event.preventDefault()}
                  onclick={() => void openStudentStats(student)}
                >
                  <span class="search-result-avatar">{student.nombre.slice(0, 1).toLocaleUpperCase()}</span>
                  <span class="search-result-info">
                    <span class="search-result-name">{student.nombre}</span>
                    <span class="search-result-code">{student.codigo}</span>
                    <span class="search-result-meta">
                      {[student.sexo === 'M' ? 'M' : (student.sexo === 'F' ? 'F' : ''), colegios.find(c => c.id === student.colegioId)?.nombre || '', allGrados.find(g => g.id === student.gradoId)?.nombre || '', allSecciones.find(s => s.id === student.seccionId)?.nombre || ''].filter(Boolean).join(' · ')}
                    </span>
                  </span>
                  <svg class="search-result-arrow" viewBox="0 0 16 16" aria-hidden="true">
                    <path d="M3 8h9m-3-3 3 3-3 3" />
                  </svg>
                </button>
              {/each}
            {:else}
              <div class="student-search-empty">{t('dash.search.sinResultados')}</div>
            {/if}
          </div>
        {/if}
      </div>
    </div>

    <!-- Pending work -->
    {#if pendingWork.length > 0}
      <div class="glass-card pending-card">
        <h2 class="card-title">{t('dash.pending.titulo')}</h2>
        <ul class="pending-list">
          {#each pendingWork as p}
            <li class="pending-item">
              <span class="pending-dot" style="background: {p.color}"></span>
              <span class="pending-text">{p.texto}</span>
              {#if p.tab}
                <button class="pending-go" onclick={() => { if (p.tab) onNavigate?.(p.tab); }} type="button">{t('dash.pending.ir')}</button>
              {/if}
            </li>
          {/each}
        </ul>
      </div>
    {/if}

    <div class="dash-columns">
      <div class="dash-main">
        <!-- Trend mini charts -->
        <div class="glass-card trend-card">
          <div class="dashboard-card-heading">
            <span class="dashboard-card-icon attendance-icon" aria-hidden="true">{@html ICONO_CARD.asistencias}</span>
            <h2 class="card-title">{t('dash.trend.titulo')}</h2>
          </div>
          {#if trends.length === 0}
            <p class="placeholder-text">{t('dash.trend.proximamente')}</p>
          {:else}
            {@const totalP = attendanceSummary.presentes}
            {@const totalA = attendanceSummary.ausentes}
            {@const totalJ = attendanceSummary.justificados}
            {@const total = attendanceSummary.total}
            <div class="donut-wrap">
              <svg viewBox="0 0 120 120" class="donut" aria-hidden="true">
                <circle cx="60" cy="60" r="48" fill="none" stroke="var(--bg-tertiary)" stroke-width="14" />
                {#each [{v: totalP, c: 'var(--success)'}, {v: totalA, c: 'var(--danger)'}, {v: totalJ, c: 'var(--warning)'}] as seg, i}
                  {@const prev = (i === 0 ? 0 : (i === 1 ? totalP : totalP + totalA))}
                  {@const pct = total > 0 ? seg.v / total : 0}
                  {@const r = 48}
                  {@const circ = 2 * Math.PI * r}
                  {@const dash = pct * circ}
                  {@const gap = circ - dash}
                  {@const offset = total > 0 ? (prev / total) * circ : 0}
                  <circle cx="60" cy="60" r={r} fill="none" stroke={seg.c} stroke-width="14"
                    stroke-dasharray="{dash} {gap}" stroke-dashoffset={-offset} transform="rotate(-90 60 60)" />
                {/each}
                <text x="60" y="62" text-anchor="middle" font-size="14" font-weight="600" fill="var(--text-primary)">{attendanceSummary.rate}%</text>
              </svg>
              <div class="donut-legend">
                <span><span class="dot present-dot"></span>{t('dash.act.estado.presente')} <strong>{totalP}</strong></span>
                <span><span class="dot absent-dot"></span>{t('dash.act.estado.ausente')} <strong>{totalA}</strong></span>
                <span><span class="dot excused-dot"></span>{t('dash.act.estado.justificado')} <strong>{totalJ}</strong></span>
              </div>
            </div>
            <div class="trend-list">
            {#each trends as d}
              {@const day = attendanceOf(d)}
              {@const maxDay = attendanceSummary.maxDayTotal}
                <div class="trend-row">
                  <span class="trend-fecha">{d.fecha}</span>
                  <div class="trend-bar-track" aria-hidden="true">
                    <div class="trend-bar-fill p" style="width: {maxDay > 0 ? (day.presentes / maxDay) * 100 : 0}%"></div>
                    <div class="trend-bar-fill a" style="width: {maxDay > 0 ? (day.ausentes / maxDay) * 100 : 0}%"></div>
                    <div class="trend-bar-fill j" style="width: {maxDay > 0 ? (day.justificados / maxDay) * 100 : 0}%"></div>
                  </div>
                  <span class="trend-breakdown">
                    <span>{t('dash.act.estado.presente')} <strong>{day.presentes}</strong></span>
                    <span>{t('dash.act.estado.ausente')} <strong>{day.ausentes}</strong></span>
                    <span>{t('dash.act.estado.justificado')} <strong>{day.justificados}</strong></span>
                    <span>{t('dash.qa.notas')} <strong>{d.notas}</strong></span>
                  </span>
                </div>
              {/each}
            </div>
          {/if}
        </div>

        <!-- Top / low performers by grade -->
        <div class="glass-card performers-card">
          <div class="performers-heading">
            <button
              class="performers-toggle"
              type="button"
              aria-expanded={performersExpanded}
              aria-controls="dashboard-performers-content"
              onclick={togglePerformers}
            >
              <span class="dashboard-card-icon performance-icon" aria-hidden="true">{@html ICONO_CARD.grados}</span>
              <span class="performers-toggle-copy">
                <span class="card-title">{t('dash.performers.titulo')}</span>
                <span class="performers-toggle-hint">{t(performersExpanded ? 'dash.performers.collapse' : 'dash.performers.expand')}</span>
              </span>
              <svg class="performers-chevron" class:expanded={performersExpanded} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <path d="m7 10 5 5 5-5" />
              </svg>
            </button>
          </div>
          {#if performersExpanded}
            <div class="performers-content" id="dashboard-performers-content">
            <div class="performers-limit">
              <span class="performers-limit-label">{t('dash.performers.limit')}</span>
              <SelectChip
                clase="performers-limit-select"
                label={t('dash.performers.limit')}
                value={performerLimit}
                onchange={(value) => {
                  const limit = Number(value);
                  if ([5, 8, 10].includes(limit)) {
                    performerLimit = limit;
                    void loadPerformers();
                  }
                }}
                options={[5, 8, 10].map((count) => ({ value: count, label: String(count) }))}
              />
            </div>
          {#if performers.gradeSections.length === 0 && performers.top.length === 0 && performers.bottom.length === 0}
            <p class="placeholder-text">{t('dash.performers.proximamente')}</p>
          {:else}
            {#if performers.gradeSections.length > 0}
              <div class="perf-sections">
                {#each performers.gradeSections as p}
                  <div class="perf-section-card">
                    <div class="psc-head">
                      <span class="psc-name">{p.colegio} · {p.grado} · {p.seccion}</span>
                      <span class="psc-avg">{p.promedio.toFixed(2)}</span>
                    </div>
                    <div class="psc-bar" aria-hidden="true"><div class="psc-fill" style="width: {sectionAverageWidth(p.promedio)}%"></div></div>
                    <div class="psc-meta">{p.totalEstudiantes} est · {p.totalNotas} notas</div>
                  </div>
                {/each}
              </div>
            {/if}
            <div class="perf-rank">
              {#if performerGroups.top.length > 0}
                <div class="perf-col perf-col-top">
                  <h3 class="perf-sub"><span class="medal gold" aria-hidden="true">↑</span> {t('dash.performers.top')}</h3>
                  {#each performerGroups.top as section (section.key)}
                    <div class="rank-section">
                      <h4 class="rank-section-title">{section.label}</h4>
                      {#each section.students as p, i}
                        <div class="rank-row">
                          <span class="rank-pos">{i+1}</span>
                          <div class="rank-info">
                            <span class="rank-name">{p.nombre}</span>
                          </div>
                          <span class="rank-avg">{p.promedio.toFixed(2)}</span>
                        </div>
                      {/each}
                    </div>
                  {/each}
                </div>
              {/if}
              {#if performerGroups.bottom.length > 0}
                <div class="perf-col perf-col-low">
                  <h3 class="perf-sub"><span class="medal red" aria-hidden="true">↓</span> {t('dash.performers.bottom')}</h3>
                  {#each performerGroups.bottom as section (section.key)}
                    <div class="rank-section">
                      <h4 class="rank-section-title">{section.label}</h4>
                      {#each section.students as p, i}
                        <div class="rank-row">
                          <span class="rank-pos low">{i+1}</span>
                          <div class="rank-info">
                            <span class="rank-name">{p.nombre}</span>
                          </div>
                          <span class="rank-avg low">{p.promedio.toFixed(2)}</span>
                        </div>
                      {/each}
                    </div>
                  {/each}
                </div>
              {/if}
                </div>
              {/if}
            </div>
          {/if}
        </div>

      </div>

      <aside class="dash-side">
        <!-- Recent notifications -->
        <div class="glass-card notif-card">
          <h2 class="card-title">{t('dash.notif.titulo')}</h2>
          {#if notificationsError}
            <p class="placeholder-text">{t('dash.notif.error', { e: notificationsError })}</p>
          {:else if notifications.length === 0}
            <p class="placeholder-text">{t('dash.notif.empty')}</p>
          {:else}
            <ul class="notif-list">
              {#each notifications as n}
                <li>
                  <button class="notif-item" type="button" onclick={() => goTo('asistencia')}>
                    <span class="notif-tipo">{t('dash.notif.attendance')}</span>
                    <span class="notif-title">{n.titulo}</span>
                    <span class="notif-fecha">{fmtFecha(n.fecha) || n.fecha}</span>
                  </button>
                </li>
              {/each}
            </ul>
          {/if}
        </div>
      </aside>
    </div>

    <!-- Recent activity: what changed in the last 30 days. Each card opens
         the detailed list of that category. -->
    {#if actividad}
      <div class="activity-section">
        <div class="section-header">
          <h2 class="section-title">{t('dash.act.titulo')}</h2>
          <span class="section-hint">{t('dash.act.periodo', { n: actividad.dias })}</span>
        </div>

        <div class="activity-grid">
          {#each ACTIVITY_CARDS as card}
            {@const data = activityCardOf(card.tipo)}
            <button
              class="activity-card"
              style="--card-accent: {card.accent};"
              onclick={() => (actividadTipo = card.tipo)}
              title={t('dash.act.verDetalle')}
            >
              <span class="card-icon" aria-hidden="true">{@html ICONO_CARD[card.icon]}</span>
              <div class="activity-body">
                <div class="activity-top">
                  <span class="activity-value">{data?.total ?? 0}</span>
                  <span class="activity-label">{t(card.label as Parameters<typeof t>[0])}</span>
                </div>
                <div class="activity-meta">
                  <span>{t('dash.act.hoy', { n: data?.hoy ?? 0 })}</span>
                  <span class="dot">·</span>
                  <span>{t('dash.act.semana', { n: data?.semana ?? 0 })}</span>
                </div>
                <div class="activity-last">
                  {t('dash.act.ultima', { fecha: actividadFecha(data?.ultima ?? '') })}
                </div>
              </div>
            </button>
          {/each}
        </div>

        <div class="glass-card activity-feed-card">
          <div class="section-header">
            <h2 class="card-title">{t('dash.act.recientes')}</h2>
          </div>
          {#if activityFeed.length > 0}
            <div class="activity-feed">
              {#each activityFeed as it}
                <div class="feed-row">
                  <span class="feed-icon" aria-hidden="true">{@html ICONO_CARD.actividad}</span>
                  <div class="feed-body">
                    <span class="feed-title">{it.titulo}</span>
                    <span class="feed-detail">
                      {#if esConfigItem(it)}<span class="feed-cat">{categoriaLabel(it.categoria)}</span>{/if}
                      {activityDetalle(it)}
                    </span>
                  </div>
                  <span class="feed-time">{actividadFecha(it.fecha)}</span>
                </div>
              {/each}
            </div>
          {:else}
            <div class="empty-state-sm">
              <span class="empty-state-ico" aria-hidden="true">{@html ICONO_CARD.correo}</span>
              <span>{t('dash.act.sinCambios')}</span>
            </div>
          {/if}
        </div>
      </div>
    {/if}

  {/if}
</div>

{#if detalle}
  <div class="modal-overlay" use:portalToBody onclick={() => (detalle = null)}>
    <div class="modal-content" onclick={(e) => e.stopPropagation()}>
      <div class="detalle-head">
        <h3 class="detalle-titulo">{detalleTitulo}</h3>
        <button class="modal-x" type="button" aria-label={t('comun.cerrar')} title={t('comun.cerrar')} onclick={() => (detalle = null)}>
          <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg>
        </button>
      </div>
      <div class="detalle-list">
        {#if detalle.items.length === 0}
          <div class="empty-state-sm"><span class="empty-state-ico" aria-hidden="true">{@html ICONO_CARD.correo}</span><span>{t('dash.sinRegistros')}</span></div>
        {:else}
          {#each detalle.items as it}
            <div class="detalle-row">
              <div style="min-width:0">
                <div class="det-nombre">{it.nombre}</div>
                {#if it.colegio}<div class="det-sub">{it.colegio}</div>{/if}
              </div>
              <span class="det-fecha" title={t('dash.ultimaModificacion')}>{it.actualizado || '—'}</span>
            </div>
          {/each}
        {/if}
      </div>
      <button class="detalle-cerrar" onclick={() => (detalle = null)}>{t('comun.cerrar')}</button>
    </div>
  </div>
{/if}

{#if actividadTipo}
  <div class="modal-overlay" use:portalToBody onclick={() => (actividadTipo = null)}>
    <div class="modal-content" onclick={(e) => e.stopPropagation()}>
      <div class="detalle-head">
        <h3 class="detalle-titulo">{actividadTitulo}</h3>
        <button class="modal-x" type="button" aria-label={t('comun.cerrar')} title={t('comun.cerrar')} onclick={() => (actividadTipo = null)}>
          <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg>
        </button>
      </div>
      <div class="detalle-list">
        {#if actividadItems.length === 0}
          <div class="empty-state-sm"><span class="empty-state-ico" aria-hidden="true">{@html ICONO_CARD.correo}</span><span>{t('dash.act.sinCambios')}</span></div>
        {:else}
          {#each actividadItems as it}
            <div class="detalle-row">
              <div class="det-main">
                <div class="det-nombre">{it.titulo}</div>
                <div class="det-sub">
                  {#if esConfigItem(it)}<span class="feed-cat">{categoriaLabel(it.categoria)}</span>{/if}
                  {activityDetalle(it)}{#if it.colegio} · {it.colegio}{/if}
                </div>
              </div>
              <span class="det-fecha">{actividadFecha(it.fecha)}</span>
            </div>
          {/each}
        {/if}
      </div>
      <button class="detalle-cerrar" onclick={() => (actividadTipo = null)}>{t('comun.cerrar')}</button>
    </div>
  </div>
{/if}

{#if studentStatsLoading || studentStats || studentStatsError}
  <div
    class="modal-overlay student-stats-overlay"
    use:portalToBody
    onpointerdown={(event) => {
      if (event.target === event.currentTarget) {
        closeStudentStats();
      }
    }}
  >
    <div
      class="modal-content student-stats-modal"
      role="dialog"
      aria-modal="true"
      aria-labelledby="student-stats-title"
      onkeydown={(event) => { if (event.key === 'Escape') closeStudentStats(); }}
    >
      {#if studentStatsLoading}
        <div class="student-stats-loading">
          <div class="loading-spinner"></div>
          <span>{t('dash.student.loading')}</span>
        </div>
      {:else if studentStatsError}
        <div class="student-stats-error">
          <h3 id="student-stats-title">{t('dash.student.errorTitle')}</h3>
          <p>{studentStatsError}</p>
          <button class="detalle-cerrar" onclick={closeStudentStats}>{t('comun.cerrar')}</button>
        </div>
      {:else if studentStats}
        <div class="student-stats-header">
          <div class="student-profile-avatar">{studentStats.nombre.slice(0, 1).toLocaleUpperCase()}</div>
          <div class="student-profile-info">
            <h3 id="student-stats-title">{studentStats.nombre}</h3>
            <p>{studentStats.codigo} · {studentStats.colegio} · {studentStats.grado} · {studentStats.seccion}</p>
            <span>{studentStats.anoLectivo}</span>
          </div>
          <button
            class="modal-x"
            type="button"
            aria-label={t('comun.cerrar')}
            title={t('comun.cerrar')}
            onclick={closeStudentStats}
          >
            <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg>
          </button>
        </div>
        <div class="student-stats-content">
          <section class="student-metrics" aria-label={t('dash.student.overview')}>
            <div class="student-metric">
              <span class="student-metric-label">{t('dash.student.average')}</span>
              <strong>{studentStats.promedio.toFixed(2)}</strong>
              <span>{t('dash.student.fromGrades', { n: studentStats.totalNotas })}</span>
            </div>
            <div class="student-metric">
              <span class="student-metric-label">{t('dash.student.attendanceRate')}</span>
              <strong>{studentStats.porcentajeAsistencia.toFixed(0)}%</strong>
              <span>{t('dash.student.fromAttendance', { n: studentStats.totalAsistencias })}</span>
            </div>
            <div class="student-metric">
              <span class="student-metric-label">{t('dash.act.estado.presente')}</span>
              <strong class="metric-present">{studentStats.presentes}</strong>
              <span>{t('dash.student.attendanceCount')}</span>
            </div>
            <div class="student-metric">
              <span class="student-metric-label">{t('dash.act.estado.ausente')}</span>
              <strong class="metric-absent">{studentStats.ausentes}</strong>
              <span>{t('dash.student.attendanceCount')}</span>
            </div>
            <div class="student-metric">
              <span class="student-metric-label">{t('dash.act.estado.justificado')}</span>
              <strong class="metric-excused">{studentStats.justificados}</strong>
              <span>{t('dash.student.attendanceCount')}</span>
            </div>
          </section>

          <section class="student-stats-section">
            <h4>{t('dash.student.subjects')}</h4>
            {#if studentStats.notasPorAsignatura.length > 0}
              {@const maxAverage = Math.max(...studentStats.notasPorAsignatura.map((subject) => subject.promedio), 1)}
              <div class="student-subject-list">
                {#each studentStats.notasPorAsignatura as subject}
                  <div class="student-subject-row">
                    <div class="student-subject-heading">
                      <span>{subject.asignatura}</span>
                      <span>{subject.promedio.toFixed(2)} <small>· {subject.totalNotas} {t('dash.student.grades')}</small></span>
                    </div>
                    <div class="student-subject-track" aria-hidden="true">
                      <div style="width: {Math.min(100, Math.max(0, subject.promedio / maxAverage * 100))}%"></div>
                    </div>
                  </div>
                {/each}
              </div>
            {:else}
              <p class="student-stats-empty">{t('dash.student.noGrades')}</p>
            {/if}
          </section>

          <section class="student-stats-section">
            <h4>{t('dash.student.finalGrades')}</h4>
            {#if studentStats.notasFinalesPorPeriodo.length > 0}
              <div class="student-final-grade-summary">
                {#each studentStats.notasFinalesPorPeriodo as period}
                  <article class="student-final-grade-card" class:year-final={period.nombre === 'yearFinal'}>
                    <span>{studentGradePeriodLabel(period.nombre)}</span>
                    {#if period.disponible}
                      <strong>{period.nota.toFixed(2)} <small>/ {period.maximo.toFixed(2)}</small></strong>
                    {:else}
                      <strong class="student-final-grade-empty">—</strong>
                      <small>{t('dash.student.noFinalGrade')}</small>
                    {/if}
                  </article>
                {/each}
              </div>
              <div class="student-final-cuts">
                <h5>{t('dash.student.finalByCut')}</h5>
                <div class="student-final-cut-list">
                  {#each studentStats.notasFinalesPorCorte as cut}
                    <div class="student-final-cut-row">
                      <span>{cut.nombre}</span>
                      {#if cut.disponible}
                        <strong>{cut.nota.toFixed(2)} <small>/ {cut.maximo.toFixed(2)}</small></strong>
                      {:else}
                        <strong class="student-final-grade-empty">—</strong>
                      {/if}
                    </div>
                  {/each}
                </div>
              </div>
            {:else}
              <p class="student-stats-empty">{t('dash.student.noFinalGrade')}</p>
            {/if}
          </section>

          <section class="student-stats-section">
            <h4>{t('dash.student.recentAttendance')}</h4>
            {#if studentStats.asistenciasRecientes.length > 0}
              <div class="student-attendance-list">
                {#each studentStats.asistenciasRecientes as attendance}
                  <div class="student-attendance-row">
                    <span>{fmtFecha(attendance.fecha) || attendance.fecha}</span>
                    <span class="attendance-status {attendance.estado.toLowerCase()}">{studentAttendanceLabel(attendance.estado)}</span>
                  </div>
                {/each}
              </div>
            {:else}
              <p class="student-stats-empty">{t('dash.student.noAttendance')}</p>
            {/if}
          </section>
        </div>
      {/if}
    </div>
  </div>
{/if}

<style>
  /* =====================================================================
     Dashboard · estética macOS
     Superficies translúcidas, bordes de 1px, radios del sistema (7 / 12 /
     18) y un único color de acento por tarjeta, aplicado al icono y a
     una barra superior fina (nunca al fondo ni a un borde grueso).
     ===================================================================== */
  .dashboard {
    padding: 1.5rem;
    height: 100%;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
    font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", "Segoe UI", sans-serif;
    color: var(--text-primary);
  }
  .loading-container, .error-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0.75rem;
    height: 50vh;
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .loading-spinner {
    width: 28px;
    height: 28px;
    border: 2.5px solid var(--border);
    border-top-color: var(--primary-color);
    border-radius: 50%;
    animation: spin 0.8s linear infinite;
  }
  @keyframes spin { to { transform: rotate(360deg); } }
  .error-icon {
    display: flex;
    color: var(--danger);
  }
  .error-icon :global(svg) { width: 28px; height: 28px; }
  .retry-btn {
    padding: 0.4rem 1rem;
    background: var(--primary-color);
    border: none;
    color: #fff;
    border-radius: var(--radius-sm);
    cursor: pointer;
    font-family: inherit;
    font-size: 0.85rem;
    font-weight: 600;
    transition: background 0.15s ease;
  }
  .retry-btn:hover { background: var(--primary-hover); }

  /* Aviso de base recién creada (sin estudiantes) */
  .empty-hint {
    display: flex; align-items: flex-start; gap: 0.9rem;
    padding: 1rem 1.15rem;
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
  }
  .empty-hint-icon {
    width: 38px; height: 38px; flex-shrink: 0;
    border-radius: var(--radius-sm);
    background: var(--primary-light);
    color: var(--primary-color);
    display: flex; align-items: center; justify-content: center;
  }
  .empty-hint-body { min-width: 0; flex: 1; }
  .empty-hint-title { font-size: 0.92rem; font-weight: 700; color: var(--text-primary); margin-bottom: 0.25rem; }
  .empty-hint-text { font-size: 0.78rem; color: var(--text-secondary); line-height: 1.55; margin: 0 0 0.7rem; }
  .empty-hint-text strong { color: var(--text-primary); }
  .empty-hint-text em { color: var(--primary-color); font-style: normal; font-weight: 600; }
  .empty-hint-btn {
    display: inline-flex; align-items: center; gap: 0.4rem;
    padding: 0.45rem 1rem; border: none; border-radius: var(--radius-sm);
    background: var(--primary-color); color: #fff;
    font-family: inherit;
    font-size: 0.8rem; font-weight: 600; cursor: pointer;
    transition: background 0.15s ease;
  }
  .empty-hint-btn:hover { background: var(--primary-hover); }

  /* ------------------------------------------------------ encabezado */
  .dashboard-header { display: flex; align-items: flex-start; justify-content: space-between; flex-wrap: wrap; gap: 0.5rem; }
  .dashboard-title {
    margin: 0;
    font-size: 1.5rem;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--text-primary);
  }
  .dashboard-subtitle { font-size: 0.8rem; color: var(--text-secondary); margin: 0.25rem 0 0 0; }
  .dashboard-subtitle strong { color: var(--text-primary); font-weight: 600; }
  .dashboard-select {
    background: var(--input-bg);
    border: 1px solid var(--input-border);
    color: var(--text-primary);
    padding: 0.4rem 0.75rem;
    border-radius: var(--radius-sm);
    font-family: inherit;
    font-size: 0.85rem;
    outline: none;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
    cursor: pointer;
  }
  .dashboard-select:hover { border-color: var(--border-hover); }
  .dashboard-select:focus-visible {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }

  /* ------------------------------------------------- tarjetas resumen */
  /* KPIs en paralelo: 6 columnas en escritorio ancho, 3 en tablet y 2 en
     teléfono. Se mantiene la tarjeta translúcida con barra de acento. */
  .dash-kpis { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 0.75rem; }

  /* Barra de herramientas: acciones rápidas + buscador de estudiantes. */
  .dash-toolbar {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(260px, 380px);
    align-items: center;
    gap: 0.75rem;
  }

  /* Distribución de dos columnas en escritorio: analítica a la izquierda,
     avisos a la derecha. En pantallas angostas pasa a una sola columna. */
  .dash-columns {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(300px, 400px);
    gap: 1.25rem;
    align-items: start;
  }
  .dash-main, .dash-side { display: flex; flex-direction: column; gap: 1.25rem; min-width: 0; }
  /* Tarjeta KPI: icono a la izquierda, cifra y etiqueta al lado, y una barra
     de acento fina arriba (el color va en la barra y el icono, nunca en el
     fondo ni en un borde grueso). */
  .kpi-card {
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
    padding: 0.8rem 0.9rem;
    display: flex;
    align-items: center;
    gap: 0.75rem;
    position: relative;
    overflow: hidden;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .kpi-card::before {
    content: '';
    position: absolute;
    left: 14px;
    top: 0;
    width: 34px;
    height: 3px;
    border-radius: 0 0 3px 3px;
    background: var(--card-accent, var(--primary-color));
  }
  .kpi-card:hover {
    border-color: var(--card-hover-border);
    box-shadow: var(--shadow-lg);
  }
  .kpi-icon {
    width: 38px;
    height: 38px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--card-accent, var(--primary-color));
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .kpi-body { display: flex; flex-direction: column; gap: 0.1rem; min-width: 0; }
  .kpi-value {
    font-size: 1.35rem;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--text-primary);
    line-height: 1.1;
  }
  .kpi-label {
    font-size: 11px;
    color: var(--text-muted);
    text-transform: uppercase;
    letter-spacing: 0.03em;
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .card-icon {
    width: 38px;
    height: 38px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--card-accent, var(--primary-color));
    display: flex;
    align-items: center;
    justify-content: center;
  }

  /* ------------------------------------------------- actividad reciente */
  .activity-section { display: flex; flex-direction: column; gap: 0.75rem; }
  .section-header {
    display: flex; align-items: baseline; justify-content: space-between;
    gap: 0.75rem; flex-wrap: wrap;
  }
  .section-title {
    margin: 0;
    font-size: 0.95rem;
    font-weight: 600;
    letter-spacing: -0.01em;
    color: var(--text-primary);
  }
  .section-hint { font-size: 0.72rem; color: var(--text-muted); font-weight: 500; }

  .activity-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: 0.75rem;
  }
  .activity-card {
    position: relative;
    display: flex;
    align-items: flex-start;
    gap: 0.7rem;
    padding: 0.85rem 0.9rem;
    text-align: left;
    font-family: inherit;
    color: var(--text-primary);
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
    cursor: pointer;
    overflow: hidden;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .activity-card::before {
    content: '';
    position: absolute;
    left: 14px;
    top: 0;
    width: 34px;
    height: 3px;
    border-radius: 0 0 3px 3px;
    background: var(--card-accent, var(--primary-color));
  }
  .activity-card:hover { border-color: var(--card-hover-border); box-shadow: var(--shadow-lg); }
  .activity-card:focus-visible {
    outline: none;
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }
  .activity-body { display: flex; flex-direction: column; gap: 0.1rem; min-width: 0; flex: 1; }
  .activity-top { display: flex; align-items: baseline; gap: 0.45rem; flex-wrap: wrap; }
  .activity-value {
    font-size: 1.45rem;
    font-weight: 700;
    letter-spacing: -0.02em;
    line-height: 1.1;
    color: var(--text-primary);
  }
  .activity-label {
    font-size: 10.5px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.03em;
    color: var(--text-muted);
  }
  .activity-meta {
    display: flex; align-items: center; gap: 0.3rem; flex-wrap: wrap;
    font-size: 0.7rem; color: var(--text-secondary); font-weight: 500;
  }
  .activity-meta .dot { color: var(--text-muted); }
  .activity-last {
    font-size: 0.68rem;
    color: var(--text-muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .activity-feed-card { padding: 1rem 1.1rem; }
  .activity-feed { display: flex; flex-direction: column; gap: 0.15rem; }
  .feed-row {
    display: flex; align-items: center; gap: 0.65rem;
    padding: 0.45rem 0.4rem;
    border-radius: var(--radius-sm);
    transition: background 0.15s ease;
  }
  .feed-row:hover { background: var(--bg-tertiary); }
  .feed-icon {
    width: 28px; height: 28px; flex-shrink: 0;
    display: flex; align-items: center; justify-content: center;
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--primary-color);
  }
  .feed-body { display: flex; flex-direction: column; gap: 0.05rem; min-width: 0; flex: 1; }
  .feed-title {
    font-size: 0.82rem; font-weight: 600; color: var(--text-primary);
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
  }
  .feed-detail {
    font-size: 0.71rem; color: var(--text-secondary);
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
  }
  .feed-cat {
    display: inline-block;
    margin-right: 0.3rem;
    padding: 0 0.35rem;
    border-radius: 4px;
    background: var(--bg-tertiary);
    color: var(--text-muted);
    font-size: 0.65rem;
    font-weight: 600;
  }
  .feed-time {
    font-size: 0.66rem;
    color: var(--text-muted);
    white-space: nowrap;
    flex-shrink: 0;
  }

  /* ------------------------------------------ tarjeta de barras (grado) */
  .card-title {
    font-size: 13px;
    font-weight: 600;
    color: var(--text-primary);
    margin: 0 0 0.9rem;
  }
  .dashboard-card-heading {
    display: flex;
    align-items: center;
    gap: 0.65rem;
    margin-bottom: 1rem;
  }
  .dashboard-card-heading .card-title { margin: 0; }
  .performers-heading {
    display: flex;
    align-items: center;
    gap: 0.65rem;
    margin: 0;
  }
  .performers-toggle {
    display: flex;
    align-items: center;
    gap: 0.65rem;
    width: 100%;
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--text-primary);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .performers-toggle:focus-visible { outline: 2px solid var(--input-focus-border); outline-offset: 4px; border-radius: var(--radius-sm); }
  .performers-toggle-copy { display: flex; flex: 1; flex-direction: column; gap: 0.2rem; min-width: 0; }
  .performers-toggle-copy .card-title { margin: 0; }
  .performers-toggle-hint { color: var(--text-muted); font-size: 0.68rem; }
  .performers-chevron {
    flex: 0 0 auto;
    width: 18px;
    height: 18px;
    color: var(--text-secondary);
    transition: transform 0.18s ease;
  }
  .performers-chevron.expanded { transform: rotate(180deg); }
  .performers-content {
    display: flex;
    flex-direction: column;
    gap: 0.85rem;
    margin-top: 0.9rem;
    padding-top: 0.85rem;
    border-top: 1px solid var(--border-light);
  }
  .performers-limit {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    flex: 0 0 auto;
    align-self: flex-end;
  }
  .performers-limit-label {
    color: var(--text-secondary);
    font-size: 0.72rem;
    white-space: nowrap;
  }
  .performers-limit :global(> div) { width: 64px !important; }
  .performers-limit :global(.performers-limit-select) {
    min-height: 32px;
    padding: 0.35rem 0.5rem;
    border-radius: var(--radius-sm);
    font-size: 0.78rem;
  }
  .dashboard-card-icon {
    width: 34px;
    height: 34px;
    flex: 0 0 auto;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border: 1px solid var(--border-light);
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
  }
  .attendance-icon { color: var(--success); }
  .performance-icon { color: var(--primary-color); }
  .dashboard-card-icon :global(svg) { width: 19px; height: 19px; }
  .trend-card, .performers-card {
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border-color: var(--card-border);
    box-shadow: var(--shadow);
  }
  .glass-card {
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
    padding: 1.25rem;
  }
  .grade-card {}
  .grade-list { display: flex; flex-direction: column; gap: 0.65rem; }
  .grade-row { display: flex; align-items: center; gap: 0.75rem; min-width: 0; }
  .grade-name { font-size: 0.8rem; color: var(--text-primary); width: auto; min-width: 0; max-width: 50%; flex: 0 1 auto; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .grade-seccion { color: var(--primary-color); font-weight: 700; }
  .grade-colegio { color: var(--text-muted); font-weight: 500; font-size: 0.72rem; }
  .grade-bar-track {
    flex: 1 1 auto; min-width: 0; height: 10px;
    background: var(--bg-tertiary);
    border-radius: 999px;
    overflow: hidden;
  }
  .grade-bar-fill {
    height: 100%;
    background: var(--primary-color);
    border-radius: 999px;
    transition: width 0.5s ease;
    min-width: 4px;
  }
  .grade-count { font-size: 0.8rem; color: var(--text-secondary); width: 30px; flex: 0 0 auto; text-align: right; font-weight: 700; }

  .empty-state-sm {
    display: flex; flex-direction: column; align-items: center; gap: 0.5rem;
    padding: 1.5rem 0; font-size: 0.85rem; color: var(--text-muted);
  }
  .empty-state-ico { display: flex; color: var(--text-muted); }

  /* ------------------------------------------------------------ modal */
  .modal-overlay {
    position: fixed;
    inset: 0;
    background: var(--modal-overlay);
    backdrop-filter: blur(8px);
    -webkit-backdrop-filter: blur(8px);
    z-index: 3000;
    display: flex;
    align-items: center;
    justify-content: center;
    overflow-y: auto;
    overscroll-behavior: contain;
    padding: max(1rem, env(safe-area-inset-top)) max(1rem, env(safe-area-inset-right))
      max(1rem, env(safe-area-inset-bottom)) max(1rem, env(safe-area-inset-left));
  }
  .modal-content {
    width: 420px;
    max-width: 92vw;
    max-height: 80dvh;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    background: var(--bg-elevated);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-lg);
    color: var(--text-primary);
    padding: 1.5rem;
    animation: modal-in 0.2s cubic-bezier(0.34,1.3,0.64,1);
  }
  .student-stats-modal {
    width: min(680px, 92vw);
    max-height: min(82dvh, 900px);
    padding: 0;
    overflow: hidden;
  }
  .student-stats-header {
    display: flex;
    align-items: center;
    gap: 0.9rem;
    padding: 1.25rem 1.4rem;
    border-bottom: 1px solid var(--border-light);
  }
  .student-profile-avatar, .search-result-avatar {
    display: flex;
    align-items: center;
    justify-content: center;
    flex: 0 0 auto;
    border-radius: var(--radius);
    background: var(--primary-light);
    color: var(--primary-color);
    font-weight: 700;
  }
  .student-profile-avatar { width: 48px; height: 48px; font-size: 1.25rem; }
  .student-profile-info { min-width: 0; flex: 1; }
  .student-profile-info h3 { margin: 0; color: var(--text-primary); font-size: 1.05rem; font-weight: 650; }
  .student-profile-info p {
    margin: 0.25rem 0 0;
    overflow: hidden;
    color: var(--text-secondary);
    font-size: 0.75rem;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .student-profile-info > span { color: var(--text-muted); font-size: 0.7rem; }
  .search-clear {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: 0 0 auto;
    width: 30px;
    height: 30px;
    padding: 0;
    border: 1px solid var(--border-light);
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    cursor: pointer;
  }
  .search-clear svg { width: 14px; height: 14px; fill: none; stroke: currentColor; stroke-width: 1.6; stroke-linecap: round; }
  .search-clear:hover { background: var(--bg-hover); color: var(--text-primary); }
  .student-stats-content { display: flex; flex-direction: column; gap: 1rem; min-height: 0; overflow-y: auto; padding: 1rem 1.4rem 1.4rem; }
  .student-metrics { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 0.55rem; }
  .student-metric {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    min-width: 0;
    padding: 0.75rem;
    border: 1px solid var(--border-light);
    border-radius: var(--radius);
    background: var(--surface);
  }
  .student-metric-label { overflow: hidden; color: var(--text-secondary); font-size: 0.68rem; text-overflow: ellipsis; white-space: nowrap; }
  .student-metric strong { color: var(--text-primary); font-size: 1.25rem; font-variant-numeric: tabular-nums; }
  .student-metric > span:last-child { color: var(--text-muted); font-size: 0.62rem; }
  .student-metric .metric-present { color: var(--success); }
  .student-metric .metric-absent { color: var(--danger); }
  .student-metric .metric-excused { color: var(--warning); }
  .student-stats-section { display: flex; flex-direction: column; gap: 0.55rem; }
  .student-stats-section h4 { margin: 0; color: var(--text-primary); font-size: 0.82rem; font-weight: 600; }
  .student-final-grade-summary { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 0.5rem; }
  .student-final-grade-card {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    min-width: 0;
    padding: 0.7rem;
    border: 1px solid var(--border-light);
    border-radius: var(--radius);
    background: var(--surface);
  }
  .student-final-grade-card > span { color: var(--text-secondary); font-size: 0.68rem; }
  .student-final-grade-card > strong,
  .student-final-cut-row > strong {
    color: var(--text-primary);
    font-size: 0.95rem;
    font-variant-numeric: tabular-nums;
    font-weight: 650;
  }
  .student-final-grade-card > strong small,
  .student-final-cut-row > strong small { color: var(--text-muted); font-size: 0.68rem; font-weight: 400; }
  .student-final-grade-card.year-final { border-color: var(--primary-color); }
  .student-final-grade-card.year-final > strong { color: var(--primary-color); }
  .student-final-grade-empty { color: var(--text-muted) !important; }
  .student-final-grade-card > small { color: var(--text-muted); font-size: 0.65rem; }
  .student-final-cuts { display: flex; flex-direction: column; gap: 0.4rem; }
  .student-final-cuts h5 { margin: 0; color: var(--text-secondary); font-size: 0.68rem; font-weight: 600; }
  .student-final-cut-list { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0.4rem; }
  .student-final-cut-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    min-width: 0;
    padding: 0.55rem 0.65rem;
    border: 1px solid var(--border-light);
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    font-size: 0.7rem;
  }
  .student-final-cut-row > span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .student-subject-list, .student-attendance-list { display: flex; flex-direction: column; gap: 0.4rem; }
  .student-subject-row { display: flex; flex-direction: column; gap: 0.35rem; padding: 0.55rem 0.65rem; border-radius: var(--radius-sm); background: var(--bg-tertiary); }
  .student-subject-heading, .student-attendance-row { display: flex; align-items: center; justify-content: space-between; gap: 0.65rem; color: var(--text-primary); font-size: 0.73rem; }
  .student-subject-heading > span:first-child { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .student-subject-heading > span:last-child { flex: 0 0 auto; font-variant-numeric: tabular-nums; font-weight: 600; }
  .student-subject-heading small { color: var(--text-muted); font-size: 0.65rem; font-weight: 400; }
  .student-subject-track { height: 4px; overflow: hidden; border-radius: 999px; background: var(--border-light); }
  .student-subject-track > div { height: 100%; border-radius: inherit; background: var(--primary-color); }
  .student-attendance-row { padding: 0.5rem 0.65rem; border-radius: var(--radius-sm); background: var(--bg-tertiary); }
  .attendance-status { font-size: 0.68rem; font-weight: 600; }
  .attendance-status.p { color: var(--success); }
  .attendance-status.a { color: var(--danger); }
  .attendance-status.j { color: var(--warning); }
  .student-stats-empty { margin: 0; color: var(--text-muted); font-size: 0.75rem; }
  .student-stats-loading, .student-stats-error { display: flex; flex-direction: column; align-items: center; gap: 0.8rem; padding: 2rem; color: var(--text-secondary); }
  .student-stats-error h3, .student-stats-error p { margin: 0; text-align: center; }
  @keyframes modal-in { from { opacity: 0; transform: translateY(-8px) scale(0.98); } to { opacity: 1; transform: none; } }
  /* Bottom-sheet entry: modal-in drops from the top, wrong direction for a sheet
     anchored to the bottom edge (phones only, see the 480px block). */
  @keyframes sheet-in { from { opacity: 0; transform: translateY(16px); } to { opacity: 1; transform: none; } }
  .detalle-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 0.75rem; margin-bottom: 1rem; }
  .detalle-titulo {
    margin: 0;
    font-size: 13px;
    font-weight: 600;
    color: var(--text-primary);
  }
  .detalle-list { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 0.35rem; }
  .detalle-row {
    display: flex; align-items: center; justify-content: space-between; gap: 0.75rem;
    padding: 0.55rem 0.7rem; border-radius: var(--radius-sm);
    background: var(--bg-tertiary); border: 1px solid var(--border-light);
  }
  .det-main { min-width: 0; }
  .det-nombre { font-size: 0.85rem; font-weight: 600; color: var(--text-primary); }
  .det-sub { font-size: 0.68rem; color: var(--text-muted); margin-top: 1px; }
  .det-fecha { font-size: 0.65rem; color: var(--text-muted); white-space: nowrap; flex-shrink: 0; }
  .detalle-cerrar {
    margin-top: 1rem; padding: 0.5rem 1rem; border-radius: var(--radius-sm); border: none;
    background: var(--primary-color); color: #fff; font-family: inherit; font-weight: 600; cursor: pointer;
    transition: background 0.15s ease;
  }
  .detalle-cerrar:hover { background: var(--primary-hover); }

  @media (max-width: 1280px) {
    .dash-kpis { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  }
  @media (max-width: 1180px) {
    .dash-columns { grid-template-columns: 1fr; }
  }
  @media (max-width: 768px) {
    .dashboard { padding: 0.75rem 0.5rem; gap: 0.85rem; }
    .dash-kpis { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0.5rem; }
    .dash-toolbar { grid-template-columns: 1fr; }
    .dash-columns, .dash-main, .dash-side { gap: 0.85rem; }
    .glass-card { padding: 0.9rem 0.7rem; }
    .grade-card { padding: 0.75rem; }
    .grade-list { gap: 0.5rem; }
    .grade-row {
      flex-direction: column;
      align-items: stretch;
      gap: 0.25rem;
      width: 100%;
    }
    .grade-name {
      max-width: 100%;
      min-width: 0;
      width: 100%;
      flex: 0 0 auto;
      white-space: normal;
      overflow: visible;
      text-overflow: clip;
    }
    .grade-bar-track { width: 100%; flex: 0 0 auto; }
    .grade-count { width: 100%; flex: 0 0 auto; text-align: right; }
  }
  .quick-actions { display: flex; gap: 0.5rem; flex-wrap: wrap; }
  .qa-btn {
    display: inline-flex; align-items: center; gap: 0.45rem;
    padding: 0.5rem 0.85rem; border-radius: var(--radius-sm);
    background: var(--surface); border: 1px solid var(--border);
    color: var(--text-primary); font-size: 0.8rem; font-weight: 500;
    cursor: pointer; transition: background 0.15s ease, border-color 0.15s ease;
  }
  .qa-btn:hover { background: var(--bg-hover); border-color: var(--border-hover); }
  .qa-ico { display: inline-flex; color: var(--primary-color); }
  .search-shortcut {
    position: relative;
    display: flex; align-items: center; gap: 0.5rem;
    padding: 0.5rem 0.65rem; border-radius: var(--radius);
    background: var(--surface); border: 1px solid var(--border);
    color: var(--text-secondary);
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .search-shortcut:focus-within { border-color: var(--input-focus-border); box-shadow: 0 0 0 3px var(--primary-light); }
  .search-shortcut > svg { flex: 0 0 auto; color: var(--text-muted); }
  .search-shortcut input {
    flex: 1; border: none; background: transparent; outline: none;
    color: var(--text-primary); font-size: 0.85rem;
  }
  .search-shortcut input::placeholder { color: var(--text-muted); }
  .search-shortcut input::-webkit-search-cancel-button { display: none; }
  .student-search-results {
    position: absolute;
    top: calc(100% + 6px);
    left: 0;
    right: 0;
    z-index: 100;
    max-height: min(360px, 55vh);
    overflow-y: auto;
    padding: 0.35rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-elevated);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    box-shadow: var(--shadow-lg);
  }
  .student-search-result {
    display: flex;
    align-items: center;
    gap: 0.65rem;
    width: 100%;
    padding: 0.55rem 0.6rem;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-primary);
    font: inherit;
    text-align: left;
    cursor: pointer;
    overflow: hidden;
  }
  .student-search-result:hover, .student-search-result:focus-visible { outline: none; background: var(--bg-hover); }
  .search-result-avatar { width: 32px; height: 32px; font-size: 0.85rem; }
  .search-result-info { display: flex; flex: 1; flex-direction: column; min-width: 0; gap: 0.1rem; }
  .search-result-name { overflow: hidden; font-size: 0.8rem; font-weight: 600; text-overflow: ellipsis; white-space: nowrap; }
  .search-result-code { color: var(--text-muted); font-size: 0.68rem; }
  .search-result-meta { font-size: 0.64rem; line-height: 1.35; color: var(--text-secondary); overflow-wrap: anywhere; }
  .search-result-arrow { flex: 0 0 auto; width: 15px; height: 15px; fill: none; stroke: var(--text-muted); stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
  .student-search-empty { padding: 0.8rem 0.65rem; color: var(--text-secondary); font-size: 0.78rem; }
  @media (max-width: 768px) {
    .student-search-result { align-items: flex-start; gap: 0.5rem; padding: 0.55rem 0.5rem; }
    .search-result-avatar { flex: 0 0 auto; margin-top: 0.1rem; }
    .search-result-meta { font-size: 0.66rem; line-height: 1.4; }
  }
  .pending-card { }
  .pending-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 0.5rem; }
  .pending-item { display: flex; align-items: center; gap: 0.6rem; font-size: 0.85rem; }
  .pending-dot { width: 8px; height: 8px; border-radius: 50%; flex-shrink: 0; }
  .pending-text { flex: 1; color: var(--text-primary); }
  .pending-go {
    background: transparent; border: 1px solid var(--border); border-radius: var(--radius-sm);
    padding: 0.2rem 0.6rem; font-size: 0.75rem; cursor: pointer; color: var(--text-primary);
  }
  .pending-go:hover { background: var(--bg-hover); }
  .placeholder-text { color: var(--text-secondary); font-size: 0.85rem; margin: 0; }
  .trend-list, .perf-list, .notif-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 0.4rem; }
  .trend-row { display: grid; grid-template-columns: 5.25rem minmax(3rem, 0.8fr) minmax(12rem, 2fr); align-items: center; gap: 0.65rem; font-size: 0.72rem; }
  .trend-fecha { min-width: 0; color: var(--text-secondary); font-variant-numeric: tabular-nums; }
  .trend-bar-track { display: flex; width: 100%; height: 8px; background: var(--bg-tertiary); border-radius: 999px; overflow: hidden; }
  .trend-bar-fill { height: 100%; min-width: 0; }
  .trend-bar-fill.p { background: var(--success); }
  .trend-bar-fill.a { background: var(--danger); }
  .trend-bar-fill.j { background: var(--warning); }
  .trend-breakdown { display: flex; flex-wrap: wrap; gap: 0.25rem 0.65rem; color: var(--text-secondary); font-size: 0.67rem; }
  .trend-breakdown span { white-space: nowrap; }
  .trend-breakdown strong { color: var(--text-primary); font-variant-numeric: tabular-nums; }
  .perf-cols { display: grid; grid-template-columns: 1fr 1fr; gap: 0.75rem; }
  .perf-sub { font-size: 0.8rem; margin: 0 0 0.3rem; color: var(--text-primary); }
  .perf-list li { font-size: 0.8rem; display: flex; gap: 0.4rem; align-items: center; }
  .perf-grade { color: var(--text-secondary); font-size: 0.7rem; }
  .perf-avg { margin-left: auto; font-weight: 600; color: var(--primary-color); }
  .notif-item {
    width: 100%;
    border: 1px solid var(--border-light);
    border-radius: var(--radius-sm);
    padding: 0.55rem 0.65rem;
    background: var(--bg-tertiary);
    color: var(--text-primary);
    font: inherit;
    font-size: 0.75rem;
    display: flex;
    gap: 0.55rem;
    align-items: center;
    text-align: left;
    cursor: pointer;
  }
  .notif-item:hover { background: var(--bg-hover); }
  .notif-tipo { flex: 0 0 auto; font-size: 0.66rem; padding: 0.15rem 0.4rem; border-radius: var(--radius-sm); background: var(--primary-light); color: var(--primary-color); }
  .notif-title { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .notif-fecha { margin-left: auto; color: var(--text-secondary); font-size: 0.7rem; }
  .donut-wrap { display: flex; align-items: center; gap: 1rem; margin-bottom: 1rem; padding: 0.25rem 0 0.85rem; border-bottom: 1px solid var(--border-light); }
  .donut { width: 104px; height: 104px; flex: 0 0 auto; }
  .donut-legend { display: flex; flex-direction: column; gap: 0.55rem; font-size: 0.76rem; color: var(--text-secondary); }
  .donut-legend span { display: flex; align-items: center; gap: 0.4rem; }
  .donut-legend strong { margin-left: auto; color: var(--text-primary); font-variant-numeric: tabular-nums; }
  .dot { display: inline-block; width: 8px; height: 8px; flex: 0 0 auto; border-radius: 50%; }
  .present-dot { background: var(--success); }
  .absent-dot { background: var(--danger); }
  .excused-dot { background: var(--warning); }
  .perf-sections { display: grid; grid-template-columns: repeat(auto-fill, minmax(180px, 1fr)); gap: 0.65rem; margin-bottom: 0.9rem; }
  .perf-section-card {
    min-width: 0;
    background: var(--surface);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--border-light);
    border-radius: var(--radius);
    padding: 0.75rem 0.8rem;
  }
  .psc-head { display: flex; justify-content: space-between; align-items: center; gap: 0.5rem; margin-bottom: 0.55rem; }
  .psc-name { min-width: 0; font-size: 0.75rem; color: var(--text-primary); font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .psc-avg { font-size: 0.9rem; font-weight: 700; color: var(--primary-color); font-variant-numeric: tabular-nums; }
  .psc-bar { height: 5px; background: var(--bg-tertiary); border-radius: 999px; overflow: hidden; margin-bottom: 0.45rem; }
  .psc-fill { height: 100%; background: var(--primary-color); border-radius: 999px; transition: width 0.3s ease; }
  .psc-meta { font-size: 0.68rem; color: var(--text-secondary); }
  .perf-rank { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0.75rem; }
  .perf-col {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    min-width: 0;
    padding: 0.8rem;
    background: var(--surface);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--border-light);
    border-radius: var(--radius);
  }
  .perf-sub { display: flex; align-items: center; gap: 0.4rem; font-size: 0.78rem; margin: 0 0 0.2rem; color: var(--text-primary); }
  .medal { display: inline-flex; align-items: center; justify-content: center; width: 22px; height: 22px; border-radius: var(--radius-sm); font-size: 0.76rem; font-weight: 700; margin-right: 0.1rem; }
  .medal.gold { color: var(--success); background: color-mix(in srgb, var(--success) 14%, transparent); }
  .medal.red { color: var(--danger); background: color-mix(in srgb, var(--danger) 12%, transparent); }
  .rank-row {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    min-width: 0;
    padding: 0.5rem 0.45rem;
    background: var(--card-bg);
    border: 1px solid var(--border-light);
    border-radius: var(--radius-sm);
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .rank-row:hover { background: var(--bg-hover); border-color: var(--border-hover); }
  .rank-pos { width: 22px; height: 22px; border-radius: 7px; background: var(--bg-tertiary); display: flex; align-items: center; justify-content: center; font-size: 0.68rem; font-weight: 600; color: var(--text-secondary); flex-shrink: 0; font-variant-numeric: tabular-nums; }
  .rank-pos.low { background: color-mix(in srgb, var(--danger) 12%, transparent); color: var(--danger); }
  .rank-section { display: flex; flex-direction: column; gap: 0.35rem; }
  .rank-section + .rank-section { margin-top: 0.35rem; padding-top: 0.65rem; border-top: 1px solid var(--border-light); }
  .rank-section-title { margin: 0 0 0.1rem; color: var(--text-secondary); font-size: 0.68rem; font-weight: 600; }
  .rank-info { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .rank-name { font-size: 0.8rem; font-weight: 500; color: var(--text-primary); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .rank-sub { font-size: 0.65rem; color: var(--text-secondary); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .rank-avg { font-size: 0.85rem; font-weight: 700; color: var(--primary-color); flex-shrink: 0; font-variant-numeric: tabular-nums; }
  .rank-avg.low { color: var(--danger); }
  @media (max-width: 600px) {
    .perf-rank { grid-template-columns: 1fr; }
    .perf-sections { grid-template-columns: 1fr; }
    .trend-row { grid-template-columns: 4.5rem minmax(2rem, 1fr); gap: 0.45rem; }
    .trend-breakdown { grid-column: 2; font-size: 0.64rem; }
  }
  @media (max-width: 480px) {
    .performers-heading { align-items: center; flex-direction: row; }
    .performers-limit { align-self: flex-end; }

    /* ── Student results on a phone ───────────────────────────────────
       Bottom sheet, and the whole point is that the grades are reachable
       without scrolling three screens. Desktop geometry is untouched. */
    .student-stats-overlay { align-items: flex-end; padding: 0; }
    .student-stats-modal {
      width: 100%;
      max-width: none;
      /* The card is flush with the screen edge, so the bottom inset has to be
         filled by the card itself: otherwise the last rows sit under the
         gesture bar. The entry slides up because the sheet is bottom-anchored. */
      max-height: 90dvh;
      border-radius: var(--radius-lg) var(--radius-lg) 0 0;
      padding-bottom: max(0rem, env(safe-area-inset-bottom));
      animation-name: sheet-in;
    }
    .student-stats-header { gap: 0.65rem; padding: 0.6rem 0.85rem; }
    .student-profile-avatar { width: 34px; height: 34px; font-size: 0.9rem; }
    .student-profile-info h3 { font-size: 0.95rem; }
    /* The single ellipsized line dropped grade and section at 360dp; wrapping
       costs one line and loses no data. */
    .student-profile-info p { white-space: normal; font-size: 0.68rem; line-height: 1.25; }
    .student-stats-content { gap: 0.7rem; padding: 0.7rem 0.85rem 0.85rem; }

    /* Metrics: two KPI cards and the three attendance counts as a chip row.
       Five equal cards took ~237px of a ~440px scroller before one grade showed,
       and three of them repeated the same "attendance records" subtitle. */
    .student-metrics { grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 0.35rem; }
    .student-metric:nth-child(-n+2) { grid-column: span 3; }
    .student-metric:nth-child(n+3) {
      grid-column: span 2;
      flex-direction: row; align-items: baseline; justify-content: center; gap: 0.3rem;
      padding: 0.3rem 0.4rem; border-radius: var(--radius-sm); background: var(--bg-tertiary);
    }
    .student-metric:nth-child(n+3) .student-metric-label { font-size: 0.62rem; }
    .student-metric:nth-child(n+3) strong { font-size: 1rem; }
    .student-metric:nth-child(n+3) > span:last-child { display: none; }

    .student-final-grade-summary { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .student-final-grade-card.year-final { grid-column: 1 / -1; }
    /* One column: two columns ellipsized the very thing that identifies a row. */
    .student-final-cut-list { grid-template-columns: 1fr; }

    .student-subject-row { gap: 0.28rem; padding: 0.34rem 0.5rem; }
    .student-subject-heading { font-size: 0.7rem; }

    /* Recent attendance is four facts, not four rows: flow pills. */
    .student-attendance-list { flex-direction: row; flex-wrap: wrap; gap: 0.3rem; }
    .student-attendance-row {
      justify-content: center; gap: 0.4rem; padding: 0.22rem 0.5rem;
      border: 1px solid var(--border-light); border-radius: 999px; background: var(--bg-tertiary);
      font-size: 0.68rem;
    }
  }
</style>
