import { todayArgentina } from "./datetime.ts";

export interface RankingPrefill {
  schoolYearId?: string | undefined;
  stageId?: string | undefined;
  disciplineId?: string | undefined;
  courseIds?: string[] | undefined;
}

export type FieldErrors<K extends string> = Partial<Record<K, string | undefined>>;

export function clearFieldError<K extends string>(prev: FieldErrors<K>, key: K): FieldErrors<K> {
  if (prev[key] === undefined) return prev;
  const next = { ...prev };
  delete next[key];
  return next;
}

export interface CourseFormValues {
  name: string;
  color: string;
  badge: string;
}

export type CourseField = keyof CourseFormValues;

export interface StageFormValues {
  name: string;
  eventId: string;
}

export type StageField = keyof StageFormValues;

export interface DisciplineFormValues {
  name: string;
  description: string;
}

export type DisciplineField = keyof DisciplineFormValues;

export interface PointEntryFormValues {
  stageId: string;
  disciplineId: string;
  courseIds: string[];
  occurredOn: string;
  points: string;
  reason: string;
  detail: string;
}

export type PointEntryField =
  | "stageId"
  | "disciplineId"
  | "courses"
  | "occurredOn"
  | "points"
  | "reason"
  | "detail";

export interface ReversalFormValues {
  reason: string;
  detail: string;
}

export type ReversalField = keyof ReversalFormValues;

const HEX_COLOR_RE = /^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/;
const ISO_DATE_RE = /^\d{4}-\d{2}-\d{2}$/;

/** Accepts only 3- or 6-digit hex colors so API strings never inject unsafe CSS into inline styles. */
export function sanitizeHexColor(raw: string | null | undefined): string | null {
  if (!raw) return null;
  const trimmed = raw.trim();
  return HEX_COLOR_RE.test(trimmed) ? trimmed.toLowerCase() : null;
}

/** Formats signed point totals cleanly (`+15 pts`, `-5 pts`, `0 pts`). */
export function formatPoints(points: number): string {
  if (points > 0) return `+${points} pts`;
  return `${points} pts`;
}

/** Formats standard competition rank positions (`1°`, `3°`, or unranked). */
export function formatRank(rank: number | null | undefined): string {
  if (rank == null || rank <= 0) return "Sin puesto";
  return `${rank}°`;
}

/** Returns a new ordered ID array after moving an item one slot up (-1) or down (+1). */
export function reorderIds(ids: readonly string[], index: number, direction: -1 | 1): string[] {
  const nextIndex = index + direction;
  if (index < 0 || index >= ids.length || nextIndex < 0 || nextIndex >= ids.length) {
    return [...ids];
  }
  const copy = [...ids];
  const [moved] = copy.splice(index, 1);
  if (moved === undefined) return [...ids];
  copy.splice(nextIndex, 0, moved);
  return copy;
}

function addCsvIds(target: string[], raw: string | null): void {
  if (!raw) return;
  for (const part of raw.split(",")) {
    const trimmed = part.trim();
    if (trimmed && !target.includes(trimmed)) {
      target.push(trimmed);
    }
  }
}

/** Reads Stage, Discipline, School Year, and CourseIds prefills from query string and history state. */
export function parseRankingPrefill(search: string, historyState?: unknown): RankingPrefill {
  const params = new URLSearchParams(search);
  const stateObj =
    historyState && typeof historyState === "object" ? (historyState as Record<string, unknown>) : null;

  const schoolYearId =
    params.get("schoolYearId")?.trim() ||
    params.get("ciclo")?.trim() ||
    (typeof stateObj?.schoolYearId === "string" ? stateObj.schoolYearId.trim() : "");

  const stageId =
    params.get("stageId")?.trim() ||
    params.get("etapa")?.trim() ||
    (typeof stateObj?.stageId === "string" ? stateObj.stageId.trim() : "");

  const disciplineId =
    params.get("disciplineId")?.trim() ||
    params.get("disciplina")?.trim() ||
    (typeof stateObj?.disciplineId === "string" ? stateObj.disciplineId.trim() : "");

  const courseIds: string[] = [];
  for (const val of params.getAll("courseIds")) addCsvIds(courseIds, val);
  for (const val of params.getAll("courseId")) addCsvIds(courseIds, val);
  for (const val of params.getAll("cursos")) addCsvIds(courseIds, val);
  for (const val of params.getAll("curso")) addCsvIds(courseIds, val);

  if (Array.isArray(stateObj?.courseIds)) {
    for (const item of stateObj.courseIds) {
      if (typeof item === "string") addCsvIds(courseIds, item);
    }
  }
  if (typeof stateObj?.courseId === "string") {
    addCsvIds(courseIds, stateObj.courseId);
  }

  return {
    ...(schoolYearId ? { schoolYearId } : {}),
    ...(stageId ? { stageId } : {}),
    ...(disciplineId ? { disciplineId } : {}),
    ...(courseIds.length > 0 ? { courseIds } : {}),
  };
}

export function validateCourseValues(values: CourseFormValues): Partial<Record<CourseField, string>> {
  const errors: Partial<Record<CourseField, string>> = {};
  const name = values.name.trim();
  if (!name) {
    errors.name = "Escribí un nombre para el curso.";
  } else if (name.length > 80) {
    errors.name = "El nombre no puede superar los 80 caracteres.";
  }

  const color = values.color.trim();
  if (color && !HEX_COLOR_RE.test(color)) {
    errors.color = "Usá un color hexadecimal válido, por ejemplo #1b4332.";
  }

  const badge = values.badge.trim();
  if (badge.length > 32) {
    errors.badge = "La sigla o distintivo no puede superar los 32 caracteres.";
  }

  return errors;
}

export function validateStageValues(values: StageFormValues): Partial<Record<StageField, string>> {
  const errors: Partial<Record<StageField, string>> = {};
  const name = values.name.trim();
  if (!name) {
    errors.name = "Escribí un nombre para la etapa.";
  } else if (name.length > 120) {
    errors.name = "El nombre de la etapa no puede superar los 120 caracteres.";
  }
  return errors;
}

export function validateDisciplineValues(
  values: DisciplineFormValues,
): Partial<Record<DisciplineField, string>> {
  const errors: Partial<Record<DisciplineField, string>> = {};
  const name = values.name.trim();
  if (!name) {
    errors.name = "Escribí un nombre para la disciplina.";
  } else if (name.length > 120) {
    errors.name = "El nombre de la disciplina no puede superar los 120 caracteres.";
  }
  if (values.description.trim().length > 500) {
    errors.description = "La descripción no puede superar los 500 caracteres.";
  }
  return errors;
}

function isValidIsoCalendarDate(value: string): boolean {
  if (!ISO_DATE_RE.test(value)) return false;
  const [y, m, d] = value.split("-").map(Number);
  if (y === undefined || m === undefined || d === undefined) return false;
  const dt = new Date(Date.UTC(y, m - 1, d));
  return dt.getUTCFullYear() === y && dt.getUTCMonth() === m - 1 && dt.getUTCDate() === d;
}

export function validatePointEntryValues(
  values: PointEntryFormValues,
): Partial<Record<PointEntryField, string>> {
  const errors: Partial<Record<PointEntryField, string>> = {};

  if (!values.stageId.trim()) {
    errors.stageId = "Elegí una etapa.";
  }
  if (values.courseIds.length === 0) {
    errors.courses = "Elegí al menos un curso.";
  }

  const occurredOn = values.occurredOn.trim();
  if (!occurredOn || !isValidIsoCalendarDate(occurredOn)) {
    errors.occurredOn = "Ingresá una fecha válida.";
  } else if (occurredOn > todayArgentina()) {
    errors.occurredOn = "La fecha no puede ser futura.";
  }

  const trimmedPoints = values.points.trim();
  const parsedPoints = Number(trimmedPoints);
  if (!trimmedPoints || !Number.isInteger(parsedPoints)) {
    errors.points = "Ingresá una cantidad entera de puntos.";
  } else if (parsedPoints === 0) {
    errors.points = "El puntaje tiene que ser distinto de cero.";
  }

  const reason = values.reason.trim();
  if (!reason) {
    errors.reason = "Escribí el motivo del movimiento.";
  } else if (reason.length > 200) {
    errors.reason = "El motivo no puede superar los 200 caracteres.";
  }

  if (values.detail.trim().length > 1000) {
    errors.detail = "El detalle no puede superar los 1000 caracteres.";
  }

  return errors;
}

export function validateReversalValues(
  values: ReversalFormValues,
): Partial<Record<ReversalField, string>> {
  const errors: Partial<Record<ReversalField, string>> = {};
  const reason = values.reason.trim();
  if (!reason) {
    errors.reason = "Escribí un motivo para la reversa.";
  } else if (reason.length > 200) {
    errors.reason = "El motivo no puede superar los 200 caracteres.";
  }
  if (values.detail.trim().length > 1000) {
    errors.detail = "El detalle no puede superar los 1000 caracteres.";
  }
  return errors;
}
