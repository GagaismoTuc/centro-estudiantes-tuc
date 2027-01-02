import { useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { call } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { errorFields, errorMessage } from "../api/errors.ts";
import type { components } from "../api/schema.gen.ts";
import { hasRole, useMe, useSession } from "../auth/session.tsx";
import { ConfirmDialog } from "../components/ConfirmDialog.tsx";
import { FormStatus, SubmitButton, type Status } from "../components/Form.tsx";
import { Icon } from "../components/Icon.tsx";
import { useDocumentTitle } from "../components/Page.tsx";
import { SchoolPageHeader } from "../components/SchoolPageHeader.tsx";
import { EVENT_CATEGORIES, EVENT_STATUS_LABELS, eventCategoryLabel, formatEventDateRange, formatEventTimeRange, type EventCategory, type EventStatus } from "../lib/events.ts";
import { Link } from "../lib/router.tsx";
import { FeaturedEventControls } from "./FeaturedEventControls.tsx";

type CalendarEvent = components["schemas"]["CalendarEvent"];
type CalendarEventsResponse = components["schemas"]["CalendarEventsResponse"];
type SchoolYear = components["schemas"]["SchoolYear"];
type SchoolYearsResponse = components["schemas"]["SchoolYearsResponse"];

type EventFormValues = {
  title: string;
  category: EventCategory;
  sport: "football" | null;
  startsOn: string;
  endsOn: string;
  startTime: string;
  endTime: string;
  location: string;
  description: string;
  awardsPoints: boolean;
};

type EventField = "title" | "category" | "sport" | "startsOn" | "endsOn" | "startTime" | "endTime" | "location" | "description";

const TIME_RE = /^([01]\d|2[0-3]):[0-5]\d$/;
const DATE_RE = /^\d{4}-\d{2}-\d{2}$/;

const EMPTY_FORM: EventFormValues = {
  title: "",
  category: "deportiva",
  sport: null,
  startsOn: "",
  endsOn: "",
  startTime: "",
  endTime: "",
  location: "",
  description: "",
  awardsPoints: false,
};

function valuesFromEvent(ev: CalendarEvent): EventFormValues {
  return {
    title: ev.title,
    category: ev.category,
    sport: ev.sport ?? null,
    startsOn: ev.startsOn,
    endsOn: ev.endsOn,
    startTime: ev.startTime ?? "",
    endTime: ev.endTime ?? "",
    location: ev.location ?? "",
    description: ev.description ?? "",
    awardsPoints: ev.awardsPoints,
  };
}

function initialYearId(years: SchoolYear[]): string {
  return years.find((y) => y.status === "active")?.id ?? years[0]?.id ?? "";
}

function serverEventFields(code: string): EventField[] {
  if (code === "invalid_category") return ["category"];
  if (code === "invalid_sport") return ["sport"];
  if (code === "invalid_range") return ["startsOn", "endsOn"];
  return errorFields(code).filter((name): name is EventField =>
    ["title", "category", "startsOn", "endsOn", "startTime", "endTime", "location", "description"].includes(name),
  );
}

function validateEventValues(values: EventFormValues): Partial<Record<EventField, string>> {
  const errors: Partial<Record<EventField, string>> = {};
  const title = values.title.trim();
  if (!title) errors.title = "Escribí un título para el evento.";
  else if (Array.from(title).length > 200) errors.title = "El título puede tener hasta 200 caracteres.";

  if (!EVENT_CATEGORIES.some((c) => c.value === values.category)) {
    errors.category = "Elegí una categoría válida para el evento.";
  }

  const startsValid = DATE_RE.test(values.startsOn);
  const endsValid = DATE_RE.test(values.endsOn);
  if (!startsValid) errors.startsOn = "Elegí una fecha de inicio válida.";
  if (!endsValid) errors.endsOn = "Elegí una fecha de fin válida.";
  if (startsValid && endsValid && values.endsOn < values.startsOn) {
    errors.endsOn = "La fecha de fin no puede ser anterior a la de inicio.";
  }

  const startTime = values.startTime.trim();
  const endTime = values.endTime.trim();
  if (startTime && !TIME_RE.test(startTime)) errors.startTime = "Usá formato HH:MM, por ejemplo 09:00.";
  if (endTime && !TIME_RE.test(endTime)) errors.endTime = "Usá formato HH:MM, por ejemplo 12:30.";
  else if (endTime && !startTime) errors.endTime = "Elegí una hora de inicio antes de cargar la hora de fin.";
  else if (startTime && endTime && startsValid && endsValid && values.startsOn === values.endsOn && endTime < startTime) {
    errors.endTime = "La hora de fin no puede ser anterior a la de inicio.";
  }

  if (Array.from(values.location.trim()).length > 200) {
    errors.location = "El lugar puede tener hasta 200 caracteres.";
  }
  if (Array.from(values.description.trim()).length > 2000) {
    errors.description = "La descripción puede tener hasta 2000 caracteres.";
  }
  return errors;
}

function FieldInlineError({ id, message }: { id: string; message?: string | undefined }) {
  if (!message) return null;
  return (
    <div className="field__error form-status" data-tone="error" id={id} role="alert">
      <p>
        <Icon name="alert" />
        <span>{message}</span>
      </p>
    </div>
  );
}

type EventFormProps = {
  heading: string;
  submitLabel: string;
  initial: EventFormValues;
  pending: boolean;
  externalStatusId: string;
  onSubmit: (values: EventFormValues) => Promise<{ ok: boolean; code?: string }>;
  onCancel?: () => void;
};

function EventForm({ heading, submitLabel, initial, pending, externalStatusId, onSubmit, onCancel }: EventFormProps) {
  const baseId = useId();
  const [values, setValues] = useState<EventFormValues>(initial);
  const [errors, setErrors] = useState<Partial<Record<EventField, string>>>({});
  const [related, setRelated] = useState<EventField[]>([]);
  const headingId = useId();

  const titleRef = useRef<HTMLInputElement>(null);
  const categoryRef = useRef<HTMLSelectElement>(null);
  const sportRef = useRef<HTMLSelectElement>(null);
  const startsOnRef = useRef<HTMLInputElement>(null);
  const endsOnRef = useRef<HTMLInputElement>(null);
  const startTimeRef = useRef<HTMLInputElement>(null);
  const endTimeRef = useRef<HTMLInputElement>(null);
  const locationRef = useRef<HTMLInputElement>(null);
  const descriptionRef = useRef<HTMLTextAreaElement>(null);
  const focusNext = useRef<HTMLElement | null>(null);

  useEffect(() => {
    setValues(initial);
    setErrors({});
    setRelated([]);
  }, [initial]);

  useLayoutEffect(() => {
    if (!focusNext.current) return;
    focusNext.current.focus();
    focusNext.current = null;
  });

  function fieldRef(name: EventField): HTMLElement | null {
    switch (name) {
      case "title":
        return titleRef.current;
      case "category":
        return categoryRef.current;
      case "sport":
        return sportRef.current ?? categoryRef.current;
      case "startsOn":
        return startsOnRef.current;
      case "endsOn":
        return endsOnRef.current;
      case "startTime":
        return startTimeRef.current;
      case "endTime":
        return endTimeRef.current;
      case "location":
        return locationRef.current;
      case "description":
        return descriptionRef.current;
    }
  }

  function updateField<K extends keyof EventFormValues>(key: K, value: EventFormValues[K]) {
    setValues((prev) => ({
      ...prev,
      [key]: value,
      ...(key === "category" && value !== "deportiva" ? { sport: null } : {}),
    }));
    if (key in errors) {
      setErrors((prev) => {
        const next = { ...prev };
        delete next[key as EventField];
        return next;
      });
    }
    if (related.length > 0) setRelated([]);
  }

  function describedBy(name: EventField, hasHint?: boolean): string | undefined {
    const ids = [
      hasHint ? `${baseId}-${name}-hint` : null,
      errors[name] ? `${baseId}-${name}-error` : null,
      related.includes(name) ? externalStatusId : null,
    ].filter(Boolean);
    return ids.length > 0 ? ids.join(" ") : undefined;
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const nextErrors = validateEventValues(values);
    const orderedFields: EventField[] = ["title", "category", "startsOn", "endsOn", "startTime", "endTime", "location", "description"];
    const firstInvalid = orderedFields.find((f) => Boolean(nextErrors[f]));
    if (firstInvalid) {
      setErrors(nextErrors);
      setRelated([]);
      const target = fieldRef(firstInvalid);
      focusNext.current = target;
      target?.focus();
      return;
    }
    setErrors({});
    setRelated([]);
    const result = await onSubmit(values);
    if (!result.ok && result.code) {
      const affected = serverEventFields(result.code);
      if (affected[0] === "sport" && !sportRef.current) affected[0] = "category";
      setRelated(affected);
      const target = affected[0] ? fieldRef(affected[0]) : null;
      if (target) {
        focusNext.current = target;
        target.focus();
      }
    }
  }

  return (
    <section className="panel" aria-labelledby={headingId}>
      <h2 id={headingId}>{heading}</h2>
      <form className="stack" noValidate onSubmit={(e) => void handleSubmit(e)}>
        <div className="field">
          <label htmlFor={`${baseId}-title`}>Título</label>
          <input
            ref={titleRef}
            id={`${baseId}-title`}
            name="title"
            type="text"
            maxLength={200}
            value={values.title}
            aria-invalid={errors.title || related.includes("title") ? true : undefined}
            aria-describedby={describedBy("title")}
            onChange={(e) => updateField("title", e.target.value)}
          />
          <FieldInlineError id={`${baseId}-title-error`} message={errors.title} />
        </div>

        <div className="calendar-form-grid">
          <div className="field">
            <label htmlFor={`${baseId}-category`}>Categoría</label>
            <select
              ref={categoryRef}
              id={`${baseId}-category`}
              name="category"
              value={values.category}
              aria-invalid={errors.category || related.includes("category") ? true : undefined}
              aria-describedby={describedBy("category")}
              onChange={(e) => updateField("category", e.target.value as EventCategory)}
            >
              {EVENT_CATEGORIES.map((item) => (
                <option key={item.value} value={item.value}>
                  {item.label}
                </option>
              ))}
            </select>
            <FieldInlineError id={`${baseId}-category-error`} message={errors.category} />
          </div>

          {values.category === "deportiva" && (
            <div className="field">
              <label htmlFor={`${baseId}-sport`}>Deporte (opcional)</label>
              <select
                ref={sportRef}
                id={`${baseId}-sport`}
                name="sport"
                value={values.sport ?? ""}
                aria-invalid={related.includes("sport") || undefined}
                aria-describedby={describedBy("sport")}
                onChange={(e) => updateField("sport", e.target.value === "football" ? "football" : null)}
              >
                <option value="">Sin especificar</option>
                <option value="football">Fútbol</option>
              </select>
            </div>
          )}

          <div className="field">
            <label htmlFor={`${baseId}-location`}>Lugar (opcional)</label>
            <input
              ref={locationRef}
              id={`${baseId}-location`}
              name="location"
              type="text"
              maxLength={200}
              value={values.location}
              aria-invalid={errors.location || related.includes("location") ? true : undefined}
              aria-describedby={describedBy("location")}
              onChange={(e) => updateField("location", e.target.value)}
            />
            <FieldInlineError id={`${baseId}-location-error`} message={errors.location} />
          </div>

          <div className="field">
            <label htmlFor={`${baseId}-startsOn`}>Fecha de inicio</label>
            <input
              ref={startsOnRef}
              id={`${baseId}-startsOn`}
              name="startsOn"
              type="date"
              value={values.startsOn}
              aria-invalid={errors.startsOn || related.includes("startsOn") ? true : undefined}
              aria-describedby={describedBy("startsOn")}
              onChange={(e) => updateField("startsOn", e.target.value)}
            />
            <FieldInlineError id={`${baseId}-startsOn-error`} message={errors.startsOn} />
          </div>

          <div className="field">
            <label htmlFor={`${baseId}-endsOn`}>Fecha de fin</label>
            <input
              ref={endsOnRef}
              id={`${baseId}-endsOn`}
              name="endsOn"
              type="date"
              value={values.endsOn}
              aria-invalid={errors.endsOn || related.includes("endsOn") ? true : undefined}
              aria-describedby={describedBy("endsOn")}
              onChange={(e) => updateField("endsOn", e.target.value)}
            />
            <FieldInlineError id={`${baseId}-endsOn-error`} message={errors.endsOn} />
          </div>

          <div className="field">
            <label htmlFor={`${baseId}-startTime`}>Hora de inicio (opcional)</label>
            <p className="field__hint" id={`${baseId}-startTime-hint`}>
              Formato HH:MM (24 hs).
            </p>
            <input
              ref={startTimeRef}
              id={`${baseId}-startTime`}
              name="startTime"
              type="text"
              inputMode="numeric"
              placeholder="HH:MM"
              maxLength={5}
              value={values.startTime}
              aria-invalid={errors.startTime || related.includes("startTime") ? true : undefined}
              aria-describedby={describedBy("startTime", true)}
              onChange={(e) => updateField("startTime", e.target.value)}
            />
            <FieldInlineError id={`${baseId}-startTime-error`} message={errors.startTime} />
          </div>

          <div className="field">
            <label htmlFor={`${baseId}-endTime`}>Hora de fin (opcional)</label>
            <p className="field__hint" id={`${baseId}-endTime-hint`}>
              Formato HH:MM (24 hs).
            </p>
            <input
              ref={endTimeRef}
              id={`${baseId}-endTime`}
              name="endTime"
              type="text"
              inputMode="numeric"
              placeholder="HH:MM"
              maxLength={5}
              value={values.endTime}
              aria-invalid={errors.endTime || related.includes("endTime") ? true : undefined}
              aria-describedby={describedBy("endTime", true)}
              onChange={(e) => updateField("endTime", e.target.value)}
            />
            <FieldInlineError id={`${baseId}-endTime-error`} message={errors.endTime} />
          </div>
        </div>

        <div className="field">
          <label htmlFor={`${baseId}-description`}>Descripción (opcional)</label>
          <textarea
            ref={descriptionRef}
            id={`${baseId}-description`}
            name="description"
            rows={3}
            maxLength={2000}
            value={values.description}
            aria-invalid={errors.description || related.includes("description") ? true : undefined}
            aria-describedby={describedBy("description")}
            onChange={(e) => updateField("description", e.target.value)}
          />
          <FieldInlineError id={`${baseId}-description-error`} message={errors.description} />
        </div>

        <label className="calendar-checkbox" htmlFor={`${baseId}-awardsPoints`}>
          <input
            id={`${baseId}-awardsPoints`}
            name="awardsPoints"
            type="checkbox"
            checked={values.awardsPoints}
            onChange={(e) => updateField("awardsPoints", e.target.checked)}
          />
          <span>Este evento suma puntos para el ranking</span>
        </label>

        <div className="panel__actions">
          <SubmitButton pending={pending}>{submitLabel}</SubmitButton>
          {onCancel && (
            <button type="button" className="button button--secondary" onClick={onCancel}>
              Cancelar edición
            </button>
          )}
        </div>
      </form>
    </section>
  );
}

export function Calendar() {
  useDocumentTitle("Calendario");
  const me = useMe();
  const { refresh } = useSession();

  const canReadCalendar = hasRole(me, "officer") || hasRole(me, "school_admin") || hasRole(me, "veedor");
  const [yearsData, setYearsData] = useState<SchoolYearsResponse | null | undefined>(undefined);
  const [eventsData, setEventsData] = useState<CalendarEventsResponse | null | undefined>(undefined);
  const [selectedYearId, setSelectedYearId] = useState("");
  const [statusFilter, setStatusFilter] = useState<"all" | EventStatus>("all");
  const [categoryFilter, setCategoryFilter] = useState<"all" | EventCategory>("all");
  const [loadStatus, setLoadStatus] = useState<Status>(null);

  const [formStatus, setFormStatus] = useState<Status>(null);
  const [createFormKey, setCreateFormKey] = useState(0);
  const [submitting, setSubmitting] = useState(false);
  const [editing, setEditing] = useState<CalendarEvent | null>(null);
  const [actionStatus, setActionStatus] = useState<Status>(null);
  const [busyEventId, setBusyEventId] = useState<string | null>(null);

  const [cancelTarget, setCancelTarget] = useState<CalendarEvent | null>(null);
  const [cancelReason, setCancelReason] = useState("");
  const [cancelError, setCancelError] = useState<string | undefined>(undefined);

  const formStatusRef = useRef<HTMLDivElement>(null);
  const actionStatusRef = useRef<HTMLDivElement>(null);
  const cancelButtonRefs = useRef<Record<string, HTMLButtonElement | null>>({});
  const cancelReasonRef = useRef<HTMLTextAreaElement>(null);
  const selectedYearIdRef = useRef("");
  const eventsRequestSeqRef = useRef(0);
  const pendingFocus = useRef<{ type: "form-status" } | { type: "action-status" } | { type: "cancel-btn"; id: string } | null>(null);
  const [focusSeq, setFocusSeq] = useState(0);

  const listHeadingId = useId();
  const filtersHeadingId = useId();
  const formStatusId = useId();
  const cancelReasonId = useId();
  const cancelReasonErrId = useId();

  const handleAuthCode = useCallback(
    (code: string) => {
      if (code === "mfa_required" || code === "unauthenticated") {
        void refresh();
      }
    },
    [refresh],
  );

  const loadEventsForYear = useCallback(
    async (yearId?: string) => {
      const seq = ++eventsRequestSeqRef.current;
      const result = await call(
        apiClient.GET("/events", {
          params: yearId ? { query: { schoolYearId: yearId } } : {},
        }),
      );
      if (seq !== eventsRequestSeqRef.current) return;
      if (result.ok) {
        setEventsData(result.data);
        setLoadStatus(null);
        return;
      }
      handleAuthCode(result.code);
      setEventsData(null);
      setLoadStatus({ tone: "error", text: errorMessage(result.code, "event") });
    },
    [handleAuthCode],
  );

  const loadAll = useCallback(async () => {
    if (!canReadCalendar) {
      setYearsData(null);
      setEventsData(null);
      return;
    }
    const yearsResult = await call(apiClient.GET("/school-years"));
    if (!yearsResult.ok) {
      handleAuthCode(yearsResult.code);
      setYearsData(null);
      setEventsData(null);
      setLoadStatus({ tone: "error", text: errorMessage(yearsResult.code, "school-year") });
      return;
    }
    setYearsData(yearsResult.data);
    const currentYearId = selectedYearIdRef.current;
    const nextYearId =
      currentYearId && yearsResult.data.schoolYears.some((y) => y.id === currentYearId)
        ? currentYearId
        : initialYearId(yearsResult.data.schoolYears);
    if (nextYearId !== currentYearId) {
      selectedYearIdRef.current = nextYearId;
      setSelectedYearId(nextYearId);
    }
    await loadEventsForYear(nextYearId || undefined);
  }, [canReadCalendar, handleAuthCode, loadEventsForYear]);

  useEffect(() => {
    void loadAll();
  }, [loadAll, me]);

  useEffect(() => {
    if (cancelError) cancelReasonRef.current?.focus();
  }, [cancelError]);

  useEffect(() => {
    const target = pendingFocus.current;
    if (!target || cancelTarget !== null) return;
    pendingFocus.current = null;
    if (target.type === "form-status") formStatusRef.current?.focus();
    else if (target.type === "action-status") actionStatusRef.current?.focus();
    else cancelButtonRefs.current[target.id]?.focus();
  }, [focusSeq, cancelTarget, formStatus, actionStatus]);

  const schoolYears = yearsData?.schoolYears ?? [];
  const selectedYear = schoolYears.find((y) => y.id === selectedYearId) ?? schoolYears[0] ?? null;
  const canManage = Boolean((eventsData?.canManage ?? yearsData?.canManage) && (hasRole(me, "officer") || hasRole(me, "school_admin")));
  const isClosedYear = selectedYear?.status === "closed";
  const canMutateSelectedYear = canManage && selectedYear?.status === "active";
  const showAdminFallbackNote = hasRole(me, "school_admin") && !hasRole(me, "officer");

  const filteredEvents = useMemo(() => {
    const items = eventsData?.events ?? [];
    return items.filter((ev) => {
      if (statusFilter !== "all" && ev.status !== statusFilter) return false;
      if (categoryFilter !== "all" && ev.category !== categoryFilter) return false;
      return true;
    });
  }, [eventsData, statusFilter, categoryFilter]);

  function failFormMutation(code: string): { ok: false; code: string } {
    handleAuthCode(code);
    setFormStatus({ tone: "error", text: errorMessage(code, "event") });
    if (serverEventFields(code).length === 0) {
      pendingFocus.current = { type: "form-status" };
      setFocusSeq((n) => n + 1);
    }
    return { ok: false, code };
  }

  async function submitCreate(values: EventFormValues): Promise<{ ok: boolean; code?: string }> {
    setSubmitting(true);
    setFormStatus(null);
    const result = await call(
      apiClient.POST("/events", {
        body: {
          ...(selectedYear?.id ? { schoolYearId: selectedYear.id } : {}),
          ...(values.sport ? { sport: values.sport } : {}),
          title: values.title.trim(),
          category: values.category,
          startsOn: values.startsOn,
          endsOn: values.endsOn,
          startTime: values.startTime.trim() || null,
          endTime: values.endTime.trim() || null,
          location: values.location.trim() || null,
          description: values.description.trim() || null,
          awardsPoints: values.awardsPoints,
        },
      }),
    );
    setSubmitting(false);
    if (result.ok) {
      setCreateFormKey((k) => k + 1);
      setFormStatus({ tone: "ok", text: `Creamos el evento «${result.data.title}» en estado borrador.` });
      pendingFocus.current = { type: "form-status" };
      setFocusSeq((n) => n + 1);
      await loadEventsForYear(selectedYear?.id);
      return { ok: true };
    }
    return failFormMutation(result.code);
  }

  async function submitEdit(values: EventFormValues): Promise<{ ok: boolean; code?: string }> {
    if (!editing) return { ok: false };
    setSubmitting(true);
    setFormStatus(null);
    const result = await call(
      apiClient.PATCH("/events/{id}", {
        params: { path: { id: editing.id } },
        body: {
          ...(values.sport !== (editing.sport ?? null) ? { sport: values.sport } : {}),
          title: values.title.trim(),
          category: values.category,
          startsOn: values.startsOn,
          endsOn: values.endsOn,
          startTime: values.startTime.trim() || null,
          endTime: values.endTime.trim() || null,
          location: values.location.trim() || null,
          description: values.description.trim() || null,
          awardsPoints: values.awardsPoints,
        },
      }),
    );
    setSubmitting(false);
    if (result.ok) {
      setEditing(null);
      setFormStatus({ tone: "ok", text: `Actualizamos el evento «${result.data.title}».` });
      pendingFocus.current = { type: "form-status" };
      setFocusSeq((n) => n + 1);
      await loadEventsForYear(selectedYear?.id);
      return { ok: true };
    }
    return failFormMutation(result.code);
  }

  async function publishEvent(ev: CalendarEvent) {
    if (busyEventId) return;
    setBusyEventId(ev.id);
    setActionStatus(null);
    const result = await call(apiClient.POST("/events/{id}/publish", { params: { path: { id: ev.id } } }));
    setBusyEventId(null);
    if (result.ok) {
      setActionStatus({ tone: "ok", text: `Publicamos el evento «${result.data.title}». Ya se ve en el portal público.` });
      pendingFocus.current = { type: "action-status" };
      setFocusSeq((n) => n + 1);
      await loadEventsForYear(selectedYear?.id);
      return;
    }
    handleAuthCode(result.code);
    setActionStatus({ tone: "error", text: errorMessage(result.code, "event") });
    pendingFocus.current = { type: "action-status" };
    setFocusSeq((n) => n + 1);
  }

  async function confirmCancelEvent() {
    if (!cancelTarget || busyEventId) return;
    const reason = cancelReason.trim();
    if (Array.from(reason).length > 500) {
      setCancelError("El motivo de cancelación puede tener hasta 500 caracteres.");
      return;
    }
    const target = cancelTarget;
    setCancelTarget(null);
    setCancelReason("");
    setCancelError(undefined);
    setBusyEventId(target.id);
    setActionStatus(null);
    const result = await call(
      apiClient.POST("/events/{id}/cancel", {
        params: { path: { id: target.id } },
        body: { cancellationReason: reason || null },
      }),
    );
    setBusyEventId(null);
    if (result.ok) {
      if (editing?.id === target.id) setEditing(null);
      setActionStatus({ tone: "ok", text: `Cancelamos el evento «${result.data.title}».` });
      pendingFocus.current = { type: "action-status" };
      setFocusSeq((n) => n + 1);
      await loadEventsForYear(selectedYear?.id);
      return;
    }
    handleAuthCode(result.code);
    setActionStatus({ tone: "error", text: errorMessage(result.code, "event") });
    pendingFocus.current = { type: "action-status" };
    setFocusSeq((n) => n + 1);
  }

  async function saveFeatured(schoolYearId: string, eventId: string | null) {
    const result = await call(apiClient.PUT("/featured-event", { body: { schoolYearId, eventId } }));
    if (!result.ok) {
      handleAuthCode(result.code);
      return errorMessage(result.code, "event");
    }
    if (selectedYearIdRef.current === schoolYearId) await loadEventsForYear(schoolYearId);
    return null;
  }

  function onYearChange(nextYearId: string) {
    selectedYearIdRef.current = nextYearId;
    setSelectedYearId(nextYearId);
    setEditing(null);
    setFormStatus(null);
    setActionStatus(null);
    void loadEventsForYear(nextYearId);
  }

  const editInitial = useMemo(() => (editing ? valuesFromEvent(editing) : EMPTY_FORM), [editing]);

  return (
    <>
      <SchoolPageHeader
        eyebrow="Vida estudiantil"
        title="Calendario anual"
        description="Organizá actividades del ciclo lectivo como borrador, publicalas en el portal escolar o cancelalas con motivo visible."
      />

      {yearsData && showAdminFallbackNote && (
        <p className="muted" role="note">
          {canManage
            ? "Sin comisión directiva activa: podés administrar eventos como respaldo."
            : "Solo lectura: cuando hay una comisión directiva activa, sus integrantes administran el calendario."}
        </p>
      )}

      {isClosedYear && selectedYear && (
        <p className="muted" role="note">
          Ciclo lectivo «{selectedYear.name}» cerrado. Solo lectura: sus eventos quedaron archivados y no se pueden modificar.
        </p>
      )}

      {yearsData && schoolYears.length === 0 && (
        <section className="panel">
          <p className="muted">
            Todavía no hay ningún ciclo lectivo creado. Creá uno en <Link to="/ciclos">Ciclos lectivos</Link> antes de cargar eventos.
          </p>
        </section>
      )}

      {canMutateSelectedYear && selectedYear && eventsData?.schoolYearId === selectedYear.id && (
        <FeaturedEventControls
          key={selectedYear.id}
          events={eventsData.events}
          onSave={(eventId) => saveFeatured(selectedYear.id, eventId)}
        />
      )}

      {canMutateSelectedYear && editing && (
        <EventForm
          heading="Editar evento"
          submitLabel="Guardar cambios"
          initial={editInitial}
          pending={submitting}
          externalStatusId={formStatusId}
          onSubmit={submitEdit}
          onCancel={() => {
            setEditing(null);
            setFormStatus(null);
          }}
        />
      )}

      {canMutateSelectedYear && !editing && (
        <EventForm
          key={`create-${createFormKey}`}
          heading="Nuevo evento"
          submitLabel="Crear evento"
          initial={EMPTY_FORM}
          pending={submitting}
          externalStatusId={formStatusId}
          onSubmit={submitCreate}
        />
      )}

      <FormStatus id={formStatusId} ref={formStatusRef} status={formStatus} />

      <section className="panel" aria-labelledby={filtersHeadingId}>
        <h2 id={filtersHeadingId}>Filtros</h2>
        <div className="calendar-filters">
          {schoolYears.length > 0 && (
            <div className="field">
              <label htmlFor="calendar-filter-year">Ciclo lectivo</label>
              <select
                id="calendar-filter-year"
                value={selectedYear?.id ?? ""}
                onChange={(e) => onYearChange(e.target.value)}
              >
                {schoolYears.map((y) => (
                  <option key={y.id} value={y.id}>
                    {y.name} {y.status === "active" ? "(Vigente)" : "(Cerrado)"}
                  </option>
                ))}
              </select>
            </div>
          )}
          <div className="field">
            <label htmlFor="calendar-filter-status">Estado</label>
            <select
              id="calendar-filter-status"
              value={statusFilter}
              onChange={(e) => setStatusFilter(e.target.value as "all" | EventStatus)}
            >
              <option value="all">Todos</option>
              <option value="draft">Borrador</option>
              <option value="published">Publicado</option>
              <option value="cancelled">Cancelado</option>
            </select>
          </div>
          <div className="field">
            <label htmlFor="calendar-filter-category">Categoría</label>
            <select
              id="calendar-filter-category"
              value={categoryFilter}
              onChange={(e) => setCategoryFilter(e.target.value as "all" | EventCategory)}
            >
              <option value="all">Todas</option>
              {EVENT_CATEGORIES.map((item) => (
                <option key={item.value} value={item.value}>
                  {item.label}
                </option>
              ))}
            </select>
          </div>
        </div>
      </section>

      <section className="panel" aria-labelledby={listHeadingId}>
        <h2 id={listHeadingId}>Eventos del ciclo</h2>
        <FormStatus ref={actionStatusRef} status={actionStatus ?? (canReadCalendar ? loadStatus : null)} />
        {!canReadCalendar && (
          <p className="muted">Solo la comisión directiva o la administración de la escuela pueden acceder a este calendario.</p>
        )}
        {eventsData === undefined && canReadCalendar && <p className="muted">Cargando…</p>}
        {eventsData && filteredEvents.length === 0 && (
          <p className="muted">No hay eventos que coincidan con los filtros elegidos.</p>
        )}
        {filteredEvents.length > 0 && (
          <ul className="calendar-list">
            {filteredEvents.map((ev) => {
              const timeRange = formatEventTimeRange(ev.startTime, ev.endTime);
              const tone = ev.status === "published" ? "ok" : ev.status === "cancelled" ? "error" : undefined;
              return (
                <li key={ev.id} className="calendar-card">
                  <div className="calendar-card__header">
                    <div>
                      <h3 className="calendar-card__title">
                        <bdi>{ev.title}</bdi>
                      </h3>
                      <p className="calendar-card__meta">
                        <span>{formatEventDateRange(ev.startsOn, ev.endsOn)}</span>
                        {timeRange && <span>{timeRange}</span>}
                        {ev.location && (
                          <span>
                            <bdi>{ev.location}</bdi>
                          </span>
                        )}
                      </p>
                    </div>
                    <div className="calendar-card__badges">
                      <span className="badge" data-tone={tone}>
                        {EVENT_STATUS_LABELS[ev.status]}
                      </span>
                      <span className="badge">{eventCategoryLabel(ev.category)}</span>
                      {ev.awardsPoints && (
                        <span className="badge" data-tone="ok">
                          Suma puntos
                        </span>
                      )}
                      {ev.hasBudget && <span className="badge">Con presupuesto</span>}
                      {ev.scheduleEnabled && <span className="badge">Con cronograma</span>}
                    </div>
                  </div>
                  {ev.description && (
                    <p className="calendar-card__desc">
                      <bdi>{ev.description}</bdi>
                    </p>
                  )}
                  {ev.status === "cancelled" && ev.cancellationReason && (
                    <p className="calendar-card__cancel-reason">
                      <strong>Motivo de cancelación:</strong> <bdi>{ev.cancellationReason}</bdi>
                    </p>
                  )}
                  {(ev.scheduleEnabled || canMutateSelectedYear) && (
                    <div className="calendar-card__actions">
                      <Link className="button button--secondary" to={`/eventos/${encodeURIComponent(ev.id)}/cronograma`}>
                        {canMutateSelectedYear ? "Gestionar cronograma" : "Ver cronograma"}
                      </Link>
                    </div>
                  )}
                  {canMutateSelectedYear && ev.status !== "cancelled" && (
                    <div className="calendar-card__actions">
                      <button
                        type="button"
                        className="button button--secondary button--small"
                        disabled={busyEventId === ev.id}
                        onClick={() => {
                          setEditing(ev);
                          setFormStatus(null);
                        }}
                      >
                        Editar
                      </button>
                      {ev.status === "draft" && (
                        <button
                          type="button"
                          className="button button--primary button--small"
                          disabled={busyEventId === ev.id}
                          onClick={() => void publishEvent(ev)}
                        >
                          Publicar
                        </button>
                      )}
                      {ev.status === "published" && (
                        <button
                          ref={(el) => {
                            cancelButtonRefs.current[ev.id] = el;
                          }}
                          type="button"
                          className="button button--secondary button--small"
                          disabled={busyEventId === ev.id}
                          onClick={() => {
                            setCancelReason("");
                            setCancelError(undefined);
                            setCancelTarget(ev);
                          }}
                        >
                          Cancelar evento
                        </button>
                      )}
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </section>

      {cancelTarget && (
        <ConfirmDialog
          title="¿Cancelar este evento?"
          confirmLabel="Confirmar cancelación"
          onCancel={() => {
            const targetId = cancelTarget.id;
            pendingFocus.current = { type: "cancel-btn", id: targetId };
            setCancelTarget(null);
            setCancelReason("");
            setCancelError(undefined);
            setFocusSeq((n) => n + 1);
          }}
          onConfirm={() => void confirmCancelEvent()}
        >
          <p>
            Vas a cancelar <strong><bdi>{cancelTarget.title}</bdi></strong>. Seguirá visible en el portal público como «Cancelado».
          </p>
          <div className="field">
            <label htmlFor={cancelReasonId}>Motivo de cancelación (opcional)</label>
            <textarea
              ref={cancelReasonRef}
              id={cancelReasonId}
              name="cancellationReason"
              rows={2}
              maxLength={500}
              value={cancelReason}
              aria-invalid={cancelError ? true : undefined}
              aria-describedby={cancelError ? cancelReasonErrId : undefined}
              onChange={(e) => {
                setCancelReason(e.target.value);
                if (cancelError) setCancelError(undefined);
              }}
            />
            <FieldInlineError id={cancelReasonErrId} message={cancelError} />
          </div>
        </ConfirmDialog>
      )}
    </>
  );
}
