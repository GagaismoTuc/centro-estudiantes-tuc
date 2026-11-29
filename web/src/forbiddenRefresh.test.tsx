import { fireEvent, render, screen, waitFor } from "@testing-library/react";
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
