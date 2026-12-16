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
    expect(screen.getByText(/Ciclo lectivo vigente/i)).toBeTruthy();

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
    expect(within(sections).getByRole("heading", { name: "Ranking" })).toBeTruthy();
    expect(within(sections).getByRole("heading", { name: "Calendario" })).toBeTruthy();
    expect(within(sections).getByRole("heading", { name: "Cronogramas" })).toBeTruthy();
    expect(within(sections).getByRole("heading", { name: "Rendición" })).toBeTruthy();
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
