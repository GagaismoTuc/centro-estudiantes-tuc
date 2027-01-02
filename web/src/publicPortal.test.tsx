import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";
import { App } from "./App.tsx";
import { THEME_KEY } from "./lib/theme.ts";
import { fail, mockApi, ok, sentTo } from "./test/api.ts";

function renderAt(url: string) {
  window.history.replaceState(null, "", url);
  return render(<App />);
}

const year2026 = {
  id: "y-2026",
  name: "2026",
  status: "active" as const,
  closedAt: null,
  championCourseIds: [],
};

const year2025 = {
  id: "y-2025",
  name: "2025",
  status: "closed" as const,
  closedAt: "2025-12-01T15:00:00Z",
  championCourseIds: [],
};

describe("public School portal (/escuela/:slug)", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test("renders outside SessionProvider with zero /auth/me requests and zero WebSockets/EventSources", async () => {
    const wsSpy = vi.fn();
    const esSpy = vi.fn();
    vi.stubGlobal("WebSocket", wsSpy);
    vi.stubGlobal("EventSource", esSpy);

    const sent = mockApi({
      "GET /public/schools/escuela-normal-1": ok({
        slug: "escuela-normal-1",
        schoolName: "Escuela Normal Superior N° 1",
        publicAccountabilityEnabled: false,
        schoolYears: [year2026, year2025],
      }),
      "GET /public/schools/escuela-normal-1/ranking": ok({
        schoolYearId: "y-2026",
        standings: [],
        stages: [],
      }),
    });

    renderAt("/escuela/escuela-normal-1");

    const heading = await screen.findByRole("heading", { level: 1, name: "Escuela Normal Superior N° 1" });
    expect(heading.querySelector("bdi")?.textContent).toBe("Escuela Normal Superior N° 1");
    expect(sentTo(sent, "GET /public/schools/escuela-normal-1")).toHaveLength(1);
    expect(sentTo(sent, "GET /auth/me")).toHaveLength(0);
    expect(wsSpy).not.toHaveBeenCalled();
    expect(esSpy).not.toHaveBeenCalled();
  });

  test("shows a clean Spanish 404 screen when the slug is not found and never calls /auth/me", async () => {
    const sent = mockApi({
      "GET /public/schools/desconocida": fail(404, "not_found"),
    });

    renderAt("/escuela/desconocida");

    expect(await screen.findByRole("heading", { level: 1, name: "No encontramos esta escuela" })).toBeTruthy();
    expect(screen.getByText(/revisá el enlace/i)).toBeTruthy();
    expect(sentTo(sent, "GET /public/schools/desconocida")).toHaveLength(1);
    expect(sentTo(sent, "GET /auth/me")).toHaveLength(0);
  });

  test("handles /escuela and /escuela/ cleanly without API calls or /auth/me", async () => {
    for (const path of ["/escuela", "/escuela/"]) {
      const sent = mockApi({});
      const view = renderAt(path);
      expect(await screen.findByRole("heading", { level: 1, name: "No encontramos esta escuela" })).toBeTruthy();
      expect(sent).toHaveLength(0);
      view.unmount();
    }
  });

  test("switches between active and closed School years, syncs ?ciclo=, and respects initial ?ciclo=", async () => {
    mockApi({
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
    });

    renderAt("/escuela/comercio-1");

    const select = (await screen.findByLabelText("Ciclo lectivo")) as HTMLSelectElement;
    expect(select.value).toBe("y-2026");
    expect(select.selectedOptions[0]?.textContent).toBe("2026 (Vigente)");
    expect(screen.getByText("Activo")).toBeTruthy();
    expect(screen.queryByText(/Ciclo lectivo vigente/i)).toBeNull();

    fireEvent.change(select, { target: { value: "y-2025" } });
    await waitFor(() => expect(window.location.search).toBe("?ciclo=y-2025"));
    expect(screen.getByText(/Archivo histórico cerrado/i)).toBeTruthy();
    expect(screen.getByText(/01\/12\/2025/)).toBeTruthy();

    const sent = mockApi({
      "GET /public/schools/comercio-1": ok({
        slug: "comercio-1",
        schoolName: "Escuela de Comercio 1",
        publicAccountabilityEnabled: false,
        schoolYears: [year2026, year2025],
      }),
      "GET /public/schools/comercio-1/ranking": ok({
        schoolYearId: "y-2025",
        standings: [],
        stages: [],
      }),
    });
    renderAt("/escuela/comercio-1?ciclo=y-2025");
    const preselected = (await screen.findAllByLabelText("Ciclo lectivo")).at(-1) as HTMLSelectElement;
    expect(preselected.value).toBe("y-2025");
    expect(sentTo(sent, "GET /auth/me")).toHaveLength(0);
  });

  test("refetches a failed ranking when navigating from Inicio to Ranking in the same cycle", async () => {
    const ranking = "GET /public/schools/demo/ranking";
    const sent = mockApi({
      "GET /public/schools/demo": ok({
        slug: "demo",
        schoolName: "Escuela Demo",
        publicAccountabilityEnabled: false,
        schoolYears: [year2026],
      }),
      [ranking]: [fail(503, "internal_error"), ok({ schoolYearId: year2026.id, standings: [], stages: [] })],
    });
    renderAt("/escuela/demo?ciclo=y-2026");
    await screen.findByRole("alert");
    const nav = within(screen.getByRole("navigation", { name: "Portal público" }));
    fireEvent.click(nav.getByRole("link", { name: /^Ranking/ }));

    expect(window.location.pathname).toBe("/escuela/demo/ranking");
    expect(window.location.search).toBe("?ciclo=y-2026");
    await waitFor(() => expect(sentTo(sent, ranking)).toHaveLength(2));
    await screen.findByText("Todavía no hay cursos con puntaje en este ciclo lectivo.");
    expect(screen.queryByRole("alert")).toBeNull();
    expect(sentTo(sent, "GET /auth/me")).toHaveLength(0);
  });

  test("handles empty schoolYears cleanly and renders Rendición only when enabled", async () => {
    mockApi({
      "GET /public/schools/sin-ciclos": ok({
        slug: "sin-ciclos",
        schoolName: "Colegio Sin Ciclos",
        publicAccountabilityEnabled: false,
        schoolYears: [],
      }),
    });
    const first = renderAt("/escuela/sin-ciclos");
    expect(await screen.findByRole("heading", { level: 1, name: "Colegio Sin Ciclos" })).toBeTruthy();
    expect(screen.getByText(/Todavía no hay ciclos lectivos publicados/i)).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "Rendición" })).toBeNull();
    first.unmount();

    mockApi({
      "GET /public/schools/con-rendicion": ok({
        slug: "con-rendicion",
        schoolName: "Colegio Transparente",
        publicAccountabilityEnabled: true,
        schoolYears: [year2026],
      }),
      "GET /public/schools/con-rendicion/ranking": ok({
        schoolYearId: "y-2026",
        standings: [],
        stages: [],
      }),
    });
    renderAt("/escuela/con-rendicion");
    expect(await screen.findByRole("heading", { level: 1, name: "Colegio Transparente" })).toBeTruthy();
    const sections = screen.getByRole("region", { name: "Secciones del portal" });
    expect(screen.getAllByRole("link").map(link => link.getAttribute("href"))).toEqual([
      "#contenido",
      "/escuela/con-rendicion?ciclo=y-2026",
      "/escuela/con-rendicion/calendario?ciclo=y-2026",
      "/escuela/con-rendicion/cronogramas?ciclo=y-2026",
      "/escuela/con-rendicion/rendicion?ciclo=y-2026",
      "/escuela/con-rendicion/ranking?ciclo=y-2026",
    ]);
    expect(screen.getAllByRole("region").indexOf(sections)).toBeLessThan(
      screen.getAllByRole("region").indexOf(screen.getByRole("region", { name: "Ranking intercursos" })),
    );
    expect(within(sections).getByRole("heading", { name: "Ranking" })).toBeTruthy();
    expect(within(sections).getByRole("heading", { name: "Calendario" })).toBeTruthy();
    expect(within(sections).getByRole("heading", { name: "Cronogramas" })).toBeTruthy();
    expect(within(sections).getByRole("heading", { name: "Rendición" })).toBeTruthy();
  });

  const school = { slug: "sur", schoolName: "Escuela Sur", schoolYears: [], publicAccountabilityEnabled: true };
  const route = "GET /public/schools/sur/accountability-reports";
  const summary = {
    term: "Gestión 2024", from: "2024-03-01", to: "2024-11-30", publishedAt: "2024-12-02T01:30:00Z",
    openingCents: 0, closingCents: 40000,
    totals: [{ name: "Ventas", direction: "income", totalCents: 50000 }],
    eventTotals: [{ eventTitle: "Peña", incomeCents: 50000, expenseCents: -10000, netCents: 40000 }],
  };

  test("R2 hides Rendición and never fetches reports on a disabled deep link", async () => {
    const sent = mockApi({ "GET /public/schools/sur": ok({ ...school, publicAccountabilityEnabled: false }) });
    renderAt("/escuela/sur/rendicion");
    await screen.findByText("No encontramos esta sección");
    expect(screen.queryByRole("link", { name: "Rendición" })).toBeNull();
    expect(sent.map(s => s.path)).toEqual(["/public/schools/sur"]);
  });

  test("R2 hides the tab if the last report disappears after portal discovery", async () => {
    mockApi({ "GET /public/schools/sur": ok(school), [route]: ok([]) });
    renderAt("/escuela/sur/rendicion");
    await screen.findByText("No encontramos esta sección");
    expect(screen.queryByRole("link", { name: "Rendición" })).toBeNull();
  });

  test("R3 R5 even without cycles renders only aggregates with exact cents and Argentina dates", async () => {
    const sent = mockApi({
      "GET /public/schools/sur": ok(school),
      [route]: ok([{
        ...summary, openingCents: "MAX", publishedBy: "PRIVATE1", publishedByName: "PRIVATE2",
        entries: [{ description: "PRIVATE3" }], dues: [{ name: "PRIVATE4", payerName: "PRIVATE5" }],
        roster: [{ name: "PRIVATE6" }],
      }]),
    });
    const handler = vi.mocked(fetch).getMockImplementation()!;
    vi.mocked(fetch).mockImplementation(async (input, init) => {
      const response = await handler(input, init);
      if (!(input as Request).url.endsWith("/accountability-reports")) return response;
      return new Response((await response.text()).replace('"MAX"', "9223372036854775807"));
    });
    renderAt("/escuela/sur");
    fireEvent.click(await screen.findByRole("link", { name: "Rendición" }));
    const report = await screen.findByRole("article", { name: summary.term });
    expect(report.textContent).toContain("Del 01/03/2024 al 30/11/2024");
    expect(report.textContent).toContain("01/12/2024 22:30");
    expect(report.textContent).toContain("$ 92.233.720.368.547.758,07");
    expect(within(report).getByText("Saldo final").nextElementSibling?.textContent).toBe("$ 400,00");
    expect(within(report).getByText("Ventas").closest("li")?.textContent).toContain("$ 500,00");
    const event = within(report).getByText("Peña").closest("li")!;
    for (const value of ["Ingresos $ 500,00", "Gastos -$ 100,00", "Neto $ 400,00"]) expect(event.textContent).toContain(value);
    expect(document.body.innerHTML).not.toMatch(/PRIVATE|Descargar|Publicada por/);
    expect(sent.map(s => s.path)).toEqual(["/public/schools/sur", "/public/schools/sur/accountability-reports"]);
    expect(window.location.search).toBe("");
  });

  test("R5 focuses the public read error and retries without private requests", async () => {
    const sent = mockApi({ "GET /public/schools/sur": ok(school), [route]: [fail(500, "server_error"), ok([summary])] });
    renderAt("/escuela/sur/rendicion");
    const error = await screen.findByRole("alert");
    await waitFor(() => expect(document.activeElement).toBe(error));
    fireEvent.click(screen.getByRole("button", { name: "Reintentar" }));
    await screen.findByText(summary.term);
    expect(sentTo(sent, route)).toHaveLength(2);
    expect(sentTo(sent, "GET /auth/me")).toHaveLength(0);
  });

  test("R5 leaving the school aborts the pending report read and removes the old tab", async () => {
    mockApi({
      "GET /public/schools/sur": ok(school),
      "GET /public/schools/norte": ok({ ...school, slug: "norte", schoolName: "Escuela Norte", publicAccountabilityEnabled: false }),
    });
    const handler = vi.mocked(fetch).getMockImplementation()!;
    let signal: AbortSignal | undefined;
    vi.mocked(fetch).mockImplementation(async (input, init) => {
      const request = input as Request;
      if (!request.url.endsWith("/accountability-reports")) return handler(input, init);
      signal = request.signal;
      return new Promise<Response>(resolve => request.signal.addEventListener("abort", () => resolve(Response.json([summary]))));
    });
    renderAt("/escuela/sur/rendicion");
    await screen.findByText("Cargando rendiciones…");
    window.history.pushState(null, "", "/escuela/norte/rendicion");
    fireEvent(window, new PopStateEvent("popstate"));
    await screen.findByText("Escuela Norte");
    expect(signal?.aborted).toBe(true);
    expect(screen.queryByText(summary.term)).toBeNull();
    expect(screen.queryByRole("link", { name: "Rendición" })).toBeNull();
  });

  test("R5 closed years preserve public summaries without exposing private fields", async () => {
    vi.stubGlobal("innerWidth", 360);
    const sent = mockApi({
      "GET /public/schools/sur": ok({
        ...school,
        schoolYears: ["2024", "2025"].map(id => ({ ...year2025, id, name: id, status: "closed" })),
      }),
      [route]: ok([{
        ...summary,
        publishedBy: "PRIVATE",
        entries: [{ name: "PRIVATE" }],
        eventTotals: [{ eventTitle: "Feria", incomeCents: 0, expenseCents: 0, netCents: 0, payer: "PRIVATE" }],
      }]),
    });
    renderAt("/escuela/sur/rendicion/?ciclo=invalid");
    await screen.findByText("Feria");
    fireEvent.change(screen.getByLabelText("Ciclo lectivo"), { target: { value: "2025" } });
    expect(location.search).toBe("?ciclo=2025");
    expect(document.body.innerHTML).not.toContain("PRIVATE");
    expect(sentTo(sent, route)).toHaveLength(1);
    expect(screen.getByRole("link", { name: "Rendición" }).getAttribute("aria-current")).toBe("page");
  });

  test("R5 keeps an explicit archive while the schedule loads and after failure", async () => {
    let release!: () => void;
    const pending = new Promise<void>(resolve => { release = resolve; });
    vi.mocked(fetch).mockImplementation(async input => {
      if ((input as Request).url.endsWith("/schedule")) {
        await pending;
        return Response.json({ error: "not_found" }, { status: 404 });
      }
      return Response.json({ ...school, schoolYears: [year2026, year2025] });
    });
    renderAt("/escuela/sur/eventos/e/cronograma?ciclo=y-2025");
    await screen.findByText("Actualizando…");
    function expectArchive() {
      expect((screen.getByLabelText("Ciclo lectivo") as HTMLSelectElement).value).toBe(year2025.id);
      expect(screen.getByRole("link", { name: "Ranking" }).getAttribute("href")).toBe("/escuela/sur/ranking?ciclo=y-2025");
    }
    expectArchive();
    release();
    await screen.findByRole("alert");
    expectArchive();
  });

  test("R5 archived schedule without ciclo uses the event year for status and navigation", async () => {
    const event = {
      id: "e", schoolYearId: year2025.id, title: "Feria 2025",
      startsOn: "2025-05-01", endsOn: "2025-05-01", category: "cultural",
      status: "published", awardsPoints: false, hasSchedule: true,
    };
    let release!: () => void;
    const pending = new Promise<void>(resolve => { release = resolve; });
    vi.mocked(fetch).mockImplementation(async input => {
      if ((input as Request).url.endsWith("/schedule")) {
        await pending;
        return Response.json({ event, blocks: [] });
      }
      return Response.json({ ...school, schoolYears: [year2026, year2025] });
    });
    renderAt("/escuela/sur/eventos/e/cronograma");
    await screen.findByText("Actualizando…");
    const loadingStatus = screen.queryByText("Activo");
    release();
    await screen.findByText("Feria 2025");
    expect(screen.queryByText("Activo")).toBeNull();
    expect(loadingStatus).toBeNull();
    expect(screen.getByText("Cerrado")).toBeTruthy();
    expect((screen.getByLabelText("Ciclo lectivo") as HTMLSelectElement).value).toBe(year2025.id);
    const nav = within(screen.getByRole("navigation", { name: "Portal público" }));
    for (const [label, path] of [["Inicio", ""], ["Ranking", "/ranking"], ["Calendario", "/calendario"],
      ["Cronogramas", "/cronogramas"], ["Rendición", "/rendicion"]] as const) {
      expect(nav.getByText(label).getAttribute("href")).toBe("/escuela/sur" + path + "?ciclo=y-2025");
    }
  });

  test("R5 at 360 px keeps the archive across modules without filtering the continuous Fund", async () => {
    vi.stubGlobal("innerWidth", 360);
    const sent = mockApi({
      "GET /public/schools/sur": ok({ ...school, schoolYears: [year2026, year2025, { ...year2025, id: "y-2024", name: "2024" }] }),
      "GET /public/schools/sur/ranking": ok({ schoolYearId: year2025.id, standings: [], stages: [] }),
      "GET /public/schools/sur/events": [ok({ schoolYearId: "y-2024", events: [] }), ok({ schoolYearId: "y-2024", events: [] }), ok({ schoolYearId: "y-2025", events: [] })],
      [route]: ok([summary]),
    });
    renderAt("/escuela/sur/ranking?ciclo=y-2025");
    const nav = within(await screen.findByRole("navigation", { name: "Portal público" }));
    fireEvent.click(nav.getByText("Rendición"));
    await screen.findByText(summary.term);
    expect(window.location.search).toBe("?ciclo=y-2025");
    fireEvent.change(screen.getByLabelText("Ciclo lectivo"), { target: { value: "y-2024" } });
    expect(screen.getByText(/Archivo histórico cerrado/)).toBeTruthy();
    expect(screen.getByText(summary.term)).toBeTruthy();
    expect(sentTo(sent, route)).toHaveLength(1);
    const requests = vi.mocked(fetch).mock.calls.map(([input]) => new URL((input as Request).url));
    expect(requests.filter(url => url.pathname.endsWith("/accountability-reports")).map(url => url.search)).toEqual([""]);
    for (const label of ["Calendario", "Cronogramas"]) {
      fireEvent.click(nav.getByText(label));
      expect(window.location.pathname).toBe("/escuela/sur/" + label.toLowerCase());
      expect(window.location.search).toBe("?ciclo=y-2024");
      await screen.findByText("No hay actividades publicadas para este ciclo lectivo.");
    }
    expect(nav.getByText("Ranking").getAttribute("href")).toBe("/escuela/sur/ranking?ciclo=y-2024");
    window.history.replaceState(null, "", "/escuela/sur/cronogramas?ciclo=y-2025");
    fireEvent(window, new PopStateEvent("popstate"));
    expect((screen.getByLabelText("Ciclo lectivo") as HTMLSelectElement).value).toBe("y-2025");
    expect(nav.getByText("Rendición").getAttribute("href")).toBe("/escuela/sur/rendicion?ciclo=y-2025");
    expect(sentTo(sent, "GET /auth/me")).toHaveLength(0);
  });

  test("provides ThemeSwitch on the public portal without SessionProvider", async () => {
    mockApi({
      "GET /public/schools/escuela-theme": ok({
        slug: "escuela-theme",
        schoolName: "Colegio Tema",
        publicAccountabilityEnabled: false,
        schoolYears: [],
      }),
    });
    renderAt("/escuela/escuela-theme");
    const banner = await screen.findByRole("banner");
    fireEvent.click(within(banner).getByRole("radio", { name: "Oscuro" }));
    expect(localStorage.getItem(THEME_KEY)).toBe("dark");
    expect(document.documentElement.dataset.theme).toBe("dark");
  });
});
