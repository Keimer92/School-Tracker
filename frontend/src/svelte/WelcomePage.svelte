<script lang="ts">
  import { onMount } from "svelte";
  import { bridge } from "../lib/bridge";
  import { syncManager, type DownloadProgress } from "../lib/driveSyncService";
  import { setBackAuthInProgress, registerBackHandler } from "../lib/androidBack";
  import { iniciarSesionGoogleConNube } from "../lib/cloudLogin";
  import { getProfile, getCurrentEmail } from "../lib/accountProfiles";
  import { importarKeyDesdeArchivo, conectarConKeyManual } from "../lib/d1KeyImport";
  import { loginWithEmail, registerWithEmail, resetPasswordWithCode, sendOtpToEmail, resetWithOtp } from "../lib/cloudCredentials";
  import { d1SyncService } from "../lib/d1SyncService";
  import { setCurrentEmail } from "../lib/accountProfiles";
  import {
    crearNubeNueva,
    recuperarConCodigo,
    guardarCodigosComoArchivo,
    textoCodigos,
    WORKER_POR_DEFECTO,
  } from "../lib/nubeSinCuenta";
  import { iconoCloudflare, iconoDrive } from "../lib/iconosMarca";
  import appIcon from "../assets/app-icon.png";
  import BrowserPicker from "./BrowserPicker.svelte";
  import LanguagePicker from "./LanguagePicker.svelte";
  import WelcomeIntro from "./welcome/WelcomeIntro.svelte";
  import { t, getLocale } from "../lib/i18n.svelte";
  import { fmtFechaHoraNica } from "../lib/fecha";

  /** Misma fuente que usa cloudLogin.ts para no divergir. */
  const DEFAULT_WORKER = import.meta.env.VITE_D1_WORKER_URL
    || 'https://schooltracker-d1-sync.pedroluisnfc.workers.dev';

  let view: 'landing' | 'cloud' | 'wizard' = $state('landing');
  let step = $state(1);

  /*
   * First-run product tour. The flag lives in localStorage (not in
   * app_settings) because the database does not exist yet when this screen is
   * shown. If storage is unavailable the tour is considered seen, so a broken
   * storage never shows it on every boot.
   */
  const INTRO_SEEN_KEY = 'stp_welcome_intro_seen';
  let introSeen = $state(readIntroSeen());

  function readIntroSeen(): boolean {
    try {
      return localStorage.getItem(INTRO_SEEN_KEY) === '1';
    } catch {
      return true;
    }
  }

  function finishIntro() {
    introSeen = true;
    try {
      localStorage.setItem(INTRO_SEEN_KEY, '1');
    } catch {
      // Storage blocked: the tour will simply show again next boot.
    }
  }

  function replayIntro() {
    introSeen = false;
  }
  let loading = $state(false);
  let loadingMessage = $state('');
  let errorMsg = $state('');
  /**
   * Detalle técnico del fallo de conexión, cuando lo hubo.
   *
   * `errorMsg` es el texto amable para el usuario; este es el mensaje crudo que
   * devuelve el Worker o la capa de red. Se muestran los dos porque el amable
   * es el mismo para causas muy distintas (timeout, econn, 403, DNS mal) y sin
   * esto no hay forma de saber cuál falló.
   *
   * Es estado aparte, no un anexo de `errorMsg`, para poder limpiarlo sin tocar
   * el texto principal y para que el `{#if}` del template no dependa de parsear
   * el mensaje traducido.
   */
  let errorMsgTecnico = $state('');

  // ── Vista de Cloudflare, SEPARADA de Drive ──
  //
  // Antes la nube no tenía tarjeta propia: solo existía como *fallback* dentro
  // del flujo de Drive (`retryCloudRestore` cuando el Drive venía vacío). Eso
  // mezclaba dos servicios que no dependen uno del otro y hacía que un problema
  // en Drive pareciera un problema de la nube.
  //
  // Ahora son dos entradas independientes:
  //   · Cloudflare → D1, con la `schoolKey` (guardada, `.key` o escrita a mano)
  //   · Drive      → respaldo de archivo, con Google
  //
  // Y en ninguno de los dos hace falta Google para recuperar: la `schoolKey` es
  // la credencial, y Google solo interviene en el alta inicial de Drive.
  let viewNube = $state(false);
  let nubeAuthTab = $state<'login' | 'register' | 'forgot'>('login');
  let authResetCode = $state('');
  let authOtpCode = $state('');
  let authRecoveryMode = $state<'otp' | 'code'>('otp');
  let keyManual = $state('');
  let workerManual = $state('');
  let codigoRecuperacion = $state('');
  let codigosNuevos = $state<{ schoolKey: string; codigos: string[] } | null>(null);
  let otpEnviando = $state(false);
  let otpCooldown = $state(0);
  let otpTimer: any = null;

  async function handleSendOtp() {
    errorMsg = '';
    errorMsgTecnico = '';
    const email = authEmail.trim();
    if (!email || !email.includes('@')) {
      errorMsg = t('welcome.nube.faltaEmail');
      return;
    }
    otpEnviando = true;
    try {
      await sendOtpToEmail(DEFAULT_WORKER, email);
      await bridge.emit('show-toast', {
        message: t('welcome.nube.codigoEnviadoToast'),
        type: 'success'
      });
      otpCooldown = 60;
      if (otpTimer) clearInterval(otpTimer);
      otpTimer = setInterval(() => {
        if (otpCooldown > 0) otpCooldown--;
        else clearInterval(otpTimer);
      }, 1000);
    } catch (err: any) {
      console.warn('[Welcome] sendOtp falló:', err);
      errorMsg = err?.message || String(err);
      errorMsgTecnico = err?.stack || String(err);
    } finally {
      otpEnviando = false;
    }
  }
  let authEmail = $state('');
  let authPassword = $state('');
  let authPasswordConfirm = $state('');
  let showPassword = $state(false);
  let showOpcionesAvanzadas = $state(false);
  let preserveCloudSetup = $state(false);

  async function handleCloudEmailAuth() {
    errorMsg = '';
    errorMsgTecnico = '';
    const email = authEmail.trim();
    const pass = authPassword;

    if (nubeAuthTab === 'forgot') {
      if (!email) {
        errorMsg = t('welcome.nube.faltaEmail');
        return;
      }
      if (pass.length < 8) {
        errorMsg = t('welcome.nube.passShort');
        return;
      }

      if (authRecoveryMode === 'otp') {
        const otp = authOtpCode.trim();
        if (!otp) {
          errorMsg = t('welcome.nube.faltaOtp');
          return;
        }
        loading = true;
        loadingMessage = t('welcome.nube.restaurando');
        try {
          const res = await resetWithOtp(DEFAULT_WORKER, email, otp, pass);
          await d1SyncService.saveConfig(DEFAULT_WORKER, res.schoolKey);
          setCurrentEmail(res.email);
          await bridge.emit('show-toast', {
            message: t('welcome.nube.resetExito'),
            type: 'success'
          });
          viewNube = false;
          await detectarCredencialNube();
          await continuarConNubeGuardada();
        } catch (err: any) {
          console.warn('[Welcome] Reset OTP falló:', err);
          errorMsg = err?.message || String(err);
          errorMsgTecnico = err?.stack || String(err);
        } finally {
          loading = false;
          loadingMessage = '';
        }
        return;
      } else {
        const code = authResetCode.trim();
        if (!code) {
          errorMsg = t('welcome.nube.camposIncompletos');
          return;
        }
        loading = true;
        loadingMessage = t('welcome.nube.restaurando');
        try {
          const res = await resetPasswordWithCode(DEFAULT_WORKER, email, code, pass);
          await d1SyncService.saveConfig(DEFAULT_WORKER, res.schoolKey);
          setCurrentEmail(res.email);
          await bridge.emit('show-toast', {
            message: t('welcome.nube.resetExito'),
            type: 'success'
          });
          viewNube = false;
          await detectarCredencialNube();
          await continuarConNubeGuardada();
        } catch (err: any) {
          console.warn('[Welcome] Reset password falló:', err);
          errorMsg = err?.message || String(err);
          errorMsgTecnico = err?.stack || String(err);
        } finally {
          loading = false;
          loadingMessage = '';
        }
        return;
      }
    }

    if (!email || !pass) {
      errorMsg = t('welcome.nube.camposIncompletos');
      return;
    }

    if (pass.length < 8) {
      errorMsg = t('welcome.nube.passShort');
      return;
    }

    if (nubeAuthTab === 'register' && pass !== authPasswordConfirm) {
      errorMsg = t('welcome.nube.passMismatch');
      return;
    }

    loading = true;
    loadingMessage = nubeAuthTab === 'login'
      ? t('welcome.nube.restaurando')
      : t('welcome.nube.creando');

    try {
      const isRegistration = nubeAuthTab === 'register';
      const res = isRegistration
        ? await registerWithEmail(DEFAULT_WORKER, email, pass)
        : await loginWithEmail(DEFAULT_WORKER, email, pass);

      await d1SyncService.saveConfig(DEFAULT_WORKER, res.schoolKey);
      setCurrentEmail(res.email);

      await bridge.emit('show-toast', {
        message: t(isRegistration ? 'welcome.nube.nuevaTitulo' : 'welcome.nube.loginExito'),
        type: 'success'
      });

      if (isRegistration) {
        preserveCloudSetup = true;
        viewNube = false;
        goToWizard();
        return;
      }

      viewNube = false;
      await detectarCredencialNube();
      await continuarConNubeGuardada();
    } catch (err: any) {
      console.warn('[Welcome] Email auth falló:', err);
      errorMsg = err?.message || String(err);
      errorMsgTecnico = err?.stack || String(err);
    } finally {
      loading = false;
      loadingMessage = '';
    }
  }
  /** Crea una nube vacía sin cuenta y deja la clave configurada. */
  async function crearNube() {
    loading = true;
    errorMsg = '';
    errorMsgTecnico = '';
    loadingMessage = t('welcome.nube.creando');
    try {
      const alta = await crearNubeNueva(WORKER_POR_DEFECTO);
      const ok = await conectarConKeyManual(alta.worker, alta.schoolKey);
      if (!ok) return;
      // Los códigos se muestran UNA vez: el Worker solo guarda su hash.
      codigosNuevos = { schoolKey: alta.schoolKey, codigos: alta.codigos };
    } catch (e: any) {
      errorMsg = e?.message || String(e);
      errorMsgTecnico = e?.stack || String(e);
      console.warn('[Welcome] crearNube falló:', e);
    } finally {
      loading = false;
      loadingMessage = '';
    }
  }

  /** Cierra la pantalla de códigos y entra: nube vacía → asistente. */
  async function terminarAlta() {
    codigosNuevos = null;
    await detectarCredencialNube();
    await continuarConNubeGuardada();
  }

  /** Canjea un código y restaura la base de esa nube. */
  async function recuperarCodigo() {
    const codigo = codigoRecuperacion.trim();
    if (!codigo) {
      errorMsg = t('welcome.nube.faltaCodigo');
      return;
    }
    loading = true;
    errorMsg = '';
    errorMsgTecnico = '';
    loadingMessage = t('welcome.nube.restaurando');
    try {
      const res = await recuperarConCodigo(codigo, WORKER_POR_DEFECTO);
      const ok = await conectarConKeyManual(res.worker, res.schoolKey);
      if (!ok) return;
      codigoRecuperacion = '';
      viewNube = false;
      await detectarCredencialNube();
      await continuarConNubeGuardada();
    } catch (e: any) {
      errorMsg = e?.message || String(e);
      errorMsgTecnico = e?.stack || String(e);
      console.warn('[Welcome] recuperarCodigo falló:', e);
    } finally {
      loading = false;
      loadingMessage = '';
    }
  }

  /** Descarga los códigos como .txt. En Android va por MediaStore
   *  (`guardar_en_descargas`): un `<a download>` no hace nada en el WebView. */
  async function descargarCodigos() {
    if (!codigosNuevos) return;
    try {
      await guardarCodigosComoArchivo(codigosNuevos.schoolKey, codigosNuevos.codigos);
      await bridge.emit('show-toast', { message: t('welcome.nube.codigosGuardados'), type: 'success' });
    } catch (e) {
      console.warn('[Welcome] descargar códigos falló:', e);
      errorMsg = t('welcome.nube.codigosGuardarError');
    }
  }

  async function copiarCodigos() {
    if (!codigosNuevos) return;
    try {
      await navigator.clipboard.writeText(
        textoCodigos(codigosNuevos.schoolKey, codigosNuevos.codigos),
      );
      await bridge.emit('show-toast', { message: t('welcome.nube.codigosCopiados'), type: 'success' });
    } catch {
      errorMsg = t('welcome.nube.codigosCopiarError');
    }
  }

  async function conectarDesdeViewNube() {
    const sk = keyManual.trim();
    if (!sk) {
      errorMsg = t('welcome.nube.faltaClave');
      return;
    }
    const wu = workerManual.trim() || DEFAULT_WORKER;
    const ok = await conectarConKeyManual(wu, sk);
    if (!ok) return;
    viewNube = false;
    // La credencial recién guardada habilita la restauración directa.
    await detectarCredencialNube();
    await continuarConNubeGuardada();
  }


  /**
   * La base local ya tiene datos de OTRO maestro.
   *
   * Desde que la BD se llama `school.db` (sin el correo en el nombre), un equipo
   * que se traspasa conserva los datos del dueño anterior. En la nube cada uno
   * queda separado por su `sk`, pero localmente el maestro nuevo arrancaría
   * viendo el colegio del otro, y el primer push subiría esos datos a SU
   * namespace. Se avisa ANTES de entrar y se ofrece limpiar: es la diferencia
   * entre "el maestro ve datos ajenos" y "empezó en cero".
   */
  let baseConDatosAjenos = $state(false);
  let estudiantesEnBase = $state(0);
  let limpiando = $state(false);

  async function detectarBaseConDatos() {
    try {
      const e = await bridge.invoke<{ tieneEstudiantes: boolean; estudiantes: number; tieneEscuela: boolean }>("estado_base_local");
      // Solo interesa si hay datos SIN nube configurada: si ya hay `schoolKey`,
      // esta base pertenece a alguien y el login la va a reasignar sola.
      baseConDatosAjenos = e.tieneEstudiantes && !e.tieneEscuela;
      estudiantesEnBase = e.estudiantes;
    } catch (err) {
      console.warn('[Welcome] no se pudo inspeccionar la base local:', err);
    }
  }

  /** Deja la base en cero. Borra datos y sesión de nube: el maestro entra limpio. */
  async function limpiarParaNuevoMaestro() {
    const ok = await bridge.dialog.ask(
      t('welcome.limpiar.nuevo'),
      { title: t('welcome.limpiar.titulo'), kind: 'warning', okLabel: t('welcome.limpiar.btn'), cancelLabel: t('comun.cancelar') }
    );
    if (!ok) return;
    limpiando = true;
    try {
      await bridge.invoke("reset_profile_account");
      baseConDatosAjenos = false;
      estudiantesEnBase = 0;
      await bridge.emit("show-toast", { message: t('welcome.limpiar.ok'), type: 'success' });
    } catch (err) {
      console.error('[Welcome] no se pudo limpiar la base:', err);
      await bridge.emit("show-toast", { message: t('welcome.limpiar.error'), type: 'error' });
    } finally { limpiando = false; }
  }


  // Detección de plataforma (mismo patrón que AsistenciaPage)
  let isAndroid = $state(/Android/i.test(navigator.userAgent));
  let isMobile = $state(/Mobi|Android|iPhone|iPad/i.test(navigator.userAgent));
  let isAndroidMobile = $derived(isAndroid || (isMobile && !/Windows/i.test(navigator.userAgent)));

  // Progreso de descarga de la BD desde Drive (reportado por driveSyncService)
  let downloadProgress = $state<DownloadProgress | null>(null);
  $effect(() => {
    if (loading) {
      return registerBackHandler(() => { cancelAuth(); return true; });
    }
  });
  function fmtBytes(n: number): string {
    if (n >= 1048576) return (n / 1048576).toFixed(1) + ' MB';
    if (n >= 1024) return (n / 1024).toFixed(0) + ' KB';
    return n + ' B';
  }

  interface GradItem { nombre: string; cualitativo: boolean; }
  interface DiasClase { lunes: boolean; martes: boolean; miercoles: boolean; jueves: boolean; viernes: boolean; sabado: boolean; domingo: boolean; }
  interface ColegioItem { nombre: string; tipo: 'Primaria' | 'Secundaria'; dias: DiasClase; asignaturas: string[]; }

  const gradosPrimaria = ['1er grado', '2do grado', '3er grado', '4to grado', '5to grado', '6to grado'];
  const gradosSecundaria = ['7mo grado', '8vo grado', '9no grado', '10mo grado', '11mo grado'];
  /** Catálogo completo de grados para los toggles del wizard. */
  const GRADOS_CATALOGO: { nombre: string; n: number; nivel: 'Primaria' | 'Secundaria' }[] = [
    ...gradosPrimaria.map((nombre, i) => ({ nombre, n: i + 1, nivel: 'Primaria' as const })),
    ...gradosSecundaria.map((nombre, i) => ({ nombre, n: i + 7, nivel: 'Secundaria' as const })),
  ];
  /** Secciones precargadas para marcar (decisión 2026-09: solo A-D). */
  const SECCIONES_CATALOGO = ['A', 'B', 'C', 'D'];

  /**
   * Asignaturas precargadas, en los mismos dos grupos que usa el backend
   * (`seed_default_data`): las cuantitativas con nota numérica y las
   * cualitativas con etiqueta. Se muestran como toggles, pero el campo de texto
   * sigue disponible para agregar materias propias del colegio.
   */
  const ASIGNATURAS_CATALOGO: { nombre: string; cualitativo: boolean }[] = [
    { nombre: 'Ingles', cualitativo: false },
    { nombre: 'Matematicas', cualitativo: false },
    { nombre: 'Fisica', cualitativo: false },
    { nombre: 'Biologia', cualitativo: false },
    { nombre: 'Ciencias Naturales', cualitativo: false },
    { nombre: 'Ciencias Sociales', cualitativo: false },
    { nombre: 'TAC', cualitativo: true },
    { nombre: 'AEP', cualitativo: true },
    { nombre: 'Convivencia & Civismo', cualitativo: true },
    { nombre: 'Creciendo en Valores', cualitativo: true },
    { nombre: 'Derecho & Dignidad de la Mujer', cualitativo: true },
    { nombre: 'Educación Física', cualitativo: true },
  ];

  let inputAnos = $state<string[]>([]);
  let inputColegios = $state<ColegioItem[]>([]);
  let inputGrados = $state<GradItem[]>([]);
  let inputSecciones = $state<string[]>([]);
  let inputAsignaturas = $state<GradItem[]>([]);
  let currentInput = $state('');

  /**
   * Toggles de grados y secciones. El estado vive en arrays (NO en atributos
   * del DOM) para que Svelte 5 lo rastree al re-renderizar.
   */
  let gradosMarcados = $state<string[]>([]);
  let seccionesMarcadas = $state<string[]>([]);
  /** Asignatura del catálogo precargado elegida como activa. */
  let asignaturasCatalogo = $state<string[]>([]);
  /** Materias escritas a mano que se agregan al final de la lista. */
  let asignaturasPropias = $state<GradItem[]>([]);

  function toggleGrado(nombre: string) {
    gradosMarcados = gradosMarcados.includes(nombre)
      ? gradosMarcados.filter(g => g !== nombre)
      : [...gradosMarcados, nombre];
  }
  function toggleSeccion(nombre: string) {
    seccionesMarcadas = seccionesMarcadas.includes(nombre)
      ? seccionesMarcadas.filter(s => s !== nombre)
      : [...seccionesMarcadas, nombre];
  }
  function toggleTodosGrados(nivel: 'Primaria' | 'Secundaria') {
    const delNivel = GRADOS_CATALOGO.filter(g => g.nivel === nivel).map(g => g.nombre);
    const todosPuestos = delNivel.every(g => gradosMarcados.includes(g));
    gradosMarcados = todosPuestos
      ? gradosMarcados.filter(g => !delNivel.includes(g))
      : Array.from(new Set([...gradosMarcados, ...delNivel]));
  }
  function toggleTodasSecciones() {
    seccionesMarcadas = seccionesMarcadas.length === SECCIONES_CATALOGO.length
      ? []
      : [...SECCIONES_CATALOGO];
  }
  function toggleAsignaturaCatalogo(nombre: string) {
    asignaturasCatalogo = asignaturasCatalogo.includes(nombre)
      ? asignaturasCatalogo.filter(a => a !== nombre)
      : [...asignaturasCatalogo, nombre];
  }
  function toggleTodasAsignaturas(cualitativo: boolean) {
    const delGrupo = ASIGNATURAS_CATALOGO.filter(a => a.cualitativo === cualitativo).map(a => a.nombre);
    const todasPuestas = delGrupo.every(a => asignaturasCatalogo.includes(a));
    asignaturasCatalogo = todasPuestas
      ? asignaturasCatalogo.filter(a => !delGrupo.includes(a))
      : Array.from(new Set([...asignaturasCatalogo, ...delGrupo]));
  }
  /** Todas las asignaturas finales: catálogo marcado + las escritas a mano. */
  function asignaturasElegidas(): GradItem[] {
    const delCatalogo = ASIGNATURAS_CATALOGO
      .filter(a => asignaturasCatalogo.includes(a.nombre))
      .map(a => ({ nombre: a.nombre, cualitativo: a.cualitativo }));
    return [...delCatalogo, ...asignaturasPropias];
  }

  /**
   * Tipo del colegio deducido de los grados marcados: si hay algún grado de
   * Secundaria (7mo-11mo) el colegio es Secundaria, aunque también ofrezca
   * primaria. Es la misma convención que usa `seed_colegio_grados` en Rust
   * (Primaria 1-6, Secundaria 7-11).
   */
  const tipoDesdeGrados = $derived<'Primaria' | 'Secundaria'>(
    gradosMarcados.some(g => gradosSecundaria.includes(g)) ? 'Secundaria' : 'Primaria'
  );
  const cantidadPrimaria = $derived(gradosMarcados.filter(g => gradosPrimaria.includes(g)).length);
  const cantidadSecundaria = $derived(gradosMarcados.filter(g => gradosSecundaria.includes(g)).length);

  /** Aplica los toggles a los arrays que consume el backend. */
  function sincronizarToggles() {
    inputGrados = gradosMarcados.map(n => ({
      nombre: n,
      // 1er y 2do grado son cualitativos por defecto en el modelo.
      cualitativo: n === '1er grado' || n === '2do grado',
    }));
    inputSecciones = [...seccionesMarcadas];
    inputAsignaturas = asignaturasElegidas();
  }

  // `steps` y `resumen` usan `t()`, así que van en `$derived`: con un `const`
  // se calcularían al importar el módulo y no cambiarían con el idioma.
  const steps = $derived([
    { title: t('welcome.wizard.stepAnios'), icon: 'calendar', key: 'anos' },
    { title: t('welcome.wizard.stepAsignaturas'), icon: 'book', key: 'asignaturas' },
    { title: t('welcome.wizard.stepGrados'), icon: 'chart', key: 'grados' },
    { title: t('welcome.wizard.stepSecciones'), icon: 'users', key: 'secciones' },
    { title: t('welcome.wizard.stepColegios'), icon: 'school', key: 'colegios' },
    { title: t('welcome.wizard.stepResumen'), icon: 'check', key: 'resumen' },
  ] as const);

  /**
   * Iconos SVG inline (nada de emoji).
   *
   * Cada entrada es el CONTENIDO interno de un `<svg viewBox="0 0 24 24">` de
   * trazo: `fill="none"`, `stroke="currentColor"` y `stroke-width="1.7"`, como
   * manda el design system. Se guardan como strings para poder inyectarlos con
   * `{@html}` desde cualquier `{@each}` sin duplicar markup.
   */
  const ICONS: Record<string, string> = {
    cloud: '<path d="M6.8 18.5a4.4 4.4 0 0 1-.4-8.8 5.9 5.9 0 0 1 11.4 1.2A3.8 3.8 0 0 1 17.4 18.5Z"/>',
    download: '<path d="M12 3.5v11.5"/><path d="M7.5 10.5 12 15l4.5-4.5"/><path d="M4 16.5v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"/>',
    sparkle: '<path d="M11 4.2 12.6 8 16.4 9.6 12.6 11.2 11 15l-1.6-3.8L5.6 9.6 9.4 8Z"/><path d="M17.6 14.4l.8 1.9 1.9.8-1.9.8-.8 1.9-.8-1.9-1.9-.8 1.9-.8Z"/>',
    key: '<circle cx="8" cy="12" r="3.6"/><path d="M11.6 12H21"/><path d="M18 12v3"/><path d="M15 12v2.2"/>',
    chevronRight: '<path d="m9.5 5 7 7-7 7"/>',
    chevronLeft: '<path d="m14.5 5-7 7 7 7"/>',
    calendar: '<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M8 3v4"/><path d="M16 3v4"/><path d="M3.5 10.5h17"/>',
    book: '<path d="M12 6.6S10.2 4.6 4 4.6v13.8c6.2 0 8 2 8 2s1.8-2 8-2V4.6c-6.2 0-8 2-8 2Z"/><path d="M12 6.6v13.8"/>',
    chart: '<path d="M4 20h16"/><path d="M7.5 20v-6"/><path d="M12 20V7"/><path d="M16.5 20v-9"/>',
    users: '<path d="M15.5 19.5V18a4 4 0 0 0-4-4h-3a4 4 0 0 0-4 4v1.5"/><circle cx="10" cy="7" r="3.4"/><path d="M16.5 5.2a3.4 3.4 0 0 1 0 6.6"/><path d="M20.5 19.5V18a4 4 0 0 0-2.6-3.7"/>',
    school: '<path d="M3 20.5h18"/><path d="M5.5 20.5V9.5L12 4.5l6.5 5v11"/><path d="M10 20.5v-5.5h4v5.5"/>',
    check: '<path d="m5 12.6 4.6 4.6L19 7.5"/>',
    warning: '<path d="M12 4.2 2.9 19.5h18.2Z"/><path d="M12 10v4.4"/><path d="M12 17.2h.01"/>',
    refresh: '<path d="M20 12a8 8 0 1 1-2.4-5.7"/><path d="M20 3.5v4.2h-4.2"/>',
    settings: '<circle cx="12" cy="12" r="3"/><path d="M12 2.8v2.6"/><path d="M12 18.6v2.6"/><path d="M2.8 12h2.6"/><path d="M18.6 12h2.6"/><path d="m5.5 5.5 1.9 1.9"/><path d="m16.6 16.6 1.9 1.9"/><path d="m18.5 5.5-1.9 1.9"/><path d="M7.4 16.6l-1.9 1.9"/>',
    broom: '<path d="M4 7h16"/><path d="M9.5 7V4.5h5V7"/><path d="m6.5 7 1 12.5h9L17.5 7"/><path d="M10 11v5"/><path d="M14 11v5"/>',
    pencil: '<path d="M4 20h4L19.2 8.8a2.1 2.1 0 0 0-3-3L5 17v3Z"/><path d="m14.5 6.5 3 3"/>',
    globe: '<circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17"/><path d="M12 3.5c2.4 2.4 3.7 5.3 3.7 8.5s-1.3 6.1-3.7 8.5c-2.4-2.4-3.7-5.3-3.7-8.5S9.6 5.9 12 3.5Z"/>',
    clock: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.2V12l3 1.8"/>',
  };

  function cancelAuth() {
    setBackAuthInProgress(false);
    bridge.invoke("gd_cancel_oauth").catch(() => {});
    loading = false;
    loadingMessage = '';
    errorMsg = '';
  }

  /**
   * Opción 1: login con Google y restauración del último respaldo de Drive.
   *
   * El `schoolKey` NO se lo pide al usuario: lo devuelve el propio Worker en
   * `/auth` tras verificar el ID token, igual que hace la opción 2. La única
   * diferencia entre ambas es de dónde vienen los datos (Drive vs D1), no cómo
   * se obtiene la conexión.
   *
   * `skipSync: true` porque no queremos un sync con D1 todavía: si la nube
   * estuviera vacía, el pull no traería nada y sólo alimentaría el `last_sync`.
   * Lo que se restaura es el archivo de Drive.
   */
  async function handleDriveLogin() {
    loading = true;
    errorMsg = '';
    errorMsgTecnico = '';
    try {
      const res = await iniciarSesionGoogleConNube({
        onStatus: (m) => { loadingMessage = m; },
        setBackAuth: setBackAuthInProgress,
        skipSync: true,
      });
      if (res.status === 'sin-nube') {
        // La cuenta no está en la lista ALLOWED_EMAILS del Worker, pero Drive
        // ya quedó vinculado. Se sigue igual: esta opción restaura desde Drive,
        // que es un servicio aparte. Solo se pierde el sync con D1.
        tieneNube = false;
        await bridge.emit("show-toast", { message: "ℹ️ " + t('welcome.nube.sinNube'), type: "info" });
        loadingMessage = t('welcome.google.nueva');
        await restoreFromDrive();
        return;
      }
      if (res.status !== 'ok') {
        // `CloudLoginResult` marca la cancelación con `status`, no con una
        // propiedad `cancelled`: preguntar por `res.cancelled` daba siempre
        // undefined y el usuario veía "error desconocido" al cancelar.
        if (res.status === 'cancelled') {
          errorMsg = 'Iniciá sesión con Google para continuar.';
          errorMsgTecnico = '';
          return;
        }
        /**
         * El mensaje amable NO reemplaza al técnico: se muestran los dos.
         *
         * Antes se guardaba solo `friendlyCloudError(...).body`, que para
         * timeout/econn/HTTP ya viene redactado y sin detalle. El resultado era
         * un "No se pudo conectar con la nube" idéntico para un proxy caído, un
         * 403 del Worker y un DNS mal escrito, sin ninguna pista de cuál era.
         *
         * `errorMsgTecnico` se muestra aparte (como hace `cloudRetryError` en el
         * reintento) y se limpia apenas arranca un login nuevo, así no queda de
         * un intento anterior.
         */
        errorMsg = friendlyCloudError(res.error || 'error desconocido').body;
        errorMsgTecnico = res.error || '';
        console.warn('[Welcome] login sin conexión:', res.status, res.error);
        return;
      }
      // La nube queda configurada con la key autoritativa del Worker antes de
      // restaurar: si el resync posterior corriera con la config vacía crearía
      // un namespace nuevo y el vínculo con los datos se perdería.
      tieneNube = true;
      loadingMessage = t('welcome.google.nueva');
      await restoreFromDrive();
    } catch (e: any) {
      // El técnico va en su propio campo, no substituted en `errorMsg`: si el
      // mensaje es largo o viene en JSON, pisar el texto principal dejaba la
      // pantalla con un muro de caracteres y sin explicación.
      errorMsg = e?.message || String(e);
      errorMsgTecnico = e?.stack || String(e);
      console.warn('[Welcome] handleDriveLogin lanzó:', e);
    } finally {
      loading = false;
      loadingMessage = '';
    }
  }

  function goToWizard() {
    view = 'wizard';
    step = 1;
    errorMsg = '';
    errorMsgTecnico = '';
    currentInput = '';
  }

  /**
   * Avisa al usuario y lo conduce al wizard.
   *
   * El aviso NO puede quedar en `errorMsg`, porque `goToWizard()` lo limpia en
   * el mismo paso: si se mostrara ahí, desaparecería antes de poder leerse y el
   * usuario aparecería en el wizard sin entender por qué. Por eso se emite como
   * toast, se espera un instante y recién entonces se cambia de vista.
   */
  async function irAlWizardTrasAviso() {
    const aviso = errorMsg || 'No encontramos datos previos. Vamos a configurar tu base de datos desde cero.';
    errorMsg = '';
    errorMsgTecnico = '';
    driveSinRespaldo = false;
    await bridge.emit("show-toast", { message: aviso, type: "info" });
    loadingMessage = t('welcome.wizard.preparando');
    // Pausa deliberada: da tiempo a leer el motivo antes de que el wizard
    // cubra la portada.
    await new Promise((r) => setTimeout(r, 2200));
    loading = false;
    loadingMessage = '';
    goToWizard();
  }

  /** Detecta errores transitorios del Worker (cuota free agotada, red, rate limit). */
  function isTransientCloudError(msg: string): boolean {
    const m = msg.toLowerCase();
    return /1106|10000|429|503|502|504|timeout|timed out|exceeded|quota|limit|rate|overloaded|econn|network|fetch failed|cors|invalid request|typeerror|failed to fetch|aborterror|nserror|ssl|tls|handshake|certificate/i.test(m);
  }

  /** Health check rápido al Worker: ¿está vivo y responde? */
  async function pingWorker(): Promise<{ ok: boolean; ms: number; error?: string }> {
    const url = (import.meta.env.VITE_D1_WORKER_URL || 'https://schooltracker-d1-sync.pedroluisnfc.workers.dev') + '/ping';
    const t0 = Date.now();
    try {
      const ctrl = new AbortController();
      const t = setTimeout(() => ctrl.abort(), 8000);
      const res = await fetch(url, { method: 'GET', signal: ctrl.signal });
      clearTimeout(t);
      return { ok: res.ok, ms: Date.now() - t0 };
    } catch (e: any) {
      return { ok: false, ms: Date.now() - t0, error: typeof e === 'string' ? e : (e?.message || String(e)) };
    }
  }

  /** Horas/minutos hasta el reinicio de cuota diaria de Cloudflare (00:00 UTC). */
  function cloudflareResetInfo(): string {
    const now = new Date();
    const next = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() + 1, 0, 0, 0));
    const ms = next.getTime() - now.getTime();
    const h = Math.floor(ms / 3600000);
    const min = Math.floor((ms % 3600000) / 60000);
    if (h > 0) return `${h}h ${min}min`;
    return `${min} min`;
  }

  /** Mensaje amable para errores transitorios (cuota free agotada, etc.). */
  function friendlyCloudError(msg: string): { title: string; body: string } {
    const m = msg.toLowerCase();
    if (/1106|10000|429|quota|exceeded|rate|limit/.test(m)) {
      return {
        title: t('welcome.nube.quotaTitulo'),
        body: t('welcome.nube.quotaBody', { reinicio: cloudflareResetInfo() }),
      };
    }
    if (/0 filas aplicadas|no devolvió datos/.test(m)) {
      return { title: t('welcome.nube.sinDatosTitulo'), body: t('welcome.nube.sinDatosBody') };
    }
    if (/faltan catálogos base/.test(m)) {
      return { title: t('welcome.nube.incompletosTitulo'), body: t('welcome.nube.incompletosBody') };
    }
    if (/timeout|econn|network|fetch failed|overloaded/.test(m)) {
      return { title: t('welcome.nube.noConectadoTitulo'), body: t('welcome.nube.noConectadoBody') };
    }
    if (/d1 no está configurado/.test(m)) {
      return { title: t('welcome.nube.noConfigTitulo'), body: t('welcome.nube.noConfigBody') };
    }
    if (/worker error|http \d{3}/.test(m)) {
      return { title: t('welcome.nube.errorServidorTitulo'), body: t('welcome.nube.errorServidorBody') };
    }
    return { title: t('welcome.nube.errorTitulo'), body: t('welcome.nube.errorBody') };
  }

  let showCloudRetry = $state(false);
  let cloudRetryError = $state('');
  /** Si el restore aplicó datos parciales (algunas tablas, faltan catálogos base). */
  let partialRestoreApplied = $state(false);
  /**
   * La opción 1 (Drive) puede quedarse sin nada que restaurar: la cuenta no
   * tiene respaldos, o el respaldo veio vacío. Antes eso dejaba al usuario
   * atrapado en el Welcome sin salida, así que acá se ofrecen las dos
   * alternativas reales: probar la nube o arrancar de cero.
   */
  let driveSinRespaldo = $state(false);
  /** Diagnóstico visible del fallo: cuenta y cuántos respaldos encontró. */
  let driveAccount = $state('');
  let driveFilesCount = $state<number | null>(null);
  /** ¿El login con Google devolvió una key de nube válida? Si es false
   *  (cuenta nueva, fuera de ALLOWED_EMAILS) NO hay nada que buscar en
   *  Cloudflare, así que ante un Drive vacío se va directo al wizard en vez de
   *  gastar un intento de descarga. */
  let tieneNube = $state(false);
  /** Archivo de Drive que terminó restaurándose con datos. */
  let driveBackupInfo = $state<DriveFileInfo | null>(null);
  /** Respaldos descartados por venir con la base vacía o fallar la descarga. */
  let driveDescartados = $state<string[]>([]);
  /** Archivo que se está probando/descargando, para mostrarlo en el modal. */
  let loadingMessageFile = $state('');
  type DriveFileInfo = { name: string; size: number; modified: string };

  async function restoreCloudHasData(): Promise<boolean> {
    await bridge.invoke('d1_restore_from_cloud');
    // The local initialized flag may belong to a previous session. Clear it
    // after the authoritative restore so initialization reflects restored data.
    await bridge.invoke('clear_app_initialized');
    return bridge.invoke<boolean>('is_app_initialized');
  }


  /** Reintenta el restore sin volver a pedir login (ya autenticado). */
  async function retryCloudRestore() {
    loading = true;
    showCloudRetry = false;
    cloudRetryError = '';
    loadingMessage = t('welcome.nube.reintentando');
    try {
      const hasData = await restoreCloudHasData();
      if (hasData) {
        await entrarALaApp();
        setTimeout(() => { solicitarPermisoNotificaciones(); }, 1800);
        loading = false; loadingMessage = '';
        return;
      }
      // El Worker respondió bien pero sin datos: es una respuesta CONCLUYENTE de
      // que no hay nada que recuperar (cuenta nueva o datos borrados), no un
      // fallo transitorio. En ese caso se encamina al wizard, que es donde
      // el usuario va a terminar de todos modos. El bloque de opciones
      // `showCloudRetry` queda reservado para errores reales (red, cuota,
      // rate limit), donde saltar al wizard a ciegas podría hacer perder datos
      // que sí están en la nube.
      errorMsg = t('welcome.nube.vaciaRespuesta');
      loading = false; loadingMessage = '';
      await irAlWizardTrasAviso();
    } catch (e: any) {
      const m = typeof e === 'string' ? e : (e?.message || String(e));
      // Cualquier fallo del reintento ofrece opciones (Drive incluido),
      // nunca wizard automático ni descarga silenciosa.
      cloudRetryError = m;
      showCloudRetry = true;
    }
    loading = false;
    loadingMessage = '';
  }

  /** El usuario confirma que quiere crear datos locales aunque la nube no respondió. */
  function forceManualSetup() {
    showCloudRetry = false;
    cloudRetryError = '';
    goToWizard();
  }

  /** El usuario quiere continuar al Dashboard con los datos parciales
   *  que SÍ se descargaron (catálogos base incompletos por cuota). */
  async function continueWithPartialData() {
    loading = true;
    showCloudRetry = false;
    cloudRetryError = '';
    loadingMessage = t('welcome.inicializandoParcial');
    try {
      await entrarALaApp();
      setTimeout(() => { solicitarPermisoNotificaciones(); }, 1800);
    } catch (e: any) {
      errorMsg = t('welcome.errorGenerico', { msg: typeof e === 'string' ? e : (e?.message || String(e)) });
    }
    loading = false; loadingMessage = '';
  }

  /** ¿Hay tokens de Google Drive guardados en localStorage? */
  function isDriveLinked(): boolean {
    try {
      const raw = localStorage.getItem('schooltracker-google-drive-settings');
      if (!raw) return false;
      const j = JSON.parse(raw);
      return !!(j?.accessToken);
    } catch { return false; }
  }

  /**
   * Reconcilia la nube D1 con la base recien restaurada desde Drive.
   *
   * ANTES hacia siempre `d1_reset_remote` + `d1_sync_all {full:true}`, es decir
   * BORRABA toda la nube y volvia a subir la base entera. Con ~8.000 filas
   * sincronizables eso son ~16.000 operaciones de escritura de D1 (7.960 de ellas
   * en el push) y el plan gratis permite 100.000 filas escritas por dia: unas
   * pocas restauraciones bastaban para agotar la cuota, y como el push fallido
   * dejaba `last_push_sync` en NULL, cada trigger reintentaba el push completo
   * hasta vaciar el dia. Todo eso sin que el usuario tocara un solo dato.
   *
   * AHORA consulta cuantas filas hay en la nube (`d1_remote_stats`) y decide:
   *
   * - La nube TIENE datos -> merge incremental: push de lo realmente mas nuevo
   *   (el cursor de push se conservó) + pull completo que fusiona. Cuesta una
   *   peticion y unas pocas escrituras, y no pisa nada de lo que ya esta ahi.
   * - La nube esta VACIA o muy atrasada -> ahi si el push completo es lo
   *   correcto, porque si no los datos del respaldo nunca llegarian a la nube
   *   (el cursor incremental los daria por ya subidos). Si ademas quedaran
   *   tombstones de una purga vieja, se borran antes con `d1_reset_remote` para
   *   que no se coman las filas recien subidas.
   */
  async function sincronizarNubeTrasRestore(): Promise<boolean> {
    /**
     * ⚠️ Ninguna de estas llamadas lleva `force: true`.
     *
     * Antes todas lo llevaban, y eso era un error: `force` existe para que los
     * BOTONES MANUALES del usuario ignoren el freno de reintentos, pero este
     * es un trigger automático (el usuario solo restauró desde Drive y espera
     * entrar). Con `force`, un push completo por cuota agotada se reintentaba
     * en vez de hacer pull-silencioso, y con ~8.000 filas eso vaciaba el día
     * entero de escrituras sin que nadie tocara nada.
     *
     * El freno ya está consultado por el llamador (`d1_push_en_espera`), así
     * que si está armado ni siquiera llegamos acá.
     */
    // Cuantas filas sincronizables hay ahora mismo en la base local.
    let filasLocales = 0;
    try {
      filasLocales = await bridge.invoke<number>('contar_filas_sincronizables');
    } catch (e) {
      console.warn('[Cloud] no se pudo contar las filas locales:', e);
    }

    let stats: any = null;
    try {
      stats = await bridge.invoke<any>('d1_remote_stats');
    } catch (e) {
      // Sin estadisticas no se puede decidir con seguridad. El merge incremental
      // es la opcion conservative: no borra nada de la nube y no la pisa.
      console.warn('[Cloud] d1_remote_stats falló; se hace merge incremental:', e);
    }

    const enNube = Number(stats?.total ?? -1);
    const tombstones = Number(stats?.tombstones ?? 0);

    // Umbral: la nube se considera "atrasada" si tiene menos de la mitad de las
    // filas locales. Con la base poblada (~8.000) son miles de filas de diferencia
    // real, no ruido por una sincronizacion parcial.
    const nubeVacia = enNube >= 0 && enNube < Math.max(1, Math.floor(filasLocales * 0.5));

    if (nubeVacia && tombstones > 0) {
      console.log(`[Cloud] nube casi vacía (${enNube} filas) con ${tombstones} tombstones: se purga antes de subir`);
      await bridge.invoke('d1_reset_remote');
      await bridge.invoke('d1_sync_all', { full: true, source: 'drive-restore' });
    } else if (nubeVacia) {
      console.log(`[Cloud] nube casi vacía (${enNube} de ${filasLocales} filas locales): push completo`);
      await bridge.invoke('d1_sync_all', { full: true, source: 'drive-restore' });
    } else {
      console.log(
        `[Cloud] nube con ${enNube} filas vs ${filasLocales} locales: merge incremental (push de lo nuevo + pull de fusión)`
      );
      await bridge.invoke('d1_sync_all', { source: 'drive-restore-merge' });
    }
    return true;
  }

  /** Restaura el último respaldo de Google Drive (workaround para cuota D1).
   *  Antes de restaurar: compara la fecha del respaldo con `last_sync` de D1.
   *  Si Drive es más viejo, advierte porque podría pisar cambios recientes
   *  sincronizados a D1 (asistencias/notas del desktop). El usuario decide. */
  async function restoreFromDrive() {
    loading = true;
    showCloudRetry = false;
    cloudRetryError = '';
    driveSinRespaldo = false;
    loadingMessage = t('welcome.drive.buscando');
    try {
      const { driveSyncService } = await import('../lib/driveSyncService');
      // Diagnóstico: los respaldos se filtran por el email de la cuenta, así que
      // saber QUÉ cuenta se conectó y cuántos archivos hay es lo primero para
      // entender un "no encontró respaldos".
      try {
        const s = JSON.parse(localStorage.getItem('schooltracker-google-drive-settings') || '{}');
        driveAccount = s?.googleUserEmail || '(sin email en ajustes)';
      } catch {}
      const backups = await driveSyncService.listBackups();
      driveFilesCount = backups.length;
      // `listSyncFiles` ya devuelve el "_latest" primero (ver `priorizarLatest`),
      // así que este bucle arranca por el último estado conocido y solo cae al
      // snapshot con timestamp si el "_latest" falla o viene con la base vacía.
      console.debug(
        '[Drive] orden de restauracion:',
        backups.map((b: any) => b.name)
      );
      if (backups.length === 0) {
        driveSinRespaldo = true;
        if (!tieneNube) {
          // Caso "cuenta nueva": ni Drive tiene respaldos ni existe namespace
          // en la nube (el Worker respondió sin-nube). No hay nada que buscar en
          // ninguna parte, así que se informa y se pasa al wizard en vez de
          // dejar al usuario en un callejón sin salida.
          loading = false; loadingMessage = '';
          errorMsg = t('welcome.drive.nuevaCuenta');
          await irAlWizardTrasAviso();
          return;
        }
        // Con nube configurada, Drive vacío puede ser un teléfono perdido: se
        // intenta recuperar desde Cloudflare. Si tampoco trae datos,
        // `retryCloudRestore` encamina al wizard.
        errorMsg = t('welcome.drive.sinRespaldo');
        loading = false; loadingMessage = '';
        await retryCloudRestore();
        return;
      }
      // Se recorren del más nuevo al más viejo y se corta en el primero que
      // traiga datos: el "_latest" puede estar vacío si un respaldo automático
      // corrió con la base ya purgada y lo sobrescribió con una copia en cero.
      const descartados: string[] = [];
      let restaurado: DriveFileInfo | null = null;
      for (const b of backups) {
        const tam = ((b.size || 0) / 1024).toFixed(1);
        // El nombre va aparte (`loadingMessageFile`): metido en el mensaje se
        // partía en varias líneas y empujaba el modal.
        loadingMessage = t('welcome.drive.descargando');
        loadingMessageFile = `${b.name} · ${tam} KB`;
        try {
          await driveSyncService.pullById(b.id);
        } catch (e) {
          console.warn(`[Drive] no se pudo restaurar ${b.name}:`, e);
          descartados.push(`${b.name} (falló la descarga)`);
          continue;
        }
        const ok = await bridge.invoke<boolean>('is_app_initialized');
        if (ok) { restaurado = { name: b.name, size: b.size || 0, modified: b.modifiedTime || b.createdTime || '' }; break; }
        descartados.push(`${b.name} (base vacía)`);
        console.warn(`[Drive] ${b.name} restauró una base vacía; pruebo el siguiente`);
      }
      driveBackupInfo = restaurado;
      driveDescartados = descartados;
      loadingMessageFile = '';
      if (!restaurado) {
        // Todos los respaldos restauraron una base vacía.
        driveSinRespaldo = true;
        errorMsg = t('welcome.drive.todosVacios');
        loading = false; loadingMessage = '';
        return;
      }
      console.log('[Drive] restaurado desde', restaurado.name);
      // Aviso si el respaldo quedó más viejo que la última sincronización D1.
      const cfg = await bridge.invoke<any>('d1_get_config').catch(() => null);
      const d1LastSync = cfg?.lastSync || null;
      /**
       * ¿El respaldo de Drive es MÁS NUEVO que la última sincronización de la nube?
       *
       * Es el caso inverso al aviso de abajo, y decide si reconciliar D1 tiene
       * sentido. Si el respaldo de Drive es más nuevo, la nube está atrasada por
       * definición: un merge solo podría traer filas viejas de la nube hacia
       * la base buena que acabamos de restaurar, y un push completo gastaría
       * cuota para subir datos que el propio Drive ya tiene.
       *
       * `last_sync` se lee del `.db` YA RESTAURADO (el pull de Drive sobrescribe
       * el archivo), así que es "cuándo se sincronizó la nube en el momento en
       * que se hizo el respaldo" — un proxy razonable de qué tan atrasada está.
       *
       * Si `last_sync` es null no se puede comparar: se deja el resync correr,
       * porque "no saber" no es lo mismo que "saber que está atrasada".
       */
      let driveMasNuevoQueNube = false;
      if (d1LastSync && restaurado.modified) {
        const driveTime = Date.parse(restaurado.modified);
        const d1Time = Date.parse(d1LastSync.replace(' ', 'T') + 'Z');
        if (!isNaN(d1Time) && !isNaN(driveTime)) {
          // Margen de 1 min: los timestamps de Drive y del Worker tienen
          // precisión de segundos y el reloj local puede arrastrar unos
          // segundos; sin el margen, un empate technical disparaba el push.
          driveMasNuevoQueNube = driveTime > d1Time + 60_000;
        }
      }
      if (d1LastSync && restaurado.modified) {
        const driveTime = Date.parse(restaurado.modified);
        const d1Time = Date.parse(d1LastSync.replace(' ', 'T') + 'Z');
        if (!isNaN(d1Time) && !isNaN(driveTime) && driveTime < d1Time - 60_000) {
          const fmt = (iso: string) => fmtFechaHoraNica(iso, getLocale()) || iso;
          const ok = await bridge.dialog.ask(
            'Aviso: ' + t('welcome.drive.antiguoAviso', {
              fecha: fmt(restaurado.modified),
              fechaNube: fmt(d1LastSync.replace(' ', 'T') + 'Z'),
            }),
            {
              title: t('welcome.drive.antiguoTitulo'),
              kind: 'warning',
              okLabel: t('welcome.drive.antiguoSi'),
              cancelLabel: t('welcome.drive.antiguoNo'),
            }
          );
          if (!ok) { loading = false; loadingMessage = ''; driveSinRespaldo = true; errorMsg = t('welcome.drive.cancelado'); return; }
        }
      }
      try { await bridge.invoke('gd_reload_database'); } catch {}
      // ── Watchdog: el respaldo YA está en disco ──
      //
      // Todo lo que viene de acá para adelante es *nube*: reconfigurar D1, el
      // resync y el intercambio de tokens. Nada de eso es motivo para dejar al
      // usuario clavado en el WelcomePage con el spinner, y una sola llamada
      // colgada (cuota de Cloudflare, worker caído, /stats sin desplegar) lo
      // dejaba exactamente así. Se corre la cadena con un tope de tiempo y, si
      // no termina, se entra igual a la app: los datos están restaurados.
      const RESTAURADO_EN = Date.now();
      const paso = (m: string) => console.warn(`[Welcome] +${((Date.now() - RESTAURADO_EN) / 1000).toFixed(1)}s ${m}`);
      paso('respaldo en disco; reconfigurando nube…');
      await conTope(
        async () => {
          // ⚠️ ORDEN CRÍTICO: restaurar Drive SOBRESCRIBE el archivo .db completo,
          // y con él la tabla `d1_config` que se guardó en el login. Si no se
          // vuelve a guardar después, el resync falla con "D1 no está
          // configurado" y la cuenta queda sin nube. La key se lee del perfil de
          // la cuenta activa (guardado en localStorage), no se pasa por parámetro.
          const perfil = getProfile(getCurrentEmail());
          if (perfil?.schoolKey) {
            try {
              await bridge.invoke('d1_save_config', { workerUrl: perfil.workerUrl || DEFAULT_WORKER, schoolKey: perfil.schoolKey });
              paso('config de nube re-aplicada tras restaurar');
            } catch (e) {
              paso('no se pudo re-aplicar d1_config: ' + e);
            }
          } else {
            paso('sin perfil de cuenta: d1_config puede quedar vacía');
          }

          loadingMessage = t('welcome.nube.sincronizando');
          /**
           * ¿Saltear la reconciliación con D1?
           *
           * Es un trigger AUTOMÁTICO (el usuario ya restorationó desde Drive y
           * solo está esperando entrar), y por lo tanto NO lleva `force`: el
           * freno de reintentos de la cuota tiene que poder aplicarse. Hay dos
           * casos en que no tiene sentido intentarlo:
           *
           *  · El respaldo de Drive es más nuevo que la nube → la nube está
           *    atrasada; un merge solo traería filas viejas hacia la base
           *    buena, y un push completo gastaría cuota en subir lo que Drive
           *    ya tiene.
           *  · El freno de cuota está armado → el push va a fallar igual, y
           *    cada intento consume el día entero de escrituras.
           *
           * Saltarlo NO pierde datos: el `last_push_sync` no avanza y la nube se
           * reconcilia sola en el próximo sync que sí tenga cuota.
           */
          let motivoSalteo = '';
          if (driveMasNuevoQueNube) {
            motivoSalteo = 'el respaldo de Drive es más nuevo que la nube';
          } else {
            try {
              if (await bridge.invoke<boolean>('d1_push_en_espera')) {
                motivoSalteo = 'la nube está en pausa por un push fallido previo (cuota)';
              }
            } catch (e) {
              // No se pudo consultar el freno: se intenta igual, porque quedarse
              // sin nube configurada es peor que gastar una petición.
              paso('no se pudo consultar el freno de cuota: ' + e);
            }
          }

          if (motivoSalteo) {
            paso('resync con la nube OMITIDO: ' + motivoSalteo);
          } else {
          try {
            await sincronizarNubeTrasRestore();
            nubeSincronizada = true;
          } catch (resyncErr) {
            // console.warn (NO debug): DevTools oculta console.debug salvo nivel
            // "Verbose", y esto es justamente el punto que hay que ver sin
            // configurar nada. Una nube caida NO debe impedir entrar a la app.
            paso('resync con la nube fallo (se entra igual): ' + resyncErr);
            try {
              const { syncService } = await import('../lib/syncService');
              await syncService.stopPeriodicSync();
            } catch {}
          }
          }
          paso('entrando a la app...');
          await entrarALaApp();
          paso('listo');
        },
        40_000,
        'la sincronización con la nube no respondió'
      );
      // Si el tope venció, `entrarALaApp` puede no haberse corrido: se asegura.
      if (!appIniciada) {
        paso('el tope venció; se entra a la app de todos modos');
        await entrarALaApp().catch((e) => console.warn('[Welcome] entrarALaApp de emergencia fallo:', e));
      }
      // El permiso de notificaciones solo tiene sentido si la nube quedó
      // funcionando; si el resync falló (cuota, worker caído) se omite para no
      // pedir un permiso que la app no va a poder usar.
      if (nubeSincronizada) {
        setTimeout(() => { solicitarPermisoNotificaciones(); }, 1800);
      }
      return;
    } catch (e: any) {
      const m = typeof e === 'string' ? e : (e?.message || String(e));
      errorMsg = t('welcome.drive.error', { msg: m });
      driveSinRespaldo = true;
    }
    loading = false; loadingMessage = '';
  }

  /** Pide el permiso POST_NOTIFICATIONS (Android 13+) en la primera ejecución. */
  /**
   * Entra a la app tras una restauración o el asistente.
   *
   * Además de `welcome-complete` emite `catalog-updated` / `data-updated`:
   * las páginas están MONTADAS desde el arranque (con `display:none`), así que
   * ya consultaron los catálogos y los tienen cacheados con el valor vacío que
   * había antes del seed. Sin este aviso el Dashboard seguía mostrando
   * "0 grados / 0 secciones" aunque los datos estuvieran escritos.
   */
  /**
   * Corre `tarea` con un tope de tiempo. Si el tope vence, NO lanza: solo avisa
   * y deja seguir el flujo, porque el llamador tiene un camino de recuperación
   * (entrar a la app con los datos que ya están en disco).
   *
   * Existe por un motivo concreto: la fase de nube del restore depende de
   * llamadas que pueden colgarse sin resolver (cuota de Cloudflare, worker
   * caído, un endpoint sin desplegar) y cualquiera de ellas dejaba al usuario
   * clavado en el WelcomePage con el spinner girando, sin error y sin salida.
   * `Promise.race` no cancela la tarea perdedora: si termina después, su
   * `catch` propio ya no hace daño, y por eso `tarea` debe manejar sus errores.
   */
  async function conTope(tarea: () => Promise<void>, ms: number, motivo: string) {
    let ticked = false;
    const reloj = setTimeout(() => {
      ticked = true;
      console.warn(`[Welcome] ${motivo}: se sigue adelante a los ${ms / 1000}s (los datos ya están en disco)`);
    }, ms);
    try {
      await Promise.race([
        tarea(),
        new Promise<void>((resolve) => setTimeout(() => { if (ticked) resolve(); }, ms)),
      ]);
    } finally {
      clearTimeout(reloj);
    }
  }

  /** `true` una vez que la app quedó marcada como inicializada. */
  let appIniciada = $state(false);
  /** `true` si el resync con la nube terminó bien. */
  let nubeSincronizada = $state(false);

  // ── Acceso a la nube SIN Google ──
  //
  // El `schoolKey` es todo lo que hace falta para hablar con Cloudflare: es un
  // string que viaja en el header `X-School-Key` y el Worker lo rutea por KV. Es
  // decir, Cloudflare NO depende de Google para nada que no sea el alta inicial.
  //
  // Ese key se guarda en DOS lugares, y la diferencia importa acá:
  //
  //   · `d1_config` (dentro del .db)      → se pierde si borraste la base
  //   · perfil de cuenta (localStorage)    → SOBREVIVE perder el .db
  //
  // Por eso se busca en el perfil primero: si perdiste la base por un Formatear o
  // un "limpiar datos" de Android, seguís pudiendo volver a entrar con la nube
  // sin pasar por Google.
  let credencialNube = $state<{ schoolKey: string; workerUrl: string; email: string } | null>(null);

  async function detectarCredencialNube() {
    // 1) Perfil en localStorage (sobrevive a la pérdida del .db).
    try {
      const p = getProfile(getCurrentEmail());
      if (p?.schoolKey) {
        credencialNube = { schoolKey: p.schoolKey, workerUrl: p.workerUrl || DEFAULT_WORKER, email: getCurrentEmail() || '' };
        return;
      }
    } catch { /* ignorable */ }
    // 2) `d1_config` dentro del .db, por si el perfil no está.
    try {
      const cfg = await bridge.invoke<{ workerUrl?: string; schoolKey?: string } | null>('d1_get_config');
      if (cfg?.schoolKey) {
        credencialNube = { schoolKey: cfg.schoolKey, workerUrl: cfg.workerUrl || DEFAULT_WORKER, email: '' };
      }
    } catch { /* ignorable */ }
  }

  /**
   * Restaura desde Cloudflare con la credencial YA GUARDADA, sin pasar por
   * Google.
   *
   * Esta es la ruta que hace que Cloudflare no dependa de Google: si el
   * dispositivo ya tuvo un alta, volver a entrar es un `d1_restore_from_cloud` y
   * nada más. Antes, la única forma de recuperar la base era iniciar sesión con
   * Google, lo que ataba la copia de seguridad de tu trabajo a que Google
   * estuviera disponible y tu cuenta estuviera bien.
   */
  async function continuarConNubeGuardada() {
    const cred = credencialNube;
    if (!cred) return;
    loading = true;
    errorMsg = '';
    errorMsgTecnico = '';
    showCloudRetry = false;
    loadingMessage = t('welcome.nube.restaurando');
    try {
      // Re-aplicar la config: si la base se perdió, `d1_config` también, y sin
      // esto el restorecorrería contra un namespace vacío.
      await bridge.invoke('d1_save_config', { workerUrl: cred.workerUrl, schoolKey: cred.schoolKey });
      loadingMessage = t('welcome.nube.descargando');

      await conTope(
        async () => {
          const hasData = await restoreCloudHasData();
          if (hasData) { await entrarALaApp(); return; }
          // El Worker respondió bien pero la base llegó vacía. Es una respuesta
          // CONCLUYENTE de que no hay nada que recuperar, no un fallo transitorio.
          await irAlWizardTrasAviso();
        },
        40_000,
        'la restauración desde la nube no respondió'
      );
      if (!appIniciada) await entrarALaApp().catch((e) => console.warn('[Welcome] entrarALaApp de emergencia fallo:', e));
    } catch (e: any) {
      const m = typeof e === 'string' ? e : (e?.message || String(e));
      // Se ofrecen alternativas reales (reintentar, Google, Drive, wizard) en
      // vez de dejar al usuario clavado en el spinner.
      cloudRetryError = m;
      showCloudRetry = true;
    }
    loading = false;
    loadingMessage = '';
  }

  async function entrarALaApp() {
    console.warn('[Welcome] set_app_initialized...');
    await bridge.invoke('set_app_initialized');
    appIniciada = true;
    console.warn('[Welcome] set_app_initialized OK; emitiendo welcome-complete');
    bridge.emit('catalog-updated', { timestamp: Date.now() });
    bridge.emit('data-updated', { timestamp: Date.now() });
    bridge.emit('welcome-complete');
  }

  async function solicitarPermisoNotificaciones() {
    if (!/Android/i.test(navigator.userAgent)) return;
    // Solo pedir una vez por instalación (evita diálogos repetidos raros)
    if (localStorage.getItem('stp_notif_permiso_pedido')) return;
    localStorage.setItem('stp_notif_permiso_pedido', '1');
    try { await bridge.invoke('gd_request_notification_permission'); } catch (e) { console.error('Permiso notificaciones:', e); }
  }

  /**
   * "Empezar de cero" implica empezar SIN nube. Si el usuario pasó antes por
   * Drive o Cloudflare, quedó con la cuenta de Google enlazada y su archivo .db
   * como activo: sin esto, la base nueva se seguía subiendo al namespace de la
   * cuenta anterior.
   */
  async function desvincularSiHaceFalta() {
    const tieneSesion = !!localStorage.getItem('schooltracker-google-drive-settings');
    const tieneCuenta = !!getCurrentEmail();
    let tieneConfig = false;
    try { tieneConfig = !!(await bridge.invoke<any>('d1_get_config'))?.schoolKey; } catch {}
    if (!tieneSesion && !tieneCuenta && !tieneConfig) return;

    // Parar todo lo que pudiera seguir subiendo datos a la nube vieja.
    try { const { syncService } = await import('../lib/syncService'); await syncService.stopPeriodicSync(); } catch {}
    try { const { stopWsSync } = await import('../lib/wsSyncService'); stopWsSync(); } catch {}
    try { const { driveSyncService } = await import('../lib/driveSyncService'); driveSyncService.stopPeriodicSync(); } catch {}

    // Quitar tokens de Drive y el marcador de cuenta actual del localStorage.
    localStorage.removeItem('schooltracker-google-drive-settings');
    localStorage.removeItem('stp_current_account');

    // Quitar el marcador de cuenta activa en disco, limpiar d1_config y volver
    // a abrir `school.db` (el archivo por cuenta queda intacto, no se borra).
    try { await bridge.invoke('desvincular_cuenta'); } catch (e) { console.warn('[Wizard] desvinculación falló:', e); }
    console.log('[Wizard] cuenta desvinculada: base limpia, sin nube');
  }

  async function handleWizardComplete() {
    sincronizarToggles();
    if (inputAnos.length === 0 || inputColegios.length === 0 || inputGrados.length === 0 ||
        inputSecciones.length === 0 || inputAsignaturas.length === 0) {
      errorMsg = t('welcome.wizard.minimoElementos');
      return;
    }
    loading = true;
    errorMsg = '';
    try {
      if (!preserveCloudSetup) await desvincularSiHaceFalta();
      // El sistema anexa " grado" a lo que el usuario escriba en Grados
      // (p. ej. "1er" -> "1er grado"), salvo que ya lo incluya.
      const grados = inputGrados.map((g) => {
        const t = g.nombre.trim();
        return { nombre: /grado\s*$/i.test(t) ? t : t + ' grado', cualitativo: g.cualitativo };
      });
      const asignaturas = inputAsignaturas.map((a) => ({ nombre: a.nombre.trim(), cualitativo: a.cualitativo }));
      await bridge.invoke('seed_selected_data', {
        selections: {
          anos: inputAnos.map((a) => a.trim()),
          // El tipo del colegio lo decide la lógica de los toggles: si hay
          // algún grado de Secundaria marcado, el colegio es Secundaria.
          colegios: inputColegios.map((c) => ({ ...c, tipo: tipoDesdeGrados })),
          grados,
          secciones: inputSecciones.map((s) => s.trim()),
          asignaturas,
        }
      });
      await entrarALaApp();
      preserveCloudSetup = false;
      setTimeout(() => { solicitarPermisoNotificaciones(); }, 1800);
    } catch (e: any) {
      errorMsg = t('welcome.wizard.errorGuardando', { msg: e?.message || String(e) });
    }
    loading = false;
  }

  function nextStep() { if (step < steps.length) step++; }
  function prevStep() { if (step > 1) step--; }

  /** Valida el paso actual. `currentItems()` ya refleja los toggles de grados
   *  y secciones, así que no hace falta un caso especial por paso. */
  function puedeAvanzar(): boolean {
    return currentItems().length > 0;
  }

  type StepKey = 'anos' | 'colegios' | 'grados' | 'secciones' | 'asignaturas';
  function stepKey(): StepKey {
    return steps[step - 1].key as StepKey;
  }
  function stepLabel(): string {
    const map: Record<StepKey, string> = {
      anos: 'años lectivos', colegios: 'colegios', grados: 'grados',
      secciones: 'secciones', asignaturas: 'asignaturas',
    };
    return map[stepKey()];
  }
  function inputPlaceholder(): string {
    const map: Record<StepKey, string> = {
      anos: 'Ej: 2026', colegios: 'Ej: Colegio Central',
      grados: 'Ej: 1er (se agrega "grado")', secciones: 'Ej: A',
      asignaturas: 'Ej: Matemáticas',
    };
    return map[stepKey()];
  }
  /**
   * Días que se ofrecen en el asistente: LUNES a VIERNES.
   * Sábado y domingo se quitaron del catálogo (decisión del usuario: el colegio
   * es de entre semana). El tipo `DiasClase` los mantiene porque así está la
   * tabla en la base, pero quedan siempre en false.
   */
  const diasKeys: (keyof DiasClase)[] = ['lunes', 'martes', 'miercoles', 'jueves', 'viernes'];
  function defaultDias(): DiasClase {
    return { lunes: true, martes: true, miercoles: true, jueves: true, viernes: true, sabado: false, domingo: false };
  }
  function diaShort(k: keyof DiasClase): string {
    // El asistente solo ofrece L-V, pero `DiasClase` conserva sábado y domingo
    // porque así vienen en la BD; el mapa los cubre para no dejar el índice sin tipo.
    const CORTO: Partial<Record<keyof DiasClase, string>> = {
      lunes: 'L', martes: 'M', miercoles: 'X', jueves: 'J', viernes: 'V', sabado: 'S', domingo: 'D',
    };
    return CORTO[k] || '';
  }
  /** Forzar finde en false: el asistente ya no los ofrece. */
  function soloEntreSemana(d: DiasClase): DiasClase {
    return { ...d, sabado: false, domingo: false };
  }
  function currentItems(): (string | GradItem | ColegioItem)[] {
    const k = stepKey();
    if (k === 'anos') return inputAnos;
    if (k === 'colegios') return inputColegios;
    if (k === 'asignaturas') return asignaturasElegidas();
    // Grados y secciones salen de los toggles. Se derivan SIN mutar estado:
    // `sincronizarToggles()` solo se invoca al finalizar, para no tener efectos
    // secundarios dentro de una función que el markup llama en cada render.
    if (k === 'grados') return gradosMarcados.map(nombre => ({
      nombre, cualitativo: nombre === '1er grado' || nombre === '2do grado',
    }));
    return [...seccionesMarcadas];
  }
  function setItems(arr: string[]) {
    const k = stepKey();
    if (k === 'anos') inputAnos = arr;
    else if (k === 'secciones') inputSecciones = arr;
  }
  function chipLabel(item: string | GradItem | ColegioItem): string {
    return typeof item === 'string' ? item : item.nombre;
  }
  function addCurrentItem() {
    const v = currentInput.trim();
    if (!v) return;
    const k = stepKey();
    // Grados y secciones son catálogos con toggles: no se escriben a mano.
    if (k === 'asignaturas') {
      // Si el texto coincide con una del catálogo, se marca ese toggle en
      // lugar de crear una materia nueva duplicada.
      const delCatalogo = ASIGNATURAS_CATALOGO.find(
        a => a.nombre.toLowerCase() === v.toLowerCase()
      );
      if (delCatalogo) {
        if (!asignaturasCatalogo.includes(delCatalogo.nombre)) {
          asignaturasCatalogo = [...asignaturasCatalogo, delCatalogo.nombre];
        }
      } else if (!asignaturasPropias.some((a) => a.nombre.toLowerCase() === v.toLowerCase())) {
        asignaturasPropias = [...asignaturasPropias, { nombre: v, cualitativo: false }];
      }
    } else if (k === 'colegios') {
      if (!inputColegios.some((c) => c.nombre.toLowerCase() === v.toLowerCase())) {
        // El tipo lo deducen los toggles de grados (ver `tipoDesdeGrados`), así
        // que aquí no se fuerza nada. Tampoco se auto-agrean grados: si se
        // hicieran aquí pisarían lo que el usuario marcó a mano.
        inputColegios = [...inputColegios, { nombre: v, tipo: 'Primaria', dias: soloEntreSemana(defaultDias()), asignaturas: [] }];
      }
    } else {
      const items = [...(currentItems() as string[])];
      if (!items.some((x) => x.toLowerCase() === v.toLowerCase())) items.push(v);
      setItems(items);
    }
    currentInput = '';
  }
  function removeItem(i: number) {
    const k = stepKey();
    // Asignaturas: el índice corresponde al catálogo marcado + las propias.
    if (k === 'asignaturas') {
      const delCatalogo = ASIGNATURAS_CATALOGO
        .filter(a => asignaturasCatalogo.includes(a.nombre))
        .map(a => a.nombre);
      if (i < delCatalogo.length) {
        asignaturasCatalogo = asignaturasCatalogo.filter(a => a !== delCatalogo[i]);
      } else {
        asignaturasPropias = asignaturasPropias.filter((_, idx) => idx !== i - delCatalogo.length);
      }
      return;
    }
    if (k === 'colegios') { inputColegios = inputColegios.filter((_, idx) => idx !== i); return; }
    if (k === 'grados' || k === 'secciones') return;  // solo toggles
    setItems((currentItems() as string[]).filter((_, idx) => idx !== i));
  }
  function toggleDia(ci: number, dk: keyof DiasClase) {
    if (dk === 'sabado' || dk === 'domingo') return;  // fuera del catálogo
    inputColegios = inputColegios.map((c, idx) => {
      if (idx !== ci) return c;
      const dias = { ...c.dias, [dk]: !c.dias[dk] };
      return { ...c, dias };
    });
  }
  function toggleAsignaturaColegio(ci: number, nombre: string) {
    inputColegios = inputColegios.map((c, idx) => {
      if (idx !== ci) return c;
      const has = c.asignaturas.includes(nombre);
      const asignaturas = has ? c.asignaturas.filter((n) => n !== nombre) : [...c.asignaturas, nombre];
      return { ...c, asignaturas };
    });
  }

  function getResumenItems() {
    // Grados y secciones salen de los TOGGLES, no del array de entrada: ese
    // array solo se llena en `sincronizarToggles()` al finalizar.
    const gradosResumen = gradosMarcados.map((g) => {
      const t = g.trim();
      return /grado\s*$/i.test(t) ? t : t + ' grado';
    });
    return [
      { label: t('welcome.wizard.stepAnios'), items: inputAnos.join(', '), icon: 'calendar' },
      { label: t('welcome.wizard.stepGrados'), items: gradosResumen.join(', '), icon: 'chart' },
      { label: t('welcome.wizard.stepSecciones'), items: seccionesMarcadas.join(', '), icon: 'users' },
      { label: t('welcome.wizard.stepColegios'), items: inputColegios.map((c) => c.nombre).join(', '), icon: 'school' },
      { label: t('welcome.wizard.stepAsignaturas'), items: asignaturasElegidas().map((a) => a.nombre).join(', '), icon: 'book' },
    ];
  }

  // Suscripción al progreso de descarga (todas las plataformas)
  onMount(() => {
    // Enlace profundo (schooltracker://conectar?key=...): la app se abrio con
    // la nube ya configurada. App.svelte ya guardo la config; aqui se restaura
    // la base desde la nube (mismo camino que "Recover from the cloud").
    const onDeepLink = () => {
      void (async () => {
        try {
          await detectarCredencialNube();
          await continuarConNubeGuardada();
        } catch (e) {
          console.warn("[Welcome] deep link fallo:", e);
        }
      })();
    };
    window.addEventListener("schooltracker:deep-link", onDeepLink);
    syncManager.subscribe((s) => { downloadProgress = s.downloadProgress ?? null; });
    void detectarBaseConDatos();
    // ¿Hay credencial de nube ya guardada? Si la hay, aparece la vía de entrada
    // SIN Google. Es una llamada a un comando local y otra a localStorage: no
    // toca la red, así que no retrasa el primer render.
    void detectarCredencialNube();
    // Pide el permiso de notificaciones (Android 13+) al entrar al Welcome.
    setTimeout(() => { void solicitarPermisoNotificaciones(); }, 800);
    return () => window.removeEventListener("schooltracker:deep-link", onDeepLink);
  });
</script>

<!--
  Snippet de icono: SVG inline de trazo (nunca emoji).
  `currentColor` + `fill="none"` + `stroke-width="1.7"`, 24-28px.
-->
{#snippet icon(name: string, size = 24)}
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
    focusable="false">{@html ICONS[name] ?? ''}</svg>
{/snippet}

<div class="welcome-page">
  <!--
    Sin orbes ni degradados: el fondo es PLANO (`--bg-primary`). La profundidad
    viene de superficies translúcidas (`--blur`), no de gradientes.
  -->
  <!-- Selector de idioma flotante. Va ACÁ (hijo directo de `.welcome-page`)
       y no dentro de cada vista: así está en la portada, en el asistente y en
       la pantalla de nube, y también en Android (antes el
       `{#if !isAndroidMobile}` lo escondía justo en el primer arranque).
       `position: fixed` lo mantiene anclado aunque la vista haga scroll; el
       popover se cierra al tocar afuera o con Escape. -->
  <LanguagePicker flotante />
  <!-- La vista de nube se decide con `viewNube`, pero la portada manda por
       `view`. Sin `!viewNube` acá, la tarjeta de la nube ponía `viewNube = true`
       y seguía renderizando la portada (el click parecía no hacer nada). -->
  {#if view === 'landing' && !viewNube}
    {#if !introSeen}
      <!-- First run: the interactive tour replaces the landing cards until
           the user finishes or skips it. -->
      <WelcomeIntro onFinish={finishIntro} />
    {:else}
    <div class="welcome-container" class:android={isAndroidMobile}>
      <div class="welcome-brand">
        {#if isAndroidMobile}
          <div class="welcome-brand-row">
            <div class="welcome-logo-wrap welcome-logo-wrap-sm">
              <img class="welcome-logo welcome-logo-sm" src={appIcon} alt="School Tracker" draggable="false" />
            </div>
            <div class="welcome-brand-text">
              <h1 class="welcome-title welcome-title-sm">{t("welcome.appTitle")}</h1>
              <p class="welcome-subtitle">{t("welcome.subtitle")}</p>
            </div>
          </div>
        {:else}
          <div class="welcome-logo-wrap">
            <img class="welcome-logo" src={appIcon} alt="School Tracker" draggable="false" />
          </div>
          <h1 class="welcome-title">{t("welcome.appTitle")}</h1>
          <p class="welcome-subtitle">{t("welcome.subtitle")}</p>
        {/if}
      </div>
      <div class="welcome-cards" class:android={isAndroidMobile}>
        <!--
          1. CLOUDFLARE — servicio propio, sin Google.

          Antes la nube no tenía entrada propia: solo era un fallback dentro del
          flujo de Drive. Eso mezclaba dos servicios independientes y hacía que
          un problema de uno pareciera del otro. Ahora la tarjeta abre una vista
          con las cuatro vías para llegar al namespace:

            · credencial ya guardada → restaurar directo (un toque)
            · Google en el navegador → la clave llega sola (automático)
            · archivo .key          → equipo nuevo, sin Google
            · pegar la clave a mano → si no tenés el archivo

          En las cuatro, la `schoolKey` es la credencial. Google no aparece.
        -->
        <button class="welcome-card card-nube" class:android={isAndroidMobile} onclick={() => { viewNube = true; errorMsg = ''; }} disabled={loading}>
          <div class="welcome-card-icon">{@html iconoCloudflare(26)}</div>
          <div class="welcome-card-body">
            <h3>{t('welcome.cardNube.title')}</h3>
            <p>{t('welcome.cardNube.desc')}</p>
            <span class="welcome-card-tags">
              {#if credencialNube}
                <span class="welcome-tag">{t('welcome.cardNube.tagGuardada')}</span>
              {/if}
              <span class="welcome-tag">{t('welcome.cardNube.tagSinGoogle')}</span>
            </span>
          </div>
          <div class="welcome-card-arrow">{@render icon('chevronRight', 18)}</div>
        </button>

        <!-- 2. Google Drive: respaldo de archivo. Servicio aparte de la nube. -->

        <button class="welcome-card card-drive" class:android={isAndroidMobile} onclick={() => handleDriveLogin()} disabled={loading}>
          <div class="welcome-card-icon">{@html iconoDrive(26)}</div>
          <div class="welcome-card-body">
            <h3>{t("welcome.cardGoogle.title")}</h3>
            <p>{t("welcome.cardGoogle.desc")}</p>
            <span class="welcome-card-tags"><span class="welcome-tag">{t("welcome.cardGoogle.tag1")}</span><span class="welcome-tag">{t("welcome.cardGoogle.tag2")}</span></span>
          </div>
          <div class="welcome-card-arrow">{@render icon('chevronRight', 18)}</div>
        </button>

        <!-- 3. Base limpia con asistente de instalación -->
        <button class="welcome-card card-wizard" class:android={isAndroidMobile} onclick={goToWizard} disabled={loading}>
          <div class="welcome-card-icon">{@render icon('sparkle', 26)}</div>
          <div class="welcome-card-body">
            <h3>{t("welcome.cardWizard.title")}</h3>
            <p>{t("welcome.cardWizard.desc")}</p>
            <span class="welcome-card-tags"><span class="welcome-tag">{t("welcome.cardWizard.tag1")}</span><span class="welcome-tag">{t("welcome.cardWizard.tag2")}</span></span>
          </div>
          <div class="welcome-card-arrow">{@render icon('chevronRight', 18)}</div>
        </button>

      </div>
      {#if errorMsg}
        <div class="welcome-error">{errorMsg}</div>
      {/if}
      {#if errorMsgTecnico}
        <details class="welcome-error-detalle">
          <summary>Detalle técnico</summary>
          <pre>{errorMsgTecnico}</pre>
        </details>
      {/if}
      <!-- Aviso de base traspasada: hay datos de otro maestro en esta máquina. -->
      {#if baseConDatosAjenos}
        <div class="welcome-notice">
          <div class="welcome-notice-icon">{@render icon('warning', 22)}</div>
          <div class="welcome-card-body">
            <h3>{t('welcome.limpiar.titulo')}</h3>
            <p>{t('welcome.limpiar.aviso', { n: estudiantesEnBase })}</p>
            <div class="welcome-notice-actions">
              <button class="btn-secondary" onclick={limpiarParaNuevoMaestro} disabled={limpiando}>
                {@render icon('broom', 16)}
                {t('welcome.limpiar.btn')}
              </button>
            </div>
          </div>
        </div>
      {/if}
      <!-- Selector de navegador del login. Tiene que estar AQUÍ y no solo en
           Ajustes: el login arranca en esta pantalla, así que un usuario a quien
           Windows le abre Edge no tiene forma de cambiarlo si la única entrada
           está más adentro. Se compacta en una línea para no competir con las
           tarjetas de entrada. -->
      <!-- Secondary controls share one row so the replay entry does not push
           the browser picker below the fold on 768px tall desktops. -->
      <div class="welcome-secondary">
        {#if !isAndroidMobile}
          <BrowserPicker compacto />
        {/if}
        <button class="welcome-link" onclick={replayIntro}>
          <svg viewBox="0 0 24 24" width="12" height="12" fill="currentColor" aria-hidden="true"><path d="M8 5.2v13.6c0 .5.55.8.97.55l10.5-6.8a.65.65 0 0 0 0-1.1L8.97 4.65A.65.65 0 0 0 8 5.2z"/></svg>
          {t('intro.replay')}
        </button>
      </div>
      {#if driveSinRespaldo}
        <!-- El respaldo de Drive no sirvió. Las otras dos opciones siguen
             accesibles desde la portada, así que solo alcanza con volver. -->
        <button class="welcome-link" onclick={() => { driveSinRespaldo = false; errorMsg = ''; }}>{t("welcome.wizard.volver")}</button>
      {/if}
    </div>
    {/if}

  {:else if viewNube}
    <!--
      Vista de CLOUDFLARE. Deliberadamente aparte de la de Drive: son dos
      servicios sin relación, con credenciales distintas y modos de falla
      distintos. Mezclarlos hacía que un Drive vacío pareciera "la nube no
      funciona" y empujara a un login con Google innecesario.
    -->
    <div class="welcome-container wizard-container">
      <button class="welcome-back" onclick={() => { viewNube = false; errorMsg = ''; }}>{t("welcome.wizard.volverBoton")}</button>

      <div class="welcome-hero">
        <div class="welcome-hero-icon">{@html iconoCloudflare(28)}</div>
        <h1 class="welcome-title">{t('welcome.nube.vistaTitulo')}</h1>
        <p class="welcome-subtitle">{t('welcome.nube.vistaSubtitulo')}</p>
      </div>

      {#if errorMsg}<div class="welcome-error">{errorMsg}</div>{/if}
      {#if errorMsgTecnico}
        <details class="welcome-error-detalle">
          <summary>Detalle técnico</summary>
          <pre>{errorMsgTecnico}</pre>
        </details>
      {/if}

      {#if codigosNuevos}
        <!--
          Los códigos se muestran UNA sola vez: en el Worker solo queda el
          SHA-256. Si el usuario cierra esta pantalla sin guardarlos, la única
          copia es la clave que ya quedó configurada en este equipo.
        -->
        <div class="welcome-panel">
          <h3 class="welcome-panel-title">{t('welcome.nube.codigosTitulo')}</h3>
          <p class="welcome-panel-desc">{t('welcome.nube.codigosDesc')}</p>
          <div class="welcome-clave">{codigosNuevos.schoolKey}</div>
          <div class="welcome-codigos">
            {#each codigosNuevos.codigos as c}
              <div class="welcome-codigo">{c}</div>
            {/each}
          </div>
          <div class="welcome-codigos-acciones">
            <button class="btn-secundario" type="button" onclick={copiarCodigos}>
              {t('welcome.nube.codigosCopiar')}
            </button>
            <button class="btn-secundario" type="button" onclick={descargarCodigos}>
              {t('welcome.nube.codigosDescargar')}
            </button>
          </div>
          <button class="btn-primary" type="button" onclick={terminarAlta} disabled={loading}>
            {t('welcome.nube.codigosListo')}
          </button>
        </div>
      {:else}

      <!-- Credencial ya guardada en este equipo -->
      {#if credencialNube}
        <div class="welcome-notice welcome-notice-ok">
          <div class="welcome-notice-icon">{@render icon('check', 22)}</div>
          <div class="welcome-card-body">
            <h3>{t('welcome.nube.tieneClave')}</h3>
            <p>{credencialNube.email || t('welcome.nube.sinEmailGuardado')}</p>
          </div>
        </div>
        <button class="welcome-card card-nube" class:android={isAndroidMobile} onclick={() => continuarConNubeGuardada()} disabled={loading}>
          <div class="welcome-card-icon">{@html iconoCloudflare(26)}</div>
          <div class="welcome-card-body">
            <h3>{t('welcome.nube.restaurar')}</h3>
            <p>{t('welcome.nube.restaurarDesc')}</p>
          </div>
          <div class="welcome-card-arrow">{@render icon('chevronRight', 18)}</div>
        </button>
      {/if}

      <!-- Formulario de Correo y Contrasena (Login / Registro) -->
      <div class="welcome-panel auth-panel">
        <div class="auth-tabs" role="tablist">
          <button
            type="button"
            role="tab"
            aria-selected={nubeAuthTab === 'login'}
            class="auth-tab"
            class:active={nubeAuthTab === 'login'}
            onclick={() => { nubeAuthTab = 'login'; errorMsg = ''; }}
          >
            {t('welcome.nube.tabLogin')}
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={nubeAuthTab === 'register'}
            class="auth-tab"
            class:active={nubeAuthTab === 'register'}
            onclick={() => { nubeAuthTab = 'register'; errorMsg = ''; }}
          >
            {t('welcome.nube.tabRegister')}
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={nubeAuthTab === 'forgot'}
            class="auth-tab"
            class:active={nubeAuthTab === 'forgot'}
            onclick={() => { nubeAuthTab = 'forgot'; errorMsg = ''; }}
          >
            {t('welcome.nube.tabForgot')}
          </button>
        </div>

        <form class="auth-form" onsubmit={(e) => { e.preventDefault(); handleCloudEmailAuth(); }}>
          <div class="auth-field">
            <label class="auth-label" for="cloud-email">{t('welcome.nube.email')}</label>
            <input
              id="cloud-email"
              class="wizard-input auth-input"
              type="email"
              placeholder={t('welcome.nube.emailPh')}
              autocomplete="email"
              bind:value={authEmail}
              disabled={loading}
              required
            />
          </div>

          {#if nubeAuthTab === 'forgot'}
            <!-- Sub-selector de método de recuperación -->
            <div class="recovery-mode-chips">
              <button
                type="button"
                class="recovery-chip"
                class:active={authRecoveryMode === 'otp'}
                onclick={() => { authRecoveryMode = 'otp'; errorMsg = ''; }}
              >
                {t('welcome.nube.recuperarMetodoOtp')}
              </button>
              <button
                type="button"
                class="recovery-chip"
                class:active={authRecoveryMode === 'code'}
                onclick={() => { authRecoveryMode = 'code'; errorMsg = ''; }}
              >
                {t('welcome.nube.recuperarMetodoCodigo')}
              </button>
            </div>

            {#if authRecoveryMode === 'otp'}
              <div class="auth-field">
                <label class="auth-label" for="cloud-otp-input">{t('welcome.nube.otpLabel')}</label>
                <div class="otp-input-wrapper">
                  <input
                    id="cloud-otp-input"
                    class="wizard-input auth-input"
                    type="text"
                    inputmode="numeric"
                    maxlength="6"
                    placeholder={t('welcome.nube.otpPh')}
                    autocomplete="one-time-code"
                    bind:value={authOtpCode}
                    disabled={loading}
                    required
                  />
                  <button
                    type="button"
                    class="otp-send-btn"
                    onclick={handleSendOtp}
                    disabled={otpEnviando || otpCooldown > 0 || loading}
                  >
                    {#if otpCooldown > 0}
                      {t('welcome.nube.reintentarEn', { s: otpCooldown })}
                    {:else if otpEnviando}
                      ...
                    {:else}
                      {t('welcome.nube.enviarCodigoBtn')}
                    {/if}
                  </button>
                </div>
              </div>
            {:else}
              <div class="auth-field">
                <label class="auth-label" for="cloud-reset-code">{t('welcome.nube.codigoTitulo')}</label>
                <input
                  id="cloud-reset-code"
                  class="wizard-input auth-input"
                  type="text"
                  placeholder="ST-XXXX-XXXX-XXXX"
                  autocomplete="off"
                  autocapitalize="characters"
                  spellcheck="false"
                  bind:value={authResetCode}
                  disabled={loading}
                  required
                />
              </div>
            {/if}
          {/if}

          <div class="auth-field">
            <label class="auth-label" for="cloud-pass">
              {nubeAuthTab === 'forgot' ? t('welcome.nube.newPassword') : t('welcome.nube.password')}
            </label>
            <div class="auth-pass-wrapper">
              <input
                id="cloud-pass"
                class="wizard-input auth-input"
                type={showPassword ? 'text' : 'password'}
                placeholder={nubeAuthTab === 'forgot' ? t('welcome.nube.newPasswordPh') : t('welcome.nube.passwordPh')}
                autocomplete={nubeAuthTab === 'login' ? 'current-password' : 'new-password'}
                bind:value={authPassword}
                disabled={loading}
                required
              />
              <button
                type="button"
                class="auth-pass-toggle"
                onclick={() => { showPassword = !showPassword; }}
                title={showPassword ? 'Ocultar' : 'Mostrar'}
                aria-label={showPassword ? 'Ocultar contrasena' : 'Mostrar contrasena'}
              >
                {#if showPassword}
                  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24"/>
                    <line x1="1" y1="1" x2="23" y2="23"/>
                  </svg>
                {:else}
                  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/>
                    <circle cx="12" cy="12" r="3"/>
                  </svg>
                {/if}
              </button>
            </div>
          </div>

          {#if nubeAuthTab === 'register'}
            <div class="auth-field">
              <label class="auth-label" for="cloud-pass-confirm">{t('welcome.nube.confirmPassword')}</label>
              <input
                id="cloud-pass-confirm"
                class="wizard-input auth-input"
                type={showPassword ? 'text' : 'password'}
                placeholder={t('welcome.nube.confirmPassword')}
                autocomplete="new-password"
                bind:value={authPasswordConfirm}
                disabled={loading}
                required
              />
            </div>
          {/if}

          <button class="btn-primary auth-submit" type="submit" disabled={loading}>
            {#if nubeAuthTab === 'login'}
              {t('welcome.nube.btnEntrar')}
            {:else if nubeAuthTab === 'register'}
              {t('welcome.nube.btnRegistrar')}
            {:else}
              {t('welcome.nube.btnRestablecer')}
            {/if}
          </button>

          {#if nubeAuthTab === 'login'}
            <button
              type="button"
              class="auth-forgot-link"
              onclick={() => { nubeAuthTab = 'forgot'; errorMsg = ''; }}
            >
              {t('welcome.nube.olvidoBtn')}
            </button>
          {/if}
        </form>
      </div><!-- Opciones Avanzadas (archivo .key, recuperacion con codigo, creacion rapida) -->
      <div class="welcome-advanced-section">
        <button
          type="button"
          class="welcome-advanced-toggle"
          onclick={() => { showOpcionesAvanzadas = !showOpcionesAvanzadas; }}
        >
          <span>{t('welcome.nube.opcionesAvanzadas')}</span>
          <span class="advanced-arrow" class:open={showOpcionesAvanzadas}>
            {@render icon('chevronRight', 16)}
          </span>
        </button>

        {#if showOpcionesAvanzadas}
          <div class="advanced-content">
            <button class="welcome-card card-drive" class:android={isAndroidMobile} onclick={crearNube} disabled={loading}>
              <div class="welcome-card-icon">{@html iconoCloudflare(26)}</div>
              <div class="welcome-card-body">
                <h3>{t('welcome.nube.nuevaTitulo')}</h3>
                <p>{t('welcome.nube.nuevaDesc')}</p>
              </div>
              <div class="welcome-card-arrow">{@render icon('chevronRight', 18)}</div>
            </button>

            <button class="welcome-card card-key" class:android={isAndroidMobile}
              onclick={async () => {
                const actual = await bridge.invoke<any>('d1_get_config').catch(() => null);
                const ok = await importarKeyDesdeArchivo({ actual: actual?.schoolKey ? { workerUrl: actual.workerUrl, schoolKey: actual.schoolKey } : null });
                if (!ok) return;
                await detectarCredencialNube();
                viewNube = false;
                await continuarConNubeGuardada();
              }}
              disabled={loading}>
              <div class="welcome-card-icon">{@render icon('key', 26)}</div>
              <div class="welcome-card-body">
                <h3>{t('welcome.nube.importarKey')}</h3>
                <p>{t('welcome.nube.importarKeyDesc')}</p>
              </div>
              <div class="welcome-card-arrow">{@render icon('chevronRight', 18)}</div>
            </button>

            <div class="welcome-panel">
              <h3 class="welcome-panel-title">{t('welcome.nube.codigoTitulo')}</h3>
              <p class="welcome-panel-desc">{t('welcome.nube.codigoDesc')}</p>
              <input
                class="wizard-input"
                placeholder="ST-XXXX-XXXX-XXXX"
                autocomplete="off"
                autocapitalize="characters"
                spellcheck="false"
                bind:value={codigoRecuperacion} />
              <button class="btn-primary" onclick={recuperarCodigo} disabled={loading}>
                {t('welcome.nube.codigoBoton')}
              </button>
            </div>

            <div class="welcome-panel">
              <h3 class="welcome-panel-title">{t('welcome.nube.manualTitulo')}</h3>
              <p class="welcome-panel-desc">{t('welcome.nube.manualDesc')}</p>
              <input
                class="wizard-input"
                placeholder={t('welcome.nube.manualPhClave')}
                bind:value={keyManual} />
              <input
                class="wizard-input"
                placeholder={t('welcome.nube.manualPhWorker')}
                bind:value={workerManual} />
              <button class="btn-primary" onclick={conectarDesdeViewNube} disabled={loading}>
                {t('welcome.nube.manualBoton')}
              </button>
            </div>
          </div>
        {/if}
      </div>      {/if}
    </div>

  {:else if view === 'wizard'}
    <div class="welcome-container wizard-container">
      <button class="welcome-back" onclick={() => { view = 'landing'; errorMsg = ''; step = 1; }}>{t("welcome.wizard.volverBoton")}</button>
      <div class="wizard-progress">
        {#each steps as s, i}
          <div class="wizard-step-dot" class:active={i + 1 === step} class:done={i + 1 < step}>
            {@render icon(s.icon, 18)}
          </div>
          {#if i < steps.length - 1}
            <div class="wizard-step-line" class:done={i + 1 < step}></div>
          {/if}
        {/each}
      </div>
      <div class="wizard-step-label">{@render icon(steps[step - 1].icon, 16)} <span>{steps[step - 1].title}</span></div>

      {#if step === steps.length}
        <div class="wizard-resumen">
          {#each getResumenItems() as item}
            <div class="resumen-row">
              <span class="resumen-icon">{@render icon(item.icon, 18)}</span>
              <div class="resumen-body">
                <span class="resumen-label">{item.label}</span>
                <span class="resumen-value">{item.items || 'Ninguno'}</span>
              </div>
            </div>
          {/each}
          <div class="resumen-row resumen-row-final">
            <span class="resumen-icon">{@render icon('school', 18)}</span>
            <div class="resumen-body">
              <span class="resumen-label">{t("welcome.wizard.tipo")}</span>
              <span class="resumen-value">{tipoDesdeGrados} · {cantidadPrimaria} primaria / {cantidadSecundaria} secundaria</span>
            </div>
          </div>
          <p class="resumen-nota">
            Los cortes evaluativos y la configuración de calificaciones se incluirán automáticamente.
          </p>
        </div>
      {:else}
        <div class="wizard-items">
          {#if stepKey() === 'grados'}
            <!-- GRADOS: catálogo precargado con toggles (sin checkboxes) -->
            <div class="wizard-tipo-row">
              <span class="wizard-tipo-label">Tipo:</span>
              <div class="wizard-tipo-segmented">
                <button class="wizard-tipo-btn" class:active={tipoDesdeGrados === 'Primaria'} onclick={() => { gradosMarcados = gradosPrimaria; }}>{@render icon('school', 15)} {t("welcome.wizard.primaria")}</button>
                <button class="wizard-tipo-btn" class:active={tipoDesdeGrados === 'Secundaria'} onclick={() => { gradosMarcados = gradosSecundaria; }}>{@render icon('school', 15)} {t("welcome.wizard.secundaria")}</button>
              </div>
            </div>
            <p class="wizard-hint">
              {t("welcome.wizard.hintGrados")}
            </p>

            {#each ['Primaria', 'Secundaria'] as nivel}
              {@const lista = GRADOS_CATALOGO.filter(g => g.nivel === nivel)}
              {@const marcadosDelNivel = lista.filter(g => gradosMarcados.includes(g.nombre)).length}
              <div class="wizard-grupo-head">
                <span class="wizard-grupo-titulo" class:secundaria={nivel === 'Secundaria'}>
                  {@render icon('school', 15)} <span>{nivel === 'Primaria' ? t('welcome.wizard.primaria') : t('welcome.wizard.secundaria')}</span>
                </span>
                <span class="wizard-grupo-cont">{marcadosDelNivel}/{lista.length}</span>
                <button class="wizard-grupo-all" class:active={marcadosDelNivel === lista.length} onclick={() => toggleTodosGrados(nivel as 'Primaria' | 'Secundaria')}>
                  {marcadosDelNivel === lista.length ? 'Quitar todos' : 'Todos'}
                </button>
              </div>
              <div class="wizard-toggle-grid">
                {#each lista as g (g.nombre)}
                  <button class="wizard-toggle-card" class:active={gradosMarcados.includes(g.nombre)} onclick={() => toggleGrado(g.nombre)}>
                    <span class="wizard-toggle-check">{#if gradosMarcados.includes(g.nombre)}{@render icon('check', 12)}{/if}</span>
                    <span class="wizard-toggle-name">{g.nombre}</span>
                  </button>
                {/each}
              </div>
            {/each}
          {:else if stepKey() === 'secciones'}
            <!-- SECCIONES: catálogo precargado con toggles -->
            <div class="wizard-grupo-head">
              <span class="wizard-grupo-titulo">{@render icon('users', 15)} <span>Secciones</span></span>
              <span class="wizard-grupo-cont">{seccionesMarcadas.length}/{SECCIONES_CATALOGO.length}</span>
              <button class="wizard-grupo-all" class:active={seccionesMarcadas.length === SECCIONES_CATALOGO.length} onclick={toggleTodasSecciones}>
                {seccionesMarcadas.length === SECCIONES_CATALOGO.length ? 'Quitar todas' : 'Todas'}
              </button>
            </div>
            <p class="wizard-hint">{t("welcome.wizard.hintSecciones")}</p>
            <div class="wizard-toggle-grid secciones">
            {#each SECCIONES_CATALOGO as s (s)}
              <button class="wizard-toggle-card seccion" class:active={seccionesMarcadas.includes(s)} onclick={() => toggleSeccion(s)} title={t("welcome.wizard.seccionTitle", { s })}>
                <span class="wizard-toggle-check">{#if seccionesMarcadas.includes(s)}{@render icon('check', 12)}{/if}</span>
                <span class="wizard-toggle-name">{s}</span>
              </button>
            {/each}
            </div>

          {:else if stepKey() === 'colegios'}
            <div class="wizard-hint">
              {#if tipoDesdeGrados === 'Secundaria'}
                {t("welcome.wizard.tipoAplicara1")} <strong>{t("welcome.wizard.secundaria")}</strong> {t("welcome.wizard.tipoAplicara2")}
              {:else}
                {t("welcome.wizard.tipoAplicara1")} <strong>{t("welcome.wizard.primaria")}</strong> {t("welcome.wizard.tipoAplicara2")}
              {/if}
            </div>
            <div class="wizard-input-row">
              <input class="wizard-input" type="text" placeholder={t("welcome.wizard.phColegio")}
                bind:value={currentInput}
                onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addCurrentItem(); } }} />
              <button class="wizard-add-btn" onclick={addCurrentItem}>{t("welcome.wizard.agregar")}</button>
            </div>
            {#if inputColegios.length === 0}
              <p class="wizard-empty">{t("welcome.wizard.sinColegios")}</p>
            {:else}
              <div class="wizard-colegios">
                {#each inputColegios as col, ci}
                  <div class="wizard-colegio-card">
                    <div class="wizard-colegio-head">
                      <span class="wizard-colegio-name">{col.nombre}</span>
                      <span class="wizard-colegio-tipo-badge" class:secundaria={tipoDesdeGrados === 'Secundaria'}>
                        {tipoDesdeGrados === 'Primaria' ? 'Primaria' : 'Secundaria'}
                      </span>
                      <button class="wizard-chip-x" onclick={() => removeItem(ci)} aria-label="Eliminar">×</button>
                    </div>
                    <div class="wizard-colegio-label">{t("welcome.wizard.diasClases")}</div>
                    <div class="wizard-dias">
                      {#each diasKeys as dk}
                        <button class="wizard-dia" class:active={col.dias[dk]} onclick={() => toggleDia(ci, dk)}>{diaShort(dk)}</button>
                      {/each}
                    </div>
                    <div class="wizard-colegio-label">{t("welcome.wizard.asignaturasImparte")}</div>
                    <div class="wizard-asig">
                      {#each asignaturasElegidas() as a}
                        <button class="wizard-asig-chip" class:active={col.asignaturas.includes(a.nombre)} onclick={() => toggleAsignaturaColegio(ci, a.nombre)}>{a.nombre}</button>
                      {/each}
                    </div>
                  </div>
                {/each}
              </div>
            {/if}
          {:else if stepKey() === 'asignaturas'}
            <!-- ASIGNATURAS: catálogo precargado con toggles (sin checkboxes) -->
            <p class="wizard-hint">
              {t("welcome.wizard.hintAsignaturas")}
            </p>

            {#each [{ clave: false, titulo: t("welcome.wizard.grupoCuantitativas") }, { clave: true, titulo: t("welcome.wizard.grupoCualitativas") }] as grupo (grupo.titulo)}
              {@const lista = ASIGNATURAS_CATALOGO.filter(a => a.cualitativo === grupo.clave)}
              {@const marcadas = lista.filter(a => asignaturasCatalogo.includes(a.nombre)).length}
              <div class="wizard-grupo-head">
                <span class="wizard-grupo-titulo">{grupo.titulo}</span>
                <span class="wizard-grupo-cont">{marcadas}/{lista.length}</span>
                <button class="wizard-grupo-all" class:active={marcadas === lista.length} onclick={() => toggleTodasAsignaturas(grupo.clave)}>
                  {marcadas === lista.length ? 'Quitar todas' : 'Todas'}
                </button>
              </div>
              <div class="wizard-toggle-grid asignaturas">
                {#each lista as a (a.nombre)}
                  <button class="wizard-toggle-card" class:cual={a.cualitativo} class:active={asignaturasCatalogo.includes(a.nombre)}
                    onclick={() => toggleAsignaturaCatalogo(a.nombre)} title={a.nombre}>
                    <span class="wizard-toggle-check">{#if asignaturasCatalogo.includes(a.nombre)}{@render icon('check', 12)}{/if}</span>
                    <span class="wizard-toggle-name">{a.nombre}</span>
                  </button>
                {/each}
              </div>
            {/each}

            {#if asignaturasPropias.length > 0}
              <div class="wizard-grupo-head">
                <span class="wizard-grupo-titulo">{@render icon('pencil', 15)} <span>Agregadas por vos</span></span>
                <span class="wizard-grupo-cont">{asignaturasPropias.length}</span>
              </div>
              <div class="wizard-toggle-grid asignaturas">
                {#each asignaturasPropias as a, i (a.nombre)}
                  <button class="wizard-toggle-card activeown" onclick={() => asignaturasPropias = asignaturasPropias.filter((_, j) => j !== i)}>
                    <span class="wizard-toggle-check">{@render icon('check', 12)}</span>
                    <span class="wizard-toggle-name">{a.nombre}</span>
                    {#if a.cualitativo}<span class="wizard-asig-flag">C</span>{/if}
                  </button>
                {/each}
              </div>
            {/if}

            <div class="wizard-input-row" style="margin-top:0.9rem;">
              <input class="wizard-input" type="text" placeholder={t("welcome.wizard.phAsignatura")}
                bind:value={currentInput}
                onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addCurrentItem(); } }} />
              <button class="wizard-add-btn" onclick={addCurrentItem}>{t("welcome.wizard.agregar")}</button>
            </div>
          {:else}
            <div class="wizard-input-row">
              <input class="wizard-input" type="text" placeholder={inputPlaceholder()}
                bind:value={currentInput}
                onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addCurrentItem(); } }} />
              <button class="wizard-add-btn" onclick={addCurrentItem}>{t("welcome.wizard.agregar")}</button>
            </div>
            {#if currentItems().length === 0}
              <p class="wizard-empty">{t("welcome.wizard.sinItems", { item: stepLabel() })}</p>
            {:else}
              <div class="wizard-chips">
              {#each currentItems() as item, i}
                <div class="wizard-chip">
                  <span>{chipLabel(item)}</span>
                  <button class="wizard-chip-x" onclick={() => removeItem(i)} aria-label="Eliminar">×</button>
                </div>
              {/each}
              </div>
            {/if}
          {/if}
        </div>
      {/if}

      {#if errorMsg}
        <div class="welcome-error">{errorMsg}</div>
        {#if errorMsgTecnico}
          <details class="welcome-error-detalle">
            <summary>Detalle técnico</summary>
            <pre>{errorMsgTecnico}</pre>
          </details>
        {/if}
        <p class="welcome-diag">
          Diagnóstico: cuenta <code>{driveAccount || '—'}</code> ·
          respaldos en Drive: <code>{driveFilesCount === null ? '?' : driveFilesCount}</code>
          {#if driveBackupInfo}
            <br />restaurado: <code>{driveBackupInfo.name}</code> ·
            tamaño: <code>{(driveBackupInfo.size / 1024).toFixed(1)} KB</code>
          {/if}
          {#if driveDescartados.length > 0}
            <br />descartados: {#each driveDescartados as d, i}<code>{d}</code>{i < driveDescartados.length - 1 ? ' · ' : ''}{/each}
          {/if}
        </p>
      {/if}

      <div class="wizard-nav">
        <button class="wizard-btn" onclick={prevStep} disabled={step === 1}>{@render icon('chevronLeft', 15)} Anterior</button>
        <div class="wizard-step-counter">{step} / {steps.length}</div>
        {#if step < steps.length}
          <button class="wizard-btn primary" onclick={nextStep} disabled={!puedeAvanzar()}>{t("welcome.wizard.siguiente")}</button>
        {:else}
          <button class="wizard-btn primary" onclick={handleWizardComplete} disabled={loading}>
            {loading ? 'Guardando...' : 'Comenzar'}
          </button>
        {/if}
      </div>
    </div>
  {/if}

  <!-- Modal emergente de progreso (login / sync / descarga) -->
  {#if loading}
    <div class="loading-overlay">
      <div class="loading-modal">
        {#if downloadProgress}
          <div class="dl-progress-wrap">
            <div class="dl-progress-bar">
              <div class="dl-progress-fill" style="width: {downloadProgress.pct}%;"></div>
            </div>
            <p class="welcome-loading-text">
              Descargando base de datos · {downloadProgress.pct}%
              {#if downloadProgress.total > 0}
                · {fmtBytes(downloadProgress.loaded)} / {fmtBytes(downloadProgress.total)}
              {:else}
                · {fmtBytes(downloadProgress.loaded)}
              {/if}
            </p>
          </div>
        {:else}
          <div class="welcome-logo loading-spin">
            <img src={appIcon} alt="" draggable="false" />
          </div>
          <div class="welcome-loading-bar">
            <div class="welcome-loading-bar-inner"></div>
          </div>
        {/if}
        <p class="welcome-loading-text">{loadingMessage}</p>
        {#if loadingMessageFile}
          <p class="dl-file-name" title={loadingMessageFile}>{loadingMessageFile}</p>
        {/if}
        <button class="btn-secondary" onclick={cancelAuth}>{t("comun.cancelar")}</button>
      </div>
    </div>
  {/if}

  <!-- Modal: error transitorio de la nube (cuota agotada / red / pull vacío). Permite reintentar. -->
  {#if showCloudRetry}
    {@const info = friendlyCloudError(cloudRetryError)}
    <div class="loading-overlay">
      <div class="loading-modal" style="gap:0.6rem;">
        <div class="modal-icon-row">
          <span class="modal-icon modal-icon-cloud">{@render icon('cloud', 26)}</span>
          <span class="modal-icon modal-icon-warn">{@render icon('warning', 26)}</span>
        </div>
        <h3 class="modal-title">{info.title}</h3>
        <p class="modal-text">
          {info.body}
        </p>
        {#if cloudRetryError}
          <details class="modal-details">
            <summary>{t("welcome.wizard.verDetalle")}</summary>
            <pre>{cloudRetryError}</pre>
          </details>
        {/if}
        <div class="modal-actions">
          <button class="btn-primary" onclick={retryCloudRestore}>
            {@render icon('refresh', 15)} Reintentar descarga
          </button>
          {#if isDriveLinked()}
            <button class="btn-secondary" onclick={restoreFromDrive}>
              {@html iconoDrive(15)} Restaurar desde Drive
            </button>
          {/if}
          <button class="btn-secondary" onclick={forceManualSetup}>
            {@render icon('settings', 15)} Configurar manualmente
          </button>
        </div>
        {#if isDriveLinked()}
          <p class="modal-footnote">
            Google Drive está vinculado con tu cuenta. Si tienes respaldos recientes ahí, puedes restaurar sin esperar a que se libere la cuota de Cloudflare.
          </p>
        {/if}
      </div>
    </div>
  {/if}
</div>

<style>
  /* ══════════════════════════════════════════════════════════════════════
     Portada (WelcomePage) — estética macOS
     Reglas: fondo plano (--bg-primary), profundidad con superficies
     translúcidas (--blur), iconos SVG de trazo, radios 7/12/18, tarjetas
     con --card-bg + --card-border + --shadow, y soporte claro/oscuro vía
     tokens (nunca colores hardcodeados).
     ══════════════════════════════════════════════════════════════════════ */

  .welcome-page {
    position: fixed; inset: 0;
    display: flex; align-items: flex-start; justify-content: center;
    background: var(--bg-primary);
    z-index: 10000; overflow-y: auto; overflow-x: hidden;
    padding: 2rem 1rem;
    font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", "Segoe UI", sans-serif;
    color: var(--text-primary);
    /* ⚠️ NO agregar `transform` ni `backdrop-filter` acá: el popover del
       LanguagePicker es `position: fixed` y quedaría confinado (GOTCHA). */
  }

  .ic { display: block; flex-shrink: 0; }

  /* Anti-resaltado táctil (WebView Android deja las tarjetas "enfocadas" en azul) */
  button {
    -webkit-tap-highlight-color: transparent;
    -webkit-touch-callout: none;
    font-family: inherit;
  }
  .welcome-card:focus, .welcome-back:focus, .wizard-btn:focus { outline: none; }

  /* ── Contenedor ── */
  .welcome-container {
    width: 100%; max-width: 540px; margin: auto;
    display: flex; flex-direction: column; align-items: center; gap: 1.4rem;
  }
  .wizard-container { max-width: 600px; }
  .welcome-container.android { gap: 0.85rem; }

  /* ── Marca ── */
  .welcome-brand { text-align: center; display: flex; flex-direction: column; align-items: center; gap: 0.75rem; }
  .welcome-brand-row { display: flex; align-items: center; gap: 0.9rem; align-self: stretch; }
  .welcome-brand-text { display: flex; flex-direction: column; align-items: flex-start; gap: 0.15rem; text-align: left; flex: 1; min-width: 0; }

  /* El logo vive sobre una superficie redondeada (radio grande + sombra suave). */
  .welcome-logo-wrap {
    display: flex; align-items: center; justify-content: center;
    padding: 10px; border-radius: var(--radius-lg);
    background: var(--bg-elevated);
    border: 1px solid var(--border);
    box-shadow: var(--shadow-lg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
  }
  .welcome-logo-wrap-sm { padding: 6px; }
  .welcome-logo {
    width: 88px; height: 88px; display: block;
    border-radius: var(--radius);
    user-select: none; -webkit-user-drag: none; flex-shrink: 0;
  }
  .welcome-logo-sm { width: 44px; height: 44px; border-radius: var(--radius-sm); }
  /* El logo del cartelito de "cargando" se dimensiona con el CONTENEDOR: sin esto
     el <img> se dibuja a su tamaño natural (256 px) y se sale de la tarjeta,
     tapando el mensaje (parecía que la app estaba colgada). */
  .loading-spin {
    animation: floatY 2.6s ease-in-out infinite;
    width: 72px !important; height: 72px !important;
    border-radius: var(--radius-lg) !important;
    overflow: hidden; background: var(--bg-tertiary);
  }
  .loading-spin img {
    width: 100%; height: 100%;
    object-fit: contain;
    border-radius: var(--radius-lg) !important;
  }
  @keyframes floatY { 0%, 100% { transform: translateY(0); } 50% { transform: translateY(-6px); } }

  .welcome-title {
    margin: 0; font-size: 1.75rem; font-weight: 700; letter-spacing: -0.02em;
    color: var(--text-primary);
  }
  .welcome-title-sm { font-size: 1.2rem; }
  .welcome-subtitle { margin: 0; color: var(--text-secondary); font-size: 0.9rem; line-height: 1.45; }

  /* ── Tarjetas de entrada ── */
  .welcome-cards { display: flex; flex-direction: column; gap: 0.8rem; width: 100%; }
  .welcome-cards.android { gap: 0.55rem; }

  /*
    Staggered entrance when the landing mounts. `backwards` (not `both`) is
    deliberate: with `both` the final keyframe would keep owning `transform`
    and the `:active` sink below would never apply.
  */
  .welcome-cards > .welcome-card {
    animation: welcome-card-in 0.4s cubic-bezier(0.22, 1, 0.36, 1) backwards;
  }
  .welcome-cards > .welcome-card:nth-child(2) { animation-delay: 0.06s; }
  .welcome-cards > .welcome-card:nth-child(3) { animation-delay: 0.12s; }

  @keyframes welcome-card-in {
    from { opacity: 0; transform: translateY(10px); }
    to { opacity: 1; transform: none; }
  }

  @media (prefers-reduced-motion: reduce) {
    .welcome-cards > .welcome-card { animation: none; }
  }

  .welcome-card {
    position: relative; overflow: hidden;
    display: flex; align-items: center; gap: 0.9rem; padding: 1rem 1.1rem;
    background: var(--card-bg);
    backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
    cursor: pointer; text-align: left; width: 100%;
    color: inherit; font: inherit; user-select: none; -webkit-user-select: none;
    touch-action: manipulation;
    transition: border-color 0.15s ease, background 0.15s ease, box-shadow 0.15s ease, transform 0.15s ease;
  }
  .welcome-card.android { padding: 0.7rem 0.85rem; gap: 0.7rem; }
  .welcome-card.android .welcome-card-icon { width: 38px; height: 38px; border-radius: var(--radius-sm); }
  .welcome-card.android .welcome-card-body h3 { font-size: 0.92rem; }
  .welcome-card.android .welcome-card-body p { font-size: 0.72rem; line-height: 1.3; -webkit-line-clamp: 1; line-clamp: 1; display: -webkit-box; -webkit-box-orient: vertical; overflow: hidden; }
  .welcome-card.android .welcome-card-arrow { width: 26px; height: 26px; }

  /*
    Hover only changes color, border and shadow (the macOS rule: nothing moves
    or scales on hover). The tint comes from the card's own accent, so each
    entry keeps its identity (cloud / Drive / wizard).
  */
  .welcome-card:hover:not(:disabled) {
    border-color: color-mix(in srgb, var(--card-accent, var(--primary-color)) 42%, var(--card-border));
    background: color-mix(in srgb, var(--card-accent, var(--primary-color)) 6%, var(--card-bg));
    box-shadow: var(--shadow-lg);
  }
  /* Press feedback: the control sinks one pixel (allowed on `:active`). */
  .welcome-card:active:not(:disabled) { transform: translateY(1px); box-shadow: var(--shadow-sm); }
  .welcome-card:focus-visible {
    border-color: color-mix(in srgb, var(--card-accent, var(--primary-color)) 55%, var(--card-border));
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--card-accent, var(--primary-color)) 20%, transparent), var(--shadow);
  }
  .welcome-card:disabled { opacity: 0.5; cursor: not-allowed; }

  .welcome-card-icon {
    width: 46px; height: 46px; display: flex; align-items: center; justify-content: center; flex-shrink: 0;
    border-radius: var(--radius);
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    color: var(--card-accent, var(--primary-color));
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  /* Accent per entry. Inherited by the icon, arrow and hover tints. */
  .card-nube { --card-accent: var(--info); }
  .card-drive { --card-accent: var(--success); }
  .card-wizard { --card-accent: var(--primary-color); }
  .card-key { --card-accent: var(--warning); }

  .welcome-card:hover:not(:disabled) .welcome-card-icon {
    background: color-mix(in srgb, var(--card-accent, var(--primary-color)) 12%, var(--bg-tertiary));
    border-color: color-mix(in srgb, var(--card-accent, var(--primary-color)) 35%, var(--border));
  }

  .welcome-card-body { flex: 1; min-width: 0; }
  .welcome-card-body h3 { margin: 0 0 0.2rem; font-size: 0.98rem; font-weight: 600; letter-spacing: -0.01em; color: var(--text-primary); }
  .welcome-card-body p { margin: 0; font-size: 0.8rem; color: var(--text-secondary); line-height: 1.45; }

  .welcome-card-arrow {
    width: 28px; height: 28px; border-radius: 50%; flex-shrink: 0;
    display: flex; align-items: center; justify-content: center;
    color: var(--text-muted);
    background: var(--bg-tertiary); border: 1px solid var(--border);
    transition: color 0.15s ease, border-color 0.15s ease, background 0.15s ease;
  }
  .welcome-card:hover:not(:disabled) .welcome-card-arrow {
    color: var(--card-accent, var(--primary-color));
    border-color: color-mix(in srgb, var(--card-accent, var(--primary-color)) 42%, var(--border));
    background: color-mix(in srgb, var(--card-accent, var(--primary-color)) 10%, var(--bg-tertiary));
  }

  /* ── Etiquetas tipo "píldora" ── */
  .welcome-card-tags { display: flex; flex-wrap: wrap; gap: 0.35rem; margin-top: 0.55rem; }
  .welcome-tag {
    font-size: 11px; font-weight: 600; letter-spacing: 0.01em;
    padding: 0.12rem 0.55rem; border-radius: 999px;
    background: var(--bg-tertiary); color: var(--text-secondary);
    border: 1px solid var(--border);
  }

  /* ── Avisos (datos de otro maestro / credencial guardada) ── */
  .welcome-notice {
    width: 100%;
    display: flex; align-items: flex-start; gap: 0.85rem; padding: 0.95rem 1.05rem;
    background: var(--card-bg);
    backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-left: 3px solid var(--warning);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
  }
  .welcome-notice-ok { border-left-color: var(--success); }
  .welcome-notice-icon { color: var(--warning); flex-shrink: 0; margin-top: 2px; }
  .welcome-notice-ok .welcome-notice-icon { color: var(--success); }
  .welcome-notice-actions { display: flex; gap: 0.4rem; margin-top: 0.6rem; flex-wrap: wrap; }

  /* ── Botones ── */
  .btn-primary {
    display: inline-flex; align-items: center; justify-content: center; gap: 0.4rem;
    padding: 0.5rem 0.95rem;
    background: var(--primary-color); color: #fff;
    border: 1px solid transparent; border-radius: var(--radius-sm);
    box-shadow: 0 1px 2px rgba(0,0,0,.1);
    font-size: 0.82rem; font-weight: 600; cursor: pointer;
    transition: background 0.15s ease, box-shadow 0.15s ease;
  }
  .btn-primary:hover:not(:disabled) { background: var(--primary-hover); }
  .btn-primary:disabled { opacity: 0.5; cursor: not-allowed; }

  .btn-secondary {
    display: inline-flex; align-items: center; justify-content: center; gap: 0.4rem;
    padding: 0.5rem 0.9rem;
    background: var(--bg-tertiary); color: var(--text-primary);
    border: 1px solid var(--border); border-radius: var(--radius-sm);
    font-size: 0.8rem; font-weight: 600; cursor: pointer;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .btn-secondary:hover:not(:disabled) { background: var(--bg-hover); border-color: var(--border-hover); }
  .btn-secondary:disabled { opacity: 0.5; cursor: not-allowed; }

  /* ── Vista de nube ── */
  .welcome-hero { text-align: center; display: flex; flex-direction: column; align-items: center; gap: 0.5rem; }
  .welcome-hero-icon {
    width: 54px; height: 54px; display: flex; align-items: center; justify-content: center;
    border-radius: var(--radius-lg);
    background: var(--bg-tertiary); border: 1px solid var(--border);
    color: var(--info);
  }

  .welcome-panel {
    width: 100%;
    display: flex; flex-direction: column; gap: 0.5rem;
    background: var(--card-bg);
    backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
    padding: 1.1rem;
  }
  .welcome-panel-title { margin: 0; font-size: 0.95rem; font-weight: 600; color: var(--text-primary); }
  .welcome-panel-desc { margin: 0 0 0.35rem; font-size: 0.8rem; color: var(--text-secondary); }
/* Clave y códigos de recuperación: tipografía monoespaciada para poder
   dictarlos/copiarlos sin confundir 0/O ni 1/I. */
.welcome-clave {
  font: 600 0.8rem/1.4 ui-monospace, SFMono-Regular, Menlo, monospace;
  word-break: break-all;
  padding: 0.5rem 0.6rem;
  margin: 0.5rem 0 0.55rem;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--bg-tertiary);
}
.welcome-codigos {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 0.35rem;
  margin-bottom: 0.6rem;
}
.welcome-codigo {
  font: 600 0.82rem/1.4 ui-monospace, SFMono-Regular, Menlo, monospace;
  letter-spacing: 0.4px;
  padding: 0.45rem 0.55rem;
  border-radius: var(--radius-sm);
  border: 1px solid color-mix(in srgb, var(--primary-color) 32%, transparent);
  background: color-mix(in srgb, var(--primary-color) 10%, transparent);
  color: var(--text-primary);
  text-align: center;
}
.welcome-codigos-acciones {
  display: flex;
  gap: 0.4rem;
  margin-bottom: 0.5rem;
}
.welcome-codigos-acciones > * { flex: 1; }

  .welcome-back {
    align-self: flex-start;
    background: var(--bg-tertiary); border: 1px solid var(--border); border-radius: var(--radius-sm);
    padding: 0.4rem 0.85rem; color: var(--text-secondary); cursor: pointer; font-size: 0.82rem;
    transition: background 0.15s ease, color 0.15s ease, border-color 0.15s ease;
  }
  .welcome-back:hover { background: var(--bg-hover); color: var(--text-primary); border-color: var(--border-hover); }

  .welcome-link {
    display: inline-flex; align-items: center; gap: 0.35rem;
    padding: 0.45rem 0.85rem; border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    color: var(--text-secondary); font-size: 0.78rem; font-weight: 600;
    cursor: pointer; transition: background 0.15s ease, color 0.15s ease, border-color 0.15s ease;
  }
  .welcome-link:hover:not(:disabled) { background: var(--bg-hover); color: var(--text-primary); border-color: var(--border-hover); }
  .welcome-link:disabled { opacity: 0.4; cursor: not-allowed; }

  /* Browser picker + tour replay on a single row. */
  .welcome-secondary {
    display: flex; align-items: center; justify-content: center;
    flex-wrap: wrap; gap: 0.55rem;
  }
  /* The picker brings its own top margin for the stacked layout. */
  .welcome-secondary :global(.nav-picker-compact) { margin-top: 0; }

  /* ── Errores ── */
  .welcome-error {
    color: var(--danger); font-size: 0.84rem; text-align: center;
    padding: 0.6rem 1rem; background: var(--bg-tertiary);
    border-radius: var(--radius); width: 100%; max-width: 420px;
    border: 1px solid var(--border);
  }
  .welcome-error-detalle {
    width: 100%; max-width: 420px; margin-top: 0.35rem;
    background: var(--bg-tertiary); border: 1px solid var(--border);
    border-radius: var(--radius-sm); padding: 0.4rem 0.55rem; text-align: left;
  }
  .welcome-error-detalle summary {
    cursor: pointer; color: var(--text-secondary); font-size: 0.7rem; font-weight: 600;
    list-style: none; user-select: none;
  }
  .welcome-error-detalle summary::-webkit-details-marker { display: none; }
  .welcome-error-detalle summary::before { content: '▸ '; }
  .welcome-error-detalle[open] summary::before { content: '▾ '; }
  .welcome-error-detalle pre {
    margin: 0.4rem 0 0.2rem; color: var(--text-muted); font-size: 0.68rem;
    white-space: pre-wrap; word-break: break-word; max-height: 140px; overflow: auto;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  }

  .welcome-diag {
    font-size: 0.68rem; color: var(--text-muted); text-align: center;
    margin: 0.4rem 0 0; line-height: 1.5;
  }
  .welcome-diag code {
    font-family: ui-monospace, monospace;
    background: var(--bg-tertiary); padding: 0.05rem 0.3rem;
    border-radius: 4px; color: var(--text-secondary);
  }

  /* ── Modal de progreso ── */
  .loading-overlay {
    position: fixed; inset: 0; z-index: 100000;
    display: flex; align-items: center; justify-content: center;
    background: var(--modal-overlay);
    backdrop-filter: blur(10px); -webkit-backdrop-filter: blur(10px);
    animation: overlayIn 0.2s ease;
  }
  @keyframes overlayIn { from { opacity: 0; } to { opacity: 1; } }
  .loading-modal {
    box-sizing: border-box;
    width: min(420px, 92vw); max-width: 92vw;
    padding: 1.6rem 1.4rem 1.3rem;
    display: flex; flex-direction: column; align-items: center; gap: 0.85rem;
    background: var(--bg-elevated);
    backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--border); border-radius: var(--radius-lg);
    box-shadow: var(--shadow-lg);
    overflow: hidden;
    max-height: 90vh;
  }
  .loading-modal > * { max-width: 100%; box-sizing: border-box; }
  .welcome-loading-bar { width: 100%; max-width: 320px; height: 4px; background: var(--bg-tertiary); border-radius: 2px; overflow: hidden; }
  .welcome-loading-bar-inner { width: 100%; height: 100%; background: var(--primary-color); border-radius: 2px; animation: loadingBar 1.5s ease-in-out infinite; }
  .welcome-loading-text {
    margin: 0; color: var(--text-secondary); font-size: 0.8rem;
    max-width: 100%; text-align: center; line-height: 1.45;
    overflow-wrap: anywhere; word-break: break-word;
  }
  .dl-file-name {
    max-width: 100%; margin: 0;
    font-family: ui-monospace, monospace; font-size: 0.68rem; line-height: 1.4;
    color: var(--text-muted); text-align: center;
    overflow-wrap: anywhere; word-break: break-all;
  }
  .dl-progress-wrap { width: 100%; max-width: 320px; min-width: 0; display: flex; flex-direction: column; align-items: center; gap: 0.5rem; }
  .dl-progress-bar { width: 100%; height: 6px; background: var(--bg-tertiary); border-radius: 3px; overflow: hidden; border: 1px solid var(--border-light); }
  .dl-progress-fill { height: 100%; background: var(--primary-color); border-radius: 3px; transition: width 0.2s ease; }
  @keyframes loadingBar { 0% { transform: translateX(-100%); } 100% { transform: translateX(200%); } }

  .modal-icon-row { display: flex; align-items: center; gap: 0.4rem; }
  .modal-icon { color: var(--text-secondary); }
  .modal-icon-cloud { color: var(--info); }
  .modal-icon-warn { color: var(--warning); }
  .modal-title { margin: 0; color: var(--text-primary); font-size: 1.02rem; font-weight: 700; text-align: center; }
  .modal-text { margin: 0; color: var(--text-secondary); font-size: 0.82rem; text-align: center; line-height: 1.4; }
  .modal-details { width: 100%; max-width: 320px; }
  .modal-details summary { cursor: pointer; color: var(--text-muted); font-size: 0.72rem; }
  .modal-details pre {
    margin: 0.4rem 0 0; color: var(--text-muted); font-size: 0.7rem;
    white-space: pre-wrap; word-break: break-word;
    background: var(--bg-tertiary); padding: 0.5rem; border-radius: var(--radius-sm);
    max-height: 120px; overflow: auto;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  }
  .modal-actions { display: flex; gap: 0.5rem; flex-wrap: wrap; justify-content: center; width: 100%; }
  .modal-footnote { margin: 0; color: var(--text-muted); font-size: 0.7rem; text-align: center; line-height: 1.35; }

  /* ── Asistente ── */
  .wizard-progress { display: flex; align-items: center; gap: 0; width: 100%; max-width: 340px; }
  .wizard-step-dot {
    width: 34px; height: 34px; border-radius: 50%;
    display: flex; align-items: center; justify-content: center;
    background: var(--bg-tertiary); border: 1px solid var(--border);
    color: var(--text-muted); flex-shrink: 0;
    transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease;
  }
  .wizard-step-dot.active { border-color: var(--primary-color); color: var(--primary-color); box-shadow: 0 0 0 3px var(--primary-light); }
  .wizard-step-dot.done { background: var(--primary-light); border-color: var(--primary-color); color: var(--primary-color); }
  .wizard-step-line { flex: 1; height: 2px; background: var(--border); }
  .wizard-step-line.done { background: var(--primary-color); }
  .wizard-step-label {
    display: flex; align-items: center; justify-content: center; gap: 0.4rem;
    font-size: 0.9rem; color: var(--text-secondary); font-weight: 600; text-align: center;
  }

  .wizard-items { width: 100%; }
  .wizard-hint {
    color: var(--text-secondary); font-size: 0.78rem; line-height: 1.5;
    margin: 0 0 0.9rem; text-align: center;
  }

  .wizard-grupo-head { display: flex; align-items: center; gap: 0.6rem; margin: 1rem 0 0.6rem; }
  .wizard-grupo-titulo {
    font-size: 0.8rem; font-weight: 700; color: var(--text-primary);
    display: flex; align-items: center; gap: 0.35rem;
  }
  .wizard-grupo-titulo .ic { color: var(--text-secondary); }
  .wizard-grupo-cont {
    font-size: 0.68rem; font-weight: 700; color: var(--text-secondary);
    background: var(--bg-tertiary); padding: 0.1rem 0.45rem; border-radius: 999px;
    border: 1px solid var(--border);
  }
  .wizard-grupo-all {
    margin-left: auto; padding: 0.28rem 0.7rem; font-size: 0.7rem; font-weight: 700;
    border-radius: var(--radius-sm); border: 1px solid var(--border);
    background: var(--bg-tertiary); color: var(--text-secondary);
    cursor: pointer; transition: background 0.15s ease, color 0.15s ease, border-color 0.15s ease;
  }
  .wizard-grupo-all:hover { background: var(--bg-hover); color: var(--text-primary); }
  .wizard-grupo-all.active {
    background: var(--primary-light); border-color: var(--primary-color); color: var(--primary-color);
  }

  /* ── Toggles de catálogo (grados / secciones / asignaturas) ── */
  .wizard-toggle-card {
    display: flex; align-items: center; gap: 0.45rem; padding: 0.6rem 0.55rem;
    border-radius: var(--radius); border: 1px solid var(--border);
    background: var(--card-bg); color: var(--text-secondary);
    cursor: pointer; font-size: 0.76rem; font-weight: 600; text-align: left;
    transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease;
  }
  .wizard-toggle-card:hover { background: var(--bg-hover); border-color: var(--border-hover); }
  .wizard-toggle-card.active {
    background: var(--primary-light); border-color: var(--primary-color); color: var(--text-primary);
  }
  .wizard-toggle-check {
    width: 18px; height: 18px; flex-shrink: 0; border-radius: 6px;
    border: 1.5px solid var(--border);
    display: flex; align-items: center; justify-content: center;
    font-size: 0.65rem; color: transparent; transition: all 0.15s ease;
  }
  .wizard-toggle-card.active .wizard-toggle-check {
    background: var(--primary-color); border-color: var(--primary-color); color: #fff;
  }
  .wizard-toggle-name { min-width: 0; line-height: 1.25; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .wizard-toggle-grid { display: grid; gap: 0.5rem; grid-template-columns: repeat(auto-fill, minmax(118px, 1fr)); }
  .wizard-toggle-grid.secciones { grid-template-columns: repeat(auto-fill, minmax(92px, 1fr)); }
  .wizard-toggle-grid.asignaturas { grid-template-columns: repeat(auto-fill, minmax(172px, 1fr)); }
  .wizard-toggle-card.seccion { justify-content: center; gap: 0.5rem; padding: 0.7rem 0.6rem; }
  .wizard-toggle-card.seccion .wizard-toggle-name {
    font-size: 1.05rem; font-weight: 800; letter-spacing: 0.5px; color: inherit;
  }
  .wizard-toggle-card.cual.active { border-color: var(--primary-color); }
  .wizard-toggle-card.activeown {
    background: var(--primary-light); border-color: var(--primary-color); color: var(--text-primary);
  }
  .wizard-toggle-card.activeown .wizard-toggle-check { background: var(--primary-color); border-color: var(--primary-color); color: #fff; }
  .wizard-asig-flag {
    margin-left: auto; font-size: 0.55rem; font-weight: 800;
    padding: 0.05rem 0.25rem; border-radius: 4px;
    background: var(--primary-light); color: var(--primary-color);
  }

  /* ── Inputs libres del asistente ── */
  .wizard-input-row { display: flex; gap: 0.5rem; margin-bottom: 0.75rem; }
  .wizard-input {
    flex: 1; min-width: 0; padding: 0.55rem 0.75rem; border-radius: var(--radius);
    background: var(--input-bg); border: 1px solid var(--input-border);
    color: var(--text-primary); font-size: 0.85rem; font-family: inherit; outline: none;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .wizard-input:focus { border-color: var(--input-focus-border); box-shadow: 0 0 0 3px var(--primary-light); }
  .wizard-add-btn {
    padding: 0.55rem 0.95rem; border-radius: var(--radius-sm); cursor: pointer;
    font-size: 0.8rem; font-weight: 600; font-family: inherit;
    background: var(--primary-color); color: #fff; border: 1px solid transparent;
    box-shadow: 0 1px 2px rgba(0,0,0,.1);
    transition: background 0.15s ease;
  }
  .wizard-add-btn:hover { background: var(--primary-hover); }
  .wizard-empty {
    color: var(--text-muted); font-size: 0.8rem; text-align: center; padding: 1rem;
    background: var(--bg-tertiary); border: 1px dashed var(--border); border-radius: var(--radius);
  }

  .wizard-colegios { display: flex; flex-direction: column; gap: 0.7rem; max-height: 320px; overflow-y: auto; padding: 0.15rem; }
  .wizard-colegio-card {
    background: var(--card-bg);
    border: 1px solid var(--card-border); border-radius: var(--radius-lg); padding: 0.9rem 1rem;
    box-shadow: var(--shadow-sm);
    transition: border-color 0.15s ease;
  }
  .wizard-colegio-card:hover { border-color: var(--border-hover); }
  .wizard-colegio-head { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; margin-bottom: 0.6rem; }
  .wizard-colegio-name { font-size: 0.95rem; font-weight: 700; color: var(--text-primary); }
  .wizard-colegio-label { font-size: 0.65rem; text-transform: uppercase; letter-spacing: 0.5px; color: var(--text-muted); margin: 0.5rem 0 0.35rem; }
  .wizard-dias { display: flex; gap: 0.35rem; flex-wrap: wrap; }
  .wizard-dia {
    width: 36px; height: 36px; border-radius: var(--radius-sm); cursor: pointer;
    font-size: 0.85rem; font-weight: 700; font-family: inherit;
    background: var(--bg-tertiary); border: 1px solid var(--border);
    color: var(--text-secondary); transition: all 0.15s ease;
  }
  .wizard-dia:hover { border-color: var(--border-hover); color: var(--text-primary); }
  .wizard-dia.active {
    background: var(--primary-color); color: #fff;
    border-color: transparent; box-shadow: 0 1px 2px rgba(0,0,0,.1);
  }
  .wizard-asig { display: flex; flex-wrap: wrap; gap: 0.4rem; }
  .wizard-asig-chip {
    padding: 0.35rem 0.7rem; border-radius: 999px; cursor: pointer; font-size: 0.78rem; font-family: inherit;
    background: var(--bg-tertiary); border: 1px solid var(--border); color: var(--text-secondary);
    transition: all 0.15s ease;
  }
  .wizard-asig-chip:hover { border-color: var(--border-hover); color: var(--text-primary); }
  .wizard-asig-chip.active {
    background: var(--primary-light); border-color: var(--primary-color); color: var(--text-primary);
  }

  .wizard-tipo-row { display: flex; align-items: center; gap: 0.5rem; margin-bottom: 0.5rem; }
  .wizard-tipo-label { font-size: 0.75rem; color: var(--text-secondary); font-weight: 600; text-transform: uppercase; letter-spacing: 0.5px; }
  .wizard-tipo-segmented { display: flex; gap: 0.35rem; }
  .wizard-tipo-btn {
    display: inline-flex; align-items: center; gap: 0.35rem;
    padding: 0.35rem 0.7rem; border-radius: var(--radius-sm); cursor: pointer;
    font-size: 0.75rem; font-family: inherit; font-weight: 600;
    background: var(--bg-tertiary); border: 1px solid var(--border); color: var(--text-secondary);
    transition: all 0.15s ease;
  }
  .wizard-tipo-btn:hover { border-color: var(--border-hover); color: var(--text-primary); }
  .wizard-tipo-btn.active {
    background: var(--primary-color); color: #fff; border-color: transparent;
    box-shadow: 0 1px 2px rgba(0,0,0,.1);
  }
  .wizard-colegio-tipo-badge {
    font-size: 0.65rem; padding: 0.15rem 0.5rem; border-radius: 999px; font-weight: 600;
    background: var(--primary-light); color: var(--primary-color);
  }
  .wizard-colegio-tipo-badge.secundaria { background: var(--bg-tertiary); color: var(--text-secondary); }

  .wizard-chips { display: flex; flex-wrap: wrap; gap: 0.5rem; max-height: 280px; overflow-y: auto; padding: 0.2rem; }
  .wizard-chip {
    display: inline-flex; align-items: center; gap: 0.5rem;
    padding: 0.4rem 0.5rem 0.4rem 0.75rem;
    background: var(--card-bg);
    border: 1px solid var(--card-border);
    border-radius: 999px;
    color: var(--text-primary); font-size: 0.82rem; font-weight: 600;
    transition: border-color 0.15s ease, background 0.15s ease;
  }
  .wizard-chip:hover { border-color: var(--card-hover-border); }
  .wizard-chip-x {
    width: 19px; height: 19px; border-radius: 50%; border: none; cursor: pointer;
    background: var(--bg-tertiary); color: var(--text-secondary); font-size: 0.9rem; line-height: 1;
    display: flex; align-items: center; justify-content: center;
    transition: background 0.15s ease, color 0.15s ease; flex-shrink: 0;
  }
  .wizard-chip-x:hover { background: var(--bg-active); color: var(--text-primary); }

  .wizard-nav { display: flex; align-items: center; gap: 0.75rem; width: 100%; justify-content: space-between; }
  .wizard-btn {
    display: inline-flex; align-items: center; gap: 0.35rem;
    padding: 0.5rem 0.95rem; border-radius: var(--radius-sm);
    border: 1px solid var(--border); background: var(--bg-tertiary); color: var(--text-primary);
    cursor: pointer; font-size: 0.8rem; font-weight: 600; font-family: inherit;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .wizard-btn:hover:not(:disabled) { background: var(--bg-hover); border-color: var(--border-hover); }
  .wizard-btn:disabled { opacity: 0.4; cursor: not-allowed; }
  .wizard-btn.primary {
    background: var(--primary-color); color: #fff; border-color: transparent;
    box-shadow: 0 1px 2px rgba(0,0,0,.1);
  }
  .wizard-btn.primary:hover:not(:disabled) { background: var(--primary-hover); }
  .wizard-step-counter { font-size: 0.8rem; color: var(--text-muted); font-weight: 600; }

  /* ── Resumen del asistente ── */
  .wizard-resumen { width: 100%; display: flex; flex-direction: column; gap: 0.5rem; }
  .resumen-row {
    display: flex; align-items: center; gap: 0.75rem; padding: 0.6rem 0.8rem;
    background: var(--card-bg); border-radius: var(--radius); border: 1px solid var(--border);
  }
  .resumen-row-final { border-top: 1px solid var(--border); margin-top: 0.5rem; }
  .resumen-icon {
    width: 32px; height: 32px; flex-shrink: 0;
    display: flex; align-items: center; justify-content: center;
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary); border: 1px solid var(--border);
    color: var(--text-secondary);
  }
  .resumen-body { flex: 1; min-width: 0; }
  .resumen-label { display: block; font-size: 0.68rem; color: var(--text-muted); font-weight: 700; text-transform: uppercase; letter-spacing: 0.5px; }
  .resumen-value { display: block; font-size: 0.85rem; color: var(--text-primary); margin-top: 0.15rem; word-break: break-word; }
  .resumen-nota { color: var(--text-muted); font-size: 0.78rem; text-align: center; margin: 1rem 0 0; line-height: 1.5; }
  /* ── Cloudflare Email/Password Auth Styles (macOS Tokens) ── */
  .auth-panel {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    padding: 1.25rem;
    border-radius: var(--radius-lg);
    background: var(--surface);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--border);
    box-shadow: var(--shadow-sm);
  }

  .auth-tabs {
    display: flex;
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    padding: 2px;
    gap: 2px;
  }

  .auth-tab {
    flex: 1;
    padding: 0.45rem 0.75rem;
    font-size: 0.8rem;
    font-weight: 600;
    font-family: inherit;
    border: none;
    border-radius: calc(var(--radius-sm) - 2px);
    background: transparent;
    color: var(--text-secondary);
    cursor: pointer;
    transition: background 0.15s ease, color 0.15s ease, box-shadow 0.15s ease;
    text-align: center;
  }

  .auth-tab.active {
    background: var(--card-bg);
    color: var(--text-primary);
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08);
  }

  .auth-form {
    display: flex;
    flex-direction: column;
    gap: 0.85rem;
    width: 100%;
  }

  .auth-field {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    text-align: left;
  }

  .auth-label {
    font-size: 0.75rem;
    font-weight: 600;
    color: var(--text-secondary);
  }

  .auth-input {
    width: 100%;
    margin-bottom: 0 !important;
  }

  .auth-pass-wrapper {
    position: relative;
    display: flex;
    align-items: center;
    width: 100%;
  }

  .auth-pass-toggle {
    position: absolute;
    right: 0.5rem;
    top: 50%;
    transform: translateY(-50%);
    background: transparent;
    border: none;
    color: var(--text-muted);
    cursor: pointer;
    padding: 0.25rem;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--radius-sm);
    transition: color 0.15s ease;
  }

  .auth-pass-toggle:hover {
    color: var(--text-primary);
  }

      .recovery-mode-chips {
    display: flex;
    gap: 0.4rem;
    margin-bottom: 0.35rem;
  }

  .recovery-chip {
    flex: 1;
    padding: 0.35rem 0.6rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    font-size: 0.72rem;
    font-weight: 600;
    cursor: pointer;
    font-family: inherit;
    transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease;
    text-align: center;
  }

  .recovery-chip:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }

  .recovery-chip.active {
    background: var(--primary-light);
    border-color: var(--primary-color);
    color: var(--primary-color);
  }

  .otp-input-wrapper {
    display: flex;
    gap: 0.5rem;
    width: 100%;
    align-items: center;
  }

  .otp-input-wrapper .auth-input {
    flex: 1;
    letter-spacing: 2px;
    font-weight: 600;
  }

  .otp-send-btn {
    padding: 0.55rem 0.85rem;
    white-space: nowrap;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    font-size: 0.75rem;
    font-weight: 600;
    cursor: pointer;
    font-family: inherit;
    transition: background 0.15s ease, border-color 0.15s ease;
  }

  .otp-send-btn:hover:not(:disabled) {
    background: var(--bg-hover);
    border-color: var(--border-hover);
  }

  .otp-send-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .auth-forgot-link {
    background: transparent;
    border: none;
    color: var(--primary-color);
    font-size: 0.76rem;
    font-weight: 500;
    cursor: pointer;
    text-align: center;
    margin-top: 0.25rem;
    padding: 0.2rem 0.5rem;
    font-family: inherit;
    text-decoration: none;
    transition: opacity 0.15s ease;
  }

  .auth-forgot-link:hover {
    text-decoration: underline;
    opacity: 0.85;
  }

  .auth-submit {
    margin-top: 0.35rem;
    width: 100%;
    padding: 0.65rem 1rem;
    font-weight: 600;
    font-size: 0.85rem;
  }

  .welcome-advanced-section {
    width: 100%;
    margin-top: 0.5rem;
  }

  .welcome-advanced-toggle {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0.6rem 0.85rem;
    background: transparent;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    color: var(--text-secondary);
    font-size: 0.78rem;
    font-weight: 600;
    cursor: pointer;
    font-family: inherit;
    transition: background 0.15s ease, color 0.15s ease;
  }

  .welcome-advanced-toggle:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }

  .advanced-arrow {
    display: flex;
    align-items: center;
    transition: transform 0.2s ease;
  }

  .advanced-arrow.open {
    transform: rotate(90deg);
  }

  .advanced-content {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    margin-top: 0.75rem;
    padding-top: 0.25rem;
  }
</style>
