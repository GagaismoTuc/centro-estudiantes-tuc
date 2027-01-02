import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, onTestFinished, describe, expect, test, vi } from "vitest";
import { App } from "./App.tsx";
import type { components } from "./api/schema.gen.ts";
import { emulateDialog, fail, me, mockApi, noContent, ok, sentTo } from "./test/api.ts";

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

  const courses = ["4° A", "5° B", "6° C"].map((name, index) => ({
    id: "c" + index, name, schoolYearId: activeYear.id, color: null, badge: null, archivedAt: null, createdAt: activeYear.createdAt,
  }));
  const stage = {
    id: "stage-1", name: "Deportes", schoolYearId: activeYear.id, eventId: "ev-1", sortOrder: 0,
    createdAt: activeYear.createdAt,
    disciplines: [{ id: "disc-1", stageId: "stage-1", name: "Vóley", description: null, createdAt: activeYear.createdAt }],
  };
  const match: components["schemas"]["ScheduleBlock"] = {
    id: "match", eventId: "ev-1", schoolYearId: activeYear.id, day: "2026-09-21", startTime: "10:00", endTime: null,
    shift: "morning", title: "Semifinal", stageId: stage.id, stageName: stage.name, disciplineId: "disc-1",
    disciplineName: "Vóley", participantMode: "courses", space: "Patio", status: "scheduled",
    courses: courses.slice(0, 2).map((course) => ({ ...course, archived: false })),
    pointsAtStake: null, statusNote: null, createdAt: activeYear.createdAt, updatedAt: activeYear.createdAt,
  };
  const schedule = "/events/ev-1/schedule";
  const scheduleRoutes = {
    "GET /auth/me": ok(officerMe),
    "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
    "GET /courses": ok({ schoolYearId: activeYear.id, courses, canManage: true }),
    "GET /ranking/stages": ok({ schoolYearId: activeYear.id, stages: [stage], canManage: true }),
    "GET /schedule-spaces": ok({ spaces: ["Patio", "Salón"] }),
  };
  const change = (label: string, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } });

  test.each([0, 2, 3])("enables a schedule and creates a block with %i selected courses (zero means all)", async (count) => {
    const event = makeEvent({ scheduleEnabled: false });
    const sent = mockApi({
      ...scheduleRoutes,
      "GET /events": ok({ schoolYearId: activeYear.id, events: [event], canManage: true }),
      ["GET " + schedule]: ok({ event, blocks: [], canManage: true }),
      ["PATCH " + schedule]: ok(makeEvent()),
      ["POST " + schedule + "/blocks"]: ok({ ...match, participantMode: count ? "courses" : "all",
        courses: courses.slice(0, count).map((course) => ({ ...course, archived: false })) }, 201),
    });
    renderCalendario();
    fireEvent.click(await screen.findByRole("link", { name: "Gestionar cronograma" }));
    expect(window.location.pathname).toBe("/eventos/ev-1/cronograma");
    fireEvent.click(await screen.findByRole("button", { name: "Activar cronograma" }));
    fireEvent.click(await screen.findByRole("button", { name: "Agregar bloque" }));
    expect(sentTo(sent, "PATCH " + schedule).map((r) => r.body)).toEqual([{ scheduleEnabled: true }]);
    change("Título", "Semifinal");
    change("Inicio", "10:00");
    change("Turno", "morning");
    change("Espacio", "Patio");
    const list = (screen.getByLabelText("Espacio") as HTMLInputElement).list;
    expect(Array.from(list!.options).map((o) => o.value)).toEqual(["Patio", "Salón"]);
    if (count) {
      fireEvent.click(screen.getByLabelText("Todos los cursos"));
      for (const course of courses.slice(0, count)) fireEvent.click(screen.getByLabelText(course.name));
    }
    fireEvent.click(screen.getByRole("button", { name: "Guardar bloque" }));
    expect(await screen.findByText("Semifinal")).toBeTruthy();
    expect(sentTo(sent, "POST " + schedule + "/blocks").map((r) => r.body)).toEqual([expect.objectContaining({
      title: "Semifinal", day: event.startsOn, startTime: "10:00", shift: "morning", space: "Patio",
      participantMode: count ? "courses" : "all", courseIds: courses.slice(0, count).map((c) => c.id),
    })]);
  });

  test("finishing an all-courses block without a stage offers every course to Ranking", async () => {
    const block = {
      ...match, participantMode: "all", courses: [],
      stageId: null, stageName: null, disciplineId: null, disciplineName: null,
    };
    const patch = "PATCH " + schedule + "/blocks/match";
    const sent = mockApi({
      ...scheduleRoutes,
      ["GET " + schedule]: ok({ event: makeEvent(), blocks: [block], canManage: true }),
      [patch]: ok({ ...block, status: "finished" }),
    });
    window.history.replaceState(null, "", "/eventos/ev-1/cronograma");
    render(<App />);
    fireEvent.click(await screen.findByRole("button", { name: "Cambio rápido" }));
    change("Estado", "finished");
    fireEvent.click(screen.getByRole("button", { name: "Guardar bloque" }));
    const link = await screen.findByRole("link", { name: "Cargar puntos" });
    const url = new URL((link as HTMLAnchorElement).href);
    expect(url.pathname).toBe("/ranking");
    expect([...url.searchParams]).toEqual([
      ["schoolYearId", activeYear.id], ...courses.map((course) => ["courseIds", course.id]),
    ]);
    expect(sentTo(sent, patch).map((r) => r.body)).toEqual([expect.objectContaining({ status: "finished" })]);
    expect(sentTo(sent, "POST /ranking/point-entries")).toHaveLength(0);
  });

  test("quickly reschedules, finishes and prefills Ranking without posting points", async () => {
    const moved = { ...match, startTime: "11:30", space: "Salón", status: "rescheduled", statusNote: "Movido al salón por lluvia" };
    const patch = "PATCH " + schedule + "/blocks/match";
    const sent = mockApi({
      ...scheduleRoutes,
      ["GET " + schedule]: ok({ event: makeEvent(), blocks: [match], canManage: true }),
      [patch]: [ok(moved), ok({ ...moved, status: "finished" })],
      "GET /ranking/leaderboard": ok({ schoolYearId: activeYear.id, standings: [], stages: [stage], canManage: true, canManageCourses: true }),
      "GET /ranking/point-entries": ok({ schoolYearId: activeYear.id, entries: [], canManage: true }),
    });
    window.history.replaceState(null, "", "/eventos/ev-1/cronograma");
    render(<App />);
    fireEvent.click(await screen.findByRole("button", { name: "Cambio rápido" }));
    expect(screen.queryByLabelText("Título")).toBeNull();
    change("Estado", moved.status);
    change("Espacio", moved.space);
    change("Inicio", moved.startTime);
    change("Nota de estado", moved.statusNote);
    fireEvent.click(screen.getByRole("button", { name: "Guardar bloque" }));
    expect(await screen.findByText(moved.statusNote)).toBeTruthy();
    expect(sentTo(sent, patch)[0]?.body).toEqual({
      status: moved.status, statusNote: moved.statusNote, startTime: moved.startTime,
      endTime: null, day: match.day, space: moved.space, shift: "morning",
    });
    expect(screen.queryByRole("link", { name: "Cargar puntos" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Cambio rápido" }));
    change("Estado", "finished");
    fireEvent.click(screen.getByRole("button", { name: "Guardar bloque" }));
    fireEvent.click(await screen.findByRole("link", { name: "Cargar puntos" }));
    expect(sentTo(sent, patch)[1]?.body).toMatchObject({ status: "finished" });
    const form = within(await screen.findByRole("region", { name: "Cargar puntos" }));
    expect((form.getByLabelText("Etapa") as HTMLSelectElement).value).toBe(stage.id);
    expect((form.getByLabelText("Disciplina (opcional)") as HTMLSelectElement).value).toBe("disc-1");
    expect(courses.map((c) => (form.getByLabelText(c.name) as HTMLInputElement).checked)).toEqual([true, true, false]);
    expect(sentTo(sent, "POST /ranking/point-entries")).toHaveLength(0);
  });

  test.each([0, 1])("editing a title preserves archived participants with %i active courses", async (active) => {
    const block = { ...match, courses: match.courses.map((c, i) => ({ ...c, archived: i >= active })) };
    const patch = "PATCH " + schedule + "/blocks/match";
    const sent = mockApi({
      ...scheduleRoutes,
      "GET /courses": ok({ schoolYearId: activeYear.id, courses: courses.slice(0, active), canManage: true }),
      ["GET " + schedule]: ok({ event: makeEvent(), blocks: [block], canManage: true }),
      [patch]: ok({ ...block, title: "Final" }),
    });
    window.history.replaceState(null, "", "/eventos/ev-1/cronograma");
    render(<App />);
    fireEvent.click(await screen.findByRole("button", { name: "Editar bloque" }));
    change("Título", "Final");
    fireEvent.click(screen.getByRole("button", { name: "Guardar bloque" }));
    await waitFor(() => expect(sentTo(sent, patch)).toHaveLength(1));
    const body = sentTo(sent, patch)[0]?.body;
    expect(body).toMatchObject({ title: "Final", participantMode: "courses" });
    expect(body).not.toHaveProperty("courseIds");
    expect(await screen.findByText("Final")).toBeTruthy();
    expect(screen.getByText("4° A vs. 5° B")).toBeTruthy();
  });

  test.each([
    ["invalid_participants", [courses[0]!.name], "Elegí al menos un curso activo"],
    ["day_out_of_event_range", ["Día"], "El día del bloque"],
    ["invalid_ranking_link", ["Etapa", "Disciplina"], "La etapa, disciplina o evento"],
  ] as const)("links %s to the schedule controls and focuses the error", async (code, labels, message) => {
    const patch = "PATCH " + schedule + "/blocks/match";
    const sent = mockApi({
      ...scheduleRoutes, ["GET " + schedule]: ok({ event: makeEvent(), blocks: [match], canManage: true }),
      [patch]: fail(422, code),
    });
    window.history.replaceState(null, "", "/eventos/ev-1/cronograma");
    render(<App />);
    fireEvent.click(await screen.findByRole("button", { name: "Editar bloque" }));
    fireEvent.click(screen.getByRole("button", { name: "Guardar bloque" }));
    const error = await screen.findByText(new RegExp(message));
    expect(error.closest('[role="alert"]')).not.toBeNull();
    expect(document.activeElement).not.toBe(document.body);
    expect(document.activeElement?.contains(error)).toBe(true);
    for (const label of labels) {
      const field = screen.getByLabelText(label);
      expect(field.getAttribute("aria-invalid")).toBe("true");
      expect(document.getElementById(field.getAttribute("aria-describedby")!)?.contains(error)).toBe(true);
    }
    expect(sentTo(sent, patch)).toHaveLength(1);
    expect(screen.getByLabelText("Título")).toBeTruthy();
  });

  test.each(["enable", "delete"])("focuses the alert after a failed %s action", async (action) => {
    onTestFinished(emulateDialog());
    const enable = action === "enable";
    const route = enable ? "PATCH " + schedule : "DELETE " + schedule + "/blocks/match";
    const sent = mockApi({
      ...scheduleRoutes,
      ["GET " + schedule]: ok({ event: makeEvent({ scheduleEnabled: !enable }), blocks: enable ? [] : [match], canManage: true }),
      [route]: fail(403, "forbidden"),
    });
    window.history.replaceState(null, "", "/eventos/ev-1/cronograma");
    render(<App />);
    fireEvent.click(await screen.findByRole("button", { name: enable ? "Activar cronograma" : "Eliminar bloque" }));
    if (!enable) fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Eliminar" }));
    const alert = await screen.findByRole("alert");
    expect(document.activeElement).toBe(alert);
    expect(sentTo(sent, route)).toHaveLength(1);
    expect(screen.getByText(enable ? "Activar cronograma" : "Semifinal")).toBeTruthy();
  });

  test("focuses invalid fields and confirms schedule block deletion", async ({ onTestFinished }) => {
    onTestFinished(emulateDialog());
    const remove = "DELETE " + schedule + "/blocks/match";
    const sent = mockApi({
      ...scheduleRoutes, ["GET " + schedule]: ok({ event: makeEvent(), blocks: [match], canManage: true }),
      [remove]: ok(undefined, 204),
    });
    window.history.replaceState(null, "", "/eventos/ev-1/cronograma");
    render(<App />);
    fireEvent.click(await screen.findByRole("button", { name: "Editar bloque" }));
    expect((screen.getByRole("form", { name: "Bloque" }) as HTMLFormElement).noValidate).toBe(true);
    change("Título", " ");
    fireEvent.click(screen.getByRole("button", { name: "Guardar bloque" }));
    const title = screen.getByLabelText("Título");
    expect(document.activeElement).toBe(title);
    expect(title.getAttribute("aria-invalid")).toBe("true");
    expect(document.getElementById(title.getAttribute("aria-describedby")!)?.textContent).toContain("título");
    expect(screen.getByRole("alert").textContent).toContain("Revisá");
    expect(sentTo(sent, "PATCH " + schedule + "/blocks/match")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Cancelar" }));
    fireEvent.click(screen.getByRole("button", { name: "Eliminar bloque" }));
    const dialog = await screen.findByRole("dialog");
    expect(sentTo(sent, remove)).toHaveLength(0);
    fireEvent.click(within(dialog).getByRole("button", { name: "Eliminar" }));
    await waitFor(() => expect(screen.queryByText("Semifinal")).toBeNull());
    expect(sentTo(sent, remove)).toHaveLength(1);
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
    expect(within(nav).queryByRole("link", { name: "Notas" }) !== null).toBe(shown);
    expect(within(main).queryByRole("link", { name: /Notas/ }) !== null).toBe(shown);
    expect(within(main).queryByText("Próximamente")).toBeNull();
  });

  const fair = makeEvent({
    id: "fair", title: "Feria del libro", category: "cultural", status: "published", startsOn: "2099-05-01", endsOn: "2099-05-01",
  });
  const cup = makeEvent({ id: "cup", title: "Copa escolar", status: "published", startsOn: "2099-06-01", endsOn: "2099-06-01" });
  const featuredLabel = "Evento destacado en Inicio";
  const saveFeatured = "Guardar selección";
  const eventList = (...events: CalendarEvent[]) => ok({ schoolYearId: activeYear.id, events, canManage: true });

  test("an officer features an eligible event, replaces it and returns to automatic selection", async () => {
    const sent = mockApi({
      ...scheduleRoutes,
      "GET /events": [
        eventList(fair, cup, makeEvent({ id: "draft" }), makeEvent({ ...cup, id: "off", status: "cancelled" }),
          makeEvent({ ...fair, id: "past", startsOn: "2020-01-01", endsOn: "2020-01-01" })),
        eventList(fair, { ...cup, featured: true }),
        eventList({ ...fair, featured: true }, cup),
        eventList(fair, cup),
      ],
      "PUT /featured-event": noContent(),
    });
    renderCalendario();
    const picker = await screen.findByRole("combobox", { name: featuredLabel });
    expect(within(picker).getByRole("option", { name: "Automática", selected: true })).toBeTruthy();
    expect(within(picker).getAllByRole("option")).toHaveLength(3);
    expect(within(picker).getByRole("option", { name: /Copa escolar/ })).toBeTruthy();
    expect(within(picker).getByRole("option", { name: /Feria del libro/ })).toBeTruthy();
    for (const [value, message] of [["cup", /Destacamos «Copa escolar»/], ["fair", /Destacamos «Feria del libro»/], ["", /Volvimos a la selección automática/]] as const) {
      change(featuredLabel, value);
      fireEvent.click(screen.getByRole("button", { name: saveFeatured }));
      expect(await screen.findByText(message)).toBeTruthy();
      expect((screen.getByLabelText(featuredLabel) as HTMLSelectElement).value).toBe(value);
    }
    expect(sentTo(sent, "PUT /featured-event").map((r) => r.body)).toEqual([
      { schoolYearId: "sy-2026", eventId: "cup" },
      { schoolYearId: "sy-2026", eventId: "fair" },
      { schoolYearId: "sy-2026", eventId: null },
    ]);
  });

  test("a fallback school admin sees the saved pick and keeps it when a replacement becomes unavailable", async () => {
    const sent = mockApi({
      ...scheduleRoutes,
      "GET /auth/me": ok(adminMe),
      "GET /events": eventList(fair, { ...cup, featured: true }),
      "PUT /featured-event": fail(404, "not_found"),
    });
    renderCalendario();
    const picker = await screen.findByRole("combobox", { name: featuredLabel });
    expect(within(picker).getByRole("option", { name: /Copa escolar/, selected: true })).toBeTruthy();
    change(featuredLabel, "fair");
    fireEvent.click(screen.getByRole("button", { name: saveFeatured }));
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("No encontramos lo que buscabas.");
    expect(document.activeElement).toBe(alert);
    expect((screen.getByLabelText(featuredLabel) as HTMLSelectElement).value).toBe("cup");
    expect(sentTo(sent, "PUT /featured-event").map((r) => r.body)).toEqual([{ schoolYearId: "sy-2026", eventId: "fair" }]);
  });

  test.each(["school_admin", "veedor"] as const)("a read-only %s cannot feature events or set a sport", async (role) => {
    const sent = mockApi({
      "GET /auth/me": ok(me({ role, mfa: "satisfied" })),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: false }),
      "GET /events": ok({ schoolYearId: activeYear.id, events: [cup], canManage: false }),
    });
    renderCalendario();
    expect(await screen.findByText(cup.title)).toBeTruthy();
    expect(screen.queryByLabelText(featuredLabel)).toBeNull();
    expect(screen.queryByRole("button", { name: saveFeatured })).toBeNull();
    expect(screen.queryByLabelText("Deporte (opcional)")).toBeNull();
    expect(sentTo(sent, "PUT /featured-event")).toHaveLength(0);
  });

  const sportLabel = "Deporte (opcional)";
  test.each(["", "football"] as const)("creating a sports event uses generic artwork unless explicitly marked '%s'", async (sport) => {
    const created = makeEvent({ title: "Torneo de fútbol", sport: sport || null });
    const sent = mockApi({
      ...scheduleRoutes,
      "GET /events": [eventList(), eventList(created)],
      "POST /events": ok(created, 201),
    });
    renderCalendario();
    const form = within(await screen.findByRole("region", { name: "Nuevo evento" }));
    const selector = form.getByLabelText(sportLabel) as HTMLSelectElement;
    expect(selector.value).toBe("");
    expect(within(selector).getByRole("option", { name: "Fútbol", selected: false })).toBeTruthy();
    if (sport) change(sportLabel, sport);
    change("Título", created.title);
    change("Fecha de inicio", created.startsOn);
    change("Fecha de fin", created.endsOn);
    fireEvent.click(form.getByRole("button", { name: "Crear evento" }));
    expect(await screen.findByText(created.title)).toBeTruthy();
    const posted = sentTo(sent, "POST /events");
    expect(posted).toHaveLength(1);
    expect(posted[0]?.body).toMatchObject({ category: "deportiva", title: created.title, schoolYearId: "sy-2026" });
    if (sport) expect(posted[0]?.body).toMatchObject({ sport: "football" });
    else expect(posted[0]?.body).not.toHaveProperty("sport");
    expect((screen.getByLabelText(sportLabel) as HTMLSelectElement).value).toBe("");
  });

  test.each([
    [null, "deportiva", "football"],
    ["football", "deportiva", null],
    ["football", "cultural", null],
  ] as const)("editing sport %s under category %s sends %s", async (sport, category, next) => {
    const original = makeEvent({ title: "Jornada escolar", sport });
    const edited = { ...original, category, sport: next };
    const sent = mockApi({
      ...scheduleRoutes,
      "GET /events": [eventList(original), eventList(edited)],
      "PATCH /events/ev-1": ok(edited),
    });
    renderCalendario();
    fireEvent.click(await screen.findByRole("button", { name: "Editar" }));
    const form = within(await screen.findByRole("region", { name: "Editar evento" }));
    expect((form.getByLabelText(sportLabel) as HTMLSelectElement).value).toBe(sport ?? "");
    if (category === "deportiva") change(sportLabel, next ?? "");
    else {
      fireEvent.change(form.getByLabelText("Categoría"), { target: { value: category } });
      expect(form.queryByLabelText(sportLabel)).toBeNull();
    }
    fireEvent.click(form.getByRole("button", { name: "Guardar cambios" }));
    expect(await screen.findByText(/Actualizamos el evento «Jornada escolar»/)).toBeTruthy();
    expect(sentTo(sent, "PATCH /events/ev-1").map((r) => r.body)).toEqual([expect.objectContaining({ category, sport: next })]);
    fireEvent.click(await screen.findByRole("button", { name: "Editar" }));
    const reopened = within(await screen.findByRole("region", { name: "Editar evento" }));
    if (category === "deportiva") expect((reopened.getByLabelText(sportLabel) as HTMLSelectElement).value).toBe(next ?? "");
    else expect(reopened.queryByLabelText(sportLabel)).toBeNull();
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
    expect(screen.queryByLabelText(featuredLabel)).toBeNull();
    expect(screen.queryByRole("button", { name: saveFeatured })).toBeNull();
    expect(screen.queryByLabelText(sportLabel)).toBeNull();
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
