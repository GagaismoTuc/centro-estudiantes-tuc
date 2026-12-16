import type { components } from "../api/schema.gen.ts";
import { formatDate, todayArgentina } from "./datetime.ts";

export type EventCategory = components["schemas"]["EventCategory"];
export type EventStatus = components["schemas"]["EventStatus"];

export const EVENT_CATEGORIES: { value: EventCategory; label: string }[] = [
  { value: "deportiva", label: "Deportiva" },
  { value: "cultural", label: "Cultural" },
  { value: "solidaria", label: "Solidaria" },
  { value: "institucional", label: "Institucional" },
  { value: "recreativa", label: "Recreativa" },
];

export const EVENT_STATUS_LABELS: Record<EventStatus, string> = {
  draft: "Borrador",
  published: "Publicado",
  cancelled: "Cancelado",
};

export function eventCategoryLabel(category: string): string {
  return EVENT_CATEGORIES.find((item) => item.value === category)?.label ?? category;
}

export function formatEventDateRange(startsOn: string, endsOn: string): string {
  return startsOn === endsOn ? formatDate(startsOn) : `${formatDate(startsOn)} al ${formatDate(endsOn)}`;
}

export function formatEventTimeRange(startTime?: string | null, endTime?: string | null): string | null {
  if (!startTime) return null;
  if (!endTime) return `${startTime} hs`;
  return `${startTime} a ${endTime} hs`;
}

export function isUpcomingEvent(endsOn: string, today: string = todayArgentina()): boolean {
  return endsOn >= today;
}
