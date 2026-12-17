import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";
import { App } from "./App.tsx";
import type { components } from "./api/schema.gen.ts";
import { fail, mockApi, ok, sentTo } from "./test/api.ts";

type PublicEvent = components["schemas"]["PublicEvent"];
type PublicSchoolYear = components["schemas"]["PublicSchoolYear"];

const year2026: PublicSchoolYear = {
  id: "y-2026",
  name: "2026",
  status: "active",
  closedAt: null,
  championCourseIds: [],
};

const year2025: PublicSchoolYear = {
  id: "y-2025",
  name: "2025",
  status: "closed",
  closedAt: "2025-12-01T15:00:00Z",
  championCourseIds: [],
};

function makePublicEvent(overrides: Partial<PublicEvent> = {}): PublicEvent {
  return {
    id: "pev-1",
    schoolYearId: "y-2026",
    title: "Semana del Estudiante",
    startsOn: "2099-09-21",
    endsOn: "2099-09-25",
    startTime: "08:00",
    endTime: "18:00",
    location: "Polideportivo",
    description: "Actividades intercursos.",
    category: "deportiva",
    awardsPoints: true,
    status: "published",
    cancellationReason: null,
    hasSchedule: true,
    stageId: "st-1",
    ...overrides,
  };
}

function renderAt(url: string) {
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

describe("Public School portal Calendar (/escuela/:slug/calendario)", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  test("navigates from portal Calendario card preserving ?ciclo=, makes zero /auth/me calls and zero WebSockets/EventSources", async () => {
    const wsSpy = vi.fn();
    const esSpy = vi.fn();
    vi.stubGlobal("WebSocket", wsSpy);
    vi.stubGlobal("EventSource", esSpy);

    const upcoming = makePublicEvent({ id: "pev-upcoming", title: "Olimpíadas escolares", startsOn: "2099-05-10", endsOn: "2099-05-11" });
    const sent = mockApi({
      "GET /public/schools/comercio-1": ok({
        slug: "comercio-1",
        schoolName: "Escuela de Comercio 1",
        publicAccountabilityEnabled: false,
        schoolYears: [year2026, year2025],
      }),
      "GET /public/schools/comercio-1/ranking": ok({
        schoolYearId: "y-2026",
        standings: [],
        stages: [],
      }),
      "GET /public/schools/comercio-1/events": ok({
        schoolYearId: "y-2026",
        events: [upcoming],
      }),
    });

    renderAt("/escuela/comercio-1?ciclo=y-2026");
    const sections = await screen.findByRole("region", { name: "Secciones del portal" });
    const cardLink = within(sections).getByRole("link", { name: /Calendario/ });
    fireEvent.click(cardLink);

    await waitFor(() => expect(window.location.pathname).toBe("/escuela/comercio-1/calendario"));
    expect(window.location.search).toBe("?ciclo=y-2026");
    expect(await screen.findByText("Olimpíadas escolares")).toBeTruthy();
    expect(sentTo(sent, "GET /auth/me")).toHaveLength(0);
    expect(wsSpy).not.toHaveBeenCalled();
    expect(esSpy).not.toHaveBeenCalled();
    expect(apiUrls()).toContain("GET /public/schools/comercio-1/events?schoolYearId=y-2026");
  });

  test("renders upcoming and past events, cancelled reason, points/schedule/ranking links, filters by category, and never renders drafts", async () => {
    const events = [
      makePublicEvent({
        id: "pev-up",
        title: "Torneo de ajedrez",
        category: "recreativa",
        startsOn: "2099-06-01",
        endsOn: "2099-06-02",
        awardsPoints: true,
        hasSchedule: true,
        stageId: "st-9",
      }),
      makePublicEvent({
        id: "pev-past",
        title: "Concierto de otoño",
        category: "cultural",
        startsOn: "2020-04-01",
        endsOn: "2020-04-01",
        awardsPoints: false,
        hasSchedule: false,
        stageId: null,
      }),
      makePublicEvent({
        id: "pev-canc",
        title: "Kermés solidaria",
        category: "solidaria",
        startsOn: "2099-07-10",
        endsOn: "2099-07-10",
        status: "cancelled",
        cancellationReason: "Obras en el patio cubierto.",
        awardsPoints: false,
        hasSchedule: false,
        stageId: null,
      }),
      {
        ...makePublicEvent({ id: "pev-draft", title: "Borrador secreto" }),
        status: "draft" as unknown as "published",
      },
    ];

    mockApi({
      "GET /public/schools/normal-1": ok({
        slug: "normal-1",
        schoolName: "Escuela Normal 1",
        publicAccountabilityEnabled: false,
        schoolYears: [year2026],
      }),
      "GET /public/schools/normal-1/events": ok({ schoolYearId: "y-2026", events }),
    });

    renderAt("/escuela/normal-1/calendario");

    const upcomingRegion = await screen.findByRole("region", { name: "Próximas actividades" });
    const pastRegion = screen.getByRole("region", { name: "Actividades pasadas" });

    expect(within(upcomingRegion).getByText("Torneo de ajedrez")).toBeTruthy();
    expect(within(upcomingRegion).getByText("Kermés solidaria")).toBeTruthy();
    expect(within(upcomingRegion).getByText("Cancelado")).toBeTruthy();
    expect(within(upcomingRegion).getByText(/Obras en el patio cubierto/)).toBeTruthy();
    expect(within(upcomingRegion).getByText("Suma puntos para el ranking")).toBeTruthy();
    expect(within(upcomingRegion).getByRole("link", { name: /Ver cronograma/ })).toBeTruthy();
    expect(within(upcomingRegion).getByRole("link", { name: /Ver ranking/ })).toBeTruthy();

    expect(within(pastRegion).getByText("Concierto de otoño")).toBeTruthy();
    expect(within(pastRegion).queryByRole("link", { name: /Ver cronograma/ })).toBeNull();
    expect(within(pastRegion).queryByRole("link", { name: /Ver ranking/ })).toBeNull();
    expect(screen.queryByText("Borrador secreto")).toBeNull();

    const filterGroup = screen.getByRole("group", { name: "Filtrar por categoría" });
    fireEvent.click(within(filterGroup).getByRole("button", { name: "Cultural" }));
    expect(within(filterGroup).getByRole("button", { name: "Cultural" }).getAttribute("aria-pressed")).toBe("true");
    expect(screen.queryByText("Torneo de ajedrez")).toBeNull();
    expect(screen.getByText("Concierto de otoño")).toBeTruthy();

    fireEvent.click(within(filterGroup).getByRole("button", { name: "Institucional" }));
    expect(screen.getByText(/No hay actividades publicadas en la categoría «Institucional»/i)).toBeTruthy();
  });

  test("opens the public schedule, filters by day and shift and refreshes only the schedule over HTTP", async () => {
    const ws = vi.fn();
    const stream = vi.fn();
    vi.stubGlobal("WebSocket", ws);
    vi.stubGlobal("EventSource", stream);
    const event = makePublicEvent();
    const opening: components["schemas"]["PublicScheduleBlock"] = {
      id: "opening", day: event.startsOn, startTime: "08:00", endTime: "09:00", shift: "morning",
      title: "Apertura", stageId: null, stageName: null, disciplineId: null, disciplineName: null,
      participantMode: "all", courses: [], space: "Patio", status: "scheduled", pointsAtStake: null, statusNote: null,
    };
    const final: typeof opening = {
      ...opening, id: "final", day: event.endsOn, title: "Final de vóley", shift: "afternoon",
      startTime: "15:00", endTime: "16:00", participantMode: "courses", pointsAtStake: 25,
      courses: ["4° A", "5° B"].map((name) => ({ id: name, name, badge: null, color: null, archived: false })),
    };
    const route = "GET /public/schools/normal-1/events/pev-1/schedule";
    const blocks = [opening, { ...opening, id: "assembly", title: "Asamblea", day: final.day }, final];
    const moved = { ...final, status: "rescheduled", space: "Salón", statusNote: "Movido al salón por lluvia" };
    const sent = mockApi({
      "GET /public/schools/normal-1": ok({
        slug: "normal-1", schoolName: "Escuela Normal 1", schoolYears: [year2026], publicAccountabilityEnabled: false,
      }),
      "GET /public/schools/normal-1/events": ok({ schoolYearId: year2026.id, events: [event] }),
      [route]: [ok({ event, blocks }), ok({ event, blocks: [opening, blocks[1], moved] })],
    });

    renderAt("/escuela/normal-1/calendario");
    fireEvent.click(await screen.findByRole("link", { name: /Ver cronograma/ }));
    expect(window.location.pathname).toBe("/escuela/normal-1/eventos/pev-1/cronograma");
    expect(window.location.search).toBe("?ciclo=y-2026");
    expect(await screen.findByText("Apertura")).toBeTruthy();
    expect(screen.getByText("Todos los cursos")).toBeTruthy();
    expect(screen.queryByText(final.title)).toBeNull();
    fireEvent.change(screen.getByRole("combobox", { name: "Día" }), { target: { value: final.day } });
    expect(screen.getByText("Asamblea")).toBeTruthy();
    fireEvent.change(screen.getByRole("combobox", { name: "Turno" }), { target: { value: "afternoon" } });
    expect(screen.queryByText("Asamblea")).toBeNull();
    expect(screen.getByText(final.title)).toBeTruthy();
    expect(screen.getByText(/4° A vs. 5° B/)).toBeTruthy();
    expect(screen.getByText(/25 puntos/)).toBeTruthy();
    expect(screen.getByText(/15:00/)).toBeTruthy();
    expect(screen.getByText("Programado")).toBeTruthy();
    expect(sentTo(sent, route)).toHaveLength(1);

    const count = sent.length;
    fireEvent.click(screen.getByRole("button", { name: "Actualizar" }));
    expect(await screen.findByText(moved.statusNote)).toBeTruthy();
    expect(screen.getByText("Reprogramado")).toBeTruthy();
    expect(screen.getByText("Salón")).toBeTruthy();
    expect(screen.queryByText("Asamblea")).toBeNull();
    expect(sent.slice(count).map(({ method, path }) => method + " " + path)).toEqual([route]);
    expect(sentTo(sent, "GET /auth/me")).toHaveLength(0);
    expect(ws).not.toHaveBeenCalled();
    expect(stream).not.toHaveBeenCalled();
  });

  test("switches School year archive via ?ciclo= and handles unknown slug cleanly", async () => {
    mockApi({
      "GET /public/schools/tecnica-2": ok({
        slug: "tecnica-2",
        schoolName: "Escuela Técnica 2",
        publicAccountabilityEnabled: false,
        schoolYears: [year2026, year2025],
      }),
      "GET /public/schools/tecnica-2/events": [
        ok({
          schoolYearId: "y-2026",
          events: [makePublicEvent({ id: "ev-26", title: "Actividad 2026", schoolYearId: "y-2026" })],
        }),
        ok({
          schoolYearId: "y-2025",
          events: [makePublicEvent({ id: "ev-25", title: "Jornada histórica 2025", schoolYearId: "y-2025", endsOn: "2025-10-05" })],
        }),
      ],
      "GET /public/schools/desconocida": fail(404, "not_found"),
    });

    const view = renderAt("/escuela/tecnica-2/calendario");
    expect(await screen.findByText("Actividad 2026")).toBeTruthy();

    fireEvent.change(screen.getByLabelText("Ciclo lectivo"), { target: { value: "y-2025" } });
    await waitFor(() => expect(window.location.search).toBe("?ciclo=y-2025"));
    expect(await screen.findByText("Jornada histórica 2025")).toBeTruthy();
    expect(screen.getByText(/Archivo histórico cerrado/i)).toBeTruthy();
    expect(apiUrls()).toContain("GET /public/schools/tecnica-2/events?schoolYearId=y-2025");
    view.unmount();

    renderAt("/escuela/desconocida/calendario");
    expect(await screen.findByRole("heading", { level: 1, name: "No encontramos esta escuela" })).toBeTruthy();
    expect(apiUrls().some((u) => u.includes("/auth/me"))).toBe(false);
  });
});
