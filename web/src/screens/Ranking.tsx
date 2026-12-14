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
import { PageTitle, useDocumentTitle } from "../components/Page.tsx";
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

function joinDescribedBy(...ids: Array<string | false | null | undefined>): string | undefined {
  const parts = ids.filter((v): v is string => Boolean(v));
  return parts.length > 0 ? parts.join(" ") : undefined;
}

function DisciplineForm({
  mode,
  initialValues,
  disabled,
  submitLabel,
  onCancel,
  onSubmit,
}: {
  mode: "create" | "edit";
  initialValues?: DisciplineFormValues | undefined;
  disabled: boolean;
  submitLabel: string;
  onCancel?: (() => void) | undefined;
  onSubmit: (values: DisciplineFormValues) => Promise<{ ok: boolean; code?: string }>;
}) {
  const baseId = useId();
  const [name, setName] = useState(initialValues?.name ?? "");
  const [description, setDescription] = useState(initialValues?.description ?? "");
  const [errors, setErrors] = useState<FieldErrors<DisciplineField>>({});
  const [related, setRelated] = useState<string[]>([]);
  const [statusError, setStatusError] = useState<Status>(null);
  const [saving, setSaving] = useState(false);

  const nameRef = useRef<HTMLInputElement>(null);
  const descRef = useRef<HTMLInputElement>(null);
  const statusRef = useRef<HTMLDivElement>(null);
  const focusNext = useRef<HTMLElement | null>(null);

  const nameId = `${baseId}-disc-name`;
  const descId = `${baseId}-disc-desc`;
  const nameErrId = `${nameId}-error`;
  const descErrId = `${descId}-error`;
  const statusId = `${baseId}-disc-status`;

  useEffect(() => {
    if (focusNext.current) {
      focusNext.current.focus();
      focusNext.current = null;
    }
  }, [errors, related, statusError]);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed = { name: name.trim(), description: description.trim() };
    const nextErrors = validateDisciplineValues(trimmed);
    if (nextErrors.name || nextErrors.description) {
      setErrors(nextErrors);
      setRelated([]);
      setStatusError(null);
      const target = nextErrors.name ? nameRef.current : descRef.current;
      focusNext.current = target;
      target?.focus();
      return;
    }

    setErrors({});
    setRelated([]);
    setStatusError(null);
    setSaving(true);
    const result = await onSubmit(trimmed);
    setSaving(false);

    if (result.ok) {
      if (mode === "create") {
        setName("");
        setDescription("");
      }
      return;
    }

    if (result.code) {
      setStatusError({ tone: "error", text: errorMessage(result.code, "ranking") });
      const affected = errorFields(result.code);
      setRelated(affected);
      const target = affected.includes("description")
        ? descRef.current
        : affected.includes("name")
          ? nameRef.current
          : statusRef.current;
      focusNext.current = target;
      target?.focus();
    }
  }

  return (
    <form
      className={mode === "create" ? "ranking-discipline-form" : "ranking-stack"}
      noValidate
      onSubmit={(e) => void handleSubmit(e)}
    >
      <div className={mode === "create" ? "ranking-discipline-form__fields" : "ranking-stack"}>
        <div className="field">
          <label htmlFor={nameId}>{mode === "create" ? "Nueva disciplina" : "Nombre"}</label>
          <input
            ref={nameRef}
            id={nameId}
            name="name"
            type="text"
            maxLength={120}
            value={name}
            disabled={disabled || saving}
            aria-invalid={errors.name || related.includes("name") ? true : undefined}
            aria-describedby={joinDescribedBy(errors.name && nameErrId, related.includes("name") && statusId)}
            onChange={(e) => {
              setName(e.target.value);
              setErrors((prev) => clearFieldError(prev, "name"));
              setRelated((prev) => prev.filter((f) => f !== "name"));
            }}
          />
          <FieldInlineError id={nameErrId} message={errors.name} />
        </div>
        <div className="field">
          <label htmlFor={descId}>{mode === "create" ? "Descripción (opcional)" : "Descripción"}</label>
          <input
            ref={descRef}
            id={descId}
            name="description"
            type="text"
            maxLength={500}
            value={description}
            disabled={disabled || saving}
            aria-invalid={errors.description || related.includes("description") ? true : undefined}
            aria-describedby={joinDescribedBy(
              errors.description && descErrId,
              related.includes("description") && statusId,
            )}
            onChange={(e) => {
              setDescription(e.target.value);
              setErrors((prev) => clearFieldError(prev, "description"));
              setRelated((prev) => prev.filter((f) => f !== "description"));
            }}
          />
          <FieldInlineError id={descErrId} message={errors.description} />
        </div>
      </div>
      <FormStatus id={statusId} ref={statusRef} status={statusError} />
      <div className="panel__actions">
        <button
          type="submit"
          className={
            mode === "create"
              ? "button button--secondary button--small"
              : "button button--primary button--small"
          }
          disabled={disabled || saving}
        >
          {submitLabel}
        </button>
        {onCancel && (
          <button
            type="button"
            className="button button--secondary button--small"
            disabled={saving}
            onClick={onCancel}
          >
            Cancelar
          </button>
        )}
      </div>
    </form>
  );
}

export function Ranking({ initialPrefill }: { initialPrefill?: RankingPrefill | undefined }) {
  useDocumentTitle("Ranking intercursos");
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
  const courseStatusRef = useRef<HTMLDivElement>(null);
  const courseFocusNext = useRef<HTMLElement | null>(null);
  const archivingRef = useRef(false);

  const [editingStage, setEditingStage] = useState<RankingStage | null>(null);
  const [stageValues, setStageValues] = useState<StageFormValues>({ name: "", eventId: "" });
  const [stageErrors, setStageErrors] = useState<FieldErrors<StageField>>({});
  const [stageRelated, setStageRelated] = useState<string[]>([]);
  const [stageStatus, setStageStatus] = useState<Status>(null);
  const [savingStage, setSavingStage] = useState(false);
  const [showEventLink, setShowEventLink] = useState(false);
  const [reorderingStage, setReorderingStage] = useState(false);

  const [editingDiscipline, setEditingDiscipline] = useState<RankingDiscipline | null>(null);

  const stageNameRef = useRef<HTMLInputElement>(null);
  const stageStatusRef = useRef<HTMLDivElement>(null);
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
  const pointStatusRef = useRef<HTMLDivElement>(null);
  const pointFocusNext = useRef<HTMLElement | null>(null);

  const [filterCourseId, setFilterCourseId] = useState("");
  const [filterStageId, setFilterStageId] = useState("");
  const [reversalTarget, setReversalTarget] = useState<PointEntry | null>(null);
  const [reversalValues, setReversalValues] = useState<ReversalFormValues>({ reason: "", detail: "" });
  const [reversalErrors, setReversalErrors] = useState<FieldErrors<ReversalField>>({});
  const [reversalRelated, setReversalRelated] = useState<string[]>([]);
  const [reversalServerError, setReversalServerError] = useState<Status>(null);
  const [reversing, setReversing] = useState(false);
  const reversingRef = useRef(false);
  const reversalReasonRef = useRef<HTMLTextAreaElement>(null);
  const reversalDetailRef = useRef<HTMLTextAreaElement>(null);
  const reversalStatusRef = useRef<HTMLDivElement>(null);
  const reversalFocusNext = useRef<HTMLElement | null>(null);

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
      const target = firstServer ? courseFieldRef(firstServer) : courseStatusRef.current;
      courseFocusNext.current = target;
      target?.focus();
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
    if (!archiveTarget || archivingRef.current) return;
    archivingRef.current = true;
    setArchiving(true);
    setCourseStatus(null);
    const res = await call(
      apiClient.POST("/courses/{id}/archive", { params: { path: { id: archiveTarget.id } } }),
    );
    archivingRef.current = false;
    setArchiving(false);
    setArchiveTarget(null);
    if (!res.ok) {
      setCourseStatus({ tone: "error", text: errorMessage(res.code, "ranking") });
      courseFocusNext.current = courseStatusRef.current;
      courseStatusRef.current?.focus();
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
      const target = affected.includes("name") ? stageNameRef.current : stageStatusRef.current;
      stageFocusNext.current = target;
      target?.focus();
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

  async function handleSaveEditedDiscipline(
    disciplineId: string,
    values: DisciplineFormValues,
  ): Promise<{ ok: boolean; code?: string }> {
    const res = await call(
      apiClient.PATCH("/ranking/disciplines/{id}", {
        params: { path: { id: disciplineId } },
        body: {
          name: values.name,
          description: values.description || null,
        },
      }),
    );
    if (!res.ok) {
      return { ok: false, code: res.code };
    }
    setEditingDiscipline(null);
    await loadYearData(selectedYearId);
    return { ok: true };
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
        const target = pointFieldRef(field) ?? pointStatusRef.current;
        pointFocusNext.current = target;
        target?.focus();
      } else {
        setPointRelated([]);
        pointFocusNext.current = pointStatusRef.current;
        pointStatusRef.current?.focus();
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
    if (!reversalTarget || reversingRef.current) return;
    const trimmed = {
      reason: reversalValues.reason.trim(),
      detail: reversalValues.detail.trim(),
    };
    const nextErrors = validateReversalValues(trimmed);
    if (nextErrors.reason || nextErrors.detail) {
      setReversalErrors(nextErrors);
      setReversalRelated([]);
      setReversalServerError(null);
      const target = nextErrors.reason ? reversalReasonRef.current : reversalDetailRef.current;
      reversalFocusNext.current = target;
      target?.focus();
      return;
    }

    reversingRef.current = true;
    setReversalErrors({});
    setReversalRelated([]);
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
    reversingRef.current = false;
    setReversing(false);
    if (!res.ok) {
      setReversalServerError({ tone: "error", text: errorMessage(res.code, "ranking") });
      const affected = errorFields(res.code);
      setReversalRelated(affected);
      const target = affected.includes("reason")
        ? reversalReasonRef.current
        : affected.includes("detail")
          ? reversalDetailRef.current
          : reversalStatusRef.current;
      reversalFocusNext.current = target;
      target?.focus();
      return;
    }

    setReversalTarget(null);
    setReversalValues({ reason: "", detail: "" });
    setReversalErrors({});
    setReversalRelated([]);
    await loadYearData(selectedYearId);
  }

  useEffect(() => {
    if (courseFocusNext.current) {
      courseFocusNext.current.focus();
      courseFocusNext.current = null;
    }
  }, [courseErrors, courseRelated, courseStatus]);

  useEffect(() => {
    if (stageFocusNext.current) {
      stageFocusNext.current.focus();
      stageFocusNext.current = null;
    }
  }, [stageErrors, stageRelated, stageStatus]);

  useEffect(() => {
    if (pointFocusNext.current) {
      pointFocusNext.current.focus();
      pointFocusNext.current = null;
    }
  }, [pointErrors, pointRelated, pointStatus]);

  useEffect(() => {
    if (reversalFocusNext.current) {
      reversalFocusNext.current.focus();
      reversalFocusNext.current = null;
    }
  }, [reversalErrors, reversalRelated, reversalServerError, reversalTarget]);

  const standingsHeadingId = `${baseId}-standings`;
  const coursesHeadingId = `${baseId}-courses`;
  const archivedHeadingId = `${baseId}-archived`;
  const stagesHeadingId = `${baseId}-stages`;
  const pointsHeadingId = `${baseId}-points`;
  const historyHeadingId = `${baseId}-history`;
  const courseStatusId = `${baseId}-course-status`;
  const stageStatusId = `${baseId}-stage-status`;
  const pointStatusId = `${baseId}-point-status`;
  const reversalStatusId = `${baseId}-reversal-status`;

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
    <div className="ranking-stack ranking-screen">
      <header className="page-header ranking-header">
        <div>
          <PageTitle eyebrow="Participación estudiantil">Ranking intercursos</PageTitle>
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
        <p className="ranking-notice" role="status">
          Este ciclo lectivo está cerrado. Se muestra en modo solo lectura.
        </p>
      )}

      {!isClosedYear && data && data.canManageCourses && !data.canManage && (
        <p className="ranking-notice" role="status">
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
              <form className="ranking-stack" noValidate onSubmit={(e) => void handlePointEntrySubmit(e)}>
                <div className="ranking-form-grid">
                  <div className="field">
                    <label htmlFor={`${baseId}-point-stage`}>Etapa</label>
                    <select
                      ref={pointStageRef}
                      id={`${baseId}-point-stage`}
                      name="stageId"
                      value={pointValues.stageId}
                      aria-invalid={pointErrors.stageId || pointRelated.includes("stageId") ? true : undefined}
                      aria-describedby={joinDescribedBy(
                        pointErrors.stageId && `${baseId}-point-stage-error`,
                        pointRelated.includes("stageId") && pointStatusId,
                      )}
                      onChange={(e) => {
                        const nextStageId = e.target.value;
                        setPointValues((prev) => ({
                          ...prev,
                          stageId: nextStageId,
                          disciplineId: "",
                        }));
                        setPointErrors((prev) => clearFieldError(prev, "stageId"));
                        setPointRelated((prev) => prev.filter((f) => f !== "stageId"));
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
                      aria-invalid={pointRelated.includes("disciplineId") ? true : undefined}
                      aria-describedby={joinDescribedBy(
                        pointRelated.includes("disciplineId") && pointStatusId,
                      )}
                      onChange={(e) => {
                        setPointValues((prev) => ({ ...prev, disciplineId: e.target.value }));
                        setPointRelated((prev) => prev.filter((f) => f !== "disciplineId"));
                      }}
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
                  aria-invalid={pointErrors.courses || pointRelated.includes("courses") ? true : undefined}
                  aria-describedby={joinDescribedBy(
                    pointErrors.courses && `${baseId}-point-courses-error`,
                    pointRelated.includes("courses") && pointStatusId,
                  )}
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
                              aria-invalid={
                                pointErrors.courses || pointRelated.includes("courses") ? true : undefined
                              }
                              aria-describedby={joinDescribedBy(
                                pointErrors.courses && `${baseId}-point-courses-error`,
                                pointRelated.includes("courses") && pointStatusId,
                              )}
                              onChange={(e) => {
                                const isChecked = e.target.checked;
                                setPointValues((prev) => ({
                                  ...prev,
                                  courseIds: isChecked
                                    ? [...prev.courseIds, course.id]
                                    : prev.courseIds.filter((id) => id !== course.id),
                                }));
                                setPointErrors((prev) => clearFieldError(prev, "courses"));
                                setPointRelated((prev) => prev.filter((f) => f !== "courses"));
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
                      aria-describedby={joinDescribedBy(
                        pointErrors.occurredOn && `${baseId}-point-date-error`,
                        pointRelated.includes("occurredOn") && pointStatusId,
                      )}
                      onChange={(e) => {
                        setPointValues((prev) => ({ ...prev, occurredOn: e.target.value }));
                        setPointErrors((prev) => clearFieldError(prev, "occurredOn"));
                        setPointRelated((prev) => prev.filter((f) => f !== "occurredOn"));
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
                      aria-describedby={joinDescribedBy(
                        `${baseId}-point-value-hint`,
                        pointErrors.points && `${baseId}-point-value-error`,
                        pointRelated.includes("points") && pointStatusId,
                      )}
                      onChange={(e) => {
                        setPointValues((prev) => ({ ...prev, points: e.target.value }));
                        setPointErrors((prev) => clearFieldError(prev, "points"));
                        setPointRelated((prev) => prev.filter((f) => f !== "points"));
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
                    aria-describedby={joinDescribedBy(
                      pointErrors.reason && `${baseId}-point-reason-error`,
                      pointRelated.includes("reason") && pointStatusId,
                    )}
                    onChange={(e) => {
                      setPointValues((prev) => ({ ...prev, reason: e.target.value }));
                      setPointErrors((prev) => clearFieldError(prev, "reason"));
                      setPointRelated((prev) => prev.filter((f) => f !== "reason"));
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
                    aria-describedby={joinDescribedBy(
                      pointErrors.detail && `${baseId}-point-detail-error`,
                      pointRelated.includes("detail") && pointStatusId,
                    )}
                    onChange={(e) => {
                      setPointValues((prev) => ({ ...prev, detail: e.target.value }));
                      setPointErrors((prev) => clearFieldError(prev, "detail"));
                      setPointRelated((prev) => prev.filter((f) => f !== "detail"));
                    }}
                  />
                  <FieldInlineError id={`${baseId}-point-detail-error`} message={pointErrors.detail} />
                </div>

                <FormStatus id={pointStatusId} ref={pointStatusRef} status={pointStatus} />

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
              <form className="ranking-stack ranking-subform" noValidate onSubmit={(e) => void handleCourseSubmit(e)}>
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
                      aria-describedby={joinDescribedBy(
                        courseErrors.name && `${baseId}-course-name-error`,
                        courseRelated.includes("name") && courseStatusId,
                      )}
                      onChange={(e) => {
                        setCourseValues((prev) => ({ ...prev, name: e.target.value }));
                        setCourseErrors((prev) => clearFieldError(prev, "name"));
                        setCourseRelated((prev) => prev.filter((f) => f !== "name"));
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
                      aria-describedby={joinDescribedBy(
                        courseErrors.color && `${baseId}-course-color-error`,
                        courseRelated.includes("color") && courseStatusId,
                      )}
                      onChange={(e) => {
                        setCourseValues((prev) => ({ ...prev, color: e.target.value }));
                        setCourseErrors((prev) => clearFieldError(prev, "color"));
                        setCourseRelated((prev) => prev.filter((f) => f !== "color"));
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
                      aria-describedby={joinDescribedBy(
                        courseErrors.badge && `${baseId}-course-badge-error`,
                        courseRelated.includes("badge") && courseStatusId,
                      )}
                      onChange={(e) => {
                        setCourseValues((prev) => ({ ...prev, badge: e.target.value }));
                        setCourseErrors((prev) => clearFieldError(prev, "badge"));
                        setCourseRelated((prev) => prev.filter((f) => f !== "badge"));
                      }}
                    />
                    <FieldInlineError id={`${baseId}-course-badge-error`} message={courseErrors.badge} />
                  </div>
                </div>

                <FormStatus id={courseStatusId} ref={courseStatusRef} status={courseStatus} />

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
                        setCourseRelated([]);
                      }}
                    >
                      Cancelar edición
                    </button>
                  )}
                </div>
              </form>
            )}

            {!canMutateCourses && <FormStatus id={courseStatusId} ref={courseStatusRef} status={courseStatus} />}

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
              <form className="ranking-stack ranking-subform" noValidate onSubmit={(e) => void handleStageSubmit(e)}>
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
                      aria-describedby={joinDescribedBy(
                        stageErrors.name && `${baseId}-stage-name-error`,
                        stageRelated.includes("name") && stageStatusId,
                      )}
                      onChange={(e) => {
                        setStageValues((prev) => ({ ...prev, name: e.target.value }));
                        setStageErrors((prev) => clearFieldError(prev, "name"));
                        setStageRelated((prev) => prev.filter((f) => f !== "name"));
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

                <FormStatus id={stageStatusId} ref={stageStatusRef} status={stageStatus} />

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
                        setStageRelated([]);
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
                              <DisciplineForm
                                mode="edit"
                                initialValues={{
                                  name: disc.name,
                                  description: disc.description ?? "",
                                }}
                                disabled={isClosedYear}
                                submitLabel="Guardar"
                                onCancel={() => setEditingDiscipline(null)}
                                onSubmit={(values) => handleSaveEditedDiscipline(disc.id, values)}
                              />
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
                                    onClick={() => setEditingDiscipline(disc)}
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
                      <DisciplineForm
                        mode="create"
                        disabled={isClosedYear}
                        submitLabel="Agregar disciplina"
                        onSubmit={(values) => handleCreateDiscipline(stage.id, values)}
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
              setReversalRelated([]);
              setReversalServerError(null);
            }
          }}
          onConfirm={() => void confirmReversal()}
        >
          <p>
            Se va a registrar una contrapartida de <strong>{formatPoints(-reversalTarget.points)}</strong> para{" "}
            <strong><bdi>{reversalTarget.courseName}</bdi></strong> ({reversalTarget.reason}).
          </p>
          <div className="ranking-stack">
            <div className="field">
              <label htmlFor={`${baseId}-reversal-reason`}>Motivo de la reversa</label>
              <textarea
                ref={reversalReasonRef}
                id={`${baseId}-reversal-reason`}
                name="reason"
                rows={2}
                maxLength={200}
                value={reversalValues.reason}
                aria-invalid={reversalErrors.reason || reversalRelated.includes("reason") ? true : undefined}
                aria-describedby={joinDescribedBy(
                  reversalErrors.reason && `${baseId}-reversal-reason-error`,
                  reversalRelated.includes("reason") && reversalStatusId,
                )}
                onChange={(e) => {
                  setReversalValues((prev) => ({ ...prev, reason: e.target.value }));
                  setReversalErrors((prev) => clearFieldError(prev, "reason"));
                  setReversalRelated((prev) => prev.filter((f) => f !== "reason"));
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
                aria-invalid={reversalErrors.detail || reversalRelated.includes("detail") ? true : undefined}
                aria-describedby={joinDescribedBy(
                  reversalErrors.detail && `${baseId}-reversal-detail-error`,
                  reversalRelated.includes("detail") && reversalStatusId,
                )}
                onChange={(e) => {
                  setReversalValues((prev) => ({ ...prev, detail: e.target.value }));
                  setReversalErrors((prev) => clearFieldError(prev, "detail"));
                  setReversalRelated((prev) => prev.filter((f) => f !== "detail"));
                }}
              />
              <FieldInlineError id={`${baseId}-reversal-detail-error`} message={reversalErrors.detail} />
            </div>
            <FormStatus id={reversalStatusId} ref={reversalStatusRef} status={reversalServerError} />
          </div>
        </ConfirmDialog>
      )}
    </div>
  );
}
