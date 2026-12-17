import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";
import { App } from "./App.tsx";
import type { components } from "./api/schema.gen.ts";
import { emulateDialog, fail, me, mockApi, ok, sentTo } from "./test/api.ts";

type CalendarEvent = components["schemas"]["CalendarEvent"];
type SchoolYear = components["schemas"]["SchoolYear"];

const officerMe = me({ role: "officer", mfa: "satisfied" });
const adminMe = me({ role: "school_admin", mfa: "satisfied" });
const studentMe = me({ role: "student", mfa: "not_required" });

const activeYear: SchoolYear = {
  id: "sy-2026",
  name: "2026",
  status: "active",
  closedAt: null,
  championCourseIds: [],
  createdAt: "2026-03-01T12:00:00Z",
};

const closedYear: SchoolYear = {
  id: "sy-2025",
  name: "2025",
  status: "closed",
  closedAt: "2025-12-10T18:30:00Z",
  championCourseIds: [],
  createdAt: "2025-03-01T12:00:00Z",
};

function makeEvent(overrides: Partial<CalendarEvent> = {}): CalendarEvent {
  return {
    id: "ev-1",
    schoolYearId: "sy-2026",
    title: "Torneo de vóley",
    startsOn: "2026-09-21",
    endsOn: "2026-09-23",
    startTime: "09:00",
    endTime: "17:00",
    location: "Patio central",
    description: "Clasificación por divisiones.",
    category: "deportiva",
    awardsPoints: true,
    status: "draft",
    cancellationReason: null,
    scheduleEnabled: true,
    hasBudget: false,
    budgetId: null,
    stageId: null,
    createdAt: "2026-09-01T12:00:00Z",
    updatedAt: "2026-09-01T12:00:00Z",
    ...overrides,
  };
}

function renderCalendario() {
  window.history.replaceState(null, "", "/calendario");
  return render(<App />);
}

function apiUrls(): string[] {
  return vi.mocked(fetch).mock.calls.map(([input]) => {
    const req = input as Request;
    const url = new URL(req.url);
    return `${req.method} ${url.pathname.replace(/^\/api/, "")}${url.search}`;
  });
}

describe("Authenticated Calendar management (/calendario)", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  test.each([
    ["officer", "satisfied", true],
    ["school_admin", "satisfied", true],
    ["student", "not_required", false],
  ] as const)("nav link and Home card visibility for %s (%s): %s", async (role, mfa, shown) => {
    mockApi({ "GET /auth/me": ok(me({ role, mfa })) });
    window.history.replaceState(null, "", "/");
    render(<App />);

    const nav = await screen.findByRole("navigation", { name: "Principal" });
    const main = screen.getByRole("main");
    expect(within(nav).queryByRole("link", { name: "Calendario" }) !== null).toBe(shown);
    expect(within(main).queryByRole("link", { name: /Calendario/ }) !== null).toBe(shown);
    expect(within(nav).queryByRole("link", { name: "Notas" }) !== null).toBe(role === "officer");
    expect(within(main).queryByRole("link", { name: /Notas/ }) !== null).toBe(role === "officer");
    expect(within(main).queryByText("Próximamente")).toBeNull();
  });

  test("lists all statuses and filters by status and fixed category", async () => {
    const events: CalendarEvent[] = [
      makeEvent({ id: "ev-draft", title: "Peña estudiantil", category: "cultural", status: "draft", awardsPoints: false }),
      makeEvent({ id: "ev-pub", title: "Intercolegial mixto", category: "deportiva", status: "published" }),
      makeEvent({
        id: "ev-canc",
        title: "Colecta barrial",
        category: "solidaria",
        status: "cancelled",
        cancellationReason: "Reprogramada por alerta meteorológica.",
      }),
    ];

    mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /events": ok({ schoolYearId: "sy-2026", events, canManage: true }),
    });

    renderCalendario();

    expect(await screen.findByText("Peña estudiantil")).toBeTruthy();
    expect(screen.getByText("Intercolegial mixto")).toBeTruthy();
    expect(screen.getByText("Colecta barrial")).toBeTruthy();
    expect(screen.getByText(/Reprogramada por alerta meteorológica/)).toBeTruthy();

    fireEvent.change(screen.getByLabelText("Estado"), { target: { value: "published" } });
    expect(screen.queryByText("Peña estudiantil")).toBeNull();
    expect(screen.getByText("Intercolegial mixto")).toBeTruthy();
    expect(screen.queryByText("Colecta barrial")).toBeNull();

    fireEvent.change(screen.getByLabelText("Estado"), { target: { value: "all" } });
    fireEvent.change(screen.getByLabelText("Categoría", { selector: "#calendar-filter-category" }), { target: { value: "solidaria" } });
    expect(screen.queryByText("Intercolegial mixto")).toBeNull();
    expect(screen.getByText("Colecta barrial")).toBeTruthy();
  });

  test("validates create form with noValidate, aria-invalid, role=alert and focus, then creates draft Event", async () => {
    const created = makeEvent({
      id: "ev-new",
      title: "Feria de ciencias",
      category: "institucional",
      startsOn: "2026-10-10",
      endsOn: "2026-10-12",
      startTime: "08:30",
      endTime: "12:00",
      location: "Salón principal",
      description: "Muestras por curso.",
      awardsPoints: false,
      status: "draft",
      scheduleEnabled: false,
    });

    const sent = mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /events": [
        ok({ schoolYearId: "sy-2026", events: [], canManage: true }),
        ok({ schoolYearId: "sy-2026", events: [created], canManage: true }),
      ],
      "POST /events": ok(created, 201),
    });

    renderCalendario();

    const formSection = await screen.findByRole("region", { name: "Nuevo evento" });
    const titleInput = within(formSection).getByLabelText("Título") as HTMLInputElement;
    const form = titleInput.closest("form")!;
    expect(form.noValidate).toBe(true);

    fireEvent.click(within(formSection).getByRole("button", { name: "Crear evento" }));
    const titleAlert = (await within(formSection).findByText(/Escribí un título/i)).closest('[role="alert"]')!;
    expect(titleAlert.textContent).toMatch(/Escribí un título/i);
    expect(titleInput.getAttribute("aria-invalid")).toBe("true");
    expect(titleInput.getAttribute("aria-describedby")).toContain(titleAlert.id);
    expect(document.activeElement).toBe(titleInput);
    expect(sentTo(sent, "POST /events")).toHaveLength(0);

    fireEvent.change(titleInput, { target: { value: "Feria de ciencias" } });
    const startsOnInput = within(formSection).getByLabelText("Fecha de inicio") as HTMLInputElement;
    const endsOnInput = within(formSection).getByLabelText("Fecha de fin") as HTMLInputElement;
    fireEvent.change(startsOnInput, { target: { value: "2026-10-12" } });
    fireEvent.change(endsOnInput, { target: { value: "2026-10-10" } });
    fireEvent.click(within(formSection).getByRole("button", { name: "Crear evento" }));

    const rangeAlert = await within(formSection).findByRole("alert");
    expect(rangeAlert.textContent).toMatch(/fecha de fin/i);
    expect(endsOnInput.getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(endsOnInput);

    fireEvent.change(startsOnInput, { target: { value: "2026-10-10" } });
    fireEvent.change(endsOnInput, { target: { value: "2026-10-12" } });
    const startTimeInput = within(formSection).getByLabelText("Hora de inicio (opcional)") as HTMLInputElement;
    const endTimeInput = within(formSection).getByLabelText("Hora de fin (opcional)") as HTMLInputElement;
    fireEvent.change(endTimeInput, { target: { value: "12:00" } });
    fireEvent.click(within(formSection).getByRole("button", { name: "Crear evento" }));

    const timeAlert = await within(formSection).findByRole("alert");
    expect(timeAlert.textContent).toMatch(/hora de inicio/i);
    expect(endTimeInput.getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(endTimeInput);
    expect(sentTo(sent, "POST /events")).toHaveLength(0);

    fireEvent.change(within(formSection).getByLabelText("Categoría"), { target: { value: "institucional" } });
    fireEvent.change(startTimeInput, { target: { value: "08:30" } });
    fireEvent.change(within(formSection).getByLabelText("Lugar (opcional)"), { target: { value: "Salón principal" } });
    fireEvent.change(within(formSection).getByLabelText("Descripción (opcional)"), { target: { value: "Muestras por curso." } });
    fireEvent.click(within(formSection).getByRole("button", { name: "Crear evento" }));

    expect(await screen.findByText(/Creamos el evento «Feria de ciencias»/i)).toBeTruthy();
    const posted = sentTo(sent, "POST /events");
    expect(posted).toHaveLength(1);
    expect(posted[0]?.body).toEqual({
      schoolYearId: "sy-2026",
      title: "Feria de ciencias",
      startsOn: "2026-10-10",
      endsOn: "2026-10-12",
      startTime: "08:30",
      endTime: "12:00",
      location: "Salón principal",
      description: "Muestras por curso.",
      category: "institucional",
      awardsPoints: false,
    });
    expect(await screen.findByText("Feria de ciencias")).toBeTruthy();
    expect(screen.getAllByText("Borrador").length).toBeGreaterThan(0);
  });

  test("edits, publishes, and cancels an Event using ConfirmDialog (never window.confirm) with accessible focus restore", async () => {
    const restoreDialog = emulateDialog();
    const confirmSpy = vi.spyOn(window, "confirm");
    const draft = makeEvent({ id: "ev-1", title: "Jornada recreativa", category: "recreativa", status: "draft", location: "Patio" });
    const edited = makeEvent({ ...draft, title: "Jornada recreativa ampliada", location: null });
    const published = makeEvent({ ...edited, status: "published" });
    const cancelled = makeEvent({ ...published, status: "cancelled", cancellationReason: "Lluvia intensa" });

    const sent = mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /events": [
        ok({ schoolYearId: "sy-2026", events: [draft], canManage: true }),
        ok({ schoolYearId: "sy-2026", events: [edited], canManage: true }),
        ok({ schoolYearId: "sy-2026", events: [published], canManage: true }),
        ok({ schoolYearId: "sy-2026", events: [cancelled], canManage: true }),
      ],
      "PATCH /events/ev-1": ok(edited),
      "POST /events/ev-1/publish": ok(published),
      "POST /events/ev-1/cancel": ok(cancelled),
    });

    try {
      renderCalendario();
      await screen.findByText("Jornada recreativa");

      fireEvent.click(screen.getByRole("button", { name: "Editar" }));
      const editRegion = await screen.findByRole("region", { name: "Editar evento" });
      fireEvent.change(within(editRegion).getByLabelText("Título"), { target: { value: "Jornada recreativa ampliada" } });
      fireEvent.change(within(editRegion).getByLabelText("Lugar (opcional)"), { target: { value: "" } });
      fireEvent.click(within(editRegion).getByRole("button", { name: "Guardar cambios" }));

      expect(await screen.findByText(/Actualizamos el evento/i)).toBeTruthy();
      expect(sentTo(sent, "PATCH /events/ev-1")[0]?.body).toMatchObject({
        title: "Jornada recreativa ampliada",
        location: null,
      });

      fireEvent.click(screen.getByRole("button", { name: "Publicar" }));
      expect(await screen.findByText(/Publicamos el evento/i)).toBeTruthy();
      expect(sentTo(sent, "POST /events/ev-1/publish")).toHaveLength(1);

      const cancelTrigger = screen.getByRole("button", { name: "Cancelar evento" });
      cancelTrigger.focus();
      fireEvent.click(cancelTrigger);

      const dialog = await screen.findByRole("dialog", { name: "¿Cancelar este evento?" });
      expect(confirmSpy).not.toHaveBeenCalled();

      fireEvent.click(within(dialog).getByRole("button", { name: "Cancelar" }));
      await waitFor(() => expect(screen.queryByRole("dialog", { name: "¿Cancelar este evento?" })).toBeNull());
      expect(document.activeElement).toBe(cancelTrigger);
      expect(sentTo(sent, "POST /events/ev-1/cancel")).toHaveLength(0);

      fireEvent.click(cancelTrigger);
      const confirmDialog = await screen.findByRole("dialog", { name: "¿Cancelar este evento?" });
      const reasonInput = within(confirmDialog).getByLabelText("Motivo de cancelación (opcional)");
      fireEvent.change(reasonInput, { target: { value: "Lluvia intensa" } });
      fireEvent.click(within(confirmDialog).getByRole("button", { name: "Confirmar cancelación" }));

      expect(await screen.findByText(/Cancelamos el evento/i)).toBeTruthy();
      expect(sentTo(sent, "POST /events/ev-1/cancel")[0]?.body).toEqual({ cancellationReason: "Lluvia intensa" });
      expect(screen.getByText(/Lluvia intensa/)).toBeTruthy();
      expect(screen.queryByRole("button", { name: "Editar" })).toBeNull();
      expect(screen.queryByRole("button", { name: "Cancelar evento" })).toBeNull();
      expect(document.activeElement).not.toBe(document.body);
    } finally {
      restoreDialog();
    }
  });

  test("closed School year displays read-only archive state without mutation controls", async () => {
    const oldEvent = makeEvent({ id: "ev-2025", schoolYearId: "sy-2025", title: "Acto de cierre 2025", status: "published" });

    mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear, closedYear], canManage: true }),
      "GET /events": [
        ok({ schoolYearId: "sy-2026", events: [], canManage: true }),
        ok({ schoolYearId: "sy-2025", events: [oldEvent], canManage: true }),
      ],
    });

    renderCalendario();
    const yearSelect = (await screen.findByLabelText("Ciclo lectivo")) as HTMLSelectElement;
    fireEvent.change(yearSelect, { target: { value: "sy-2025" } });

    expect(await screen.findByText("Acto de cierre 2025")).toBeTruthy();
    expect(screen.getByText(/Solo lectura/i)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Crear evento" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Editar" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Cancelar evento" })).toBeNull();
    expect(apiUrls().some((u) => u.includes("GET /events?schoolYearId=sy-2025"))).toBe(true);
  });

  test("respects school_admin fallback (canManage=true vs false) and handles 422 invalid_title + 403 forbidden reload", async () => {
    mockApi({
      "GET /auth/me": ok(adminMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: false }),
      "GET /events": ok({ schoolYearId: "sy-2026", events: [makeEvent({ title: "Charla abierta" })], canManage: false }),
    });
    const first = renderCalendario();
    expect(await screen.findByText(/Solo lectura/i)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Crear evento" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Publicar" })).toBeNull();
    first.unmount();

    const sent = mockApi({
      "GET /auth/me": [ok(officerMe), ok(studentMe)],
      "GET /school-years": [ok({ schoolYears: [activeYear], canManage: true }), ok({ schoolYears: [activeYear], canManage: false })],
      "GET /events": [ok({ schoolYearId: "sy-2026", events: [], canManage: true }), fail(403, "forbidden")],
      "POST /events": [fail(422, "invalid_title"), fail(403, "forbidden")],
    });

    renderCalendario();
    const formSection = await screen.findByRole("region", { name: "Nuevo evento" });
    const titleInput = within(formSection).getByLabelText("Título") as HTMLInputElement;
    fireEvent.change(titleInput, { target: { value: "Semana estudiantil" } });
    fireEvent.change(within(formSection).getByLabelText("Fecha de inicio"), { target: { value: "2026-09-21" } });
    fireEvent.change(within(formSection).getByLabelText("Fecha de fin"), { target: { value: "2026-09-22" } });
    fireEvent.click(within(formSection).getByRole("button", { name: "Crear evento" }));

    expect(await screen.findByText("Escribí un título para el evento de hasta 200 caracteres.")).toBeTruthy();
    expect(titleInput.getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(titleInput);

    fireEvent.click(within(formSection).getByRole("button", { name: "Crear evento" }));
    const forbiddenMsg = await screen.findByText("No tenés permiso para hacer esto.");
    await waitFor(() => expect(screen.queryByRole("button", { name: "Crear evento" })).toBeNull());
    expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
    expect(document.activeElement).toBe(forbiddenMsg.closest(".form-status"));
  });

  test("moves focus to form status on failing PATCH /events/{id} (409 event_cancelled and 403) and resets create form after success", async () => {
    const first = makeEvent({ id: "ev-1", title: "Acto inicial", status: "published" });
    const second = makeEvent({ id: "ev-2", title: "Nuevo torneo", status: "draft" });

    const sent = mockApi({
      "GET /auth/me": [ok(officerMe), ok(studentMe)],
      "GET /school-years": [ok({ schoolYears: [activeYear], canManage: true }), ok({ schoolYears: [activeYear], canManage: false })],
      "GET /events": [
        ok({ schoolYearId: "sy-2026", events: [first], canManage: true }),
        ok({ schoolYearId: "sy-2026", events: [first, second], canManage: true }),
      ],
      "POST /events": ok(second, 201),
      "PATCH /events/ev-1": [fail(409, "event_cancelled"), fail(403, "forbidden")],
    });

    renderCalendario();
    const createSection = await screen.findByRole("region", { name: "Nuevo evento" });
    const titleInput = within(createSection).getByLabelText("Título") as HTMLInputElement;
    fireEvent.change(titleInput, { target: { value: "Nuevo torneo" } });
    fireEvent.change(within(createSection).getByLabelText("Fecha de inicio"), { target: { value: "2026-10-01" } });
    fireEvent.change(within(createSection).getByLabelText("Fecha de fin"), { target: { value: "2026-10-01" } });
    fireEvent.click(within(createSection).getByRole("button", { name: "Crear evento" }));

    expect(await screen.findByText(/Creamos el evento «Nuevo torneo»/i)).toBeTruthy();
    expect((within(screen.getByRole("region", { name: "Nuevo evento" })).getByLabelText("Título") as HTMLInputElement).value).toBe("");

    fireEvent.click(screen.getAllByRole("button", { name: "Editar" })[0]!);
    const editRegion = await screen.findByRole("region", { name: "Editar evento" });
    fireEvent.change(within(editRegion).getByLabelText("Título"), { target: { value: "Acto actualizado" } });
    fireEvent.click(within(editRegion).getByRole("button", { name: "Guardar cambios" }));

    const cancelledMsg = await screen.findByText("Este evento está cancelado y no se puede editar.");
    expect(document.activeElement).toBe(cancelledMsg.closest(".form-status"));

    fireEvent.click(within(editRegion).getByRole("button", { name: "Guardar cambios" }));
    const forbiddenMsg = await screen.findByText("No tenés permiso para hacer esto.");
    await waitFor(() => expect(screen.queryByRole("button", { name: "Guardar cambios" })).toBeNull());
    expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
    expect(document.activeElement).toBe(forbiddenMsg.closest(".form-status"));
  });
});
