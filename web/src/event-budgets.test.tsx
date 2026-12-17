import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "./App.tsx";
import { fail, me, mockApi, ok, sentTo } from "./test/api.ts";

afterEach(() => vi.restoreAllMocks());

test("officer adds a cost using a copied reference price and sees the event totals", async () => {
  const budget = { id: "b1", name: "Week", startsOn: "2026-09-21", endsOn: "2026-09-25", archived: false };
  const totals = { costCents: 2500000, incomeCents: 0, resultCents: -2500000, breakEvenCents: null };
  const sent = mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    "GET /event-budgets": ok([budget]),
    "GET /event-budgets/b1": [ok({ ...budget, totals: { costCents: 0, incomeCents: 0, resultCents: 0, breakEvenCents: null }, days: [], lines: [] }), ok({ ...budget, totals, days: [], lines: [{ id: "l1", kind: "cost", description: "Gazebo", quantity: 1, unitAmountCents: 2500000 }] })],
    "GET /contacts/headings": ok([{ id: "h1", name: "gazebos", archived: false, reserved: false }]),
    "GET /contacts": ok([{ id: "c1", headingId: "h1", name: "Gazebos", referencePrices: [{ id: "p1", description: "3x3", amountCents: 2500000, date: "2026-09-01" }] }]),
    "POST /event-budgets/b1/lines": ok({ id: "l1", kind: "cost", description: "Gazebo", quantity: 1, unitAmountCents: 2500000 }, 201),
  });
  window.history.replaceState(null, "", "/presupuestos");
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Week" }));
  fireEvent.change(await screen.findByLabelText("Contacto"), { target: { value: "c1" } });
  fireEvent.change(screen.getByLabelText("Precio de referencia"), { target: { value: "p1" } });
  expect((screen.getByLabelText("Precio unitario ($)") as HTMLInputElement).value).toBe("25000");
  fireEvent.change(screen.getByLabelText("Descripci\u00f3n"), { target: { value: "Gazebo" } });
  fireEvent.change(screen.getByLabelText("Cantidad"), { target: { value: "1" } });
  fireEvent.click(screen.getByRole("button", { name: "Agregar l\u00ednea" }));
  await waitFor(() => expect(sent.some((r) => r.method === "POST" && r.path === "/event-budgets/b1/lines" && (r.body as { unitAmountCents: number }).unitAmountCents === 2500000)).toBe(true));
  await waitFor(() => expect(screen.getByText(/^Costo:/).textContent).toContain("25.000"));
});

test("a line that would overflow the budget totals marks the price and moves focus to it", async () => {
  const budget = { id: "b1", name: "Week", startsOn: "2026-09-21", endsOn: "2026-09-25", archived: false };
  mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    "GET /event-budgets": ok([budget]),
    "GET /event-budgets/b1": ok({ ...budget, totals: { costCents: 0, incomeCents: 0, resultCents: 0, breakEvenCents: null }, days: [], lines: [] }),
    "GET /contacts/headings": ok([{ id: "h1", name: "gazebos", archived: false, reserved: false }]),
    "GET /contacts": ok([]),
    "POST /event-budgets/b1/lines": fail(422, "invalid_amount"),
  });
  window.history.replaceState(null, "", "/presupuestos");
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Week" }));
  fireEvent.change(await screen.findByLabelText("Descripción"), { target: { value: "Huge" } });
  fireEvent.change(screen.getByLabelText("Cantidad"), { target: { value: "99999999" } });
  const price = screen.getByLabelText("Precio unitario ($)") as HTMLInputElement;
  fireEvent.change(price, { target: { value: "99999999999" } });
  fireEvent.click(screen.getByRole("button", { name: "Agregar línea" }));
  await waitFor(() => expect(document.activeElement).toBe(price));
  expect(price.getAttribute("aria-invalid")).toBe("true");
  const describedBy = (price.getAttribute("aria-describedby") ?? "").split(" ").map((id) => document.getElementById(id)?.textContent ?? "").join(" ");
  expect(describedBy).toContain("El total del presupuesto sería demasiado grande.");
});

test("R3 the budget detail shows its dates as dd/mm/aaaa", async () => {
  const budget = { id: "b1", name: "Week", startsOn: "2026-11-20", endsOn: "2026-11-21", archived: false };
  const zero = { costCents: 0, incomeCents: 0, resultCents: 0, breakEvenCents: null };
  mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    "GET /event-budgets": ok([budget]),
    "GET /event-budgets/b1": ok({ ...budget, totals: zero, days: [{ day: "2026-11-20", totals: zero }], lines: [] }),
    "GET /contacts/headings": ok([]),
    "GET /contacts": ok([]),
  });
  window.history.replaceState(null, "", "/presupuestos");
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Week" }));
  expect(await screen.findByText("20/11/2026 - 21/11/2026")).toBeTruthy();
  expect(screen.getByText(/^20\/11\/2026: costo/)).toBeTruthy();
  expect(screen.queryByText(/2026-11-2/)).toBeNull();
});

test("invalid budget form focuses the first invalid field and blocks students", async () => {
  mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    "GET /event-budgets": ok([]),
    "GET /contacts/headings": ok([]),
    "GET /contacts": ok([]),
  });
  window.history.replaceState(null, "", "/presupuestos");
  const { unmount } = render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Crear presupuesto" }));
  const nameInput = screen.getByLabelText("Nombre");
  expect(nameInput.getAttribute("aria-invalid")).toBe("true");
  expect(document.activeElement).toBe(nameInput);
  expect(screen.getByText("Escrib\u00ed un nombre.")).toBeTruthy();
  unmount();

  mockApi({
    "GET /auth/me": ok(me({ role: "student", mfa: "not_required" })),
  });
  render(<App />);
  expect((await screen.findByRole("alert")).textContent).toContain("No ten\u00e9s acceso");
});

test("#130 R1 R2 R3 Presupuestos accepts 1.234,56, rejects ambiguous amounts without posting, and shows a negative result as -$ 195.269,88", async () => {
  const budget = { id: "b1", name: "Week", startsOn: "2026-09-21", endsOn: "2026-09-25", archived: false };
  const totals = { costCents: 19526988, incomeCents: 0, resultCents: -19526988, breakEvenCents: null };
  const sent = mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    "GET /event-budgets": ok([budget]),
    "GET /event-budgets/b1": ok({ ...budget, totals, days: [], lines: [] }),
    "GET /contacts/headings": ok([{ id: "h1", name: "gazebos", archived: false, reserved: false }]),
    "GET /contacts": ok([]),
    "POST /event-budgets/b1/lines": ok({ id: "l1", kind: "cost", description: "Gazebo", quantity: 1, unitAmountCents: 123456 }, 201),
  });
  window.history.replaceState(null, "", "/presupuestos");
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Week" }));
  expect((await screen.findByText(/^Costo:/)).textContent).toContain("resultado: -$ 195.269,88.");
  fireEvent.change(screen.getByLabelText("Descripción"), { target: { value: "Gazebo" } });
  fireEvent.change(screen.getByLabelText("Cantidad"), { target: { value: "1" } });
  const amount = screen.getByLabelText("Precio unitario ($)");
  for (const raw of ["1.2345", "12,345", "1.23.4", "1,234", "-5", "0", "abc", ""]) {
    fireEvent.change(amount, { target: { value: raw } });
    fireEvent.click(screen.getByRole("button", { name: "Agregar línea" }));
    await waitFor(() => expect(amount.getAttribute("aria-invalid")).toBe("true"));
    expect(document.getElementById(amount.getAttribute("aria-describedby") ?? "")?.textContent).toBe("Ingresá un monto positivo con hasta dos decimales.");
  }
  expect(sent.filter((r) => r.method === "POST")).toHaveLength(0);
  fireEvent.change(amount, { target: { value: "1.234,56" } });
  fireEvent.click(screen.getByRole("button", { name: "Agregar línea" }));
  await waitFor(() => expect(sent.filter((r) => r.method === "POST" && r.path === "/event-budgets/b1/lines")).toHaveLength(1));
  expect(sent.find((r) => r.method === "POST")?.body).toMatchObject({ unitAmountCents: 123456 });
});

async function submitBudget(startsOn: string, endsOn: string) {
  fireEvent.change(await screen.findByLabelText("Nombre"), { target: { value: "Semana" } });
  fireEvent.change(screen.getByLabelText("Inicio"), { target: { value: startsOn } });
  fireEvent.change(screen.getByLabelText("Fin"), { target: { value: endsOn } });
  fireEvent.click(screen.getByRole("button", { name: "Crear presupuesto" }));
}

test("R1 (#134) the date range error names its cause", async () => {
  const sent = mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    "GET /event-budgets": ok([]),
    "GET /contacts/headings": ok([]),
    "GET /contacts": ok([]),
    "POST /event-budgets": fail(422, "invalid_range"),
  });
  window.history.replaceState(null, "", "/presupuestos");
  render(<App />);
  await submitBudget("2026-11-05", "2026-11-01");
  expect(await screen.findByText("La fecha de fin no puede ser anterior al inicio.")).toBeTruthy();
  await submitBudget("2026-11-01", "2026-12-10");
  expect(await screen.findByText("El evento puede durar hasta 31 días.")).toBeTruthy();
  expect(screen.queryByText("La fecha de fin no puede ser anterior al inicio.")).toBeNull();
  expect(screen.queryByText(/Revisá el rango de fechas/)).toBeNull();
  expect(sentTo(sent, "POST /event-budgets").map((r) => r.body)).toEqual([
    { name: "Semana", startsOn: "2026-11-05", endsOn: "2026-11-01" },
    { name: "Semana", startsOn: "2026-11-01", endsOn: "2026-12-10" },
  ]);
});

test("R10 (#134) a server error without its own message shows the generic one, never the raw code", async () => {
  mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    "GET /event-budgets": ok([]),
    "GET /contacts/headings": ok([]),
    "GET /contacts": ok([]),
    "POST /event-budgets": fail(500, "internal"),
  });
  window.history.replaceState(null, "", "/presupuestos");
  render(<App />);
  await submitBudget("2026-11-01", "2026-11-05");
  expect(await screen.findByText("Algo salió mal de nuestro lado. Probá de nuevo en un rato.")).toBeTruthy();
  expect(document.body.textContent).not.toContain("internal");
});

test.each(["budget", "line", "edit budget", "edit line"])("#165 R9 event budget limit and focused errors: %s", async (action) => {
  const line = action.endsWith("line");
  const edit = action.startsWith("edit");
  const route = line ? (edit ? "PUT /event-budgets/b1/lines/l1" : "POST /event-budgets/b1/lines")
    : (edit ? "PUT /event-budgets/b1" : "POST /event-budgets");
  const budget = { id: "b1", name: "Week", startsOn: "2026-09-21", endsOn: "2026-09-25", archived: false };
  const sent = mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    "GET /event-budgets": ok([budget]),
    "GET /event-budgets/b1": ok({ ...budget, totals: { costCents: 0, incomeCents: 0, resultCents: 0, breakEvenCents: null }, days: [],
      lines: [{ id: "l1", kind: "sponsor", description: "Feria", quantity: 1, unitAmountCents: 100 }] }),
    "GET /contacts/headings": ok([]),
    "GET /contacts": ok([]),
    [route]: [fail(422, line ? "description_too_long" : "name_too_long"), fail(413, "body_too_large")],
  });
  window.history.replaceState(null, "", "/presupuestos");
  render(<App />);
  if (line || edit) fireEvent.click(await screen.findByRole("button", { name: "Week" }));
  if (edit) {
    fireEvent.click(await screen.findByRole("button", { name: line ? "Editar" : "Editar presupuesto" }));
  } else if (line) {
    fireEvent.change(await screen.findByLabelText("Tipo"), { target: { value: "sponsor" } });
    fireEvent.change(screen.getByLabelText("Precio unitario ($)"), { target: { value: "1" } });
  } else {
    fireEvent.change(await screen.findByLabelText("Inicio"), { target: { value: budget.startsOn } });
    fireEvent.change(screen.getByLabelText("Fin"), { target: { value: budget.endsOn } });
  }
  const input = screen.getByLabelText(line ? "Descripción" : "Nombre");
  const limit = line ? 200 : 120;
  const error = line ? "Acortá la descripción de la línea a 200 caracteres como máximo." : "Acortá el nombre del presupuesto a 120 caracteres como máximo.";
  const hint = `Máximo: ${limit} caracteres.`;
  expect(document.getElementById(input.getAttribute("aria-describedby")!)?.textContent).toBe(hint);
  const full = "🎨".repeat(limit);
  expect((input as HTMLInputElement).maxLength).toBe(4096);
  const excess = "ñ".repeat(limit + 1);
  input.focus();
  fireEvent.change(input, { target: { value: excess } });
  expect((input as HTMLInputElement).value).toBe(excess);
  expect(document.activeElement).toBe(input);
  expect(input.getAttribute("aria-invalid")).toBe("true");
  const warning = screen.getByText(error);
  expect(input.getAttribute("aria-describedby")!.split(" ").some((id) => document.getElementById(id)?.contains(warning))).toBe(true);
  expect(sentTo(sent, route)).toHaveLength(0);
  fireEvent.change(input, { target: { value: " " + full + " " } });
  expect(input.hasAttribute("aria-invalid")).toBe(false);
  fireEvent.change(input, { target: { value: "\u0085" + full + " " } });
  expect(input.hasAttribute("aria-invalid")).toBe(false);
  expect(screen.queryByText(error)).toBeNull();
  const button = line ? (edit ? "Guardar línea" : "Agregar línea") : (edit ? "Guardar cambios" : "Crear presupuesto");
  const submit = screen.getByRole("button", { name: button });
  fireEvent.click(submit);
  const message = await screen.findByText(error);
  expect(sentTo(sent, route)[0]?.body).toMatchObject({ [line ? "description" : "name"]: full });
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(document.activeElement).toBe(input);
  const ids = input.getAttribute("aria-describedby")!.split(" ");
  expect(ids.some((id) => document.getElementById(id)?.contains(message))).toBe(true);
  fireEvent.click(submit);
  const bodyError = await screen.findByText("El pedido es demasiado grande.");
  expect(document.activeElement?.contains(bodyError)).toBe(true);
  expect(input.hasAttribute("aria-invalid")).toBe(false);
  fireEvent.change(input, { target: { value: excess } });
  fireEvent.click(submit);
  expect(document.activeElement).toBe(input);
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(screen.getByText(error)).toBeTruthy();
  expect(sentTo(sent, route)).toHaveLength(2);
});
