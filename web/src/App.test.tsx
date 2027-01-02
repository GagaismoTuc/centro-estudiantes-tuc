import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import indexHtml from "../index.html?raw";
import themeScript from "../public/theme.js?raw";
import { App } from "./App.tsx";
import type { components } from "./api/schema.gen.ts";
import { guardLeave } from "./lib/router.tsx";
import { THEME_KEY } from "./lib/theme.ts";
import css from "./styles.css?raw";
import { emulateDialog, fail, me, mockApi, noContent, ok, pressEscape, renderStrict, sentTo, settle, type Reply } from "./test/api.ts";

function renderAt(url: string) {
  window.history.replaceState(null, "", url);
  return render(<App />);
}

async function expectPath(path: string) {
  await waitFor(() => expect(window.location.pathname).toBe(path));
}

describe("route guard", () => {
  test("a session load failure announces the context and retry returns to the requested page", async () => {
    const sent = mockApi({ "GET /auth/me": [fail(500, "internal_error"), ok(me())] });
    renderAt("/seguridad");
    await screen.findByRole("heading", { name: "No pudimos cargar la página" });
    const alert = screen.queryByRole("alert");
    expect(alert?.textContent).toContain("No pudimos verificar tu sesión.");
    expect(document.activeElement).toBe(alert);
    fireEvent.click(screen.getByRole("button", { name: "Reintentar" }));
    await screen.findByRole("heading", { name: "Seguridad" });
    expect(window.location.pathname).toBe("/seguridad");
    expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  test("signed-out access to an app route redirects to /ingresar", async () => {
    mockApi({});
    renderAt("/");
    await expectPath("/ingresar");
    expect(window.location.search).toBe("");
    expect(await screen.findByRole("heading", { level: 1, name: "Ingresá" })).toBeTruthy();
  });

  test("signed-out access to /padron redirects to /ingresar?next=%2Fpadron", async () => {
    mockApi({});
    renderAt("/padron");
    await expectPath("/ingresar");
    expect(window.location.search).toBe("?next=%2Fpadron");
    expect(await screen.findByRole("heading", { level: 1, name: "Ingresá" })).toBeTruthy();
  });

  test("a session with pending two-factor is sent to /seguridad/verificar instead of Inicio", async () => {
    mockApi({ "GET /auth/me": ok(me({ role: "school_admin", mfa: "pending" })) });
    renderAt("/");
    await expectPath("/seguridad/verificar");
    expect(window.location.search).toBe("");
  });

  test("signing out calls the API and returns to /ingresar", async () => {
    const sent = mockApi({
      "GET /auth/me": [ok(me())],
      "POST /auth/logout": noContent(),
    });
    renderAt("/");
    await screen.findByRole("heading", { name: "¡Hola!" });

    const sidebar = screen.getByRole("complementary");
    fireEvent.click(within(sidebar).getByRole("button", { name: "Cerrar sesión" }));

    await expectPath("/ingresar");
    expect(sentTo(sent, "POST /auth/logout")).toHaveLength(1);
  });
});

describe("T6a advisories: sign-out", () => {
  test("a failed logout keeps the user signed in and says so", async () => {
    const sent = mockApi({ "GET /auth/me": ok(me()), "POST /auth/logout": fail(503, "unavailable") });
    renderAt("/");
    const sidebar = await screen.findByRole("complementary");
    fireEvent.click(within(sidebar).getByRole("button", { name: "Cerrar sesión" }));

    expect(
      await within(sidebar).findByText("No se cerró la sesión. Algo salió mal de nuestro lado. Probá de nuevo en un rato."),
    ).toBeTruthy();
    expect(window.location.pathname).toBe("/");
    expect(screen.getByRole("heading", { name: "¡Hola!" })).toBeTruthy();
    expect(sentTo(sent, "POST /auth/logout")).toHaveLength(1);
  });

  test("a logout answered with 401 counts as signed out", async () => {
    mockApi({ "GET /auth/me": [ok(me()), fail(401, "unauthenticated")], "POST /auth/logout": fail(401, "unauthenticated") });
    renderAt("/");
    const sidebar = await screen.findByRole("complementary");
    fireEvent.click(within(sidebar).getByRole("button", { name: "Cerrar sesión" }));
    await expectPath("/ingresar");
  });
});

describe("navigation", () => {
  test.each([
    ["student", false],
    ["officer", false],
    ["school_admin", true],
  ] as const)("Padrón for %s is shown: %s", async (role, shown) => {
    mockApi({ "GET /auth/me": ok(me({ role, mfa: role === "student" ? "not_required" : "satisfied" })) });
    renderAt("/");
    const nav = await screen.findByRole("navigation", { name: "Principal" });
    expect(within(nav).getByRole("link", { name: "Inicio" }).getAttribute("aria-current")).toBe("page");
    expect(within(nav).queryByRole("link", { name: "Padrón" }) !== null).toBe(shown);
    expect(within(nav).getByRole("link", { name: "Caja" }).getAttribute("href")).toBe("/caja");
  });

  test("clicking a nav link changes the route without reloading", async () => {
    mockApi({ "GET /auth/me": ok(me({ role: "school_admin", mfa: "satisfied" })) });
    renderAt("/");
    const nav = await screen.findByRole("navigation", { name: "Principal" });
    fireEvent.click(within(nav).getByRole("link", { name: "Padrón" }));
    await expectPath("/padron");
    expect(await screen.findByRole("heading", { level: 1, name: "Padrón" })).toBeTruthy();
  });
});

describe("theme switch", () => {
  test("persists the choice and sets data-theme and the color-scheme meta", async () => {
    mockApi({ "GET /auth/me": ok(me()) });
    renderAt("/");
    const sidebar = await screen.findByRole("complementary");
    const meta = document.querySelector('meta[name="color-scheme"]');

    fireEvent.click(within(sidebar).getByRole("radio", { name: "Oscuro" }));
    expect(localStorage.getItem("color-scheme")).toBe("dark");
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(meta?.getAttribute("content")).toBe("dark");

    fireEvent.click(within(sidebar).getByRole("radio", { name: /^Sistema/ }));
    expect(localStorage.getItem("color-scheme")).toBeNull();
    expect(document.documentElement.dataset.theme).toBe("system");
    expect(meta?.getAttribute("content")).toBe("light dark");
  });
});

describe("T6a advisories: theme", () => {
  test("the sidebar and drawer switches share one theme store", async () => {
    mockApi({ "GET /auth/me": ok(me()) });
    renderAt("/");
    const sidebar = await screen.findByRole("complementary");
    fireEvent.click(screen.getByRole("button", { name: "Abrir menú" }));
    // jsdom has no showModal(), so the drawer's <dialog> never gets `open`.
    const drawer = document.getElementById("menu-drawer") as HTMLElement;
    fireEvent.click(within(drawer).getByRole("radio", { name: "Oscuro", hidden: true }));
    expect((within(sidebar).getByRole("radio", { name: "Oscuro" }) as HTMLInputElement).checked).toBe(true);
    expect(localStorage.getItem(THEME_KEY)).toBe("dark");
  });

  test("public/theme.js reads the same storage key as the app", () => {
    expect(themeScript).toContain(`localStorage.getItem("${THEME_KEY}")`);
  });

  test("each color token is declared once (light-dark), never duplicated for dark mode", () => {
    const declared = [...css.matchAll(/^\s*(--[a-z0-9-]+):/gm)].map((m) => m[1]);
    for (const token of ["--page", "--surface", "--text", "--muted", "--primary", "--accent", "--danger", "--ok", "--shadow"]) {
      expect(declared.filter((d) => d === token), token).toHaveLength(1);
    }
  });
});

test("printing recovery codes shows only the recovery area without its actions", () => {
  const print = css.match(/@media print\s*\{(?:[^{}]|\{[^{}]*\})*\}/g)?.find((block) => block.includes(".print-area"));
  expect(print).toMatch(/:where\(body:has\(\.print-area\)\) \*\s*\{\s*visibility: hidden;/);
  expect(print).toMatch(/\.print-area,\s*\.print-area \*\s*\{\s*visibility: visible;/);
  expect(print).toMatch(/\.print-area \.secret__actions\s*\{\s*display: none;/);
});

describe("document referrer policy", () => {
  test("web/index.html sets strict-origin referrer policy", () => {
    const doc = new DOMParser().parseFromString(indexHtml, "text/html");
    const meta = doc.querySelector('meta[name="referrer"]');
    expect(meta?.getAttribute("content")).toBe("strict-origin");
  });
});

/** The paragraph whose whole text (across inline children such as <bdi>) is text. */
function byText(container: HTMLElement, text: string): HTMLElement {
  return within(container).getByText((_, el) => el?.tagName === "P" && el.textContent === text);
}

// Inicio's own <header> also maps to "banner" in jsdom, so the top bar is found by class.
const topbar = () => document.querySelector<HTMLElement>(".topbar") as HTMLElement;

describe("school name", () => {
  test("the sidebar and the top bar show the active school's name as isolated text", async () => {
    mockApi({ "GET /auth/me": ok(me({ role: "school_admin", mfa: "satisfied" })) });
    renderAt("/");
    const sidebar = await screen.findByRole("complementary", { name: "Barra lateral" });
    const name = within(sidebar).getByText("Escuela Demo Tucumán");
    expect(name.tagName).toBe("BDI");
    expect(within(sidebar).getByText("Centro de Estudiantes").textContent).toBe("Centro de Estudiantes Tuc");
    expect(within(topbar()).getByText("Escuela Demo Tucumán").tagName).toBe("BDI");
  });

  test("markup in the name is shown as text", async () => {
    mockApi({ "GET /auth/me": ok(me({ tenantName: '<img src=x onerror="alert(1)">' })) });
    renderAt("/");
    const sidebar = await screen.findByRole("complementary", { name: "Barra lateral" });
    expect(within(sidebar).getByText('<img src=x onerror="alert(1)">')).toBeTruthy();
    expect(document.querySelector("img")).toBeNull();
  });

  test("without a school the sidebar and the top bar show no name", async () => {
    mockApi({ "GET /auth/me": ok(me({ tenantId: null, tenantName: null, role: null })) });
    renderAt("/");
    const sidebar = await screen.findByRole("complementary", { name: "Barra lateral" });
    expect(within(sidebar).getAllByText("Sin escuela").length).toBeGreaterThan(0);
    expect(sidebar.querySelector("bdi")).toBeNull();
    expect(within(topbar()).getByText("Centro de Estudiantes")).toBeTruthy();
    expect(topbar().querySelector("bdi")).toBeNull();
  });
});

describe("Inicio", () => {
  const fair = {
    id: "fair", title: "Feria del libro", category: "cultural", sport: null, hasSchedule: false,
    startsOn: "2027-01-05", endsOn: "2027-01-05", startTime: "10:00", endTime: "12:00", location: "Patio central",
  } satisfies components["schemas"]["FeaturedEvent"];
  const cup = {
    id: "cup", title: "Torneo de fútbol", category: "deportiva", sport: "football", hasSchedule: true,
    startsOn: "2027-03-10", endsOn: "2027-03-10", startTime: "15:30", endTime: null, location: "Cancha norte",
  } satisfies components["schemas"]["FeaturedEvent"];

  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2027-01-05T13:00:00Z"));
  });
  afterEach(() => { vi.useRealTimers(); });

  function expectScene(scene: string) {
    const scenes = screen.getByRole("main").querySelectorAll("svg[data-scene]");
    expect(scenes).toHaveLength(1);
    expect(scenes[0]?.getAttribute("data-scene")).toBe(scene);
    expect(scenes[0]?.getAttribute("aria-hidden")).toBe("true");
  }

  function expectAction(name: string, path: string) {
    const link = within(screen.getByRole("main")).getByRole("link", { name });
    expect(link.getAttribute("href")).toBe(path);
    expect(link.tabIndex).toBe(0);
    link.focus();
    expect(document.activeElement).toBe(link);
    return link;
  }

  test("the fair, football fixture and empty calendar replace one another on return to Inicio", async () => {
    const sent = mockApi({
      "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
      "GET /featured-event": [
        ok({ privateCalendar: true, event: fair }),
        ok({ privateCalendar: true, event: cup }),
        ok({ privateCalendar: true }),
      ],
      "GET /school-years": ok({ schoolYears: [], canManage: false }),
    });
    renderAt("/");
    await screen.findByRole("heading", { level: 1, name: fair.title });
    const main = within(screen.getByRole("main"));
    expectScene("books");
    expect(main.getByText("Martes 5 de enero de 2027").getAttribute("datetime")).toBe(fair.startsOn);
    expect(main.getByText(/10:00 a 12:00/)).toBeTruthy();
    expect(main.getByText(fair.location)).toBeTruthy();
    expect(main.getAllByRole("link").map(link => link.getAttribute("href"))).toEqual([
      "/calendario", "/calendario", "/eleccion", "/caja", "/notas", "/ranking",
    ]);
    for (const name of ["Elección", "Caja", "Notas", "Ranking"]) {
      expect(main.getByRole("link", { name }).querySelector('svg[aria-hidden="true"][viewBox="0 0 160 108"]')).toBeTruthy();
    }

    async function revisit(link: HTMLElement) {
      fireEvent.click(link);
      await expectPath("/calendario");
      const nav = screen.getByRole("navigation", { name: "Principal" });
      fireEvent.click(within(nav).getByRole("link", { name: "Inicio" }));
      await expectPath("/");
    }

    await revisit(expectAction("Ver calendario", "/calendario"));
    await screen.findByRole("heading", { level: 1, name: cup.title });
    expectScene("football");
    const home = screen.getByRole("main");
    expect(home.textContent).toMatch(/10 de marzo de 2027/);
    expect(home.textContent).toContain("15:30");
    expect(home.textContent).toContain(cup.location);
    expect(home.textContent).not.toMatch(/Feria del libro|enero|10:00|12:00|Patio central|Ver calendario/);
    expectAction("Ver fixture", "/eventos/cup/cronograma");

    await revisit(expectAction("Calendario", "/calendario"));
    await waitFor(() => expect(sentTo(sent, "GET /featured-event")).toHaveLength(3));
    await screen.findByRole("heading", { level: 1, name: "¡Hola!" });
    expectScene("school");
    expect(screen.getByRole("main").textContent).not.toMatch(/Torneo|marzo|15:30|Cancha norte|Ver fixture/);
    expectAction("Calendario", "/calendario");
  });

  test.each([
    ["17:00", "2027-03-10T19:59:59Z"],
    [null, "2027-03-11T02:59:59Z"],
  ] as const)("open Inicio replaces the fixture at the local end (%s) without navigation", async (endTime, now) => {
    vi.useRealTimers();
    vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout"] });
    vi.setSystemTime(new Date(now));
    const destination = { privateCalendar: false, publicSlug: "sur" };
    const sent = mockApi({
      "GET /auth/me": ok(me()),
      "GET /featured-event": [
        ok({ ...destination, event: { ...cup, endTime } }),
        ok({ ...destination, event: { ...fair, startsOn: "2027-03-12", endsOn: "2027-03-12" } }),
      ],
    });
    await act(async () => { renderAt("/"); });
    await act(async () => { await vi.advanceTimersByTimeAsync(999); });
    expectAction("Ver fixture", "/escuela/sur/eventos/cup/cronograma");
    await act(async () => { await vi.advanceTimersByTimeAsync(1); });
    expect(sentTo(sent, "GET /featured-event")).toHaveLength(2);
    expect(screen.getByRole("heading", { level: 1, name: fair.title })).toBeTruthy();
    expectScene("books");
    expectAction("Ver calendario", "/escuela/sur/calendario");
    expect(screen.getByRole("main").textContent).not.toMatch(/Torneo|Cancha norte|Ver fixture/);
  });

  test("returning to a visible tab refreshes the student's school and drops an unavailable fixture", async () => {
    const sent = mockApi({
      "GET /auth/me": ok(me()),
      "GET /featured-event": [
        ok({ privateCalendar: false, publicSlug: "sur", event: cup }),
        ok({ privateCalendar: false }),
      ],
    });
    renderAt("/");
    await screen.findByRole("heading", { level: 1, name: cup.title });
    expectAction("Ver fixture", "/escuela/sur/eventos/cup/cronograma");
    const visibility = vi.spyOn(document, "visibilityState", "get");
    try {
      visibility.mockReturnValue("hidden");
      fireEvent(document, new Event("visibilitychange"));
      visibility.mockReturnValue("visible");
      fireEvent(document, new Event("visibilitychange"));
      await screen.findByRole("heading", { level: 1, name: "¡Hola!" });
      expect(sentTo(sent, "GET /featured-event")).toHaveLength(2);
      expectScene("school");
      expect(screen.getByRole("main").textContent).not.toMatch(/Torneo|Cancha norte|Ver fixture|Calendario/i);
    } finally {
      visibility.mockRestore();
    }
  });

  test("visible Inicio picks up a newer ongoing event within a minute while the first is still running", async () => {
    vi.useRealTimers();
    vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout", "setInterval", "clearInterval"] });
    vi.setSystemTime(new Date("2027-01-05T12:59:00Z"));
    const destination = { privateCalendar: false, publicSlug: "sur" };
    const ongoing = { ...cup, startsOn: fair.startsOn, endsOn: fair.endsOn, startTime: "09:00", endTime: "13:00" };
    const sent = mockApi({
      "GET /auth/me": ok(me()),
      "GET /featured-event": [ok({ ...destination, event: ongoing }), ok({ ...destination, event: fair })],
    });
    await act(async () => { renderAt("/"); });
    expect(screen.getByRole("heading", { level: 1, name: cup.title })).toBeTruthy();
    expectAction("Ver fixture", "/escuela/sur/eventos/cup/cronograma");

    await act(async () => { await vi.advanceTimersByTimeAsync(60_000); });
    expect(sentTo(sent, "GET /featured-event").length).toBeGreaterThan(1);
    expect(screen.getByRole("heading", { level: 1, name: fair.title })).toBeTruthy();
    expectScene("books");
    expectAction("Ver calendario", "/escuela/sur/calendario");
    expect(screen.getByRole("main").textContent).not.toMatch(/Torneo|Cancha norte|Ver fixture/);
  });

  test("restoring Inicio after another tab switches schools never mixes the old identity with the new fixture", async () => {
    const officer = me({ tenantName: "Escuela Norte", role: "officer", mfa: "satisfied" });
    const student = me({ userId: "u2", tenantId: "t2", tenantName: "Escuela Sur", email: "sur@example.invalid" });
    const routes = {
      "GET /auth/me": ok(officer),
      "GET /featured-event": ok({ privateCalendar: true, event: fair }),
    };
    const sent = mockApi(routes);
    renderAt("/");
    await screen.findByRole("heading", { level: 1, name: fair.title });
    expect(within(screen.getByRole("main")).getByText("Escuela Norte")).toBeTruthy();
    expectAction("Ver calendario", "/calendario");

    const visibility = vi.spyOn(document, "visibilityState", "get");
    let mixed = false;
    const observer = new MutationObserver(() => {
      const main = screen.queryByRole("main");
      if (!main) return;
      const text = main.textContent ?? "";
      const links = within(main).queryAllByRole("link").map(link => link.getAttribute("href"));
      if (text.includes("Escuela Norte") && (text.includes(cup.title) || links.some(to => to?.startsWith("/escuela/sur/")))) mixed = true;
      if (text.includes("Escuela Sur") && (text.includes(fair.title) || links.includes("/calendario"))) mixed = true;
    });
    observer.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true });
    try {
      visibility.mockReturnValue("hidden");
      fireEvent(document, new Event("visibilitychange"));
      routes["GET /auth/me"] = ok(student);
      routes["GET /featured-event"] = ok({ privateCalendar: false, publicSlug: "sur", event: cup });
      visibility.mockReturnValue("visible");
      fireEvent(document, new Event("visibilitychange"));
      await screen.findByRole("heading", { level: 1, name: cup.title });
      expect(mixed).toBe(false);
      expect(sentTo(sent, "GET /auth/me").length).toBeGreaterThan(1);
      const main = screen.getByRole("main");
      expect(byText(main, "Escuela Sur · Alumno")).toBeTruthy();
      expect(main.textContent).not.toMatch(/Escuela Norte|Feria del libro|Patio central|Calendario/);
      expectAction("Ver fixture", "/escuela/sur/eventos/cup/cronograma");
      expect(within(main).getAllByRole("link").map(link => link.getAttribute("href"))).toEqual([
        "/escuela/sur/eventos/cup/cronograma", "/eleccion", "/caja",
      ]);
    } finally {
      observer.disconnect();
      visibility.mockRestore();
    }
  });

  test("a football title without the sport marker keeps generic sports artwork", async () => {
    mockApi({
      "GET /auth/me": ok(me()),
      "GET /featured-event": ok({ privateCalendar: false, publicSlug: "sur", event: { ...cup, sport: null } }),
    });
    renderAt("/");
    await screen.findByRole("heading", { level: 1, name: cup.title });
    expectScene("sports");
  });

  test.each([
    [true, "Ver fixture", "/escuela/sur/eventos/cup/cronograma"],
    [false, "Ver calendario", "/escuela/sur/calendario"],
  ] as const)("students use only their school's public destination (visible schedule: %s)", async (hasSchedule, label, path) => {
    mockApi({
      "GET /auth/me": ok(me()),
      "GET /featured-event": ok({ privateCalendar: false, publicSlug: "sur", event: { ...cup, hasSchedule } }),
    });
    renderAt("/");
    await screen.findByRole("heading", { level: 1, name: cup.title });
    expectScene("football");
    expectAction(label, path);
    expect(within(screen.getByRole("main")).getAllByRole("link").map(link => link.getAttribute("href")))
      .toEqual([path, "/eleccion", "/caja"]);
  });

  test.each([
    [me(), { privateCalendar: false, publicSlug: "norte" }, "/escuela/norte/calendario"],
    [me({ role: "veedor", mfa: "satisfied" }), { privateCalendar: true }, "/calendario"],
  ] as const)("an empty calendar still offers one authorized link for $0.role", async (viewer, destination, path) => {
    mockApi({ "GET /auth/me": ok(viewer), "GET /featured-event": ok(destination) });
    renderAt("/");
    await screen.findByRole("link", { name: "Ver calendario" });
    expectAction("Ver calendario", path);
    expectScene("school");
    const main = within(screen.getByRole("main"));
    expect(main.getByRole("heading", { level: 1 }).textContent).toBe("¡Hola!");
    expect(main.getAllByRole("link", { name: /calendario|fixture/i })).toHaveLength(1);
  });

  test.each([
    ["no destination", ok({ privateCalendar: false })],
    ["failed request", fail(500, "internal_error")],
  ] as const)("a student keeps a neutral Inicio and working shortcuts with %s", async (_, reply) => {
    const sent = mockApi({ "GET /auth/me": ok(me()), "GET /featured-event": reply });
    renderAt("/");
    await waitFor(() => expect(sentTo(sent, "GET /featured-event")).toHaveLength(1));
    await screen.findByRole("heading", { level: 1, name: "¡Hola!" });
    expectScene("school");
    const main = within(screen.getByRole("main"));
    expect(main.queryByText(fair.title)).toBeNull();
    expect(main.getAllByRole("link").map(link => link.getAttribute("href"))).toEqual(["/eleccion", "/caja"]);
  });

  test("administrators get a greeting and Padrón before a single Calendario when no event is eligible", async () => {
    mockApi({
      "GET /auth/me": ok(me({ role: "school_admin", mfa: "satisfied" })),
      "GET /featured-event": ok({ privateCalendar: true }),
    });
    renderAt("/");
    await screen.findByRole("heading", { level: 1, name: "¡Hola!" });
    const main = within(screen.getByRole("main"));
    expect(main.queryByText(fair.title)).toBeNull();
    expect(main.getAllByRole("link").map(link => link.getAttribute("href"))).toEqual([
      "/padron", "/calendario", "/eleccion", "/caja", "/notas", "/ranking",
    ]);
  });

  test("shows role, modules and, for an unverified email, sends a verification link", async () => {
    const sent = mockApi({
      "GET /auth/me": ok(me({ role: "school_admin", mfa: "satisfied", emailVerified: false })),
      "POST /auth/email/verification": noContent(202),
    });
    renderAt("/");
    const main = await screen.findByRole("main");
    await within(main).findByRole("heading", { name: "¡Hola!" });
    expect(byText(main, "Escuela Demo Tucum\u00e1n \u00b7 Administrador de la escuela")).toBeTruthy();
    expect(within(main).getAllByRole("link")[0]).toBe(within(main).getByRole("link", { name: /Padrón/ }));
    expect(within(main).getByRole("link", { name: /Padrón/ }).getAttribute("href")).toBe("/padron");
    expect(within(main).getByRole("link", { name: /Notas/ }).getAttribute("href")).toBe("/notas");

    const banner = within(main).getByRole("region", { name: "Verificá tu mail" });
    expect(banner.textContent).toContain("Cuando creaste la cuenta te enviamos un enlace a ana@escuela.edu.ar.");
    expect(banner.textContent).toContain("Si pedís otro, el enlace anterior deja de servir.");
    fireEvent.click(within(banner).getByRole("button", { name: "Reenviar" }));
    expect(
      await within(main).findByText("Te enviamos un enlace nuevo a ana@escuela.edu.ar. Vence en 48 horas."),
    ).toBeTruthy();
    expect(sentTo(sent, "POST /auth/email/verification")).toHaveLength(1);
  });

  test("the greeting never shows the email address", async () => {
    mockApi({ "GET /auth/me": ok(me()) });
    renderAt("/");
    const main = await screen.findByRole("main");
    const heading = await within(main).findByRole("heading", { level: 1 });
    expect(heading.textContent).toBe("¡Hola!");
  });

  test("a verified email shows no verification banner", async () => {
    mockApi({ "GET /auth/me": ok(me({ emailVerified: true })) });
    renderAt("/");
    await screen.findByRole("heading", { name: "¡Hola!" });
    expect(screen.queryByRole("button", { name: "Reenviar" })).toBeNull();
  });

  test("without a school the greeting says so and skips the featured event request", async () => {
    const sent = mockApi({ "GET /auth/me": ok(me({ tenantId: null, tenantName: null, role: null })) });
    renderAt("/");
    const main = await screen.findByRole("main");
    await within(main).findByRole("heading", { name: "¡Hola!" });
    expect(sentTo(sent, "GET /featured-event")).toHaveLength(0);
    expect(within(main).queryByRole("link", { name: /calendario|fixture/i })).toBeNull();
    expect(byText(main, "Sin escuela")).toBeTruthy();
    expect(screen.queryByText(/Escuela Demo/)).toBeNull();
  });

  test("R4 (#134) Caja and Elección link to their screens for anyone in a school", async () => {
    mockApi({ "GET /auth/me": ok(me()) });
    renderAt("/");
    const main = await screen.findByRole("main");
    await within(main).findByRole("heading", { name: "¡Hola!" });
    expect(within(main).getByRole("link", { name: /Caja/ }).getAttribute("href")).toBe("/caja");
    expect(within(main).getByRole("link", { name: /Elección/ }).getAttribute("href")).toBe("/eleccion");
    expect(within(main).getAllByRole("link").map(link => link.getAttribute("href"))).toEqual(["/eleccion", "/caja"]);
    expect(within(main).queryByText("Notas")).toBeNull();
    expect(within(main).queryByText("Próximamente")).toBeNull();
  });

  test("R4 (#134) without a school Caja and Elección are not offered", async () => {
    mockApi({ "GET /auth/me": ok(me({ tenantId: null, tenantName: null, role: null })) });
    renderAt("/");
    const main = await screen.findByRole("main");
    await within(main).findByRole("heading", { name: "¡Hola!" });
    expect(within(main).queryByRole("link", { name: /Caja/ })).toBeNull();
    expect(within(main).queryByRole("link", { name: /Elección/ })).toBeNull();
    expect(within(main).queryByText("Caja")).toBeNull();
  });

  test("an API outage on start shows a retry message instead of a blank page", async () => {
    mockApi({ "GET /auth/me": fail(503, "unavailable") });
    renderAt("/");
    expect(await screen.findByText("Algo salió mal de nuestro lado. Probá de nuevo en un rato.")).toBeTruthy();
  });
});

describe("T3 A6: leaving a guarded screen asks in the app, in Spanish", () => {
  test("a nav link opens the in-app dialog; Cancelar stays and «Salir igual» leaves", async () => {
    mockApi({ "GET /auth/me": ok(me({ role: "school_admin", mfa: "satisfied" })) });
    const nativeConfirm = vi.spyOn(window, "confirm");
    renderAt("/");
    const nav = await screen.findByRole("navigation", { name: "Principal" });
    const release = guardLeave("Los códigos generados no se van a volver a mostrar.");
    try {
      fireEvent.click(within(nav).getByRole("link", { name: "Padrón" }));
      const dialog = await screen.findByRole("dialog", { name: "¿Salir de esta pantalla?" });
      expect(dialog.textContent).toContain("Los códigos generados no se van a volver a mostrar.");
      fireEvent.click(within(dialog).getByRole("button", { name: "Cancelar" }));
      await waitFor(() => expect(screen.queryByRole("dialog", { name: "¿Salir de esta pantalla?" })).toBeNull());
      expect(window.location.pathname).toBe("/");

      fireEvent.click(within(nav).getByRole("link", { name: "Padrón" }));
      const again = await screen.findByRole("dialog", { name: "¿Salir de esta pantalla?" });
      fireEvent.click(within(again).getByRole("button", { name: "Salir igual" }));
      await expectPath("/padron");
      expect(nativeConfirm).not.toHaveBeenCalled();
    } finally {
      release();
      nativeConfirm.mockRestore();
    }
  });

  test("signing out asks the same way before ending the session", async () => {
    const sent = mockApi({ "GET /auth/me": ok(me()), "POST /auth/logout": noContent() });
    renderAt("/");
    const sidebar = await screen.findByRole("complementary");
    const release = guardLeave("Los códigos generados no se van a volver a mostrar.");
    try {
      fireEvent.click(within(sidebar).getByRole("button", { name: "Cerrar sesión" }));
      const dialog = await screen.findByRole("dialog", { name: "¿Salir de esta pantalla?" });
      expect(sentTo(sent, "POST /auth/logout")).toHaveLength(0);
      fireEvent.click(within(dialog).getByRole("button", { name: "Salir igual" }));
      await expectPath("/ingresar");
      expect(sentTo(sent, "POST /auth/logout")).toHaveLength(1);
    } finally {
      release();
    }
  });
});

describe("A6 under StrictMode: the leave dialog stays until the user answers", () => {
  let restoreDialog: () => void;
  beforeEach(() => {
    restoreDialog = emulateDialog();
  });
  afterEach(() => restoreDialog());

  const admin = me({ role: "school_admin", mfa: "satisfied" });
  const member = { id: "m1", fullName: "Ana Gómez", documentNumber: "40111222", hasActiveCode: false, hasAccount: false };
  const leaveTitle = "¿Salir de esta pantalla?";

  /** Opens /padron (from Inicio, so Back has somewhere to go) and issues a code. */
  async function codesOnScreen(extra: Record<string, Reply> = {}) {
    const sent = mockApi({
      "GET /auth/me": ok(admin),
      "GET /roster": ok([member]),
      "POST /roster/m1/access-code": ok({ code: "AAAA-BBBB-CCCC", expiresAt: "2026-12-13T15:00:00Z" }, 201),
      ...extra,
    });
    window.history.replaceState(null, "", "/");
    renderStrict(<App />);
    const nav = await screen.findByRole("navigation", { name: "Principal" });
    fireEvent.click(within(nav).getByRole("link", { name: "Padrón" }));
    const table = await screen.findByRole("table", { name: "Alumnos del padrón" });
    fireEvent.click(within(table).getByRole("button", { name: "Generar código" }));
    await screen.findByRole("region", { name: "Códigos generados" });
    return sent;
  }

  const codesShown = () => screen.queryByRole("region", { name: "Códigos generados" }) !== null;

  test("a sidebar link: the dialog stays; Cancelar keeps the codes, «Salir igual» leaves", async () => {
    await codesOnScreen();
    const sidebar = screen.getByRole("complementary");
    fireEvent.click(within(sidebar).getByRole("link", { name: "Inicio" }));
    await settle();
    const dialog = screen.getByRole("dialog", { name: leaveTitle });
    fireEvent.click(within(dialog).getByRole("button", { name: "Cancelar" }));
    await settle();
    expect(screen.queryByRole("dialog", { name: leaveTitle })).toBeNull();
    expect(window.location.pathname).toBe("/padron");
    expect(codesShown()).toBe(true);

    fireEvent.click(within(sidebar).getByRole("link", { name: "Inicio" }));
    await settle();
    fireEvent.click(within(screen.getByRole("dialog", { name: leaveTitle })).getByRole("button", { name: "Salir igual" }));
    await expectPath("/");
    expect(await screen.findByRole("heading", { level: 1, name: "¡Hola!" })).toBeTruthy();
  });

  test("Esc on the leave dialog cancels it", async () => {
    await codesOnScreen();
    fireEvent.click(within(screen.getByRole("complementary")).getByRole("link", { name: "Inicio" }));
    await settle();
    pressEscape(screen.getByRole("dialog", { name: leaveTitle }));
    await settle();
    expect(screen.queryByRole("dialog", { name: leaveTitle })).toBeNull();
    expect(window.location.pathname).toBe("/padron");
    expect(codesShown()).toBe(true);
  });

  test("a link in the phone menu: the dialog outlives the closed menu", async () => {
    await codesOnScreen();
    fireEvent.click(screen.getByRole("button", { name: "Abrir menú" }));
    const drawer = document.getElementById("menu-drawer") as HTMLElement;
    fireEvent.click(within(drawer).getByRole("link", { name: "Inicio" }));
    await settle();
    expect(drawer.hasAttribute("open")).toBe(false);
    const dialog = screen.getByRole("dialog", { name: leaveTitle });
    fireEvent.click(within(dialog).getByRole("button", { name: "Salir igual" }));
    await expectPath("/");
  });

  test("«Cerrar sesión»: the dialog stays and «Salir igual» signs out", async () => {
    const sent = await codesOnScreen({ "POST /auth/logout": noContent() });
    fireEvent.click(within(screen.getByRole("complementary")).getByRole("button", { name: "Cerrar sesión" }));
    await settle();
    const dialog = screen.getByRole("dialog", { name: leaveTitle });
    expect(sentTo(sent, "POST /auth/logout")).toHaveLength(0);
    fireEvent.click(within(dialog).getByRole("button", { name: "Salir igual" }));
    await expectPath("/ingresar");
    expect(sentTo(sent, "POST /auth/logout")).toHaveLength(1);
  });

  test("the browser's Back button asks too; Cancelar stays, «Salir igual» goes back", async () => {
    await codesOnScreen();
    window.history.back();
    await settle();
    const dialog = screen.getByRole("dialog", { name: leaveTitle });
    expect(window.location.pathname).toBe("/padron");
    expect(codesShown()).toBe(true);
    fireEvent.click(within(dialog).getByRole("button", { name: "Cancelar" }));
    await settle();
    expect(window.location.pathname).toBe("/padron");
    expect(codesShown()).toBe(true);

    window.history.back();
    await settle();
    fireEvent.click(within(screen.getByRole("dialog", { name: leaveTitle })).getByRole("button", { name: "Salir igual" }));
    await expectPath("/");
    expect(await screen.findByRole("heading", { level: 1, name: "¡Hola!" })).toBeTruthy();
  });

  test("cancelling a Back-triggered leave dialog moves focus to the screen h1", async () => {
    await codesOnScreen();
    const h1 = screen.getByRole("heading", { level: 1, name: "Padrón" });

    window.history.back();
    await settle();
    const dialog = screen.getByRole("dialog", { name: leaveTitle });
    const cancel = within(dialog).getByRole("button", { name: "Cancelar" });
    cancel.focus();
    fireEvent.click(cancel);
    await settle();
    expect(document.activeElement).toBe(h1);

    window.history.back();
    await settle();
    const dialog2 = screen.getByRole("dialog", { name: leaveTitle });
    within(dialog2).getByRole("button", { name: "Cancelar" }).focus();
    pressEscape(dialog2);
    await settle();
    expect(document.activeElement).toBe(h1);
  });

  test("cancelling a link-triggered leave dialog does not move focus to the h1", async () => {
    await codesOnScreen();
    const h1 = screen.getByRole("heading", { level: 1, name: "Padrón" });
    const link = within(screen.getByRole("complementary")).getByRole("link", { name: "Inicio" });
    link.focus();
    fireEvent.click(link);
    await settle();
    fireEvent.click(within(screen.getByRole("dialog", { name: leaveTitle })).getByRole("button", { name: "Cancelar" }));
    await settle();
    expect(document.activeElement).not.toBe(h1);
  });

  test("Back with nothing to lose just goes back", async () => {
    mockApi({ "GET /auth/me": ok(admin), "GET /roster": ok([member]) });
    window.history.replaceState(null, "", "/");
    renderStrict(<App />);
    const nav = await screen.findByRole("navigation", { name: "Principal" });
    fireEvent.click(within(nav).getByRole("link", { name: "Padrón" }));
    await screen.findByRole("table", { name: "Alumnos del padrón" });
    window.history.back();
    await expectPath("/");
    expect(await screen.findByRole("heading", { level: 1, name: "¡Hola!" })).toBeTruthy();
    expect(screen.queryByRole("dialog", { name: leaveTitle })).toBeNull();
  });

  test("the leave guard is active as soon as generated codes appear in the DOM", async () => {
    const sent = mockApi({
      "GET /auth/me": ok(admin),
      "GET /roster": ok([member]),
      "POST /roster/m1/access-code": ok({ code: "AAAA-BBBB-CCCC", expiresAt: "2026-12-13T15:00:00Z" }, 201),
      "POST /auth/logout": noContent(),
    });
    window.history.replaceState(null, "", "/");
    renderStrict(<App />);
    const nav = await screen.findByRole("navigation", { name: "Principal" });
    fireEvent.click(within(nav).getByRole("link", { name: "Padrón" }));
    const table = await screen.findByRole("table", { name: "Alumnos del padrón" });

    // Resolve on the DOM-commit microtask, before any passive-effect task can run.
    const codesMounted = new Promise<void>((resolve) => {
      const observer = new MutationObserver(() => {
        if (screen.queryByRole("region", { name: "Códigos generados" })) {
          observer.disconnect();
          resolve();
        }
      });
      observer.observe(document.body, { childList: true, subtree: true });
    });

    fireEvent.click(within(table).getByRole("button", { name: "Generar código" }));
    await codesMounted;

    const unload = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(unload);
    expect(unload.defaultPrevented).toBe(true);

    fireEvent.click(within(screen.getByRole("complementary")).getByRole("button", { name: "Cerrar sesión" }));
    await settle();
    expect(screen.getByRole("dialog", { name: leaveTitle })).toBeTruthy();
    expect(sentTo(sent, "POST /auth/logout")).toHaveLength(0);
  });
});

test("home and sidebar show all roles", async () => {
  mockApi({ "GET /auth/me": ok(me({ role: "student", roles: ["student", "school_admin"], mfa: "satisfied" })) });
  renderAt("/");
  await screen.findByRole("heading", { name: "\u00a1Hola!" });
  const sidebar = screen.getByRole("complementary");
  expect(within(sidebar).getAllByText("Alumno, Administrador de la escuela")).toHaveLength(2);
  expect(screen.getByText(/Alumno, Administrador de la escuela/, { selector: ".page-header__school" })).toBeTruthy();
});

test("home and sidebar sort roles regardless of API order", async () => {
  mockApi({ "GET /auth/me": ok(me({ role: "officer", roles: ["officer", "school_admin", "student"], mfa: "satisfied" })) });
  renderAt("/");
  await screen.findByRole("heading", { name: "\u00a1Hola!" });
  const sidebar = screen.getByRole("complementary");
  expect(within(sidebar).getAllByText("Alumno, Integrante de la comisi\u00f3n directiva, Administrador de la escuela")).toHaveLength(2);
  expect(
    screen.getByText(/Alumno, Integrante de la comisi\u00f3n directiva, Administrador de la escuela/, {
      selector: ".page-header__school",
    }),
  ).toBeTruthy();
});
