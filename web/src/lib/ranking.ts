export interface RankingPrefill {
  schoolYearId?: string | undefined;
  stageId?: string | undefined;
  disciplineId?: string | undefined;
  courseIds?: string[] | undefined;
}

const HEX_COLOR_RE = /^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/;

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
