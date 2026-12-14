import { todayArgentina } from "../lib/datetime.ts";
import { sanitizeHexColor } from "../lib/ranking.ts";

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

export type FieldErrors<K extends string> = Partial<Record<K, string | undefined>>;

const ISO_DATE_RE = /^\d{4}-\d{2}-\d{2}$/;

function isValidIsoCalendarDate(value: string): boolean {
  if (!ISO_DATE_RE.test(value)) return false;
  const [y, m, d] = value.split("-").map(Number);
  if (y === undefined || m === undefined || d === undefined) return false;
  const dt = new Date(Date.UTC(y, m - 1, d));
  return dt.getUTCFullYear() === y && dt.getUTCMonth() === m - 1 && dt.getUTCDate() === d;
}

export function clearFieldError<K extends string>(prev: FieldErrors<K>, key: K): FieldErrors<K> {
  if (prev[key] === undefined) return prev;
  const next = { ...prev };
  delete next[key];
  return next;
}

export function validateCourseValues(values: CourseFormValues): FieldErrors<CourseField> {
  const errors: FieldErrors<CourseField> = {};
  const name = values.name.trim();
  if (!name) {
    errors.name = "Escribí un nombre para el curso.";
  } else if (name.length > 80) {
    errors.name = "El nombre no puede superar los 80 caracteres.";
  }

  const color = values.color.trim();
  if (color && !sanitizeHexColor(color)) {
    errors.color = "Usá un color hexadecimal válido, por ejemplo #1b4332.";
  }

  const badge = values.badge.trim();
  if (badge.length > 32) {
    errors.badge = "La sigla o distintivo no puede superar los 32 caracteres.";
  }

  return errors;
}

export function validateStageValues(values: StageFormValues): FieldErrors<StageField> {
  const errors: FieldErrors<StageField> = {};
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
): FieldErrors<DisciplineField> {
  const errors: FieldErrors<DisciplineField> = {};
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

export function validatePointEntryValues(
  values: PointEntryFormValues,
): FieldErrors<PointEntryField> {
  const errors: FieldErrors<PointEntryField> = {};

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

export function validateReversalValues(values: ReversalFormValues): FieldErrors<ReversalField> {
  const errors: FieldErrors<ReversalField> = {};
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
