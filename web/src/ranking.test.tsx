import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";
import { App } from "./App.tsx";
import type { components } from "./api/schema.gen.ts";
import { Ranking, type RankingPrefill } from "./screens/Ranking.tsx";
import { fail, me, mockApi, ok, sentTo } from "./test/api.ts";

type Course = components["schemas"]["Course"];
type CourseStanding = components["schemas"]["CourseStanding"];
type PointEntry = components["schemas"]["PointEntry"];
type RankingStage = components["schemas"]["RankingStage"];
type SchoolYear = components["schemas"]["SchoolYear"];

const officerMe = me({ role: "officer", mfa: "satisfied" });
const adminMe = me({ role: "school_admin", mfa: "satisfied" });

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
  championCourseIds: ["c-5a"],
  createdAt: "2025-03-01T12:00:00Z",
};

function makeCourse(overrides: Partial<Course> = {}): Course {
  return {
    id: "c-5a",
    schoolYearId: "sy-2026",
    name: "5° A Sociales",
    color: "#1b4332",
    badge: "5A",
    archivedAt: null,
    createdAt: "2026-03-10T10:00:00Z",
    ...overrides,
  };
}

function makeStage(overrides: Partial<RankingStage> = {}): RankingStage {
  return {
    id: "st-1",
    schoolYearId: "sy-2026",
    name: "Olimpíadas",
    sortOrder: 0,
    eventId: null,
    disciplines: [
      {
        id: "disc-1",
        stageId: "st-1",
        name: "Fútbol mixto",
        description: "Torneo por llaves",
        createdAt: "2026-04-01T10:00:00Z",
      },
    ],
    createdAt: "2026-04-01T09:00:00Z",
    ...overrides,
  };
}

function makeEntry(overrides: Partial<PointEntry> = {}): PointEntry {
  return {
    id: "pe-1",
    schoolYearId: "sy-2026",
    stageId: "st-1",
    stageName: "Olimpíadas",
    disciplineId: "disc-1",
    disciplineName: "Fútbol mixto",
    courseId: "c-5a",
    courseName: "5° A Sociales",
    points: 20,
    occurredOn: "2026-06-15",
    reason: "Primer puesto",
    detail: "Final sin amonestaciones",
    recordedBy: "u-1",
    recordedByName: "Valentina Pérez",
    reversesEntryId: null,
    reversedByEntryId: null,
    createdAt: "2026-06-15T15:00:00Z",
    ...overrides,
  };
}

function renderRanking(url = "/ranking") {
  window.history.replaceState(null, "", url);
  return render(<App />);
}

function apiUrls(): string[] {
  return vi.mocked(fetch).mock.calls.map(([input]) => {
    const req = input as Request;
    const url = new URL(req.url);
    return `${req.method} ${url.pathname.replace(/^\/api/, "")}${url.search}`;
  });
}

describe("Authenticated Ranking management (/ranking)", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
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
    expect(within(nav).queryByRole("link", { name: "Ranking" }) !== null).toBe(shown);
    expect(within(main).queryByRole("link", { name: /Ranking/ }) !== null).toBe(shown);
  });

  test("redirects /ranking to home when user has no role", async () => {
    mockApi({ "GET /auth/me": ok(me({ role: null })) });
    renderRanking();

    await waitFor(() => expect(window.location.pathname).toBe("/"));
    expect(await screen.findByRole("heading", { name: /Todavía no estás en ninguna escuela/i })).toBeTruthy();
  });

  test("school_admin manages Courses when active board restricts ranking (canManage=false, canManageCourses=true)", async () => {
    const c5a = makeCourse();
    const standings: CourseStanding[] = [{ rank: 1, course: c5a, totalPoints: 0, isChampion: false }];
    mockApi({
      "GET /auth/me": ok(adminMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /ranking/leaderboard": ok({ schoolYearId: "sy-2026", standings, stages: [], canManage: false, canManageCourses: true }),
      "GET /courses": ok({ schoolYearId: "sy-2026", courses: [c5a], canManage: true }),
      "GET /ranking/stages": ok({ schoolYearId: "sy-2026", stages: [], canManage: false }),
      "GET /ranking/point-entries": ok({ schoolYearId: "sy-2026", entries: [], canManage: false }),
    });

    renderRanking();

    const coursesSection = await screen.findByRole("region", { name: "Cursos" });
    expect(within(coursesSection).getByRole("button", { name: "Crear curso" })).toBeTruthy();
    expect(screen.queryByRole("region", { name: "Cargar puntos" })).toBeNull();
    expect(screen.getByText(/solo la Comisión Directiva puede gestionar etapas y puntos/i)).toBeTruthy();
  });

  test("creates a Course with validation, archives it via ConfirmDialog (never window.confirm) and separates archived list", async () => {
    const confirmSpy = vi.spyOn(window, "confirm");
    const c5a = makeCourse();
    const created = makeCourse({ id: "c-6b", name: "6° B Naturales", color: "#0f766e", badge: "6B" });
    const archived = { ...created, archivedAt: "2026-06-20T12:00:00Z" };

    const sent = mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /ranking/leaderboard": [
        ok({ schoolYearId: "sy-2026", standings: [{ rank: 1, course: c5a, totalPoints: 10, isChampion: false }], stages: [], canManage: true, canManageCourses: true }),
        ok({ schoolYearId: "sy-2026", standings: [{ rank: 1, course: c5a, totalPoints: 10, isChampion: false }, { rank: 2, course: created, totalPoints: 0, isChampion: false }], stages: [], canManage: true, canManageCourses: true }),
        ok({ schoolYearId: "sy-2026", standings: [{ rank: 1, course: c5a, totalPoints: 10, isChampion: false }], stages: [], canManage: true, canManageCourses: true }),
      ],
      "GET /courses": [
        ok({ schoolYearId: "sy-2026", courses: [c5a], canManage: true }),
        ok({ schoolYearId: "sy-2026", courses: [c5a, created], canManage: true }),
        ok({ schoolYearId: "sy-2026", courses: [c5a, archived], canManage: true }),
      ],
      "GET /ranking/stages": ok({ schoolYearId: "sy-2026", stages: [], canManage: true }),
      "GET /ranking/point-entries": ok({ schoolYearId: "sy-2026", entries: [], canManage: true }),
      "POST /courses": ok(created, 201),
      "POST /courses/c-6b/archive": ok(archived),
    });

    renderRanking();

    const coursesSection = await screen.findByRole("region", { name: "Cursos" });
    const nameInput = within(coursesSection).getByLabelText("Nombre del curso") as HTMLInputElement;
    const form = nameInput.closest("form")!;
    expect(form.noValidate).toBe(true);

    // Invalid empty submit shows alert and focuses nameInput
    fireEvent.click(within(coursesSection).getByRole("button", { name: "Crear curso" }));
    const alert = (await within(coursesSection).findByText(/Escribí un nombre para el curso/i)).closest('[role="alert"]')!;
    expect(nameInput.getAttribute("aria-invalid")).toBe("true");
    expect(nameInput.getAttribute("aria-describedby")).toContain(alert.id);
    expect(document.activeElement).toBe(nameInput);
    expect(sentTo(sent, "POST /courses")).toHaveLength(0);

    fireEvent.change(nameInput, { target: { value: "6° B Naturales" } });
    fireEvent.change(within(coursesSection).getByLabelText("Color (opcional)"), { target: { value: "#0f766e" } });
    fireEvent.change(within(coursesSection).getByLabelText("Distintivo o sigla (opcional)"), { target: { value: "6B" } });
    fireEvent.click(within(coursesSection).getByRole("button", { name: "Crear curso" }));

    await waitFor(() => expect(sentTo(sent, "POST /courses")).toHaveLength(1));
    expect(sentTo(sent, "POST /courses")[0]?.body).toEqual({
      schoolYearId: "sy-2026",
      name: "6° B Naturales",
      color: "#0f766e",
      badge: "6B",
    });

    const row6b = (await within(coursesSection).findByText("6° B Naturales")).closest("li")!;
    fireEvent.click(within(row6b).getByRole("button", { name: "Archivar" }));

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/¿Archivar este curso\?/i)).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("button", { name: "Confirmar archivo" }));

    await waitFor(() => expect(sentTo(sent, "POST /courses/c-6b/archive")).toHaveLength(1));
    expect(confirmSpy).not.toHaveBeenCalled();

    const archivedRegion = await screen.findByRole("region", { name: "Cursos archivados" });
    expect(within(archivedRegion).getByText("6° B Naturales")).toBeTruthy();
    expect(within(archivedRegion).getByRole("button", { name: "Restaurar" })).toBeTruthy();
  });

  test("creates and reorders ranking stages and creates disciplines", async () => {
    const stage1 = makeStage({ id: "st-1", name: "Olimpíadas", sortOrder: 0, disciplines: [] });
    const stage2 = makeStage({ id: "st-2", name: "Cultura", sortOrder: 1, disciplines: [] });
    const addedDisc = {
      id: "disc-2",
      stageId: "st-2",
      name: "Coro estudiantil",
      description: "Presentación grupal",
      createdAt: "2026-05-01T10:00:00Z",
    };

    const sent = mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /ranking/leaderboard": ok({ schoolYearId: "sy-2026", standings: [], stages: [stage1, stage2], canManage: true, canManageCourses: true }),
      "GET /courses": ok({ schoolYearId: "sy-2026", courses: [], canManage: true }),
      "GET /ranking/stages": [
        ok({ schoolYearId: "sy-2026", stages: [stage1], canManage: true }),
        ok({ schoolYearId: "sy-2026", stages: [stage1, stage2], canManage: true }),
        ok({ schoolYearId: "sy-2026", stages: [stage1, { ...stage2, disciplines: [addedDisc] }], canManage: true }),
      ],
      "GET /ranking/point-entries": ok({ schoolYearId: "sy-2026", entries: [], canManage: true }),
      "POST /ranking/stages": ok(stage2, 201),
      "POST /ranking/stages/reorder": ok({ schoolYearId: "sy-2026", stages: [stage2, stage1], canManage: true }),
      "POST /ranking/stages/st-2/disciplines": ok(addedDisc, 201),
    });

    renderRanking();

    const stagesSection = await screen.findByRole("region", { name: "Etapas y disciplinas" });
    fireEvent.change(within(stagesSection).getByLabelText("Nombre de la etapa"), { target: { value: "Cultura" } });
    fireEvent.click(within(stagesSection).getByRole("button", { name: "Agregar etapa" }));

    await waitFor(() => expect(sentTo(sent, "POST /ranking/stages")).toHaveLength(1));
    expect(sentTo(sent, "POST /ranking/stages")[0]?.body).toEqual({
      schoolYearId: "sy-2026",
      name: "Cultura",
      eventId: null,
    });

    const moveUp = await within(stagesSection).findByRole("button", { name: "Subir etapa Cultura" });
    fireEvent.click(moveUp);

    await waitFor(() => expect(sentTo(sent, "POST /ranking/stages/reorder")).toHaveLength(1));
    expect(sentTo(sent, "POST /ranking/stages/reorder")[0]?.body).toEqual({
      schoolYearId: "sy-2026",
      stageIds: ["st-2", "st-1"],
    });

    const culturaCard = (await within(stagesSection).findByText("Cultura")).closest("li")!;
    fireEvent.change(within(culturaCard).getByLabelText("Nueva disciplina"), { target: { value: "Coro estudiantil" } });
    fireEvent.click(within(culturaCard).getByRole("button", { name: "Agregar disciplina" }));

    await waitFor(() => expect(sentTo(sent, "POST /ranking/stages/st-2/disciplines")).toHaveLength(1));
    expect(await within(stagesSection).findByText("Coro estudiantil")).toBeTruthy();
  });

  test("validates point entry form (noValidate, ARIA, focus) and records positive & negative multi-course entries", async () => {
    const c5a = makeCourse({ id: "c-5a", name: "5° A" });
    const c5b = makeCourse({ id: "c-5b", name: "5° B" });
    const st1 = makeStage();
    const createdA = makeEntry({ id: "pe-a", courseId: "c-5a", courseName: "5° A", points: -5, reason: "Penalización disciplinaria" });
    const createdB = makeEntry({ id: "pe-b", courseId: "c-5b", courseName: "5° B", points: -5, reason: "Penalización disciplinaria" });

    const sent = mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /ranking/leaderboard": ok({ schoolYearId: "sy-2026", standings: [], stages: [st1], canManage: true, canManageCourses: true }),
      "GET /courses": ok({ schoolYearId: "sy-2026", courses: [c5a, c5b], canManage: true }),
      "GET /ranking/stages": ok({ schoolYearId: "sy-2026", stages: [st1], canManage: true }),
      "GET /ranking/point-entries": [
        ok({ schoolYearId: "sy-2026", entries: [], canManage: true }),
        ok({ schoolYearId: "sy-2026", entries: [createdA, createdB], canManage: true }),
      ],
      "POST /ranking/point-entries": [ok(createdA, 201), ok(createdB, 201)],
    });

    renderRanking();

    const pointsSection = await screen.findByRole("region", { name: "Cargar puntos" });
    const submitBtn = within(pointsSection).getByRole("button", { name: "Registrar puntos" });
    expect(submitBtn.closest("form")?.noValidate).toBe(true);

    // No course checked & zero points -> validates course checkboxes first
    fireEvent.change(within(pointsSection).getByLabelText("Puntos"), { target: { value: "0" } });
    fireEvent.click(submitBtn);
    const courseAlert = (await within(pointsSection).findByText(/Elegí al menos un curso/i)).closest('[role="alert"]')!;
    expect(courseAlert).toBeTruthy();
    expect(sentTo(sent, "POST /ranking/point-entries")).toHaveLength(0);

    // Select both courses, still 0 points -> focuses Puntos input with aria-invalid
    fireEvent.click(within(pointsSection).getByLabelText("5° A"));
    fireEvent.click(within(pointsSection).getByLabelText("5° B"));
    fireEvent.click(submitBtn);
    const pointsInput = within(pointsSection).getByLabelText("Puntos") as HTMLInputElement;
    expect(await within(pointsSection).findByText(/distinto de cero/i)).toBeTruthy();
    expect(pointsInput.getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(pointsInput);

    // Select discipline and negative penalty across both selected courses
    fireEvent.change(within(pointsSection).getByLabelText("Disciplina (opcional)"), { target: { value: "disc-1" } });
    fireEvent.change(pointsInput, { target: { value: "-5" } });
    fireEvent.change(within(pointsSection).getByLabelText("Fecha"), { target: { value: "2026-06-18" } });
    fireEvent.change(within(pointsSection).getByLabelText("Motivo"), { target: { value: "Penalización disciplinaria" } });
    fireEvent.click(submitBtn);

    await waitFor(() => expect(sentTo(sent, "POST /ranking/point-entries")).toHaveLength(2));
    expect(sentTo(sent, "POST /ranking/point-entries").map((r) => r.body)).toEqual([
      {
        schoolYearId: "sy-2026",
        stageId: "st-1",
        disciplineId: "disc-1",
        courseId: "c-5a",
        points: -5,
        occurredOn: "2026-06-18",
        reason: "Penalización disciplinaria",
        detail: null,
      },
      {
        schoolYearId: "sy-2026",
        stageId: "st-1",
        disciplineId: "disc-1",
        courseId: "c-5b",
        points: -5,
        occurredOn: "2026-06-18",
        reason: "Penalización disciplinaria",
        detail: null,
      },
    ]);
  });

  test("prefills Stage, Discipline, and Course selection from URL query parameters and props", async () => {
    const c5a = makeCourse({ id: "c-5a", name: "5° A" });
    const c6b = makeCourse({ id: "c-6b", name: "6° B" });
    const st1 = makeStage({ id: "st-1", name: "Olimpíadas" });
    const st2 = makeStage({
      id: "st-2",
      name: "Cultura",
      sortOrder: 1,
      disciplines: [{ id: "disc-2", stageId: "st-2", name: "Ajedrez", description: null, createdAt: "2026-04-02T10:00:00Z" }],
    });

    mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /ranking/leaderboard": ok({ schoolYearId: "sy-2026", standings: [], stages: [st1, st2], canManage: true, canManageCourses: true }),
      "GET /courses": ok({ schoolYearId: "sy-2026", courses: [c5a, c6b], canManage: true }),
      "GET /ranking/stages": ok({ schoolYearId: "sy-2026", stages: [st1, st2], canManage: true }),
      "GET /ranking/point-entries": ok({ schoolYearId: "sy-2026", entries: [], canManage: true }),
    });

    renderRanking("/ranking?stageId=st-2&disciplineId=disc-2&courseIds=c-6b");
    const pointsSection = await screen.findByRole("region", { name: "Cargar puntos" });
    expect((within(pointsSection).getByLabelText("Etapa") as HTMLSelectElement).value).toBe("st-2");
    expect((within(pointsSection).getByLabelText("Disciplina (opcional)") as HTMLSelectElement).value).toBe("disc-2");
    expect((within(pointsSection).getByLabelText("6° B") as HTMLInputElement).checked).toBe(true);
    expect((within(pointsSection).getByLabelText("5° A") as HTMLInputElement).checked).toBe(false);

    // Also supports direct initialPrefill props for embedded / Schedule invocation
    const prefill: RankingPrefill = { stageId: "st-2", disciplineId: "disc-2", courseIds: ["c-5a", "c-6b"] };
    window.history.replaceState(null, "", "/ranking");
    mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /ranking/leaderboard": ok({ schoolYearId: "sy-2026", standings: [], stages: [st1, st2], canManage: true, canManageCourses: true }),
      "GET /courses": ok({ schoolYearId: "sy-2026", courses: [c5a, c6b], canManage: true }),
      "GET /ranking/stages": ok({ schoolYearId: "sy-2026", stages: [st1, st2], canManage: true }),
      "GET /ranking/point-entries": ok({ schoolYearId: "sy-2026", entries: [], canManage: true }),
    });
    render(<Ranking initialPrefill={prefill} />);
    await waitFor(() => {
      const sections = screen.getAllByRole("region", { name: "Cargar puntos" });
      const second = sections[1]!;
      expect((within(second).getByLabelText("5° A") as HTMLInputElement).checked).toBe(true);
      expect((within(second).getByLabelText("6° B") as HTMLInputElement).checked).toBe(true);
    });
  });

  test("audit trail shows recordedByName and reverses an entry through ConfirmDialog with required reason", async () => {
    const confirmSpy = vi.spyOn(window, "confirm");
    const c5a = makeCourse();
    const st1 = makeStage();
    const entry = makeEntry({ id: "pe-1", recordedByName: "Valentina Pérez", points: 25 });
    const reversedEntry = { ...entry, reversedByEntryId: "pe-rev" };
    const reversal = makeEntry({
      id: "pe-rev",
      points: -25,
      reason: "Error en planilla arbitral",
      recordedByName: "Marcos Paz",
      reversesEntryId: "pe-1",
    });

    const sent = mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /ranking/leaderboard": ok({ schoolYearId: "sy-2026", standings: [{ rank: 1, course: c5a, totalPoints: 25, isChampion: false }], stages: [st1], canManage: true, canManageCourses: true }),
      "GET /courses": ok({ schoolYearId: "sy-2026", courses: [c5a], canManage: true }),
      "GET /ranking/stages": ok({ schoolYearId: "sy-2026", stages: [st1], canManage: true }),
      "GET /ranking/point-entries": [
        ok({ schoolYearId: "sy-2026", entries: [entry], canManage: true }),
        ok({ schoolYearId: "sy-2026", entries: [reversal, reversedEntry], canManage: true }),
      ],
      "POST /ranking/point-entries/pe-1/reversal": ok(reversal, 201),
    });

    renderRanking();

    const historySection = await screen.findByRole("region", { name: "Historial de puntos" });
    expect(within(historySection).getByText(/Valentina Pérez/)).toBeTruthy();

    fireEvent.click(within(historySection).getByRole("button", { name: "Revertir" }));

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/¿Revertir este movimiento de puntos\?/i)).toBeTruthy();

    // Missing reason validates inline inside dialog
    fireEvent.click(within(dialog).getByRole("button", { name: "Confirmar reversa" }));
    expect(await within(dialog).findByText(/Escribí un motivo para la reversa/i)).toBeTruthy();
    expect(sentTo(sent, "POST /ranking/point-entries/pe-1/reversal")).toHaveLength(0);

    fireEvent.change(within(dialog).getByLabelText("Motivo de la reversa"), { target: { value: "Error en planilla arbitral" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Confirmar reversa" }));

    await waitFor(() => expect(sentTo(sent, "POST /ranking/point-entries/pe-1/reversal")).toHaveLength(1));
    expect(sentTo(sent, "POST /ranking/point-entries/pe-1/reversal")[0]?.body).toEqual({
      reason: "Error en planilla arbitral",
      detail: null,
    });
    expect(confirmSpy).not.toHaveBeenCalled();

    expect(await within(historySection).findByText(/Marcos Paz/)).toBeTruthy();
    expect(within(historySection).getByText(/Revertido/)).toBeTruthy();
    expect(within(historySection).queryByRole("button", { name: "Revertir" })).toBeNull();
  });

  test("renders read-only view when viewing a closed school year", async () => {
    const c5a = makeCourse({ schoolYearId: "sy-2025" });
    const entry = makeEntry({ schoolYearId: "sy-2025" });

    mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [closedYear], canManage: true }),
      "GET /ranking/leaderboard": ok({
        schoolYearId: "sy-2025",
        standings: [{ rank: 1, course: c5a, totalPoints: 80, isChampion: true }],
        stages: [],
        canManage: false,
        canManageCourses: false,
      }),
      "GET /courses": ok({ schoolYearId: "sy-2025", courses: [c5a], canManage: false }),
      "GET /ranking/stages": ok({ schoolYearId: "sy-2025", stages: [], canManage: false }),
      "GET /ranking/point-entries": ok({ schoolYearId: "sy-2025", entries: [entry], canManage: false }),
    });

    renderRanking();

    expect(await screen.findByText(/Campeón del ciclo/i)).toBeTruthy();
    expect(screen.getByText(/Este ciclo lectivo está cerrado\. Se muestra en modo solo lectura/i)).toBeTruthy();
    expect(screen.queryByRole("region", { name: "Cargar puntos" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Crear curso" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Revertir" })).toBeNull();
    expect(apiUrls().some((u) => u.includes("GET /courses"))).toBe(true);
  });

  test("surfaces ranking server errors and focuses invalid field", async () => {
    const c5a = makeCourse();

    mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /ranking/leaderboard": ok({ schoolYearId: "sy-2026", standings: [], stages: [], canManage: true, canManageCourses: true }),
      "GET /courses": ok({ schoolYearId: "sy-2026", courses: [c5a], canManage: true }),
      "GET /ranking/stages": ok({ schoolYearId: "sy-2026", stages: [], canManage: true }),
      "GET /ranking/point-entries": ok({ schoolYearId: "sy-2026", entries: [], canManage: true }),
      "POST /courses": fail(409, "course_exists"),
    });

    renderRanking();
    const coursesSection = await screen.findByRole("region", { name: "Cursos" });
    const nameInput = within(coursesSection).getByLabelText("Nombre del curso") as HTMLInputElement;
    fireEvent.change(nameInput, { target: { value: "5° A Sociales" } });
    fireEvent.click(within(coursesSection).getByRole("button", { name: "Crear curso" }));

    expect(await screen.findByText(/Ya existe un curso con ese nombre/i)).toBeTruthy();
    const statusEl = within(coursesSection).getByText(/Ya existe un curso con ese nombre/i).closest(".form-status") as HTMLElement;
    expect(statusEl.id).toBeTruthy();
    expect(nameInput.getAttribute("aria-invalid")).toBe("true");
    expect(nameInput.getAttribute("aria-describedby")).toContain(statusEl.id);
    expect(document.activeElement).toBe(nameInput);

    // Clearing field removes aria-invalid and server aria-describedby link
    fireEvent.change(nameInput, { target: { value: "5° C Sociales" } });
    expect(nameInput.getAttribute("aria-invalid")).toBeNull();
  });

  test("edits a discipline with client/server CS-9 validation, aria-describedby, focus, and PATCH update", async () => {
    const st1 = makeStage();
    const updatedDisc = { ...st1.disciplines[0]!, name: "Fútbol 7 mixto", description: "Cancha auxiliar" };
    const sent = mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /ranking/leaderboard": ok({ schoolYearId: "sy-2026", standings: [], stages: [st1], canManage: true, canManageCourses: true }),
      "GET /courses": ok({ schoolYearId: "sy-2026", courses: [], canManage: true }),
      "GET /ranking/stages": [
        ok({ schoolYearId: "sy-2026", stages: [st1], canManage: true }),
        ok({ schoolYearId: "sy-2026", stages: [{ ...st1, disciplines: [updatedDisc] }], canManage: true }),
      ],
      "GET /ranking/point-entries": ok({ schoolYearId: "sy-2026", entries: [], canManage: true }),
      "PATCH /ranking/disciplines/disc-1": [
        fail(409, "discipline_exists"),
        ok(updatedDisc),
      ],
    });

    renderRanking();
    const stagesSection = await screen.findByRole("region", { name: "Etapas y disciplinas" });
    const discRow = (await within(stagesSection).findByText("Fútbol mixto")).closest("li")!;
    fireEvent.click(within(discRow).getByRole("button", { name: "Editar" }));

    const nameInput = within(discRow).getByLabelText("Nombre") as HTMLInputElement;
    // Empty validation sets aria-invalid + aria-describedby alert + focus
    fireEvent.change(nameInput, { target: { value: "   " } });
    fireEvent.click(within(discRow).getByRole("button", { name: "Guardar" }));

    const alert = (await within(discRow).findByText(/Escribí un nombre para la disciplina/i)).closest('[role="alert"]')!;
    expect(nameInput.getAttribute("aria-invalid")).toBe("true");
    expect(nameInput.getAttribute("aria-describedby")).toContain(alert.id);
    expect(document.activeElement).toBe(nameInput);
    expect(sentTo(sent, "PATCH /ranking/disciplines/disc-1")).toHaveLength(0);

    // Server error links FormStatus via aria-describedby and focuses field
    fireEvent.change(nameInput, { target: { value: "Fútbol 7" } });
    fireEvent.click(within(discRow).getByRole("button", { name: "Guardar" }));

    const statusMsg = await within(discRow).findByText(/Ya existe una disciplina con ese nombre/i);
    const statusEl = statusMsg.closest(".form-status") as HTMLElement;
    expect(statusEl.id).toBeTruthy();
    expect(nameInput.getAttribute("aria-invalid")).toBe("true");
    expect(nameInput.getAttribute("aria-describedby")).toContain(statusEl.id);
    expect(document.activeElement).toBe(nameInput);

    // Valid edit saves
    fireEvent.change(nameInput, { target: { value: "Fútbol 7 mixto" } });
    fireEvent.change(within(discRow).getByLabelText("Descripción"), { target: { value: "Cancha auxiliar" } });
    fireEvent.click(within(discRow).getByRole("button", { name: "Guardar" }));

    await waitFor(() => expect(sentTo(sent, "PATCH /ranking/disciplines/disc-1")).toHaveLength(2));
    expect(sentTo(sent, "PATCH /ranking/disciplines/disc-1")[1]?.body).toEqual({
      name: "Fútbol 7 mixto",
      description: "Cancha auxiliar",
    });
    expect(await within(stagesSection).findByText("Fútbol 7 mixto")).toBeTruthy();
  });

  test("marks course checkboxes aria-invalid on course_archived, focuses FormStatus on unmapped/reversal errors, and guards against double submit", async () => {
    const c5a = makeCourse();
    const st1 = makeStage();
    const entry = makeEntry();

    let resolveSlowReversal!: () => void;
    const slowPromise = new Promise<void>((res) => {
      resolveSlowReversal = res;
    });

    const sent = mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /ranking/leaderboard": ok({ schoolYearId: "sy-2026", standings: [], stages: [st1], canManage: true, canManageCourses: true }),
      "GET /courses": ok({ schoolYearId: "sy-2026", courses: [c5a], canManage: true }),
      "GET /ranking/stages": ok({ schoolYearId: "sy-2026", stages: [st1], canManage: true }),
      "GET /ranking/point-entries": ok({ schoolYearId: "sy-2026", entries: [entry], canManage: true }),
      "POST /ranking/stages": fail(409, "school_year_closed"),
      "POST /ranking/point-entries": fail(409, "course_archived"),
      "POST /ranking/point-entries/pe-1/reversal": fail(409, "already_reversed"),
    });

    const baseImpl = vi.mocked(fetch).getMockImplementation()!;
    vi.mocked(fetch).mockImplementation(async (input, init) => {
      const responsePromise = baseImpl(input, init);
      const req = input as Request;
      if (req.method === "POST" && req.url.includes("/reversal")) {
        await slowPromise;
      }
      return responsePromise;
    });

    renderRanking();

    // Unmapped stage server error focuses stage FormStatus
    const stagesSection = await screen.findByRole("region", { name: "Etapas y disciplinas" });
    fireEvent.change(within(stagesSection).getByLabelText("Nombre de la etapa"), { target: { value: "Primavera" } });
    fireEvent.click(within(stagesSection).getByRole("button", { name: "Agregar etapa" }));
    const stageErr = await within(stagesSection).findByText(/ciclo lectivo está cerrado/i);
    const stageStatusEl = stageErr.closest(".form-status") as HTMLElement;
    expect(document.activeElement).toBe(stageStatusEl);

    // course_archived marks course checkbox aria-invalid and links FormStatus id
    const pointsSection = screen.getByRole("region", { name: "Cargar puntos" });
    const checkbox5a = within(pointsSection).getByLabelText("5° A Sociales") as HTMLInputElement;
    fireEvent.click(checkbox5a);
    fireEvent.change(within(pointsSection).getByLabelText("Puntos"), { target: { value: "10" } });
    fireEvent.change(within(pointsSection).getByLabelText("Fecha"), { target: { value: "2026-06-18" } });
    fireEvent.change(within(pointsSection).getByLabelText("Motivo"), { target: { value: "Bonus" } });
    fireEvent.click(within(pointsSection).getByRole("button", { name: "Registrar puntos" }));

    const archivedErr = await within(pointsSection).findByText(/archivado/i);
    const pointStatusEl = archivedErr.closest(".form-status") as HTMLElement;
    expect(pointStatusEl.id).toBeTruthy();
    expect(checkbox5a.getAttribute("aria-invalid")).toBe("true");
    expect(checkbox5a.getAttribute("aria-describedby")).toContain(pointStatusEl.id);
    expect(document.activeElement).toBe(checkbox5a);

    // Reversal double-submit guard + unmapped reversal server error focuses dialog FormStatus
    const historySection = screen.getByRole("region", { name: "Historial de puntos" });
    fireEvent.click(within(historySection).getByRole("button", { name: "Revertir" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.change(within(dialog).getByLabelText("Motivo de la reversa"), { target: { value: "Duplicado" } });
    const confirmBtn = within(dialog).getByRole("button", { name: "Confirmar reversa" });
    fireEvent.click(confirmBtn);
    fireEvent.click(confirmBtn);

    await waitFor(() => expect(sentTo(sent, "POST /ranking/point-entries/pe-1/reversal")).toHaveLength(1));
    resolveSlowReversal();

    const revErr = await within(dialog).findByText(/ya fue revertido/i);
    const revStatusEl = revErr.closest(".form-status") as HTMLElement;
    expect(document.activeElement).toBe(revStatusEl);
    expect(sentTo(sent, "POST /ranking/point-entries/pe-1/reversal")).toHaveLength(1);
  });

  test("edits and restores an archived course and lazy-loads events when linking a stage", async () => {
    const cArchived = makeCourse({ id: "c-arch", name: "4° C", archivedAt: "2026-05-01T00:00:00Z" });
    const cRestored = makeCourse({ id: "c-arch", name: "4° C", archivedAt: null });
    const cEdited = makeCourse({ id: "c-arch", name: "4° C Exactas", archivedAt: null, badge: "4CE" });
    const st1 = makeStage({ id: "st-ev", name: "Semana", eventId: "ev-1", disciplines: [] });

    const sent = mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [activeYear], canManage: true }),
      "GET /ranking/leaderboard": ok({ schoolYearId: "sy-2026", standings: [], stages: [], canManage: true, canManageCourses: true }),
      "GET /courses": [
        ok({ schoolYearId: "sy-2026", courses: [cArchived], canManage: true }),
        ok({ schoolYearId: "sy-2026", courses: [cRestored], canManage: true }),
        ok({ schoolYearId: "sy-2026", courses: [cEdited], canManage: true }),
      ],
      "GET /ranking/stages": [
        ok({ schoolYearId: "sy-2026", stages: [], canManage: true }),
        ok({ schoolYearId: "sy-2026", stages: [st1], canManage: true }),
      ],
      "GET /ranking/point-entries": ok({ schoolYearId: "sy-2026", entries: [], canManage: true }),
      "POST /courses/c-arch/unarchive": ok(cRestored),
      "PATCH /courses/c-arch": ok(cEdited),
      "GET /events": ok({
        schoolYearId: "sy-2026",
        events: [
          {
            id: "ev-1",
            schoolYearId: "sy-2026",
            title: "Semana Estudiantil",
            startsOn: "2026-09-21",
            endsOn: "2026-09-25",
            startTime: null,
            endTime: null,
            location: null,
            description: null,
            category: "deportiva",
            awardsPoints: true,
            status: "published",
            cancellationReason: null,
            scheduleEnabled: true,
            hasBudget: false,
            budgetId: null,
            stageId: null,
            createdAt: "2026-09-01T12:00:00Z",
            updatedAt: "2026-09-01T12:00:00Z",
          },
        ],
        canManage: true,
      }),
      "POST /ranking/stages": ok(st1, 201),
    });

    renderRanking();

    const archivedRegion = await screen.findByRole("region", { name: "Cursos archivados" });
    fireEvent.click(within(archivedRegion).getByRole("button", { name: "Restaurar" }));
    await waitFor(() => expect(sentTo(sent, "POST /courses/c-arch/unarchive")).toHaveLength(1));

    const coursesSection = screen.getByRole("region", { name: "Cursos" });
    const row4c = (await within(coursesSection).findByText("4° C")).closest("li")!;
    fireEvent.click(within(row4c).getByRole("button", { name: "Editar" }));
    fireEvent.change(within(coursesSection).getByLabelText("Nombre del curso"), { target: { value: "4° C Exactas" } });
    fireEvent.change(within(coursesSection).getByLabelText("Distintivo o sigla (opcional)"), { target: { value: "4CE" } });
    fireEvent.click(within(coursesSection).getByRole("button", { name: "Guardar cambios" }));

    await waitFor(() => expect(sentTo(sent, "PATCH /courses/c-arch")).toHaveLength(1));
    expect(sentTo(sent, "PATCH /courses/c-arch")[0]?.body).toEqual({
      name: "4° C Exactas",
      color: "#1b4332",
      badge: "4CE",
    });

    // Stage event linking lazy-loads GET /events
    const stagesSection = screen.getByRole("region", { name: "Etapas y disciplinas" });
    fireEvent.click(within(stagesSection).getByRole("button", { name: "Vincular con evento del calendario" }));
    const eventSelect = await within(stagesSection).findByLabelText("Evento vinculado (opcional)");
    await waitFor(() => expect(within(eventSelect).getByText("Semana Estudiantil")).toBeTruthy());
    fireEvent.change(eventSelect, { target: { value: "ev-1" } });
    fireEvent.change(within(stagesSection).getByLabelText("Nombre de la etapa"), { target: { value: "Semana" } });
    fireEvent.click(within(stagesSection).getByRole("button", { name: "Agregar etapa" }));

    await waitFor(() => expect(sentTo(sent, "POST /ranking/stages")).toHaveLength(1));
    expect(sentTo(sent, "POST /ranking/stages")[0]?.body).toEqual({
      schoolYearId: "sy-2026",
      name: "Semana",
      eventId: "ev-1",
    });
  });
});
