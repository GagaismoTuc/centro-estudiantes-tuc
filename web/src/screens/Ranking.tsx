import {
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type FormEvent,
} from "react";
import { call } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { errorFields, errorMessage } from "../api/errors.ts";
import type { components } from "../api/schema.gen.ts";
import { ConfirmDialog } from "../components/ConfirmDialog.tsx";
import { FormStatus, type Status } from "../components/Form.tsx";
import { formatDate, todayArgentina } from "../lib/datetime.ts";
import {
  formatPoints,
  formatRank,
  parseRankingPrefill,
  reorderIds,
  sanitizeHexColor,
  type RankingPrefill,
} from "../lib/ranking.ts";
import {
  clearFieldError,
  validateCourseValues,
  validateDisciplineValues,
  validatePointEntryValues,
  validateReversalValues,
  validateStageValues,
  type CourseField,
  type CourseFormValues,
  type DisciplineField,
  type DisciplineFormValues,
  type FieldErrors,
  type PointEntryField,
  type PointEntryFormValues,
  type ReversalField,
  type ReversalFormValues,
  type StageField,
  type StageFormValues,
} from "./rankingValidation.ts";
import { Link, usePathname } from "../lib/router.tsx";

export type { RankingPrefill } from "../lib/ranking.ts";

type CalendarEvent = components["schemas"]["CalendarEvent"];
type Course = components["schemas"]["Course"];
type CourseStanding = components["schemas"]["CourseStanding"];
type PointEntry = components["schemas"]["PointEntry"];
type RankingDiscipline = components["schemas"]["RankingDiscipline"];
type RankingStage = components["schemas"]["RankingStage"];
type SchoolYear = components["schemas"]["SchoolYear"];

interface LoadedRankingData {
  standings: CourseStanding[];
  courses: Course[];
  stages: RankingStage[];
  entries: PointEntry[];
  canManage: boolean;
  canManageCourses: boolean;
}

function FieldInlineError({ id, message }: { id: string; message?: string | undefined }) {
  if (!message) return null;
  return (
    <p id={id} role="alert" className="field__error">
      {message}
    </p>
  );
}

function CourseBadgeChip({ course }: { course: Pick<Course, "name" | "color" | "badge"> }) {
  const safeColor = sanitizeHexColor(course.color);
  const style = safeColor ? ({ "--course-color": safeColor } as CSSProperties) : undefined;
  return (
    <span className="ranking-course-chip" style={style}>
      {safeColor && <span className="ranking-course-swatch" aria-hidden="true" />}
      <span className="ranking-course-chip__name">
        <bdi>{course.name}</bdi>
      </span>
      {course.badge && (
        <span className="badge ranking-course-chip__badge">
          <bdi>{course.badge}</bdi>
        </span>
      )}
    </span>
  );
}

function StageDisciplineForm({
  stageId,
  disabled,
  onCreate,
}: {
  stageId: string;
  disabled: boolean;
  onCreate: (stageId: string, values: DisciplineFormValues) => Promise<{ ok: boolean; code?: string }>;
}) {
  const baseId = useId();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [errors, setErrors] = useState<FieldErrors<DisciplineField>>({});
  const [related, setRelated] = useState<string[]>([]);
  const [statusError, setStatusError] = useState<Status>(null);
  const [saving, setSaving] = useState(false);

  const nameRef = useRef<HTMLInputElement>(null);
  const descRef = useRef<HTMLInputElement>(null);
  const focusNext = useRef<HTMLElement | null>(null);

  useEffect(() => {
    if (focusNext.current) {
      focusNext.current.focus();
      focusNext.current = null;
    }
  }, [errors, related]);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const nextErrors = validateDisciplineValues({ name, description });
    if (nextErrors.name || nextErrors.description) {
      setErrors(nextErrors);
      setRelated([]);
      const target = nextErrors.name ? nameRef.current : descRef.current;
      focusNext.current = target;
      target?.focus();
      return;
    }

    setErrors({});
    setRelated([]);
    setStatusError(null);
    setSaving(true);
    const result = await onCreate(stageId, { name: name.trim(), description: description.trim() });
    setSaving(false);

    if (result.ok) {
      setName("");
      setDescription("");
      return;
    }

    if (result.code) {
      setStatusError({ tone: "error", text: errorMessage(result.code, "ranking") });
      const affected = errorFields(result.code);
      setRelated(affected);
      const target = affected.includes("description") ? descRef.current : affected.includes("name") ? nameRef.current : null;
      if (target) {
        focusNext.current = target;
        target.focus();
      }
    }
  }

  return (
    <form className="ranking-discipline-form" noValidate onSubmit={(e) => void handleSubmit(e)}>
      <div className="ranking-discipline-form__fields">
        <div className="field">
          <label htmlFor={`${baseId}-disc-name`}>Nueva disciplina</label>
          <input
            ref={nameRef}
            id={`${baseId}-disc-name`}
            name="name"
            type="text"
            maxLength={120}
            value={name}
            disabled={disabled || saving}
            aria-invalid={errors.name || related.includes("name") ? true : undefined}
            aria-describedby={errors.name ? `${baseId}-disc-name-error` : undefined}
            onChange={(e) => {
              setName(e.target.value);
              setErrors((prev) => clearFieldError(prev, "name"));
            }}
          />
          <FieldInlineError id={`${baseId}-disc-name-error`} message={errors.name} />
        </div>
        <div className="field">
          <label htmlFor={`${baseId}-disc-desc`}>Descripción (opcional)</label>
          <input
            ref={descRef}
            id={`${baseId}-disc-desc`}
            name="description"
            type="text"
            maxLength={500}
            value={description}
            disabled={disabled || saving}
            aria-invalid={errors.description || related.includes("description") ? true : undefined}
            aria-describedby={errors.description ? `${baseId}-disc-desc-error` : undefined}
            onChange={(e) => {
              setDescription(e.target.value);
              setErrors((prev) => clearFieldError(prev, "description"));
            }}
          />
          <FieldInlineError id={`${baseId}-disc-desc-error`} message={errors.description} />
        </div>
      </div>
      <FormStatus status={statusError} />
      <button type="submit" className="button button--secondary button--small" disabled={disabled || saving}>
        Agregar disciplina
      </button>
    </form>
  );
}

export function Ranking({ initialPrefill }: { initialPrefill?: RankingPrefill | undefined }) {
  const pathname = usePathname();
  const baseId = useId();

  const resolvedPrefill = useMemo<RankingPrefill>(() => {
    const urlPrefill = parseRankingPrefill(
      typeof window !== "undefined" ? window.location.search : "",
      typeof window !== "undefined" ? window.history.state : null,
    );
    return {
      schoolYearId: initialPrefill?.schoolYearId ?? urlPrefill.schoolYearId,
      stageId: initialPrefill?.stageId ?? urlPrefill.stageId,
      disciplineId: initialPrefill?.disciplineId ?? urlPrefill.disciplineId,
      courseIds: initialPrefill?.courseIds ?? urlPrefill.courseIds,
    };
  }, [
    initialPrefill?.schoolYearId,
    initialPrefill?.stageId,
    initialPrefill?.disciplineId,
    initialPrefill?.courseIds?.join(","),
    pathname,
    typeof window !== "undefined" ? window.location.search : "",
  ]);

  const [schoolYears, setSchoolYears] = useState<SchoolYear[]>([]);
  const [selectedYearId, setSelectedYearId] = useState<string>("");
  const [loadingYears, setLoadingYears] = useState(true);
  const [yearsError, setYearsError] = useState<Status>(null);

  const [data, setData] = useState<LoadedRankingData | null>(null);
  const [loadingData, setLoadingData] = useState(false);
  const [dataError, setDataError] = useState<Status>(null);
  const requestSeqRef = useRef(0);
  const appliedPrefillKeyRef = useRef("");

  const [eventsByYear, setEventsByYear] = useState<Record<string, CalendarEvent[]>>({});
  const [loadingEvents, setLoadingEvents] = useState(false);

  const [editingCourse, setEditingCourse] = useState<Course | null>(null);
  const [courseValues, setCourseValues] = useState<CourseFormValues>({ name: "", color: "", badge: "" });
  const [courseErrors, setCourseErrors] = useState<FieldErrors<CourseField>>({});
  const [courseRelated, setCourseRelated] = useState<string[]>([]);
  const [courseStatus, setCourseStatus] = useState<Status>(null);
  const [savingCourse, setSavingCourse] = useState(false);
  const [archiveTarget, setArchiveTarget] = useState<Course | null>(null);
  const [archiving, setArchiving] = useState(false);

  const courseNameRef = useRef<HTMLInputElement>(null);
  const courseColorRef = useRef<HTMLInputElement>(null);
  const courseBadgeRef = useRef<HTMLInputElement>(null);
  const courseFocusNext = useRef<HTMLElement | null>(null);

  const [editingStage, setEditingStage] = useState<RankingStage | null>(null);
  const [stageValues, setStageValues] = useState<StageFormValues>({ name: "", eventId: "" });
  const [stageErrors, setStageErrors] = useState<FieldErrors<StageField>>({});
  const [stageRelated, setStageRelated] = useState<string[]>([]);
  const [stageStatus, setStageStatus] = useState<Status>(null);
  const [savingStage, setSavingStage] = useState(false);
  const [showEventLink, setShowEventLink] = useState(false);
  const [reorderingStage, setReorderingStage] = useState(false);

  const [editingDiscipline, setEditingDiscipline] = useState<RankingDiscipline | null>(null);
  const [editDiscValues, setEditDiscValues] = useState<DisciplineFormValues>({ name: "", description: "" });
  const [editDiscError, setEditDiscError] = useState<Status>(null);
  const [savingDiscipline, setSavingDiscipline] = useState(false);

  const stageNameRef = useRef<HTMLInputElement>(null);
  const stageFocusNext = useRef<HTMLElement | null>(null);

  const [pointValues, setPointValues] = useState<PointEntryFormValues>(() => ({
    stageId: resolvedPrefill.stageId ?? "",
    disciplineId: resolvedPrefill.disciplineId ?? "",
    courseIds: resolvedPrefill.courseIds ?? [],
    occurredOn: todayArgentina(),
    points: "",
    reason: "",
    detail: "",
  }));
  const [pointErrors, setPointErrors] = useState<FieldErrors<PointEntryField>>({});
  const [pointRelated, setPointRelated] = useState<string[]>([]);
  const [pointStatus, setPointStatus] = useState<Status>(null);
  const [savingPoint, setSavingPoint] = useState(false);

  const pointStageRef = useRef<HTMLSelectElement>(null);
  const pointDisciplineRef = useRef<HTMLSelectElement>(null);
  const firstCourseCheckRef = useRef<HTMLInputElement>(null);
  const pointDateRef = useRef<HTMLInputElement>(null);
  const pointValueRef = useRef<HTMLInputElement>(null);
  const pointReasonRef = useRef<HTMLInputElement>(null);
  const pointDetailRef = useRef<HTMLTextAreaElement>(null);
  const pointFocusNext = useRef<HTMLElement | null>(null);

  const [filterCourseId, setFilterCourseId] = useState("");
  const [filterStageId, setFilterStageId] = useState("");
  const [reversalTarget, setReversalTarget] = useState<PointEntry | null>(null);
  const [reversalValues, setReversalValues] = useState<ReversalFormValues>({ reason: "", detail: "" });
  const [reversalErrors, setReversalErrors] = useState<FieldErrors<ReversalField>>({});
  const [reversalServerError, setReversalServerError] = useState<Status>(null);
  const [reversing, setReversing] = useState(false);
  const reversalReasonRef = useRef<HTMLTextAreaElement>(null);
  const reversalDetailRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    let active = true;
    async function loadYears() {
      setLoadingYears(true);
      setYearsError(null);
      const res = await call(apiClient.GET("/school-years"));
      if (!active) return;
      setLoadingYears(false);
      if (!res.ok) {
        setYearsError({ tone: "error", text: errorMessage(res.code, "ranking") });
        return;
      }
      const list = res.data.schoolYears;
      setSchoolYears(list);
      const prefilledYear = resolvedPrefill.schoolYearId
        ? list.find((y) => y.id === resolvedPrefill.schoolYearId)
        : undefined;
      const activeYear = list.find((y) => y.status === "active");
      setSelectedYearId((prefilledYear ?? activeYear ?? list[0])?.id ?? "");
    }
    void loadYears();
    return () => {
      active = false;
    };
  }, [resolvedPrefill.schoolYearId]);

  const loadYearData = useCallback(async (yearId: string) => {
    if (!yearId) {
      setData(null);
      return;
    }
    const seq = ++requestSeqRef.current;
    setLoadingData(true);
    setDataError(null);

    const [boardRes, coursesRes, stagesRes, entriesRes] = await Promise.all([
      call(apiClient.GET("/ranking/leaderboard", { params: { query: { schoolYearId: yearId } } })),
      call(apiClient.GET("/courses", { params: { query: { schoolYearId: yearId, includeArchived: true } } })),
      call(apiClient.GET("/ranking/stages", { params: { query: { schoolYearId: yearId } } })),
      call(apiClient.GET("/ranking/point-entries", { params: { query: { schoolYearId: yearId } } })),
    ]);

    if (seq !== requestSeqRef.current) return;
    setLoadingData(false);

    if (!boardRes.ok) {
      setDataError({ tone: "error", text: errorMessage(boardRes.code, "ranking") });
      return;
    }
    if (!coursesRes.ok) {
      setDataError({ tone: "error", text: errorMessage(coursesRes.code, "ranking") });
      return;
    }
    if (!stagesRes.ok) {
      setDataError({ tone: "error", text: errorMessage(stagesRes.code, "ranking") });
      return;
    }
    if (!entriesRes.ok) {
      setDataError({ tone: "error", text: errorMessage(entriesRes.code, "ranking") });
      return;
    }

    setData({
      standings: boardRes.data.standings,
      courses: coursesRes.data.courses,
      stages: stagesRes.data.stages,
      entries: entriesRes.data.entries,
      canManage: boardRes.data.canManage,
      canManageCourses: boardRes.data.canManageCourses,
    });
  }, []);

  useEffect(() => {
    if (selectedYearId) {
      void loadYearData(selectedYearId);
    }
  }, [selectedYearId, loadYearData]);

  useEffect(() => {
    if (!data || !selectedYearId) return;
    const stages = data.stages;
    const activeIds = new Set(data.courses.filter((c) => !c.archivedAt).map((c) => c.id));
    const prefillKey = `${selectedYearId}|${resolvedPrefill.stageId ?? ""}|${resolvedPrefill.disciplineId ?? ""}|${(resolvedPrefill.courseIds ?? []).join(",")}`;
    const shouldApplyPrefill = appliedPrefillKeyRef.current !== prefillKey;
    appliedPrefillKeyRef.current = prefillKey;

    setPointValues((prev) => {
      let nextStageId = prev.stageId;
      if (shouldApplyPrefill && resolvedPrefill.stageId && stages.some((s) => s.id === resolvedPrefill.stageId)) {
        nextStageId = resolvedPrefill.stageId;
      } else if (!nextStageId || !stages.some((s) => s.id === nextStageId)) {
        nextStageId = stages[0]?.id ?? "";
      }

      const stageObj = stages.find((s) => s.id === nextStageId);
      let nextDisciplineId = prev.disciplineId;
      if (
        shouldApplyPrefill &&
        resolvedPrefill.disciplineId &&
        stageObj?.disciplines.some((d) => d.id === resolvedPrefill.disciplineId)
      ) {
        nextDisciplineId = resolvedPrefill.disciplineId;
      } else if (nextDisciplineId && !stageObj?.disciplines.some((d) => d.id === nextDisciplineId)) {
        nextDisciplineId = "";
      }

      let nextCourseIds = prev.courseIds.filter((id) => activeIds.has(id));
      if (shouldApplyPrefill && resolvedPrefill.courseIds && resolvedPrefill.courseIds.length > 0) {
        const prefilledValid = resolvedPrefill.courseIds.filter((id) => activeIds.has(id));
        if (prefilledValid.length > 0) {
          nextCourseIds = prefilledValid;
        }
      }

      if (
        nextStageId === prev.stageId &&
        nextDisciplineId === prev.disciplineId &&
        nextCourseIds.join(",") === prev.courseIds.join(",")
      ) {
        return prev;
      }
      return {
        ...prev,
        stageId: nextStageId,
        disciplineId: nextDisciplineId,
        courseIds: nextCourseIds,
      };
    });
  }, [data, selectedYearId, resolvedPrefill.stageId, resolvedPrefill.disciplineId, resolvedPrefill.courseIds]);

  useEffect(() => {
    if (courseFocusNext.current) {
      courseFocusNext.current.focus();
      courseFocusNext.current = null;
    }
  }, [courseErrors, courseRelated]);

  useEffect(() => {
    if (stageFocusNext.current) {
      stageFocusNext.current.focus();
      stageFocusNext.current = null;
    }
  }, [stageErrors, stageRelated]);

  useEffect(() => {
    if (pointFocusNext.current) {
      pointFocusNext.current.focus();
      pointFocusNext.current = null;
    }
  }, [pointErrors, pointRelated]);

  const selectedYear = schoolYears.find((y) => y.id === selectedYearId) ?? null;
  const isClosedYear = selectedYear?.status === "closed";
  const canMutateCourses = Boolean(data?.canManageCourses && !isClosedYear);
  const canMutateRanking = Boolean(data?.canManage && !isClosedYear);

  const activeCourses = useMemo(
    () => (data?.courses ?? []).filter((c) => !c.archivedAt),
    [data?.courses],
  );
  const archivedCourses = useMemo(
    () => (data?.courses ?? []).filter((c) => Boolean(c.archivedAt)),
    [data?.courses],
  );
  const orderedStages = useMemo(
    () => [...(data?.stages ?? [])].sort((a, b) => a.sortOrder - b.sortOrder),
    [data?.stages],
  );

  const selectedPointStage = orderedStages.find((s) => s.id === pointValues.stageId) ?? null;
  const pointDisciplines = selectedPointStage?.disciplines ?? [];

  const championStandings = useMemo(
    () => (data?.standings ?? []).filter((s) => s.isChampion),
    [data?.standings],
  );

  const filteredEntries = useMemo(() => {
    return (data?.entries ?? []).filter((entry) => {
      if (filterCourseId && entry.courseId !== filterCourseId) return false;
      if (filterStageId && entry.stageId !== filterStageId) return false;
      return true;
    });
  }, [data?.entries, filterCourseId, filterStageId]);

  async function ensureEventsLoaded(yearId: string) {
    if (!yearId || eventsByYear[yearId] || loadingEvents) return;
    setLoadingEvents(true);
    const res = await call(apiClient.GET("/events", { params: { query: { schoolYearId: yearId } } }));
    setLoadingEvents(false);
    if (res.ok) {
      setEventsByYear((prev) => ({ ...prev, [yearId]: res.data.events }));
    }
  }

  function courseFieldRef(field: CourseField): HTMLInputElement | null {
    if (field === "name") return courseNameRef.current;
    if (field === "color") return courseColorRef.current;
    return courseBadgeRef.current;
  }

  async function handleCourseSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed: CourseFormValues = {
      name: courseValues.name.trim(),
      color: courseValues.color.trim(),
      badge: courseValues.badge.trim(),
    };
    const nextErrors = validateCourseValues(trimmed);
    const order: CourseField[] = ["name", "color", "badge"];
    const firstInvalid = order.find((f) => Boolean(nextErrors[f]));
    if (firstInvalid) {
      setCourseErrors(nextErrors);
      setCourseRelated([]);
      setCourseStatus(null);
      const target = courseFieldRef(firstInvalid);
      courseFocusNext.current = target;
      target?.focus();
      return;
    }

    setCourseErrors({});
    setCourseRelated([]);
    setCourseStatus(null);
    setSavingCourse(true);

    const res = editingCourse
      ? await call(
          apiClient.PATCH("/courses/{id}", {
            params: { path: { id: editingCourse.id } },
            body: {
              name: trimmed.name,
              color: trimmed.color || null,
              badge: trimmed.badge || null,
            },
          }),
        )
      : await call(
          apiClient.POST("/courses", {
            body: {
              schoolYearId: selectedYearId,
              name: trimmed.name,
              color: trimmed.color || null,
              badge: trimmed.badge || null,
            },
          }),
        );

    setSavingCourse(false);
    if (!res.ok) {
      setCourseStatus({ tone: "error", text: errorMessage(res.code, "ranking") });
      const affected = errorFields(res.code);
      setCourseRelated(affected);
      const firstServer = (affected.find((f): f is CourseField => f === "name" || f === "color" || f === "badge") ?? null);
      const target = firstServer ? courseFieldRef(firstServer) : null;
      if (target) {
        courseFocusNext.current = target;
        target.focus();
      }
      return;
    }

    setCourseStatus({
      tone: "ok",
      text: editingCourse ? "Curso actualizado." : "Curso creado.",
    });
    setEditingCourse(null);
    setCourseValues({ name: "", color: "", badge: "" });
    await loadYearData(selectedYearId);
  }

  async function confirmArchiveCourse() {
    if (!archiveTarget) return;
    setArchiving(true);
    setCourseStatus(null);
    const res = await call(
      apiClient.POST("/courses/{id}/archive", { params: { path: { id: archiveTarget.id } } }),
    );
    setArchiving(false);
    setArchiveTarget(null);
    if (!res.ok) {
      setCourseStatus({ tone: "error", text: errorMessage(res.code, "ranking") });
      return;
    }
    setCourseStatus({ tone: "ok", text: "Curso archivado." });
    await loadYearData(selectedYearId);
  }

  async function handleUnarchiveCourse(course: Course) {
    setCourseStatus(null);
    const res = await call(
      apiClient.POST("/courses/{id}/unarchive", { params: { path: { id: course.id } } }),
    );
    if (!res.ok) {
      setCourseStatus({ tone: "error", text: errorMessage(res.code, "ranking") });
      return;
    }
    setCourseStatus({ tone: "ok", text: "Curso restaurado." });
    await loadYearData(selectedYearId);
  }

  async function handleStageSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed: StageFormValues = {
      name: stageValues.name.trim(),
      eventId: stageValues.eventId.trim(),
    };
    const nextErrors = validateStageValues(trimmed);
    if (nextErrors.name) {
      setStageErrors(nextErrors);
      setStageRelated([]);
      setStageStatus(null);
      stageFocusNext.current = stageNameRef.current;
      stageNameRef.current?.focus();
      return;
    }

    setStageErrors({});
    setStageRelated([]);
    setStageStatus(null);
    setSavingStage(true);

    const res = editingStage
      ? await call(
          apiClient.PATCH("/ranking/stages/{id}", {
            params: { path: { id: editingStage.id } },
            body: {
              name: trimmed.name,
              eventId: trimmed.eventId || null,
            },
          }),
        )
      : await call(
          apiClient.POST("/ranking/stages", {
            body: {
              schoolYearId: selectedYearId,
              name: trimmed.name,
              eventId: trimmed.eventId || null,
            },
          }),
        );

    setSavingStage(false);
    if (!res.ok) {
      setStageStatus({ tone: "error", text: errorMessage(res.code, "ranking") });
      const affected = errorFields(res.code);
      setStageRelated(affected);
      if (affected.includes("name")) {
        stageFocusNext.current = stageNameRef.current;
        stageNameRef.current?.focus();
      }
      return;
    }

    setStageStatus({
      tone: "ok",
      text: editingStage ? "Etapa actualizada." : "Etapa agregada.",
    });
    setEditingStage(null);
    setStageValues({ name: "", eventId: "" });
    await loadYearData(selectedYearId);
  }

  async function handleMoveStage(index: number, direction: -1 | 1) {
    const ids = orderedStages.map((s) => s.id);
    const reordered = reorderIds(ids, index, direction);
    if (reordered.join(",") === ids.join(",")) return;
    setReorderingStage(true);
    setStageStatus(null);
    const res = await call(
      apiClient.POST("/ranking/stages/reorder", {
        body: { schoolYearId: selectedYearId, stageIds: reordered },
      }),
    );
    setReorderingStage(false);
    if (!res.ok) {
      setStageStatus({ tone: "error", text: errorMessage(res.code, "ranking") });
      return;
    }
    await loadYearData(selectedYearId);
  }

  async function handleCreateDiscipline(
    stageId: string,
    values: DisciplineFormValues,
  ): Promise<{ ok: boolean; code?: string }> {
    const res = await call(
      apiClient.POST("/ranking/stages/{id}/disciplines", {
        params: { path: { id: stageId } },
        body: {
          name: values.name,
          description: values.description || null,
        },
      }),
    );
    if (!res.ok) {
      return { ok: false, code: res.code };
    }
    await loadYearData(selectedYearId);
    return { ok: true };
  }

  async function handleSaveEditedDiscipline(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!editingDiscipline) return;
    const trimmed = {
      name: editDiscValues.name.trim(),
      description: editDiscValues.description.trim(),
    };
    const nextErrors = validateDisciplineValues(trimmed);
    if (nextErrors.name || nextErrors.description) {
      setEditDiscError({ tone: "error", text: nextErrors.name ?? nextErrors.description ?? "Revisá los datos." });
      return;
    }
    setSavingDiscipline(true);
    setEditDiscError(null);
    const res = await call(
      apiClient.PATCH("/ranking/disciplines/{id}", {
        params: { path: { id: editingDiscipline.id } },
        body: {
          name: trimmed.name,
          description: trimmed.description || null,
        },
      }),
    );
    setSavingDiscipline(false);
    if (!res.ok) {
      setEditDiscError({ tone: "error", text: errorMessage(res.code, "ranking") });
      return;
    }
    setEditingDiscipline(null);
    await loadYearData(selectedYearId);
  }

  function pointFieldRef(field: PointEntryField): HTMLElement | null {
    switch (field) {
      case "stageId":
        return pointStageRef.current;
      case "disciplineId":
        return pointDisciplineRef.current;
      case "courses":
        return firstCourseCheckRef.current;
      case "occurredOn":
        return pointDateRef.current;
      case "points":
        return pointValueRef.current;
      case "reason":
        return pointReasonRef.current;
      case "detail":
        return pointDetailRef.current;
    }
  }

  function mapServerPointField(code: string): PointEntryField | null {
    if (code === "reason_too_long") return "reason";
    const fields = errorFields(code);
    for (const f of fields) {
      if (
        f === "stageId" ||
        f === "disciplineId" ||
        f === "courses" ||
        f === "occurredOn" ||
        f === "points" ||
        f === "reason" ||
        f === "detail"
      ) {
        return f;
      }
    }
    return null;
  }

  async function handlePointEntrySubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const nextErrors = validatePointEntryValues(pointValues);
    const order: PointEntryField[] = [
      "stageId",
      "courses",
      "occurredOn",
      "points",
      "reason",
      "detail",
    ];
    const firstInvalid = order.find((f) => Boolean(nextErrors[f]));
    if (firstInvalid) {
      setPointErrors(nextErrors);
      setPointRelated([]);
      setPointStatus(null);
      const target = pointFieldRef(firstInvalid);
      pointFocusNext.current = target;
      target?.focus();
      return;
    }

    setPointErrors({});
    setPointRelated([]);
    setPointStatus(null);
    setSavingPoint(true);

    const parsedPoints = Number(pointValues.points.trim());
    const remainingCourses: string[] = [];
    let recordedCount = 0;
    let firstFailureCode: string | null = null;

    for (let i = 0; i < pointValues.courseIds.length; i += 1) {
      const courseId = pointValues.courseIds[i];
      if (!courseId) continue;
      const res = await call(
        apiClient.POST("/ranking/point-entries", {
          body: {
            schoolYearId: selectedYearId,
            stageId: pointValues.stageId,
            disciplineId: pointValues.disciplineId || null,
            courseId,
            points: parsedPoints,
            occurredOn: pointValues.occurredOn,
            reason: pointValues.reason.trim(),
            detail: pointValues.detail.trim() || null,
          },
        }),
      );
      if (res.ok) {
        recordedCount += 1;
      } else {
        firstFailureCode = res.code;
        remainingCourses.push(...pointValues.courseIds.slice(i));
        break;
      }
    }

    setSavingPoint(false);
    if (firstFailureCode) {
      setPointStatus({ tone: "error", text: errorMessage(firstFailureCode, "ranking") });
      setPointValues((prev) => ({ ...prev, courseIds: remainingCourses }));
      const field = mapServerPointField(firstFailureCode);
      if (field) {
        setPointRelated([field]);
        const target = pointFieldRef(field);
        pointFocusNext.current = target;
        target?.focus();
      }
      if (recordedCount > 0) {
        await loadYearData(selectedYearId);
      }
      return;
    }

    setPointStatus({
      tone: "ok",
      text:
        recordedCount === 1
          ? "Movimiento de puntos registrado."
          : `Se registraron ${recordedCount} movimientos de puntos.`,
    });
    setPointValues((prev) => ({
      ...prev,
      points: "",
      reason: "",
      detail: "",
    }));
    await loadYearData(selectedYearId);
  }

  async function confirmReversal() {
    if (!reversalTarget) return;
    const trimmed = {
      reason: reversalValues.reason.trim(),
      detail: reversalValues.detail.trim(),
    };
    const nextErrors = validateReversalValues(trimmed);
    if (nextErrors.reason || nextErrors.detail) {
      setReversalErrors(nextErrors);
      setReversalServerError(null);
      if (nextErrors.reason) reversalReasonRef.current?.focus();
      else reversalDetailRef.current?.focus();
      return;
    }

    setReversalErrors({});
    setReversalServerError(null);
    setReversing(true);
    const res = await call(
      apiClient.POST("/ranking/point-entries/{id}/reversal", {
        params: { path: { id: reversalTarget.id } },
        body: {
          reason: trimmed.reason,
          detail: trimmed.detail || null,
        },
      }),
    );
    setReversing(false);
    if (!res.ok) {
      setReversalServerError({ tone: "error", text: errorMessage(res.code, "ranking") });
      return;
    }

    setReversalTarget(null);
    setReversalValues({ reason: "", detail: "" });
    setReversalErrors({});
    await loadYearData(selectedYearId);
  }

  const standingsHeadingId = `${baseId}-standings`;
  const coursesHeadingId = `${baseId}-courses`;
  const archivedHeadingId = `${baseId}-archived`;
  const stagesHeadingId = `${baseId}-stages`;
  const pointsHeadingId = `${baseId}-points`;
  const historyHeadingId = `${baseId}-history`;

  if (loadingYears) {
    return (
      <section className="panel">
        <p className="muted">Cargando ciclos lectivos…</p>
      </section>
    );
  }

  if (yearsError) {
    return (
      <section className="panel">
        <FormStatus status={yearsError} />
      </section>
    );
  }

  if (schoolYears.length === 0) {
    return (
      <section className="panel">
        <h2>Todavía no hay ciclos lectivos</h2>
        <p className="muted">
          Para cargar cursos y puntos del ranking primero necesitás crear un ciclo lectivo activo.
        </p>
        <Link to="/ciclos" className="button button--primary button--small">
          Ir a Ciclos lectivos
        </Link>
      </section>
    );
  }

  const eventsForSelectedYear = eventsByYear[selectedYearId] ?? [];

  return (
    <div className="stack ranking-screen">
      <header className="page-header ranking-header">
        <div>
          <p className="eyebrow">Participación estudiantil</p>
          <h1>Ranking intercursos</h1>
          <p className="muted">
            Administrá cursos, etapas, disciplinas y el historial inmutable de puntos por ciclo lectivo.
          </p>
        </div>
        <div className="field ranking-year-select">
          <label htmlFor={`${baseId}-school-year`}>Ciclo lectivo</label>
          <select
            id={`${baseId}-school-year`}
            value={selectedYearId}
            onChange={(e) => {
              setSelectedYearId(e.target.value);
              setFilterCourseId("");
              setFilterStageId("");
              setEditingCourse(null);
              setEditingStage(null);
              setEditingDiscipline(null);
            }}
          >
            {schoolYears.map((y) => (
              <option key={y.id} value={y.id}>
                {y.name} {y.status === "active" ? "(Vigente)" : "(Cerrado)"}
              </option>
            ))}
          </select>
        </div>
      </header>

      {isClosedYear && (
        <p className="notice" role="status">
          Este ciclo lectivo está cerrado. Se muestra en modo solo lectura.
        </p>
      )}

      {!isClosedYear && data && data.canManageCourses && !data.canManage && (
        <p className="notice" role="status">
          Podés crear, editar y archivar cursos. Mientras haya una Comisión Directiva activa, solo la Comisión Directiva puede gestionar etapas y puntos.
        </p>
      )}

      {loadingData && !data && (
        <section className="panel">
          <p className="muted">Cargando ranking…</p>
        </section>
      )}

      {dataError && (
        <section className="panel">
          <FormStatus status={dataError} />
        </section>
      )}

      {data && (
        <>
          <section className="panel" aria-labelledby={standingsHeadingId}>
            <h2 id={standingsHeadingId}>Tabla de posiciones</h2>
            {isClosedYear && championStandings.length > 0 && (
              <div className="ranking-champion-banner" role="region" aria-label="Campeones del ciclo">
                <p className="ranking-champion-banner__label">
                  {championStandings.length === 1 ? "Campeón del ciclo" : "Campeones del ciclo"}
                </p>
                <div className="ranking-champion-banner__names">
                  {championStandings.map((c) => (
                    <CourseBadgeChip key={c.course.id} course={c.course} />
                  ))}
                </div>
              </div>
            )}

            {data.standings.length === 0 ? (
              <p className="muted">Todavía no hay cursos activos en este ciclo.</p>
            ) : (
              <ol className="ranking-board">
                {data.standings.map((s) => {
                  const safeColor = sanitizeHexColor(s.course.color);
                  const style = safeColor
                    ? ({ "--course-color": safeColor } as CSSProperties)
                    : undefined;
                  return (
                    <li
                      key={s.course.id}
                      className="ranking-board__item"
                      data-top={s.rank <= 3 ? String(s.rank) : undefined}
                      style={style}
                    >
                      <span className="ranking-board__rank">{formatRank(s.rank)}</span>
                      <div className="ranking-board__course">
                        <CourseBadgeChip course={s.course} />
                        {s.isChampion && <span className="badge" data-tone="ok">Campeón</span>}
                      </div>
                      <span
                        className={`ranking-board__points ${
                          s.totalPoints < 0 ? "ranking-points--neg" : "ranking-points--pos"
                        }`}
                      >
                        {formatPoints(s.totalPoints)}
                      </span>
                    </li>
                  );
                })}
              </ol>
            )}
          </section>

          {canMutateRanking && (
            <section className="panel" aria-labelledby={pointsHeadingId}>
              <h2 id={pointsHeadingId}>Cargar puntos</h2>
              <form className="stack" noValidate onSubmit={(e) => void handlePointEntrySubmit(e)}>
                <div className="ranking-form-grid">
                  <div className="field">
                    <label htmlFor={`${baseId}-point-stage`}>Etapa</label>
                    <select
                      ref={pointStageRef}
                      id={`${baseId}-point-stage`}
                      name="stageId"
                      value={pointValues.stageId}
                      aria-invalid={pointErrors.stageId || pointRelated.includes("stageId") ? true : undefined}
                      aria-describedby={pointErrors.stageId ? `${baseId}-point-stage-error` : undefined}
                      onChange={(e) => {
                        const nextStageId = e.target.value;
                        setPointValues((prev) => ({
                          ...prev,
                          stageId: nextStageId,
                          disciplineId: "",
                        }));
                        setPointErrors((prev) => clearFieldError(prev, "stageId"));
                      }}
                    >
                      {orderedStages.length === 0 && <option value="">Sin etapas cargadas</option>}
                      {orderedStages.map((st) => (
                        <option key={st.id} value={st.id}>
                          {st.name}
                        </option>
                      ))}
                    </select>
                    <FieldInlineError id={`${baseId}-point-stage-error`} message={pointErrors.stageId} />
                  </div>

                  <div className="field">
                    <label htmlFor={`${baseId}-point-discipline`}>Disciplina (opcional)</label>
                    <select
                      ref={pointDisciplineRef}
                      id={`${baseId}-point-discipline`}
                      name="disciplineId"
                      value={pointValues.disciplineId}
                      disabled={pointDisciplines.length === 0}
                      onChange={(e) =>
                        setPointValues((prev) => ({ ...prev, disciplineId: e.target.value }))
                      }
                    >
                      <option value="">Sin disciplina específica</option>
                      {pointDisciplines.map((d) => (
                        <option key={d.id} value={d.id}>
                          {d.name}
                        </option>
                      ))}
                    </select>
                  </div>
                </div>

                <fieldset
                  className="ranking-course-picker"
                  aria-describedby={pointErrors.courses ? `${baseId}-point-courses-error` : undefined}
                >
                  <legend>Cursos</legend>
                  {activeCourses.length === 0 ? (
                    <p className="muted small">Creá al menos un curso activo para cargar puntos.</p>
                  ) : (
                    <div className="ranking-course-picker__list">
                      {activeCourses.map((course, idx) => {
                        const checked = pointValues.courseIds.includes(course.id);
                        return (
                          <label key={course.id} className="ranking-course-check">
                            <input
                              ref={idx === 0 ? firstCourseCheckRef : undefined}
                              type="checkbox"
                              checked={checked}
                              onChange={(e) => {
                                const isChecked = e.target.checked;
                                setPointValues((prev) => ({
                                  ...prev,
                                  courseIds: isChecked
                                    ? [...prev.courseIds, course.id]
                                    : prev.courseIds.filter((id) => id !== course.id),
                                }));
                                setPointErrors((prev) => clearFieldError(prev, "courses"));
                              }}
                            />
                            <span>
                              <bdi>{course.name}</bdi>
                            </span>
                          </label>
                        );
                      })}
                    </div>
                  )}
                  <FieldInlineError id={`${baseId}-point-courses-error`} message={pointErrors.courses} />
                </fieldset>

                <div className="ranking-form-grid">
                  <div className="field">
                    <label htmlFor={`${baseId}-point-date`}>Fecha</label>
                    <input
                      ref={pointDateRef}
                      id={`${baseId}-point-date`}
                      name="occurredOn"
                      type="date"
                      value={pointValues.occurredOn}
                      aria-invalid={pointErrors.occurredOn || pointRelated.includes("occurredOn") ? true : undefined}
                      aria-describedby={pointErrors.occurredOn ? `${baseId}-point-date-error` : undefined}
                      onChange={(e) => {
                        setPointValues((prev) => ({ ...prev, occurredOn: e.target.value }));
                        setPointErrors((prev) => clearFieldError(prev, "occurredOn"));
                      }}
                    />
                    <FieldInlineError id={`${baseId}-point-date-error`} message={pointErrors.occurredOn} />
                  </div>

                  <div className="field">
                    <label htmlFor={`${baseId}-point-value`}>Puntos</label>
                    <input
                      ref={pointValueRef}
                      id={`${baseId}-point-value`}
                      name="points"
                      type="number"
                      step={1}
                      value={pointValues.points}
                      aria-invalid={pointErrors.points || pointRelated.includes("points") ? true : undefined}
                      aria-describedby={`${baseId}-point-value-hint${
                        pointErrors.points ? ` ${baseId}-point-value-error` : ""
                      }`}
                      onChange={(e) => {
                        setPointValues((prev) => ({ ...prev, points: e.target.value }));
                        setPointErrors((prev) => clearFieldError(prev, "points"));
                      }}
                    />
                    <p id={`${baseId}-point-value-hint`} className="field__hint">
                      Positivos suman, negativos descuentan por sanción o falta.
                    </p>
                    <FieldInlineError id={`${baseId}-point-value-error`} message={pointErrors.points} />
                  </div>
                </div>

                <div className="field">
                  <label htmlFor={`${baseId}-point-reason`}>Motivo</label>
                  <input
                    ref={pointReasonRef}
                    id={`${baseId}-point-reason`}
                    name="reason"
                    type="text"
                    maxLength={200}
                    value={pointValues.reason}
                    aria-invalid={pointErrors.reason || pointRelated.includes("reason") ? true : undefined}
                    aria-describedby={pointErrors.reason ? `${baseId}-point-reason-error` : undefined}
                    onChange={(e) => {
                      setPointValues((prev) => ({ ...prev, reason: e.target.value }));
                      setPointErrors((prev) => clearFieldError(prev, "reason"));
                    }}
                  />
                  <FieldInlineError id={`${baseId}-point-reason-error`} message={pointErrors.reason} />
                </div>

                <div className="field">
                  <label htmlFor={`${baseId}-point-detail`}>Detalle (opcional)</label>
                  <textarea
                    ref={pointDetailRef}
                    id={`${baseId}-point-detail`}
                    name="detail"
                    rows={2}
                    maxLength={1000}
                    value={pointValues.detail}
                    aria-invalid={pointErrors.detail || pointRelated.includes("detail") ? true : undefined}
                    aria-describedby={pointErrors.detail ? `${baseId}-point-detail-error` : undefined}
                    onChange={(e) => {
                      setPointValues((prev) => ({ ...prev, detail: e.target.value }));
                      setPointErrors((prev) => clearFieldError(prev, "detail"));
                    }}
                  />
                  <FieldInlineError id={`${baseId}-point-detail-error`} message={pointErrors.detail} />
                </div>

                <FormStatus status={pointStatus} />

                <div>
                  <button type="submit" className="button button--primary" disabled={savingPoint}>
                    {savingPoint ? "Guardando…" : "Registrar puntos"}
                  </button>
                </div>
              </form>
            </section>
          )}

          <section className="panel" aria-labelledby={coursesHeadingId}>
            <h2 id={coursesHeadingId}>Cursos</h2>

            {canMutateCourses && (
              <form className="stack ranking-subform" noValidate onSubmit={(e) => void handleCourseSubmit(e)}>
                <h3>{editingCourse ? "Editar curso" : "Nuevo curso"}</h3>
                <div className="ranking-form-grid">
                  <div className="field">
                    <label htmlFor={`${baseId}-course-name`}>Nombre del curso</label>
                    <input
                      ref={courseNameRef}
                      id={`${baseId}-course-name`}
                      name="name"
                      type="text"
                      maxLength={80}
                      value={courseValues.name}
                      aria-invalid={courseErrors.name || courseRelated.includes("name") ? true : undefined}
                      aria-describedby={courseErrors.name ? `${baseId}-course-name-error` : undefined}
                      onChange={(e) => {
                        setCourseValues((prev) => ({ ...prev, name: e.target.value }));
                        setCourseErrors((prev) => clearFieldError(prev, "name"));
                      }}
                    />
                    <FieldInlineError id={`${baseId}-course-name-error`} message={courseErrors.name} />
                  </div>

                  <div className="field">
                    <label htmlFor={`${baseId}-course-color`}>Color (opcional)</label>
                    <input
                      ref={courseColorRef}
                      id={`${baseId}-course-color`}
                      name="color"
                      type="text"
                      placeholder="#1b4332"
                      maxLength={32}
                      value={courseValues.color}
                      aria-invalid={courseErrors.color || courseRelated.includes("color") ? true : undefined}
                      aria-describedby={courseErrors.color ? `${baseId}-course-color-error` : undefined}
                      onChange={(e) => {
                        setCourseValues((prev) => ({ ...prev, color: e.target.value }));
                        setCourseErrors((prev) => clearFieldError(prev, "color"));
                      }}
                    />
                    <FieldInlineError id={`${baseId}-course-color-error`} message={courseErrors.color} />
                  </div>

                  <div className="field">
                    <label htmlFor={`${baseId}-course-badge`}>Distintivo o sigla (opcional)</label>
                    <input
                      ref={courseBadgeRef}
                      id={`${baseId}-course-badge`}
                      name="badge"
                      type="text"
                      maxLength={32}
                      value={courseValues.badge}
                      aria-invalid={courseErrors.badge || courseRelated.includes("badge") ? true : undefined}
                      aria-describedby={courseErrors.badge ? `${baseId}-course-badge-error` : undefined}
                      onChange={(e) => {
                        setCourseValues((prev) => ({ ...prev, badge: e.target.value }));
                        setCourseErrors((prev) => clearFieldError(prev, "badge"));
                      }}
                    />
                    <FieldInlineError id={`${baseId}-course-badge-error`} message={courseErrors.badge} />
                  </div>
                </div>

                <FormStatus status={courseStatus} />

                <div className="panel__actions">
                  <button type="submit" className="button button--primary button--small" disabled={savingCourse}>
                    {editingCourse ? "Guardar cambios" : "Crear curso"}
                  </button>
                  {editingCourse && (
                    <button
                      type="button"
                      className="button button--secondary button--small"
                      onClick={() => {
                        setEditingCourse(null);
                        setCourseValues({ name: "", color: "", badge: "" });
                        setCourseErrors({});
                      }}
                    >
                      Cancelar edición
                    </button>
                  )}
                </div>
              </form>
            )}

            {!canMutateCourses && <FormStatus status={courseStatus} />}

            {activeCourses.length === 0 ? (
              <p className="muted">No hay cursos activos en este ciclo lectivo.</p>
            ) : (
              <ul className="ranking-list">
                {activeCourses.map((course) => (
                  <li key={course.id} className="ranking-list__item">
                    <CourseBadgeChip course={course} />
                    {canMutateCourses && (
                      <div className="ranking-list__actions">
                        <button
                          type="button"
                          className="button button--secondary button--small"
                          onClick={() => {
                            setEditingCourse(course);
                            setCourseValues({
                              name: course.name,
                              color: course.color ?? "",
                              badge: course.badge ?? "",
                            });
                            setCourseErrors({});
                            setCourseStatus(null);
                          }}
                        >
                          Editar
                        </button>
                        <button
                          type="button"
                          className="button button--secondary button--small"
                          onClick={() => setArchiveTarget(course)}
                        >
                          Archivar
                        </button>
                      </div>
                    )}
                  </li>
                ))}
              </ul>
            )}

            {archivedCourses.length > 0 && (
              <section className="ranking-archived" aria-labelledby={archivedHeadingId}>
                <h3 id={archivedHeadingId}>Cursos archivados</h3>
                <ul className="ranking-list">
                  {archivedCourses.map((course) => (
                    <li key={course.id} className="ranking-list__item ranking-list__item--archived">
                      <div>
                        <CourseBadgeChip course={course} />
                        <span className="muted small"> (archivado)</span>
                      </div>
                      {canMutateCourses && (
                        <button
                          type="button"
                          className="button button--secondary button--small"
                          onClick={() => void handleUnarchiveCourse(course)}
                        >
                          Restaurar
                        </button>
                      )}
                    </li>
                  ))}
                </ul>
              </section>
            )}
          </section>

          <section className="panel" aria-labelledby={stagesHeadingId}>
            <h2 id={stagesHeadingId}>Etapas y disciplinas</h2>

            {canMutateRanking && (
              <form className="stack ranking-subform" noValidate onSubmit={(e) => void handleStageSubmit(e)}>
                <h3>{editingStage ? "Editar etapa" : "Nueva etapa"}</h3>
                <div className="ranking-form-grid">
                  <div className="field">
                    <label htmlFor={`${baseId}-stage-name`}>Nombre de la etapa</label>
                    <input
                      ref={stageNameRef}
                      id={`${baseId}-stage-name`}
                      name="name"
                      type="text"
                      maxLength={120}
                      value={stageValues.name}
                      aria-invalid={stageErrors.name || stageRelated.includes("name") ? true : undefined}
                      aria-describedby={stageErrors.name ? `${baseId}-stage-name-error` : undefined}
                      onChange={(e) => {
                        setStageValues((prev) => ({ ...prev, name: e.target.value }));
                        setStageErrors((prev) => clearFieldError(prev, "name"));
                      }}
                    />
                    <FieldInlineError id={`${baseId}-stage-name-error`} message={stageErrors.name} />
                  </div>

                  <div className="field">
                    {!showEventLink && !stageValues.eventId ? (
                      <div className="ranking-event-link-toggle">
                        <button
                          type="button"
                          className="button button--secondary button--small"
                          onClick={() => {
                            setShowEventLink(true);
                            void ensureEventsLoaded(selectedYearId);
                          }}
                        >
                          Vincular con evento del calendario
                        </button>
                      </div>
                    ) : (
                      <>
                        <label htmlFor={`${baseId}-stage-event`}>Evento vinculado (opcional)</label>
                        <select
                          id={`${baseId}-stage-event`}
                          value={stageValues.eventId}
                          disabled={loadingEvents}
                          onChange={(e) =>
                            setStageValues((prev) => ({ ...prev, eventId: e.target.value }))
                          }
                        >
                          <option value="">Sin evento vinculado</option>
                          {eventsForSelectedYear.map((ev) => (
                            <option key={ev.id} value={ev.id}>
                              {ev.title}
                            </option>
                          ))}
                        </select>
                      </>
                    )}
                  </div>
                </div>

                <FormStatus status={stageStatus} />

                <div className="panel__actions">
                  <button type="submit" className="button button--primary button--small" disabled={savingStage}>
                    {editingStage ? "Guardar etapa" : "Agregar etapa"}
                  </button>
                  {editingStage && (
                    <button
                      type="button"
                      className="button button--secondary button--small"
                      onClick={() => {
                        setEditingStage(null);
                        setStageValues({ name: "", eventId: "" });
                        setStageErrors({});
                      }}
                    >
                      Cancelar
                    </button>
                  )}
                </div>
              </form>
            )}

            {orderedStages.length === 0 ? (
              <p className="muted">Todavía no hay etapas definidas en este ciclo lectivo.</p>
            ) : (
              <ol className="ranking-stages">
                {orderedStages.map((stage, index) => (
                  <li key={stage.id} className="ranking-stage-card">
                    <div className="ranking-stage-card__header">
                      <div>
                        <h3>
                          <bdi>{stage.name}</bdi>
                        </h3>
                        {stage.eventId && <span className="badge">Con evento vinculado</span>}
                      </div>
                      {canMutateRanking && (
                        <div className="ranking-stage-card__actions">
                          <button
                            type="button"
                            className="button button--secondary button--small"
                            aria-label={`Subir etapa ${stage.name}`}
                            disabled={reorderingStage || index === 0}
                            onClick={() => void handleMoveStage(index, -1)}
                          >
                            Subir
                          </button>
                          <button
                            type="button"
                            className="button button--secondary button--small"
                            aria-label={`Bajar etapa ${stage.name}`}
                            disabled={reorderingStage || index === orderedStages.length - 1}
                            onClick={() => void handleMoveStage(index, 1)}
                          >
                            Bajar
                          </button>
                          <button
                            type="button"
                            className="button button--secondary button--small"
                            onClick={() => {
                              setEditingStage(stage);
                              setStageValues({ name: stage.name, eventId: stage.eventId ?? "" });
                              if (stage.eventId) {
                                setShowEventLink(true);
                                void ensureEventsLoaded(selectedYearId);
                              }
                            }}
                          >
                            Editar
                          </button>
                        </div>
                      )}
                    </div>

                    {stage.disciplines.length === 0 ? (
                      <p className="muted small">Sin disciplinas cargadas en esta etapa.</p>
                    ) : (
                      <ul className="ranking-disciplines">
                        {stage.disciplines.map((disc) => (
                          <li key={disc.id} className="ranking-disciplines__item">
                            {editingDiscipline?.id === disc.id ? (
                              <form className="stack" noValidate onSubmit={(e) => void handleSaveEditedDiscipline(e)}>
                                <div className="field">
                                  <label htmlFor={`${baseId}-edit-disc-${disc.id}`}>Nombre</label>
                                  <input
                                    id={`${baseId}-edit-disc-${disc.id}`}
                                    type="text"
                                    maxLength={120}
                                    value={editDiscValues.name}
                                    onChange={(e) =>
                                      setEditDiscValues((prev) => ({ ...prev, name: e.target.value }))
                                    }
                                  />
                                </div>
                                <div className="field">
                                  <label htmlFor={`${baseId}-edit-disc-desc-${disc.id}`}>Descripción</label>
                                  <input
                                    id={`${baseId}-edit-disc-desc-${disc.id}`}
                                    type="text"
                                    maxLength={500}
                                    value={editDiscValues.description}
                                    onChange={(e) =>
                                      setEditDiscValues((prev) => ({
                                        ...prev,
                                        description: e.target.value,
                                      }))
                                    }
                                  />
                                </div>
                                <FormStatus status={editDiscError} />
                                <div className="panel__actions">
                                  <button type="submit" className="button button--primary button--small" disabled={savingDiscipline}>
                                    Guardar
                                  </button>
                                  <button
                                    type="button"
                                    className="button button--secondary button--small"
                                    onClick={() => {
                                      setEditingDiscipline(null);
                                      setEditDiscError(null);
                                    }}
                                  >
                                    Cancelar
                                  </button>
                                </div>
                              </form>
                            ) : (
                              <>
                                <div>
                                  <strong>
                                    <bdi>{disc.name}</bdi>
                                  </strong>
                                  {disc.description && (
                                    <p className="muted small">
                                      <bdi>{disc.description}</bdi>
                                    </p>
                                  )}
                                </div>
                                {canMutateRanking && (
                                  <button
                                    type="button"
                                    className="button button--secondary button--small"
                                    onClick={() => {
                                      setEditingDiscipline(disc);
                                      setEditDiscValues({
                                        name: disc.name,
                                        description: disc.description ?? "",
                                      });
                                      setEditDiscError(null);
                                    }}
                                  >
                                    Editar
                                  </button>
                                )}
                              </>
                            )}
                          </li>
                        ))}
                      </ul>
                    )}

                    {canMutateRanking && (
                      <StageDisciplineForm
                        stageId={stage.id}
                        disabled={isClosedYear}
                        onCreate={handleCreateDiscipline}
                      />
                    )}
                  </li>
                ))}
              </ol>
            )}
          </section>

          <section className="panel" aria-labelledby={historyHeadingId}>
            <div className="ranking-history-header">
              <h2 id={historyHeadingId}>Historial de puntos</h2>
              <div className="ranking-history-filters">
                <div className="field">
                  <label htmlFor={`${baseId}-filter-course`}>Filtrar por curso</label>
                  <select
                    id={`${baseId}-filter-course`}
                    value={filterCourseId}
                    onChange={(e) => setFilterCourseId(e.target.value)}
                  >
                    <option value="">Todos los cursos</option>
                    {data.courses.map((c) => (
                      <option key={c.id} value={c.id}>
                        {c.name}
                      </option>
                    ))}
                  </select>
                </div>

                <div className="field">
                  <label htmlFor={`${baseId}-filter-stage`}>Filtrar por etapa</label>
                  <select
                    id={`${baseId}-filter-stage`}
                    value={filterStageId}
                    onChange={(e) => setFilterStageId(e.target.value)}
                  >
                    <option value="">Todas las etapas</option>
                    {orderedStages.map((s) => (
                      <option key={s.id} value={s.id}>
                        {s.name}
                      </option>
                    ))}
                  </select>
                </div>
              </div>
            </div>

            {filteredEntries.length === 0 ? (
              <p className="muted">Todavía no hay movimientos registrados con estos filtros.</p>
            ) : (
              <ul className="ranking-history">
                {filteredEntries.map((entry) => {
                  const canReverse =
                    canMutateRanking && !entry.reversesEntryId && !entry.reversedByEntryId;
                  return (
                    <li key={entry.id} className="ranking-history__item">
                      <div className="ranking-history__top">
                        <div>
                          <strong>
                            <bdi>{entry.courseName}</bdi>
                          </strong>
                          <span className="muted">
                            {" "}
                            · <bdi>{entry.stageName}</bdi>
                            {entry.disciplineName && (
                              <>
                                {" "}
                                / <bdi>{entry.disciplineName}</bdi>
                              </>
                            )}
                          </span>
                        </div>
                        <span
                          className={`ranking-history__points ${
                            entry.points < 0 ? "ranking-points--neg" : "ranking-points--pos"
                          }`}
                        >
                          {formatPoints(entry.points)}
                        </span>
                      </div>

                      <p className="ranking-history__reason">
                        <bdi>{entry.reason}</bdi>
                      </p>
                      {entry.detail && (
                        <p className="muted small">
                          <bdi>{entry.detail}</bdi>
                        </p>
                      )}

                      <div className="ranking-history__meta">
                        <span className="muted small">
                          Fecha: {formatDate(entry.occurredOn)} · Registrado por{" "}
                          <bdi>{entry.recordedByName}</bdi>
                        </span>
                        {entry.reversedByEntryId && <span className="badge">Revertido</span>}
                        {entry.reversesEntryId && <span className="badge">Reversa</span>}
                        {canReverse && (
                          <button
                            type="button"
                            className="button button--secondary button--small"
                            onClick={() => {
                              setReversalTarget(entry);
                              setReversalValues({ reason: "", detail: "" });
                              setReversalErrors({});
                              setReversalServerError(null);
                            }}
                          >
                            Revertir
                          </button>
                        )}
                      </div>
                    </li>
                  );
                })}
              </ul>
            )}
          </section>
        </>
      )}

      {archiveTarget && (
        <ConfirmDialog
          title="¿Archivar este curso?"
          confirmLabel={archiving ? "Archivando…" : "Confirmar archivo"}
          onCancel={() => {
            if (!archiving) setArchiveTarget(null);
          }}
          onConfirm={() => void confirmArchiveCourse()}
        >
          <p>
            Vas a archivar <strong><bdi>{archiveTarget.name}</bdi></strong>. Dejará de mostrarse como curso activo para nuevas cargas, pero se conservará su historial de puntos.
          </p>
        </ConfirmDialog>
      )}

      {reversalTarget && (
        <ConfirmDialog
          title="¿Revertir este movimiento de puntos?"
          confirmLabel={reversing ? "Revirtiendo…" : "Confirmar reversa"}
          onCancel={() => {
            if (!reversing) {
              setReversalTarget(null);
              setReversalErrors({});
              setReversalServerError(null);
            }
          }}
          onConfirm={() => void confirmReversal()}
        >
          <p>
            Se va a registrar una contrapartida de <strong>{formatPoints(-reversalTarget.points)}</strong> para{" "}
            <strong><bdi>{reversalTarget.courseName}</bdi></strong> ({reversalTarget.reason}).
          </p>
          <div className="stack">
            <div className="field">
              <label htmlFor={`${baseId}-reversal-reason`}>Motivo de la reversa</label>
              <textarea
                ref={reversalReasonRef}
                id={`${baseId}-reversal-reason`}
                name="reason"
                rows={2}
                maxLength={200}
                value={reversalValues.reason}
                aria-invalid={reversalErrors.reason ? true : undefined}
                aria-describedby={reversalErrors.reason ? `${baseId}-reversal-reason-error` : undefined}
                onChange={(e) => {
                  setReversalValues((prev) => ({ ...prev, reason: e.target.value }));
                  setReversalErrors((prev) => clearFieldError(prev, "reason"));
                }}
              />
              <FieldInlineError id={`${baseId}-reversal-reason-error`} message={reversalErrors.reason} />
            </div>

            <div className="field">
              <label htmlFor={`${baseId}-reversal-detail`}>Detalle adicional (opcional)</label>
              <textarea
                ref={reversalDetailRef}
                id={`${baseId}-reversal-detail`}
                name="detail"
                rows={2}
                maxLength={1000}
                value={reversalValues.detail}
                aria-invalid={reversalErrors.detail ? true : undefined}
                aria-describedby={reversalErrors.detail ? `${baseId}-reversal-detail-error` : undefined}
                onChange={(e) => {
                  setReversalValues((prev) => ({ ...prev, detail: e.target.value }));
                  setReversalErrors((prev) => clearFieldError(prev, "detail"));
                }}
              />
              <FieldInlineError id={`${baseId}-reversal-detail-error`} message={reversalErrors.detail} />
            </div>
            <FormStatus status={reversalServerError} />
          </div>
        </ConfirmDialog>
      )}
    </div>
  );
}
