import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "./App.tsx";
import css from "./styles.css?raw";
import { fail, me, mockApi, noContent, ok, sentTo } from "./test/api.ts";

afterEach(() => vi.restoreAllMocks());
const categories = [
  { id: "c1", name: "Ventas", direction: "income", active: true, reserved: false },
  { id: "c2", name: "Cuotas", direction: "income", active: true, reserved: true },
  { id: "c3", name: "Viajes", direction: "expense", active: true, reserved: false },
];
const entry = { id: "e1", categoryId: "c1", direction: "income", date: "2026-11-10", amountCents: 200000, description: "Venta de tortas", recordedBy: "Ana Ficticia", recordedAt: "2026-11-14T12:00:00Z", hasReceipt: false };
const unbudgetedEvent = {
  id: "ev-sport",
  schoolYearId: "sy1",
  title: "Torneo Intercolegial",
  startsOn: "2026-11-10",
  endsOn: "2026-11-10",
  category: "deportiva",
  awardsPoints: true,
  status: "published",
  scheduleEnabled: false,
  hasBudget: false,
  createdAt: "2026-11-01T12:00:00Z",
  updatedAt: "2026-11-01T12:00:00Z",
};
const reads = {
  "GET /finance/categories": ok(categories),
  "GET /finance/balance": ok({ balanceCents: 200000 }),
  "GET /finance/entries": ok([entry]),
  "GET /events": ok({ schoolYearId: "sy1", events: [unbudgetedEvent], canManage: true }),
  "GET /event-budgets": ok([]),
};

test("R15 students read the ledger and balance without an entry form", async () => {
  mockApi({ "GET /auth/me": ok(me()), ...reads });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText("$ 2.000,00", { selector: "p" })).toBeTruthy();
  expect(screen.getByText(/Registrado por Ana Ficticia/)).toBeTruthy();
  expect(screen.getByText(/Ventas.*10\/11\/2026/)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Nuevo movimiento" })).toBeNull();
});

test("R1 R3 the ledger shows the entry date as dd/mm/aaaa and when it was recorded in Argentina time on a 24-hour clock", async () => {
  const late = { ...entry, date: "2026-11-20", recordedAt: "2026-11-21T01:45:25Z" };
  mockApi({ "GET /auth/me": ok(me()), ...reads, "GET /finance/entries": ok([late]) });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText(/Ventas — 20\/11\/2026/)).toBeTruthy();
  expect(screen.getByText(/Registrado por Ana Ficticia — 20\/11\/2026 22:45/)).toBeTruthy();
  expect(screen.queryByText(/2026-11-20/)).toBeNull();
});

test.each([["student", "not_required"], ["officer", "satisfied"]] as const)("S10 a %s sees the ledger CSV download and the Informe link", async (role, mfa) => {
  mockApi({ "GET /auth/me": ok(me({ role, mfa })), ...reads });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText("$ 2.000,00", { selector: "p" })).toBeTruthy();
  const csv = screen.getByRole("link", { name: "Descargar CSV" });
  expect(csv.getAttribute("href")).toBe("/api/finance/entries.csv");
  expect(csv.hasAttribute("download")).toBe(true);
  expect(screen.getByRole("link", { name: "Informe" }).getAttribute("href")).toBe("/caja/informe");
});

test("R15 school admins read the ledger without an entry form", async () => {
  mockApi({ "GET /auth/me": ok(me({ role: "school_admin", mfa: "satisfied" })), ...reads });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText("$ 2.000,00", { selector: "p" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Nuevo movimiento" })).toBeNull();
});

test("#165 R10 shows the full selected Category and clears it on direction change", async () => {
  const name = "QA165" + "W".repeat(55);
  const sent = mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads,
    "GET /finance/categories": ok(categories.map((c) => c.id === "c1" ? { ...c, name } : c)),
    "GET /finance/entries": ok([]),
  });
  window.history.replaceState(null, "", "/caja");
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Nuevo movimiento" }));
  await screen.findByRole("option", { name });
  const picker = screen.getByRole("combobox", { name: "Categoría" });
  const preview = (text: string) => screen.queryByText(text, { selector: ".fund-category" });
  expect(preview(name)).toBeNull();
  fireEvent.change(picker, { target: { value: "c1" } });
  expect(preview(name)?.getAttribute("aria-hidden")).toBe("true");
  fireEvent.change(screen.getByLabelText("Tipo"), { target: { value: "expense" } });
  expect(preview(name)).toBeNull();
  fireEvent.change(picker, { target: { value: "c3" } });
  expect(preview("Viajes")).toBeTruthy();
  expect(sentTo(sent, "POST /finance/entries")).toHaveLength(0);
});

test("R15 officers record movements and R13 blocks double submission", async () => {
  const sent = mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads, "POST /finance/entries": ok(entry, 201) });
  const handler = vi.mocked(fetch).getMockImplementation()!;
  let release!: () => void;
  const pending = new Promise<void>((resolve) => { release = resolve; });
  vi.mocked(fetch).mockImplementation(async (input, init) => {
    if ((input as Request).method === "POST") await pending;
    return handler(input, init);
  });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Nuevo movimiento" }));
  await screen.findByRole("option", { name: "Ventas" });
  fireEvent.change(screen.getByLabelText("Categor\u00eda"), { target: { value: "c1" } });
  fireEvent.change(screen.getByLabelText("Fecha"), { target: { value: "2026-11-10" } });
  fireEvent.change(screen.getByLabelText("Monto en pesos"), { target: { value: "2000" } });
  fireEvent.change(screen.getByLabelText("Descripci\u00f3n"), { target: { value: "Venta de tortas" } });
  const save = screen.getByRole("button", { name: "Guardar" }); fireEvent.click(save);
  expect((save as HTMLButtonElement).disabled).toBe(true); fireEvent.click(save); release();
  await waitFor(() => expect(sentTo(sent, "POST /finance/entries")).toHaveLength(1));
  expect(sentTo(sent, "POST /finance/entries")[0]?.body).toMatchObject({ categoryId: "c1", direction: "income", date: "2026-11-10", amountCents: 200000, description: "Venta de tortas" });
});

test("R15 mfa_required returns officers to second factor", async () => {
  mockApi({ "GET /auth/me": [ok(me({ role: "officer", mfa: "satisfied" })), ok(me({ role: "officer", mfa: "pending" }))], ...reads, "POST /finance/entries": fail(403, "mfa_required") });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Nuevo movimiento" }));
  await screen.findByRole("option", { name: "Ventas" });
  fireEvent.change(screen.getByLabelText("Categor\u00eda"), { target: { value: "c1" } });
  fireEvent.change(screen.getByLabelText("Fecha"), { target: { value: "2026-11-10" } });
  fireEvent.change(screen.getByLabelText("Monto en pesos"), { target: { value: "2000" } });
  fireEvent.change(screen.getByLabelText("Descripci\u00f3n"), { target: { value: "Venta" } });
  fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
  await waitFor(() => expect(window.location.pathname).toBe("/seguridad/verificar"));
});

test("R2 and R7 the screen preserves full int64 cents without rounding", async () => {
  mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads });
  const handler = vi.mocked(fetch).getMockImplementation()!;
  let sent = "";
  vi.mocked(fetch).mockImplementation(async (input, init) => {
    const req = input as Request;
    const path = new URL(req.url).pathname;
    if (req.method === "GET" && path === "/api/finance/balance") return new Response('{"balanceCents":9223372036854775807}', { status: 200, headers: { "Content-Type": "application/json" } });
    if (req.method === "POST" && path === "/api/finance/entries") { sent = await req.text(); return new Response(JSON.stringify(entry), { status: 201, headers: { "Content-Type": "application/json" } }); }
    return handler(input, init);
  });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText("$ 92.233.720.368.547.758,07")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Nuevo movimiento" }));
  await screen.findByRole("option", { name: "Ventas" });
  fireEvent.change(screen.getByLabelText("Categor\u00eda"), { target: { value: "c1" } });
  fireEvent.change(screen.getByLabelText("Fecha"), { target: { value: "2026-11-10" } });
  fireEvent.change(screen.getByLabelText("Monto en pesos"), { target: { value: "92233720368547758,07" } });
  fireEvent.change(screen.getByLabelText("Descripci\u00f3n"), { target: { value: "Fixture" } });
  fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
  await waitFor(() => expect(sent).toContain('"amountCents":9223372036854775807'));
});

test("R15 invalid form fields are announced and focused", async () => {
  mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Nuevo movimiento" }));
  await screen.findByRole("option", { name: "Ventas" });
  fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
  const category = screen.getByLabelText("Categor\u00eda");
  expect(category.getAttribute("aria-invalid")).toBe("true");
  expect(document.activeElement).toBe(category);
  fireEvent.change(category, { target: { value: "c1" } });
  fireEvent.change(screen.getByLabelText("Monto en pesos"), { target: { value: "0" } });
  fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
  const amount = screen.getByLabelText("Monto en pesos");
  await waitFor(() => expect(amount.getAttribute("aria-invalid")).toBe("true"));
  expect(document.activeElement).toBe(amount);
  expect(document.getElementById(amount.getAttribute("aria-describedby") ?? "")?.textContent).toContain("monto positivo");
});

test("R8 officers manage categories by direction and see only permitted actions", async () => {
  const sent = mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads,
    "POST /finance/categories": ok({ id: "c4", name: "Buzos", direction: "expense", active: true, reserved: false }, 201),
    "PATCH /finance/categories/c1": ok({ ...categories[0], name: "Kiosco" }),
    "POST /finance/categories/c1/archive": ok({ ...categories[0], active: false }),
    "DELETE /finance/categories/c3": new Response(null, { status: 204 }),
  });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Categor\u00edas" }));
  expect(await screen.findByText("Reservada para los pagos de cuotas")).toBeTruthy();
  const reserved = screen.getByText("Reservada para los pagos de cuotas").closest("li")!;
  expect(reserved.querySelector("button")).toBeNull();
  const used = screen.getByText("Ventas", { selector: "strong" }).closest("li")!;
  const unused = screen.getByText("Viajes", { selector: "strong" }).closest("li")!;
  expect(within(used).getByRole("button", { name: "Archivar" })).toBeTruthy();
  expect(within(used).queryByRole("button", { name: "Borrar" })).toBeNull();
  expect(within(unused).getByRole("button", { name: "Borrar" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Agregar categor\u00eda" }));
  const name = screen.getByLabelText("Nombre de la categor\u00eda");
  await waitFor(() => expect(name.getAttribute("aria-invalid")).toBe("true"));
  expect(document.activeElement).toBe(name);
  fireEvent.change(screen.getByLabelText("Nombre de la categor\u00eda"), { target: { value: "Buzos" } });
  fireEvent.change(screen.getByLabelText("Sentido"), { target: { value: "expense" } });
  fireEvent.click(screen.getByRole("button", { name: "Agregar categor\u00eda" }));
  await waitFor(() => expect(sentTo(sent, "POST /finance/categories")).toHaveLength(1));
  fireEvent.click(within(used).getByRole("button", { name: "Renombrar" }));
  fireEvent.change(screen.getByLabelText("Nuevo nombre"), { target: { value: "Kiosco" } });
  fireEvent.click(screen.getByRole("button", { name: "Guardar nombre" }));
  await waitFor(() => expect(sentTo(sent, "PATCH /finance/categories/c1")).toHaveLength(1));
  fireEvent.click(within(used).getByRole("button", { name: "Archivar" }));
  fireEvent.click(screen.getByRole("button", { name: "Confirmar archivo" }));
  await waitFor(() => expect(sentTo(sent, "POST /finance/categories/c1/archive")).toHaveLength(1));
  fireEvent.click(within(unused).getByRole("button", { name: "Borrar" }));
  fireEvent.click(screen.getByRole("button", { name: "Confirmar borrado" }));
  await waitFor(() => expect(sentTo(sent, "DELETE /finance/categories/c3")).toHaveLength(1));
});

test("R1 created expense appears in the movement form", async () => {
  const added = { id: "c4", name: "Buzos", direction: "expense", active: true, reserved: false };
  mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads,
    "GET /finance/categories": [ok(categories), ok([...categories, added])],
    "POST /finance/categories": ok(added, 201),
  });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Categor\u00edas" }));
  await screen.findByText("Reservada para los pagos de cuotas");
  fireEvent.change(screen.getByLabelText("Nombre de la categor\u00eda"), { target: { value: "Buzos" } });
  fireEvent.change(screen.getByLabelText("Sentido"), { target: { value: "expense" } });
  fireEvent.click(screen.getByRole("button", { name: "Agregar categor\u00eda" }));
  await screen.findByText("Buzos", { selector: "strong" });
  fireEvent.click(screen.getByRole("button", { name: "Nuevo movimiento" }));
  fireEvent.change(screen.getByLabelText("Tipo"), { target: { value: "expense" } });
  expect(await screen.findByRole("option", { name: "Buzos" })).toBeTruthy();
});

test("R2 renaming changes the category shown on historical movements", async () => {
  const renamed = [{ ...categories[0]!, name: "Kiosco" }, ...categories.slice(1)];
  mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads,
    "GET /finance/categories": [ok(categories), ok(renamed)],
    "PATCH /finance/categories/c1": ok(renamed[0]),
  });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Categor\u00edas" }));
  const used = (await screen.findByText("Ventas", { selector: "strong" })).closest("li")!;
  fireEvent.click(within(used).getByRole("button", { name: "Renombrar" }));
  fireEvent.change(screen.getByLabelText("Nuevo nombre"), { target: { value: "Kiosco" } });
  fireEvent.click(screen.getByRole("button", { name: "Guardar nombre" }));
  expect(await screen.findByText(/Kiosco.*10\/11\/2026/)).toBeTruthy();
});

test("R3 archived categories disappear from entry choices but remain on historical movements", async () => {
  const archived = [{ ...categories[0]!, active: false }, ...categories.slice(1)];
  mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads,
    "GET /finance/categories": [ok(categories), ok(archived)],
    "POST /finance/categories/c1/archive": ok(archived[0]),
  });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Categor\u00edas" }));
  const used = (await screen.findByText("Ventas", { selector: "strong" })).closest("li")!;
  fireEvent.click(within(used).getByRole("button", { name: "Archivar" }));
  fireEvent.click(screen.getByRole("button", { name: "Confirmar archivo" }));
  await screen.findByText("(Archivada)", { exact: false });
  expect(screen.getByText(/Ventas.*10\/11\/2026/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Nuevo movimiento" }));
  expect(screen.queryByRole("option", { name: "Ventas" })).toBeNull();
});

const reversedOriginal = { ...entry, reversalId: "e2", reversedBy: "Beto Ficticio", reversedOn: "2026-11-14" };
const reversal = { ...entry, id: "e2", direction: "expense", date: "2026-11-14", description: "Reversión: Venta de tortas", recordedBy: "Beto Ficticio", reversesId: "e1" };

test("R9 officers revert a movement only after confirming, and cancelling sends nothing", async () => {
  const sent = mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads,
    "GET /finance/entries": [ok([entry]), ok([reversedOriginal, reversal])],
    "GET /finance/balance": [ok({ balanceCents: 200000 }), ok({ balanceCents: 0 })],
    "POST /finance/entries/e1/reversal": ok(reversal, 201),
  });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: /^Revertir/ }));
  let dialog = screen.getByRole("dialog", { name: "Revertir movimiento" });
  expect(dialog.textContent).toContain("¿Revertís este movimiento? Se va a cargar un movimiento opuesto con fecha de hoy.");
  fireEvent.click(within(dialog).getByRole("button", { name: "Cancelar" }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(sentTo(sent, "POST /finance/entries/e1/reversal")).toHaveLength(0);
  fireEvent.click(screen.getByRole("button", { name: /^Revertir/ }));
  dialog = screen.getByRole("dialog", { name: "Revertir movimiento" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Revertir" }));
  expect(await screen.findByText("$ 0,00")).toBeTruthy();
  expect(sentTo(sent, "POST /finance/entries/e1/reversal")).toHaveLength(1);
  expect(screen.getByText("Revertido por Beto Ficticio el 14/11/2026")).toBeTruthy();
});

test("R9 Revertir is shown only to officers", async () => {
  mockApi({ "GET /auth/me": ok(me()), ...reads });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText("Venta de tortas")).toBeTruthy();
  expect(screen.queryByRole("button", { name: /^Revertir/ })).toBeNull();
});

test("R9 reversed movements and Reversals have no Revertir", async () => {
  mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads, "GET /finance/entries": ok([reversedOriginal, reversal]) });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText("Reversión: Venta de tortas")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Nuevo movimiento" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: /^Revertir/ })).toBeNull();
});

test("R1 a reversed original shows who reversed it and when", async () => {
  mockApi({ "GET /auth/me": ok(me()), ...reads, "GET /finance/entries": ok([reversedOriginal, reversal]) });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText("Revertido por Beto Ficticio el 14/11/2026")).toBeTruthy();
  expect(screen.getAllByText(/^Revertido por/)).toHaveLength(1);
});

test("R9 a failed reversal moves focus to the message", async () => {
  mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads, "POST /finance/entries/e1/reversal": fail(409, "already_reversed") });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: /^Revertir/ }));
  fireEvent.click(within(screen.getByRole("dialog", { name: "Revertir movimiento" })).getByRole("button", { name: "Revertir" }));
  const message = await screen.findByText(/ya fue revertido/);
  await waitFor(() => expect(document.activeElement?.contains(message)).toBe(true));
});

test("R1 and R5 creating a movement with a receipt uploads after saving and handles receipt failure", async () => {
  const withReceipt = { ...entry, hasReceipt: true };
  const uploaded = { id: "r1", contentType: "image/jpeg", sizeBytes: 12, uploadedAt: "2026-11-14T12:05:00Z" };
  const sent = mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    ...reads,
    "GET /finance/entries": [ok([entry]), ok([withReceipt])],
    "POST /finance/entries": ok(entry, 201),
    "POST /finance/entries/e1/receipts": ok(uploaded, 201),
  });
  window.history.replaceState(null, "", "/caja");
  const firstView = render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Nuevo movimiento" }));
  await screen.findByRole("option", { name: "Ventas" });
  fireEvent.change(screen.getByLabelText("Categor\u00eda"), { target: { value: "c1" } });
  fireEvent.change(screen.getByLabelText("Fecha"), { target: { value: "2026-11-10" } });
  fireEvent.change(screen.getByLabelText("Monto en pesos"), { target: { value: "2000" } });
  fireEvent.change(screen.getByLabelText("Descripci\u00f3n"), { target: { value: "Venta de tortas" } });
  const fileInput = screen.getByLabelText("Comprobante (opcional)") as HTMLInputElement;
  fireEvent.change(fileInput, { target: { files: [new File([new Uint8Array([0xff, 0xd8, 0xff, 0xe0])], "ticket.jpg", { type: "image/jpeg" })] } });
  fireEvent.click(screen.getByRole("button", { name: "Guardar" }));

  await waitFor(() => expect(sentTo(sent, "POST /finance/entries/e1/receipts")).toHaveLength(1));
  expect(sentTo(sent, "POST /finance/entries")).toHaveLength(1);
  expect(await screen.findByText("Con comprobante")).toBeTruthy();
  firstView.unmount();

  // R5: entry succeeds (201) and receipt upload fails -> entry stays saved and exact R5 message appears.
  const sentR5 = mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    ...reads,
    "GET /finance/entries": [ok([entry]), ok([entry])],
    "POST /finance/entries": ok(entry, 201),
    "POST /finance/entries/e1/receipts": fail(415, "unsupported_media_type"),
  });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Nuevo movimiento" }));
  await screen.findByRole("option", { name: "Ventas" });
  fireEvent.change(screen.getByLabelText("Categor\u00eda"), { target: { value: "c1" } });
  fireEvent.change(screen.getByLabelText("Fecha"), { target: { value: "2026-11-10" } });
  fireEvent.change(screen.getByLabelText("Monto en pesos"), { target: { value: "2000" } });
  fireEvent.change(screen.getByLabelText("Descripci\u00f3n"), { target: { value: "Venta de tortas" } });
  fireEvent.change(screen.getByLabelText("Comprobante (opcional)"), {
    target: { files: [new File(["MZbad"], "factura.pdf", { type: "application/pdf" })] },
  });
  fireEvent.click(screen.getByRole("button", { name: "Guardar" }));

  const r5Message = await screen.findByText("El movimiento se guard\u00f3, pero el comprobante no. Volv\u00e9 a subirlo desde el detalle.");
  expect(r5Message).toBeTruthy();
  expect(sentTo(sentR5, "POST /finance/entries")).toHaveLength(1);
  expect(sentTo(sentR5, "POST /finance/entries/e1/receipts")).toHaveLength(1);
  expect(screen.getByRole("button", { name: "Cerrar detalle" })).toBeTruthy();
});

test("R1, R6, and R7 detail downloads and uploads respect roles", async () => {
  const backed = { ...entry, hasReceipt: true };
  const r1 = { id: "r1", contentType: "image/jpeg", sizeBytes: 307200, uploadedAt: "2026-11-14T12:05:00Z" };
  const r2 = { id: "r2", contentType: "application/pdf", sizeBytes: 1024, uploadedAt: "2026-11-14T12:06:00Z" };

  // Student sees only "Con comprobante", no detail or download or upload.
  mockApi({
    "GET /auth/me": ok(me()),
    ...reads,
    "GET /finance/entries": ok([backed]),
  });
  window.history.replaceState(null, "", "/caja");
  const studentView = render(<App />);
  expect(await screen.findByText("Con comprobante")).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Ver detalle/ })).toBeNull();
  expect(screen.queryByLabelText("Subir comprobante")).toBeNull();
  studentView.unmount();

  // School admin and Veedor see detail and download link, without upload control.
  for (const role of ["school_admin", "veedor"]) {
    mockApi({
      "GET /auth/me": ok(me({ role: role as never, roles: [role as never], mfa: "satisfied" })),
      ...reads,
      "GET /finance/entries": ok([backed]),
      "GET /finance/entries/e1/receipts": ok([r1]),
    });
    window.history.replaceState(null, "", "/caja");
    const view = render(<App />);
    fireEvent.click(await screen.findByRole("button", { name: /Ver detalle/ }));
    const link = await screen.findByRole("link", { name: "Descargar comprobante 1" });
    expect(link.getAttribute("href")).toBe("/api/finance/entries/e1/receipts/r1");
    expect(screen.queryByLabelText("Subir comprobante")).toBeNull();
    view.unmount();
  }

  // Officer opens detail, sees existing receipt, and uploads a second receipt.
  const sent = mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    ...reads,
    "GET /finance/entries": ok([backed]),
    "GET /finance/entries/e1/receipts": [ok([r1]), ok([r1, r2])],
    "POST /finance/entries/e1/receipts": ok(r2, 201),
  });
  window.history.replaceState(null, "", "/caja");
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: /Ver detalle/ }));
  await screen.findByRole("link", { name: "Descargar comprobante 1" });
  fireEvent.change(screen.getByLabelText("Subir comprobante"), {
    target: { files: [new File(["%PDF-1.4\n"], "dorso.pdf", { type: "application/pdf" })] },
  });
  expect(await screen.findByRole("link", { name: "Descargar comprobante 2" })).toBeTruthy();
  expect(sentTo(sent, "POST /finance/entries/e1/receipts")).toHaveLength(1);
});

test("finance detail still uploads a valid receipt", async () => {
  const receipt = { id: "r1", contentType: "application/pdf", sizeBytes: 8, uploadedAt: "2026-11-14T12:05:00Z" };
  const sent = mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    ...reads,
    "GET /finance/entries/e1/receipts": [ok([]), ok([receipt])],
    "POST /finance/entries/e1/receipts": ok(receipt, 201),
  });
  window.history.replaceState(null, "", "/caja");
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: /Ver detalle/ }));
  fireEvent.change(await screen.findByLabelText("Subir comprobante"), {
    target: { files: [new File(["%PDF-1.4"], "receipt.pdf", { type: "application/pdf" })] },
  });
  expect(await screen.findByRole("link", { name: "Descargar comprobante 1" })).toBeTruthy();
  expect(sentTo(sent, "POST /finance/entries/e1/receipts")).toHaveLength(1);
});

test("receipt upload error focuses the invalid field in the same commit", async () => {
  mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    ...reads,
    "GET /finance/entries/e1/receipts": ok([]),
    "POST /finance/entries/e1/receipts": fail(415, "unsupported_media_type"),
  });
  window.history.replaceState(null, "", "/caja");
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: /Ver detalle/ }));
  const input = await screen.findByLabelText("Subir comprobante");
  let focused: Element | null = null;
  let linked = "";
  const observer = new MutationObserver(() => {
    if (input.getAttribute("aria-invalid") !== "true") return;
    focused = document.activeElement;
    linked = (input.getAttribute("aria-describedby") ?? "").split(" ").map((id) => document.getElementById(id)?.textContent ?? "").join(" ");
    observer.disconnect();
  });
  observer.observe(input, { attributes: true, attributeFilter: ["aria-invalid"] });
  try {
    fireEvent.change(input, { target: { files: [new File(["GIF89a"], "anim.gif", { type: "image/gif" })] } });
    await waitFor(() => expect(linked).toContain("El archivo tiene que ser JPG, PNG o PDF."));
    expect(focused).toBe(input);
    expect(document.activeElement).toBe(input);
  } finally {
    observer.disconnect();
  }
});

test("R2 and R3 detail upload shows Spanish error and moves focus to invalid input", async () => {
  mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    ...reads,
    "GET /finance/entries/e1/receipts": ok([]),
    "POST /finance/entries/e1/receipts": fail(415, "unsupported_media_type"),
  });
  window.history.replaceState(null, "", "/caja");
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: /Ver detalle/ }));
  const input = await screen.findByLabelText("Subir comprobante");
  fireEvent.change(input, {
    target: { files: [new File(["GIF89a"], "anim.gif", { type: "image/gif" })] },
  });
  const errMsg = await screen.findByText("El archivo tiene que ser JPG, PNG o PDF.");
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(input.getAttribute("aria-describedby")).toContain(errMsg.id);
  await waitFor(() => {
    expect((input as HTMLInputElement).disabled).toBe(false);
    expect(document.activeElement).toBe(input);
  });

  // Empty file rejected cleanly.
  fireEvent.change(input, {
    target: { files: [new File([], "vacio.pdf", { type: "application/pdf" })] },
  });
  expect(await screen.findByText(/est\u00e1 vac\u00edo/)).toBeTruthy();
  expect(input.getAttribute("aria-invalid")).toBe("true");
  await waitFor(() => expect(document.activeElement).toBe(input));
});

test("#130 R1 R2 R3 Caja accepts 1.234,56, rejects ambiguous amounts without posting, and shows a negative balance as -$ 195.269,88", async () => {
  const sent = mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads, "GET /finance/balance": ok({ balanceCents: -19526988 }), "POST /finance/entries": ok(entry, 201) });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText("-$ 195.269,88")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Nuevo movimiento" }));
  await screen.findByRole("option", { name: "Ventas" });
  fireEvent.change(screen.getByLabelText("Categoría"), { target: { value: "c1" } });
  fireEvent.change(screen.getByLabelText("Fecha"), { target: { value: "2026-11-10" } });
  fireEvent.change(screen.getByLabelText("Descripción"), { target: { value: "Venta de tortas" } });
  const amount = screen.getByLabelText("Monto en pesos");
  for (const raw of ["1.2345", "12,345", "1.23.4", "1,234", "-5", "0", "abc", ""]) {
    fireEvent.change(amount, { target: { value: raw } });
    fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
    await waitFor(() => expect(amount.getAttribute("aria-invalid")).toBe("true"));
    expect(document.getElementById(amount.getAttribute("aria-describedby") ?? "")?.textContent).toBe("Ingresá un monto positivo con hasta dos decimales.");
  }
  expect(sentTo(sent, "POST /finance/entries")).toHaveLength(0);
  fireEvent.change(amount, { target: { value: "1.234,56" } });
  fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
  await waitFor(() => expect(sentTo(sent, "POST /finance/entries")).toHaveLength(1));
  expect(sentTo(sent, "POST /finance/entries")[0]?.body).toMatchObject({ amountCents: 123456 });
});

test("R2 (#134) each category change says what happened", async () => {
  mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads,
    "POST /finance/categories": ok({ id: "c4", name: "Buzos", direction: "expense", active: true, reserved: false }, 201),
    "PATCH /finance/categories/c1": ok({ ...categories[0], name: "Kiosco" }),
    "DELETE /finance/categories/c3": noContent(),
  });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Categorías" }));
  const used = (await screen.findByText("Ventas", { selector: "strong" })).closest("li")!;
  const unused = screen.getByText("Viajes", { selector: "strong" }).closest("li")!;
  fireEvent.change(screen.getByLabelText("Nombre de la categoría"), { target: { value: "Buzos" } });
  fireEvent.click(screen.getByRole("button", { name: "Agregar categoría" }));
  expect(await screen.findByText("Se agregó la categoría.")).toBeTruthy();
  fireEvent.click(within(used).getByRole("button", { name: "Renombrar" }));
  fireEvent.change(screen.getByLabelText("Nuevo nombre"), { target: { value: "Kiosco" } });
  fireEvent.click(screen.getByRole("button", { name: "Guardar nombre" }));
  expect(await screen.findByText("Se renombró la categoría.")).toBeTruthy();
  fireEvent.click(within(unused).getByRole("button", { name: "Borrar" }));
  fireEvent.click(screen.getByRole("button", { name: "Confirmar borrado" }));
  expect(await screen.findByText("Se borró la categoría.")).toBeTruthy();
  expect(screen.queryByText("Se actualizó la categoría.")).toBeNull();
});

async function fillExpense(amount: string) {
  fireEvent.click(await screen.findByRole("button", { name: "Nuevo movimiento" }));
  fireEvent.change(screen.getByLabelText("Tipo"), { target: { value: "expense" } });
  await screen.findByRole("option", { name: "Viajes" });
  fireEvent.change(screen.getByLabelText("Categoría"), { target: { value: "c3" } });
  fireEvent.change(screen.getByLabelText("Fecha"), { target: { value: "2026-11-20" } });
  fireEvent.change(screen.getByLabelText("Monto en pesos"), { target: { value: amount } });
  fireEvent.change(screen.getByLabelText("Descripción"), { target: { value: "Micro a la excursión" } });
  fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
}

test("#135 R1 an expense that leaves the balance negative asks for confirmation and, confirmed, is recorded", async () => {
  const sent = mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads, "GET /finance/balance": ok({ balanceCents: 317962 }), "POST /finance/entries": ok({ ...entry, categoryId: "c3", direction: "expense" }, 201) });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText("$ 3.179,62")).toBeTruthy();
  await fillExpense("100.000");
  const dialog = await screen.findByRole("dialog", { name: "Saldo negativo" });
  expect(dialog.textContent).toContain("El saldo va a quedar en -$ 96.820,38. ¿Registrar igual?");
  expect(sentTo(sent, "POST /finance/entries")).toHaveLength(0);
  fireEvent.click(within(dialog).getByRole("button", { name: "Registrar igual" }));
  await waitFor(() => expect(sentTo(sent, "POST /finance/entries")).toHaveLength(1));
  expect(sentTo(sent, "POST /finance/entries")[0]?.body).toMatchObject({ categoryId: "c3", direction: "expense", amountCents: 10000000 });
  expect(await screen.findByText("Se registró el movimiento.")).toBeTruthy();
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("#135 R2 an expense of $ 1.000 with a balance of $ 3.179,62 is recorded without a warning", async () => {
  const sent = mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads, "GET /finance/balance": ok({ balanceCents: 317962 }), "POST /finance/entries": ok({ ...entry, categoryId: "c3", direction: "expense" }, 201) });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText("$ 3.179,62")).toBeTruthy();
  await fillExpense("1.000");
  await waitFor(() => expect(sentTo(sent, "POST /finance/entries")).toHaveLength(1));
  expect(sentTo(sent, "POST /finance/entries")[0]?.body).toMatchObject({ direction: "expense", amountCents: 100000 });
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.queryByText(/El saldo va a quedar/)).toBeNull();
});

test("#135 R3 Cancelar writes nothing and the form keeps what was entered", async () => {
  const sent = mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads, "GET /finance/balance": ok({ balanceCents: 317962 }), "POST /finance/entries": ok(entry, 201) });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText("$ 3.179,62")).toBeTruthy();
  await fillExpense("100.000");
  const dialog = await screen.findByRole("dialog", { name: "Saldo negativo" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Cancelar" }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(sentTo(sent, "POST /finance/entries")).toHaveLength(0);
  expect((screen.getByLabelText("Tipo") as HTMLSelectElement).value).toBe("expense");
  expect((screen.getByLabelText("Categoría") as HTMLSelectElement).value).toBe("c3");
  expect((screen.getByLabelText("Fecha") as HTMLInputElement).value).toBe("2026-11-20");
  expect((screen.getByLabelText("Monto en pesos") as HTMLInputElement).value).toBe("100.000");
  expect((screen.getByLabelText("Descripción") as HTMLInputElement).value).toBe("Micro a la excursión");
  expect(screen.getByRole("button", { name: "Guardar" })).toBeTruthy();
});

function whiteSpaceOf(text: string) {
  const style = document.createElement("style");
  style.textContent = css;
  document.head.append(style);
  try {
    return getComputedStyle(screen.getByText(text)).whiteSpace;
  } finally {
    style.remove();
  }
}

test("#146 R3 the overdraft dialog keeps -$ 99.999.999.999,99 on one line", async () => {
  mockApi({ "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads, "GET /finance/balance": ok({ balanceCents: 0 }) });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText("$ 0,00")).toBeTruthy();
  await fillExpense("99.999.999.999,99");
  const dialog = await screen.findByRole("dialog", { name: "Saldo negativo" });
  expect(dialog.textContent).toContain("El saldo va a quedar en -$ 99.999.999.999,99. ¿Registrar igual?");
  expect(whiteSpaceOf("-$ 99.999.999.999,99")).toBe("nowrap");
});

test("#146 R3 a ledger entry of $ 99.999.999.999,99 keeps the amount on one line", async () => {
  mockApi({ "GET /auth/me": ok(me()), ...reads, "GET /finance/entries": ok([{ ...entry, amountCents: 9999999999999 }]) });
  window.history.replaceState(null, "", "/caja"); render(<App />);
  expect(await screen.findByText(/Registrado por Ana Ficticia/)).toBeTruthy();
  expect(screen.getByText("Venta de tortas").closest("li")!.textContent).toContain("Venta de tortas — $ 99.999.999.999,99 (Ingreso)");
  expect(whiteSpaceOf("$ 99.999.999.999,99")).toBe("nowrap");
});

test("#187 R2 and R6 officer tags a movement with an unbudgeted Event without rendering a Heading select", async () => {
  const taggedEntry = {
    ...entry,
    id: "e-sport",
    description: "Inscripción intercolegial",
    eventId: "ev-sport",
    eventTitle: "Torneo Intercolegial",
  };
  const sent = mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })),
    ...reads,
    "GET /finance/entries": [ok([entry]), ok([entry, taggedEntry])],
    "POST /finance/entries": ok(taggedEntry, 201),
  });
  window.history.replaceState(null, "", "/caja");
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Nuevo movimiento" }));

  const eventSelect = await screen.findByLabelText("Evento (opcional)");
  await waitFor(() => expect(within(eventSelect).getByRole("option", { name: "Torneo Intercolegial" })).toBeTruthy());

  fireEvent.change(screen.getByLabelText("Categor\u00eda"), { target: { value: "c1" } });
  fireEvent.change(screen.getByLabelText("Fecha"), { target: { value: "2026-11-10" } });
  fireEvent.change(screen.getByLabelText("Monto en pesos"), { target: { value: "2000" } });
  fireEvent.change(screen.getByLabelText("Descripci\u00f3n"), { target: { value: "Inscripción intercolegial" } });
  fireEvent.change(eventSelect, { target: { value: "ev-sport" } });

  expect(screen.queryByLabelText(/Rubro del evento/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Guardar" }));

  await waitFor(() => expect(sentTo(sent, "POST /finance/entries")).toHaveLength(1));
  const body = sentTo(sent, "POST /finance/entries")[0]?.body as Record<string, unknown>;
  expect(body).toMatchObject({ eventId: "ev-sport" });
  expect(body).not.toHaveProperty("eventBudgetId");
  expect(body).not.toHaveProperty("headingId");
  expect(await screen.findByText("Evento: Torneo Intercolegial")).toBeTruthy();
});

test.each(["add", "rename", "entry"])("#165 R9 Fund limit and focused errors: %s", async (action) => {
  const movement = action === "entry";
  const rename = action === "rename";
  const route = movement ? "POST /finance/entries" : rename ? "PATCH /finance/categories/c1" : "POST /finance/categories";
  const sent = mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "satisfied" })), ...reads,
    [route]: [fail(422, movement ? "description_too_long" : "name_too_long"), fail(413, "body_too_large")],
  });
  window.history.replaceState(null, "", "/caja");
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: movement ? "Nuevo movimiento" : "Categorías" }));
  if (movement) {
    await screen.findByRole("option", { name: "Ventas" });
    fireEvent.change(screen.getByLabelText("Categoría"), { target: { value: "c1" } });
    fireEvent.change(screen.getByLabelText("Monto en pesos"), { target: { value: "1" } });
  } else if (rename) {
    const row = (await screen.findByText("Ventas", { selector: "strong" })).closest("li")!;
    fireEvent.click(within(row).getByRole("button", { name: "Renombrar" }));
  }
  const input = screen.getByLabelText(movement ? "Descripción" : rename ? "Nuevo nombre" : "Nombre de la categoría");
  const limit = movement ? 500 : 60;
  const error = movement ? "La descripción puede tener hasta 500 caracteres." : "Acortá el nombre de la categoría a 60 caracteres como máximo.";
  const hint = `Máximo: ${limit} caracteres.`;
  expect(document.getElementById(input.getAttribute("aria-describedby")!)?.textContent).toBe(hint);
  const full = "🎨".repeat(limit);
  expect((input as HTMLInputElement).maxLength).toBe(movement ? 8192 : 4096);
  const excess = "ñ".repeat(movement ? 501 : 318);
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
  const submit = screen.getByRole("button", { name: movement ? "Guardar" : rename ? "Guardar nombre" : "Agregar categoría" });
  fireEvent.click(submit);
  const message = await screen.findByText(error);
  expect(sentTo(sent, route)[0]?.body).toMatchObject({ [movement ? "description" : "name"]: full });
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
