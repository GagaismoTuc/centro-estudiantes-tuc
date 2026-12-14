import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";
import { App } from "./App.tsx";
import type { components } from "./api/schema.gen.ts";
import { fail, mockApi, ok } from "./test/api.ts";

type PublicCourseBreakdownResponse = components["schemas"]["PublicCourseBreakdownResponse"];
type PublicCourseStanding = components["schemas"]["PublicCourseStanding"];
type PublicRankingStage = components["schemas"]["PublicRankingStage"];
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
  closedAt: "2025-12-10T18:00:00Z",
  championCourseIds: ["c-6a", "c-6b"],
};

function makeStanding(
  rank: number,
  id: string,
  name: string,
  totalPoints: number,
  isChampion = false,
  color: string | null = "#1b4332",
): PublicCourseStanding {
  return {
    rank,
    course: { id, name, color, badge: null, archived: false },
    totalPoints,
    isChampion,
  };
}

const stageOlimpiadas: PublicRankingStage = {
  id: "st-1",
  name: "Olimpíadas",
  sortOrder: 0,
  eventId: "ev-1",
  disciplines: [{ id: "disc-1", name: "Vóley mixto", description: null }],
};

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

describe("Public School portal Ranking (/escuela/:slug and /escuela/:slug/ranking)", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  test("renders live Ranking on default /escuela/:slug view with zero /auth/me or WebSocket/EventSource calls", async () => {
    const wsSpy = vi.fn();
    const esSpy = vi.fn();
    vi.stubGlobal("WebSocket", wsSpy);
    vi.stubGlobal("EventSource", esSpy);

    mockApi({
      "GET /public/schools/comercio-1": ok({
        slug: "comercio-1",
        schoolName: "Escuela de Comercio 1",
        publicAccountabilityEnabled: false,
        schoolYears: [year2026],
      }),
      "GET /public/schools/comercio-1/ranking": ok({
        schoolYearId: "y-2026",
        standings: [
          makeStanding(1, "c-5a", "5° A", 40, false, "#1b4332"),
          makeStanding(1, "c-5b", "5° B", 40, false, "javascript:alert(1)"),
          makeStanding(3, "c-4a", "4° A", -10, false, null),
        ],
        stages: [stageOlimpiadas],
      }),
    });

    renderAt("/escuela/comercio-1");

    const rankingRegion = await screen.findByRole("region", { name: "Ranking intercursos" });
    expect(await within(rankingRegion).findByText("5° A")).toBeTruthy();
    expect(within(rankingRegion).getByText("5° B")).toBeTruthy();
    expect(within(rankingRegion).getByText("4° A")).toBeTruthy();
    // Standard competition ranking (1°, 1°, 3°) and negative totals preserved faithfully
    expect(within(rankingRegion).getAllByText(/^1°$/)).toHaveLength(2);
    expect(within(rankingRegion).getByText(/^3°$/)).toBeTruthy();
    expect(within(rankingRegion).getByText(/-10\s*pts/i)).toBeTruthy();

    // Unsafe color is never injected into inline styles
    const card5b = within(rankingRegion).getByText("5° B").closest("li")!;
    expect(card5b.getAttribute("style") ?? "").not.toMatch(/javascript/i);

    expect(wsSpy).not.toHaveBeenCalled();
    expect(esSpy).not.toHaveBeenCalled();
    expect(apiUrls().some((u) => u.includes("/auth/me"))).toBe(false);
  });

  test("navigates to /escuela/:slug/ranking preserving ?ciclo= and expands Course breakdown without any personal names (Law 25.326)", async () => {
    const breakdown: PublicCourseBreakdownResponse = {
      schoolYearId: "y-2026",
      course: { id: "c-5a", name: "5° A", color: "#1b4332", badge: "5A", archived: false },
      rank: 1,
      totalPoints: 25,
      isChampion: false,
      stages: [
        {
          stage: stageOlimpiadas,
          subtotalPoints: 25,
          stageEntries: [
            {
              id: "pe-stage",
              occurredOn: "2026-09-10",
              points: -5,
              reason: "Llegada tarde de delegación",
              detail: null,
              reversesEntryId: null,
              reversedByEntryId: null,
              createdAt: "2026-09-10T10:00:00Z",
            },
          ],
          disciplines: [
            {
              discipline: { id: "disc-1", name: "Vóley mixto", description: null },
              subtotalPoints: 30,
              entries: [
                {
                  id: "pe-disc",
                  occurredOn: "2026-09-11",
                  points: 30,
                  reason: "Ganador de final",
                  detail: "2 sets a 0",
                  reversesEntryId: null,
                  reversedByEntryId: null,
                  createdAt: "2026-09-11T16:00:00Z",
                },
              ],
            },
          ],
        },
      ],
    };

    mockApi({
      "GET /public/schools/comercio-1": ok({
        slug: "comercio-1",
        schoolName: "Escuela de Comercio 1",
        publicAccountabilityEnabled: false,
        schoolYears: [year2026, year2025],
      }),
      "GET /public/schools/comercio-1/ranking": ok({
        schoolYearId: "y-2026",
        standings: [makeStanding(1, "c-5a", "5° A", 25)],
        stages: [stageOlimpiadas],
      }),
      "GET /public/schools/comercio-1/ranking/courses/c-5a": ok(breakdown),
    });

    renderAt("/escuela/comercio-1?ciclo=y-2026");

    const nav = await screen.findByRole("navigation", { name: "Portal público" });
    fireEvent.click(within(nav).getByRole("link", { name: "Ranking" }));

    await waitFor(() => expect(window.location.pathname).toBe("/escuela/comercio-1/ranking"));
    expect(window.location.search).toContain("ciclo=y-2026");

    const toggle = await screen.findByRole("button", { name: /Ver detalle.*5° A/i });
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(toggle);

    expect(await screen.findByText("Ganador de final")).toBeTruthy();
    expect(screen.getByText("2 sets a 0")).toBeTruthy();
    expect(screen.getByText("Llegada tarde de delegación")).toBeTruthy();
    expect(screen.getAllByText("+30 pts").length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText("-5 pts")).toBeTruthy();
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    // Zero recorder attribution exists in public DOM
    expect(document.body.textContent).not.toMatch(/Registrado por|recordedBy/i);
  });

  test("highlights frozen champion Course(s) in closed School Year and highlights ?etapa= stage", async () => {
    mockApi({
      "GET /public/schools/comercio-1": ok({
        slug: "comercio-1",
        schoolName: "Escuela de Comercio 1",
        publicAccountabilityEnabled: false,
        schoolYears: [year2025],
      }),
      "GET /public/schools/comercio-1/ranking": ok({
        schoolYearId: "y-2025",
        standings: [
          makeStanding(1, "c-6a", "6° A", 120, true),
          makeStanding(1, "c-6b", "6° B", 120, true),
          makeStanding(3, "c-5a", "5° A", 90, false),
        ],
        stages: [stageOlimpiadas],
      }),
    });

    renderAt("/escuela/comercio-1/ranking?ciclo=y-2025&etapa=st-1");

    const championBanner = await screen.findByRole("region", { name: /Campeones del ciclo/i });
    expect(within(championBanner).getByText("6° A")).toBeTruthy();
    expect(within(championBanner).getByText("6° B")).toBeTruthy();
    expect(screen.getByRole("status").textContent).toMatch(/Etapa destacada:\s*Olimpíadas/i);
  });

  test("shows clear error banner when ranking fetch fails", async () => {
    mockApi({
      "GET /public/schools/comercio-1": ok({
        slug: "comercio-1",
        schoolName: "Escuela de Comercio 1",
        publicAccountabilityEnabled: false,
        schoolYears: [year2026],
      }),
      "GET /public/schools/comercio-1/ranking": fail(500, "internal_error"),
    });

    renderAt("/escuela/comercio-1/ranking");
    expect(await screen.findByRole("alert")).toBeTruthy();
  });
});
