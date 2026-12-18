import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import { App } from "./App.tsx";
import { call, type Result } from "./api/call.ts";
import { apiClient } from "./api/client.ts";
import { roleLabels, SessionProvider, useSession } from "./auth/session.tsx";
import { fail, me, mockApi, ok, sentTo, settle } from "./test/api.ts";

const officer = me({ role: "officer", mfa: "satisfied" });
const student = me({ role: "student", mfa: "not_required" });
const categories = [{ id: "c1", name: "Ventas", direction: "income", active: true, reserved: false }];
const reads = { "GET /finance/categories": ok(categories), "GET /finance/balance": ok({ balanceCents: 0 }), "GET /finance/entries": ok([]), "GET /event-budgets": ok([]) };

function Probe({ calls, onResults }: { calls: number; onResults: (results: Result<unknown>[]) => void }) {
  const { session } = useSession();
  const run = async () => onResults(await Promise.all(Array.from({ length: calls }, () => call(apiClient.GET("/finance/balance")))));
  return (
    <>
      <p data-testid="who">{session.status === "user" ? roleLabels(session.me) : session.status}</p>
      <button type="button" onClick={() => void run()}>Llamar</button>
    </>
  );
}

async function submitEntry() {
  window.history.replaceState(null, "", "/caja");
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Nuevo movimiento" }));
  await screen.findByRole("option", { name: "Ventas" });
  fireEvent.change(screen.getByLabelText("Categoría"), { target: { value: "c1" } });
  fireEvent.change(screen.getByLabelText("Fecha"), { target: { value: "2026-11-10" } });
  fireEvent.change(screen.getByLabelText("Monto en pesos"), { target: { value: "2000" } });
  fireEvent.change(screen.getByLabelText("Descripción"), { target: { value: "Venta" } });
  fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
}

test("R1 a call answering forbidden reloads /auth/me through the shared call path", async () => {
  const sent = mockApi({ "GET /auth/me": [ok(officer), ok(student)], "GET /finance/balance": fail(403, "forbidden") });
  let results: Result<unknown>[] = [];
  render(<SessionProvider><Probe calls={1} onResults={(r) => { results = r; }} /></SessionProvider>);
  expect((await screen.findByText("Integrante de la comisión directiva")).dataset.testid).toBe("who");
  fireEvent.click(screen.getByRole("button", { name: "Llamar" }));
  await waitFor(() => expect(screen.getByTestId("who").textContent).toBe("Alumno"));
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
  expect(results).toEqual([{ ok: false, code: "forbidden", body: { error: "forbidden" } }]);
});

test("R1 several calls answering forbidden at once reload /auth/me only once", async () => {
  const sent = mockApi({ "GET /auth/me": [ok(officer), ok(student)], "GET /finance/balance": fail(403, "forbidden") });
  const handler = vi.mocked(fetch).getMockImplementation()!;
  let release!: () => void;
  const gate = new Promise<void>((resolve) => { release = resolve; });
  let meCalls = 0;
  vi.mocked(fetch).mockImplementation(async (input, init) => {
    const request = input as Request;
    if (new URL(request.url).pathname === "/api/auth/me" && ++meCalls > 1) await gate;
    return handler(input, init);
  });
  let results: Result<unknown>[] = [];
  render(<SessionProvider><Probe calls={3} onResults={(r) => { results = r; release(); }} /></SessionProvider>);
  await screen.findByText("Integrante de la comisión directiva");
  fireEvent.click(screen.getByRole("button", { name: "Llamar" }));
  await waitFor(() => expect(screen.getByTestId("who").textContent).toBe("Alumno"));
  expect(results.map((r) => !r.ok && r.code)).toEqual(["forbidden", "forbidden", "forbidden"]);
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
});

test("R1 a failure other than forbidden does not reload /auth/me", async () => {
  const sent = mockApi({ "GET /auth/me": ok(officer), "GET /finance/balance": fail(404, "not_found") });
  let results: Result<unknown>[] = [];
  render(<SessionProvider><Probe calls={1} onResults={(r) => { results = r; }} /></SessionProvider>);
  await screen.findByText("Integrante de la comisión directiva");
  fireEvent.click(screen.getByRole("button", { name: "Llamar" }));
  await waitFor(() => expect(results).toEqual([{ ok: false, code: "not_found", body: { error: "not_found" } }]));
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(1);
});

test("R2 R3 after forbidden the menu drops the Officer options and the screen shows the forbidden message", async () => {
  const sent = mockApi({ "GET /auth/me": [ok(officer), ok(student)], ...reads, "POST /finance/entries": fail(403, "forbidden") });
  await submitEntry();
  expect(screen.getAllByRole("link", { name: "Calculadora" }).length).toBeGreaterThan(0);
  expect(await screen.findByText("No tenés permiso para hacer esto.")).toBeTruthy();
  await waitFor(() => expect(screen.queryByRole("link", { name: "Calculadora" })).toBeNull());
  expect(screen.queryByRole("link", { name: "Contactos" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Nuevo movimiento" })).toBeNull();
  expect(screen.getByText("No tenés permiso para hacer esto.")).toBeTruthy();
  expect(window.location.pathname).toBe("/caja");
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
  expect(sentTo(sent, "POST /finance/entries")).toHaveLength(1);
});

test.each([["a server error", fail(500, "server_error")], ["forbidden", fail(403, "forbidden")]])("R3 when the reload after forbidden answers %s the screen keeps the user and the forbidden message", async (_, reload) => {
  const sent = mockApi({ "GET /auth/me": [ok(officer), reload], ...reads, "POST /finance/entries": fail(403, "forbidden") });
  await submitEntry();
  expect(await screen.findByText("No tenés permiso para hacer esto.")).toBeTruthy();
  await waitFor(() => expect(sentTo(sent, "GET /auth/me")).toHaveLength(2));
  await settle();
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
  expect(screen.getByText("No tenés permiso para hacer esto.")).toBeTruthy();
  expect(screen.getAllByRole("link", { name: "Calculadora" }).length).toBeGreaterThan(0);
  expect(window.location.pathname).toBe("/caja");
});

test("R4 no screen or component carries its own refresh on forbidden", () => {
  const sources = import.meta.glob(["./screens/*.tsx", "./components/*.tsx", "./App.tsx"], { query: "?raw", import: "default", eager: true }) as Record<string, string>;
  expect(Object.keys(sources).length).toBeGreaterThan(10);
  const offenders = Object.entries(sources).filter(([, source]) => /["'`]forbidden["'`]|onForbidden|reportFailure/.test(source)).map(([path]) => path);
  expect(offenders).toEqual([]);
});

test("R5 mfa_required still reloads the user once and sends the officer to the second factor", async () => {
  const sent = mockApi({ "GET /auth/me": [ok(officer), ok(me({ role: "officer", mfa: "pending" }))], ...reads, "POST /finance/entries": fail(403, "mfa_required") });
  await submitEntry();
  await waitFor(() => expect(window.location.pathname).toBe("/seguridad/verificar"));
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
});

test("R5 unauthenticated still reloads the user once and sends them to sign in", async () => {
  const sent = mockApi({ "GET /auth/me": [ok(officer), fail(401, "unauthenticated")], ...reads, "POST /finance/entries": fail(401, "unauthenticated") });
  await submitEntry();
  await waitFor(() => expect(window.location.pathname).toBe("/ingresar"));
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
});

const fundReport = { from: "2026-11-01", to: "2026-11-29", openingCents: 0, closingCents: 0, incomeCents: 0, expenseCents: 0, totals: [], entries: [] };
const published = { id: "r1", from: "2025-03-01", to: "2025-11-30", term: "Gestión 2025", publicVisible: false, publishedBy: "Dario Ficticio", publishedAt: "2026-03-02T15:00:00Z" };
const downloads = {
  FundReport: {
    pdf: "GET /finance/report.pdf",
    routes: { "GET /finance/report": ok(fundReport) },
    async click() {
      window.history.replaceState(null, "", "/caja/informe");
      render(<App />);
      await screen.findByRole("region", { name: "Saldos" });
      fireEvent.click(screen.getByRole("button", { name: "Descargar PDF" }));
    },
  },
  AccountabilityReports: {
    pdf: "GET /finance/accountability-reports/r1.pdf",
    routes: { "GET /school-portal-settings": ok({ publicAccountabilityEnabled: false }), "GET /finance/accountability-reports": ok([published]), "GET /finance/accountability-reports/r1": ok({ ...published, openingCents: 0, closingCents: 0, totals: [], dues: [], entries: [] }) },
    async click() {
      window.history.replaceState(null, "", "/caja/rendiciones");
      render(<App />);
      fireEvent.click(await screen.findByRole("button", { name: "Ver" }));
      fireEvent.click(within(await screen.findByRole("region", { name: "Gestión 2025" })).getByRole("button", { name: "Descargar PDF" }));
    },
  },
};
const screens = Object.keys(downloads) as (keyof typeof downloads)[];

function holdMeReloadsAfterFirst() {
  const handler = vi.mocked(fetch).getMockImplementation()!;
  let release!: () => void;
  const gate = new Promise<void>((resolve) => { release = resolve; });
  const asked = { me: 0 };
  vi.mocked(fetch).mockImplementation(async (input, init) => {
    if (new URL((input as Request).url).pathname === "/api/auth/me" && ++asked.me > 1) await gate;
    return handler(input, init);
  });
  return { asked, release };
}

test.each(screens)("R1 a forbidden %s PDF download reloads /auth/me once and keeps the forbidden message", async (name) => {
  const download = downloads[name];
  const sent = mockApi({ "GET /auth/me": [ok(officer), ok(student)], ...download.routes, [download.pdf]: fail(403, "forbidden") });
  await download.click();
  expect(await screen.findByText("No tenés permiso para hacer esto.")).toBeTruthy();
  await waitFor(() => expect(screen.queryByRole("link", { name: "Calculadora" })).toBeNull());
  await settle();
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
  expect(sentTo(sent, download.pdf)).toHaveLength(1);
  expect(screen.getByText("No tenés permiso para hacer esto.")).toBeTruthy();
});

test.each(screens)("R2 a successful %s PDF download still downloads and does not reload /auth/me", async (name) => {
  const download = downloads[name];
  const sent = mockApi({ "GET /auth/me": ok(officer), ...download.routes, [download.pdf]: ok("pdf") });
  const create = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:report");
  const revoke = vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
  const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
  try {
    await download.click();
    await waitFor(() => expect(click).toHaveBeenCalledTimes(1));
    expect(revoke).toHaveBeenCalledWith("blob:report");
    await settle();
    expect(sentTo(sent, "GET /auth/me")).toHaveLength(1);
    expect(sentTo(sent, download.pdf)).toHaveLength(1);
  } finally {
    create.mockRestore(); revoke.mockRestore(); click.mockRestore();
  }
});

test.each(screens)("R2 a server error on the %s PDF download shows its message and does not reload /auth/me", async (name) => {
  const download = downloads[name];
  const sent = mockApi({ "GET /auth/me": ok(officer), ...download.routes, [download.pdf]: fail(500, "server_error") });
  await download.click();
  await waitFor(() => expect(sentTo(sent, download.pdf)).toHaveLength(1));
  expect(await screen.findByText("Algo salió mal de nuestro lado. Probá de nuevo en un rato.")).toBeTruthy();
  await settle();
  expect(screen.queryByText("No tenés permiso para hacer esto.")).toBeNull();
  expect(screen.getAllByRole("link", { name: "Calculadora" }).length).toBeGreaterThan(0);
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(1);
});

test.each(screens)("R2 unauthenticated on the %s PDF download keeps its single sign-in reload and adds no forbidden reload", async (name) => {
  const download = downloads[name];
  const sent = mockApi({ "GET /auth/me": [ok(officer), fail(401, "unauthenticated")], ...download.routes, [download.pdf]: fail(401, "unauthenticated") });
  await download.click();
  await waitFor(() => expect(window.location.pathname).toBe("/ingresar"));
  await settle();
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
});

test.each(screens)("R3 a forbidden %s PDF download and a forbidden call arriving during its reload share one /auth/me", async (name) => {
  const download = downloads[name];
  const sent = mockApi({ "GET /auth/me": [ok(officer), ok(student)], ...download.routes, [download.pdf]: fail(403, "forbidden"), "GET /finance/balance": fail(403, "forbidden") });
  const { asked, release } = holdMeReloadsAfterFirst();
  await download.click();
  await waitFor(() => expect(asked.me).toBe(2));
  expect(await call(apiClient.GET("/finance/balance"))).toEqual({ ok: false, code: "forbidden", body: { error: "forbidden" } });
  release();
  await waitFor(() => expect(screen.queryByRole("link", { name: "Calculadora" })).toBeNull());
  await settle();
  expect(asked.me).toBe(2);
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
  expect(screen.getByText("No tenés permiso para hacer esto.")).toBeTruthy();
});
