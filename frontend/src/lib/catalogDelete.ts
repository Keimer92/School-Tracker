/**
 * Borrado de un ítem de catálogo (asignatura, grado, sección, colegio…).
 *
 * Vive aquí, y no dentro de `CategoryTabContent`, porque hay dos puntos de
 * entrada: la página de catálogos y el modal de configuración del colegio.
 * El orden es siempre el mismo:
 *
 *   1. `check_category_dependencies` — qué cuelga del ítem.
 *   2. Si hay estudiantes / notas / asistencia / currículo: se bloquea y se
 *      explica el motivo. Nunca se borra a ciegas.
 *   3. Si solo hay asignaciones a colegios (`hasLinks`), se confirma avisando
 *      de que también saldrá de esos colegios.
 *   4. `delete_category_force` — cascada + tombstones en una sola transacción.
 *
 * Devuelve `true` solo cuando la fila se borró de verdad.
 */
import { bridge } from "./bridge";
import { t } from "./i18n.svelte";

/** Respuesta de `check_category_dependencies` (ver `internal/db/catalog.go`). */
export interface DeleteCheckResponse {
  hasStudents: boolean;
  hasGrades: boolean;
  hasNotes: boolean;
  hasAttendance: boolean;
  hasLinks: boolean;
  studentCount: number;
  noteCount: number;
  attendanceCount: number;
  linkCount: number;
  /** Reporting fields for `ano_lectivo` only. */
  indicadorCount: number;
  hasConfig: boolean;
}

export interface DeleteCatalogArgs {
  /** Tabla del catálogo (`asignatura`, `grado`, `seccion`…). */
  table: string;
  id: number;
  /** Nombre del ítem; se usa en los diálogos. */
  nombre: string;
  /** Título del catálogo, solo para el toast ("Grado eliminado"). */
  titulo: string;
  /**
   * School years with data are NOT blocked: the caller may provide a typed
   * confirmation instead. Returning false cancels the deletion. Other catalogs
   * keep the original blocking behavior.
   */
  confirmarConEscritura?: (check: DeleteCheckResponse) => Promise<boolean>;
}

/**
 * Comprueba dependencias, pide confirmación y borra en cascada.
 *
 * Lanza si el comando falla; el llamador decide qué hacer con el error
 * (normalmente un toast).
 */
export async function deleteCatalogItem({
  table, id, nombre, titulo, confirmarConEscritura,
}: DeleteCatalogArgs): Promise<boolean> {
  if (!id) return false;

  const check: DeleteCheckResponse = await bridge.invoke("check_category_dependencies", { table, id });

  const bloqueos: string[] = [];
  if (check.hasGrades) bloqueos.push(t("cat.dep.curriculo"));
  if (check.hasStudents) bloqueos.push(t("cat.dep.estudiantes", { n: check.studentCount }));
  if (check.hasNotes) bloqueos.push(t("cat.dep.notas", { n: check.noteCount }));
  if (check.hasAttendance) bloqueos.push(t("cat.dep.asistencia", { n: check.attendanceCount }));

  if (bloqueos.length > 0) {
    if (table === 'ano_lectivo' && confirmarConEscritura) {
      // The typed modal IS the confirmation: no second native dialog.
      if (!(await confirmarConEscritura(check))) return false;
      await bridge.invoke("delete_category_force", { table, id });
      await bridge.emit("show-toast", { message: t("cat.eliminadoToast", { x: titulo }), type: "success" });
      return true;
    }
    await bridge.dialog.message(
      t("cat.bloqueadoMensaje", { x: nombre, lista: bloqueos.join("\n") }),
      { title: t("cat.bloqueadoTitulo"), kind: "warning", okLabel: t("cat.bloqueadoOk") },
    );
    return false;
  }

  const ok = await bridge.dialog.ask(
    check.hasLinks ? t("cat.delMensajeVinculos", { x: nombre }) : t("cat.delMensaje", { x: nombre }),
    {
      title: t("cat.delTitulo"),
      kind: "warning",
      okLabel: t("cat.eliminar"),
      cancelLabel: t("comun.cancelar"),
    },
  );
  if (!ok) return false;

  await bridge.invoke("delete_category_force", { table, id });
  await bridge.emit("show-toast", { message: t("cat.eliminadoToast", { x: titulo }), type: "success" });
  return true;
}
