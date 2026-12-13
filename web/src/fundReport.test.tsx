import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "./App.tsx";
import { fail, me, mockApi, ok, sentTo } from "./test/api.ts";

afterEach(() => vi.useRealTimers());

const sale = { id: "e1", categoryId: "c1", direction: "income", date: "2026-03-10", amountCents: 200000, description: "Venta de tortas", recordedBy: "Ana Ficticia", recordedAt: "2026-03-10T12:00:00Z" };
const rent = { id: "e2", categoryId: "c3", direction: "expense", date: "2026-04-02", amountCents: 1500000, description: "Alquiler del salón", recordedBy: "Ana Ficticia", recordedAt: "2026-04-02T12:00:00Z" };
const report = {
  from: "2026-03-01", to: "2026-11-30",
  openingCents: 1000000, closingCents: -300000, incomeCents: 200000, expenseCents: -1500000,
  totals: [
    { categoryId: "c1", name: "Ventas", direction: "income", totalCents: 200000 },
    { categoryId: "c3", name: "Alquileres", direction: "expense", totalCents: -1500000 },
  ],
  entries: [sale, rent],
};

function chooseRange(from: string, to: string) {
  fireEvent.change(screen.getByLabelText("Desde"), { target: { value: from } });
  fireEvent.change(screen.getByLabelText("Hasta"), { target: { value: to } });
  fireEvent.click(screen.getByRole("button", { name: "Ver informe" }));
}

test("S9 a Student picks a range and reads the report with its CSV link", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-11-17T15:00:00Z"));
  const sent = mockApi({ "GET /auth/me": ok(me()), "GET /finance/report": ok(report) });
  const queries: string[] = [];
  const handler = vi.mocked(fetch).getMockImplementation()!;
  vi.mocked(fetch).mockImplementation(async (input, init) => { queries.push(new URL((input as Request).url).search); return handler(input, init); });
  window.history.replaceState(null, "", "/caja/informe"); render(<App />);
  const from = await screen.findByLabelText("Desde");
  const to = screen.getByLabelText("Hasta");
  expect((from as HTMLInputElement).value).toBe("2026-11-01");
  expect((to as HTMLInputElement).value).toBe("2026-11-17");
  await waitFor(() => expect(queries).toContain("?from=2026-11-01&to=2026-11-17"));

  chooseRange("2026-03-01", "2026-11-30");
  await waitFor(() => expect(sentTo(sent, "GET /finance/report")).toHaveLength(2));
  expect(queries).toContain("?from=2026-03-01&to=2026-11-30");
  const summary = await screen.findByRole("region", { name: "Saldos" });
  expect(within(summary).getByText("Saldo inicial").nextElementSibling?.textContent).toBe("$ 10.000,00");
  expect(within(summary).getByText("Saldo final").nextElementSibling?.textContent).toBe("-$ 3.000,00");
  const movements = screen.getByRole("region", { name: "Movimientos del rango" });
  expect(within(movements).getByText("Venta de tortas")).toBeTruthy();
  expect(within(movements).getByText(/Ventas.*10\/03\/2026/)).toBeTruthy();
  const totals = screen.getByRole("region", { name: "Totales por categoría" });
  const income = within(totals).getByRole("list", { name: "Ingresos" });
  const expense = within(totals).getByRole("list", { name: "Gastos" });
  expect(within(income).getByText("Ventas").nextElementSibling?.textContent).toBe("$ 2.000,00");
  expect(within(expense).getByText("Alquileres").nextElementSibling?.textContent).toBe("-$ 15.000,00");
  const csv = screen.getByRole("link", { name: "Descargar CSV" });
  expect(csv.getAttribute("href")).toBe("/api/finance/report.csv?from=2026-03-01&to=2026-11-30");
  expect(csv.hasAttribute("download")).toBe(true);
});

test("S9 Desde after Hasta is announced in Spanish, focused and sends nothing", async () => {
  const sent = mockApi({ "GET /auth/me": ok(me()), "GET /finance/report": ok(report) });
  window.history.replaceState(null, "", "/caja/informe"); render(<App />);
  await screen.findByLabelText("Desde");
  await waitFor(() => expect(sentTo(sent, "GET /finance/report")).toHaveLength(1));
  chooseRange("2026-11-30", "2026-03-01");
  const to = screen.getByLabelText("Hasta");
  await waitFor(() => expect(to.getAttribute("aria-invalid")).toBe("true"));
  expect(document.activeElement).toBe(to);
  expect(document.getElementById(to.getAttribute("aria-describedby") ?? "")?.textContent).toBe("La fecha «Hasta» no puede ser anterior a «Desde».");
  expect(screen.queryByRole("link", { name: "Descargar CSV" })).toBeNull();
  fireEvent.change(screen.getByLabelText("Desde"), { target: { value: "" } });
  fireEvent.click(screen.getByRole("button", { name: "Ver informe" }));
  const from = screen.getByLabelText("Desde");
  await waitFor(() => expect(from.getAttribute("aria-invalid")).toBe("true"));
  expect(document.activeElement).toBe(from);
  expect(document.getElementById(from.getAttribute("aria-describedby") ?? "")?.textContent).toBe("Elegí la fecha de inicio.");
  expect(sentTo(sent, "GET /finance/report")).toHaveLength(1);
});

test("S9 the server's invalid_range is shown in Spanish and marks the dates", async () => {
  mockApi({ "GET /auth/me": ok(me()), "GET /finance/report": [ok(report), fail(422, "invalid_range")] });
  window.history.replaceState(null, "", "/caja/informe"); render(<App />);
  await screen.findByRole("region", { name: "Saldos" });
  chooseRange("2026-03-01", "2026-11-30");
  const message = await screen.findByText("Revisá las fechas: elegí las dos y que la de inicio no sea posterior a la de fin.");
  expect(message.closest("[aria-live]")).toBeTruthy();
  const from = screen.getByLabelText("Desde");
  await waitFor(() => expect(document.activeElement).toBe(from));
  expect(from.getAttribute("aria-invalid")).toBe("true");
  expect(screen.getByLabelText("Hasta").getAttribute("aria-invalid")).toBe("true");
});

test("S9 report amounts beyond 2^53 cents render exactly", async () => {
  mockApi({ "GET /auth/me": ok(me()) });
  const handler = vi.mocked(fetch).getMockImplementation()!;
  vi.mocked(fetch).mockImplementation(async (input, init) => {
    if (new URL((input as Request).url).pathname !== "/api/finance/report") return handler(input, init);
    const body = '{"from":"2026-03-01","to":"2026-11-30","openingCents":9007199254740993,"closingCents":9007199254740995,"incomeCents":9007199254740997,"expenseCents":-9007199254740999,'
      + '"totals":[{"categoryId":"c1","name":"Ventas","direction":"income","totalCents":9007199254740997},{"categoryId":"c3","name":"Alquileres","direction":"expense","totalCents":-9007199254740999}],"entries":[]}';
    return new Response(body, { status: 200, headers: { "Content-Type": "application/json" } });
  });
  window.history.replaceState(null, "", "/caja/informe"); render(<App />);
  const summary = await screen.findByRole("region", { name: "Saldos" });
  expect(within(summary).getByText("Saldo inicial").nextElementSibling?.textContent).toBe("$ 90.071.992.547.409,93");
  expect(within(summary).getByText("Saldo final").nextElementSibling?.textContent).toBe("$ 90.071.992.547.409,95");
  expect(within(summary).getByText("Total de ingresos").nextElementSibling?.textContent).toBe("$ 90.071.992.547.409,97");
  expect(within(summary).getByText("Total de gastos").nextElementSibling?.textContent).toBe("-$ 90.071.992.547.409,99");
  const totals = screen.getByRole("region", { name: "Totales por categoría" });
  expect(within(within(totals).getByRole("list", { name: "Ingresos" })).getByText("Ventas").nextElementSibling?.textContent).toBe("$ 90.071.992.547.409,97");
  expect(within(within(totals).getByRole("list", { name: "Gastos" })).getByText("Alquileres").nextElementSibling?.textContent).toBe("-$ 90.071.992.547.409,99");
});

test("S9 a range without movements shows zero totals and says so", async () => {
  mockApi({ "GET /auth/me": ok(me()), "GET /finance/report": ok({ ...report, closingCents: 1000000, incomeCents: 0, expenseCents: 0, totals: [], entries: [] }) });
  window.history.replaceState(null, "", "/caja/informe"); render(<App />);
  expect(await screen.findByText("No hay movimientos entre esas fechas.")).toBeTruthy();
  const summary = screen.getByRole("region", { name: "Saldos" });
  expect(within(summary).getByText("Saldo inicial").nextElementSibling?.textContent).toBe("$ 10.000,00");
  expect(within(summary).getByText("Total de ingresos").nextElementSibling?.textContent).toBe("$ 0,00");
  expect(within(summary).getByText("Total de gastos").nextElementSibling?.textContent).toBe("$ 0,00");
  expect(within(summary).getByText("Saldo final").nextElementSibling?.textContent).toBe("$ 10.000,00");
});

test.each([["student", "not_required"], ["officer", "satisfied"], ["school_admin", "satisfied"]] as const)("R2 %s downloads the selected fund report PDF", async (role, mfa) => {
  const sent = mockApi({ "GET /auth/me": ok(me({ role, mfa })), "GET /finance/report": ok(report), "GET /finance/report.pdf": ok("pdf") });
  const queries: string[] = [];
  const handler = vi.mocked(fetch).getMockImplementation()!;
  vi.mocked(fetch).mockImplementation(async (input, init) => {
    const url = new URL((input as Request).url);
    const response = await handler(input, init);
    if (url.pathname !== "/api/finance/report.pdf") return response;
    queries.push(url.search);
    return new Response("%PDF-1.4", { headers: { "Content-Type": "application/pdf" } });
  });
  const create = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:report");
  const revoke = vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
  let downloaded: HTMLAnchorElement | undefined;
  const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) { downloaded = this; });
  window.history.replaceState(null, "", "/caja/informe"); render(<App />);
  await screen.findByRole("region", { name: "Saldos" });
  chooseRange("2026-03-01", "2026-11-30");
  fireEvent.click(screen.getByRole("button", { name: "Descargar PDF" }));
  await waitFor(() => expect(sentTo(sent, "GET /finance/report.pdf")).toHaveLength(1));
  expect(queries).toContain("?from=2026-03-01&to=2026-11-30");
  await waitFor(() => expect(click).toHaveBeenCalled());
  expect(create).toHaveBeenCalledWith(expect.objectContaining({ type: "application/pdf" }));
  const blob = create.mock.calls[0]?.[0] as Blob;
  const contents = await new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(reader.error);
    reader.readAsText(blob);
  });
  expect(contents).toBe("%PDF-1.4");
  expect(downloaded?.getAttribute("href")).toBe("blob:report");
  expect(downloaded?.download).toBe("informe-de-caja-2026-03-01-a-2026-11-30.pdf");
  expect(revoke).toHaveBeenCalledWith("blob:report");
  create.mockRestore(); revoke.mockRestore(); click.mockRestore();
});

test("R3 an unavailable PDF shows the localized error and focuses it", async () => {
  mockApi({ "GET /auth/me": ok(me()), "GET /finance/report": ok(report), "GET /finance/report.pdf": fail(503, "pdf_unavailable") });
  window.history.replaceState(null, "", "/caja/informe"); render(<App />);
  await screen.findByRole("region", { name: "Saldos" });
  fireEvent.click(screen.getByRole("button", { name: "Descargar PDF" }));
  const message = await screen.findByText("No pudimos generar el PDF. Prob\u00e1 de nuevo en unos minutos.");
  expect(message.closest("[aria-live]")).toBeTruthy();
  await waitFor(() => expect(document.activeElement).toBe(message.closest("[aria-live]")));
});

test("R4 and R6 filters fund report, CSV and PDF by selected Event and renders exact eventTotals", async () => {
  const taggedSale = { ...sale, eventId: "ev1", eventTitle: "Peña de Primavera" };
  const eventReport = {
    from: "2026-03-01",
    to: "2026-11-30",
    eventId: "ev1",
    eventTitle: "Peña de Primavera",
    openingCents: 0,
    closingCents: 9007199254740993,
    incomeCents: 9007199254740995,
    expenseCents: -2,
    netCents: 9007199254740993,
    totals: [{ categoryId: "c1", name: "Ventas", direction: "income", totalCents: 9007199254740995 }],
    eventTotals: [{ eventId: "ev1", eventTitle: "Peña de Primavera", incomeCents: 9007199254740995, expenseCents: -2, netCents: 9007199254740993 }],
    entries: [taggedSale],
  };
  const sent = mockApi({
    "GET /auth/me": ok(me()),
    "GET /finance/events": ok([{ id: "ev1", schoolYearId: "sy1", title: "Peña de Primavera", startsOn: "2026-10-01", endsOn: "2026-10-01" }]),
    "GET /finance/report": ok(report),
    "GET /finance/report.pdf": ok("pdf"),
  });
  const queries: string[] = [];
  const handler = vi.mocked(fetch).getMockImplementation()!;
  vi.mocked(fetch).mockImplementation(async (input, init) => {
    const req = input as Request;
    const url = new URL(req.url);
    if (url.pathname === "/api/finance/report" && url.searchParams.get("eventId") === "ev1") {
      queries.push(url.search);
      return new Response(
        '{"from":"2026-03-01","to":"2026-11-30","eventId":"ev1","eventTitle":"Peña de Primavera","openingCents":0,"closingCents":9007199254740993,"incomeCents":9007199254740995,"expenseCents":-2,"netCents":9007199254740993,"totals":[{"categoryId":"c1","name":"Ventas","direction":"income","totalCents":9007199254740995}],"eventTotals":[{"eventId":"ev1","eventTitle":"Peña de Primavera","incomeCents":9007199254740995,"expenseCents":-2,"netCents":9007199254740993}],"entries":[{"id":"e1","categoryId":"c1","direction":"income","date":"2026-03-10","amountCents":200000,"description":"Venta de tortas","recordedBy":"Ana Ficticia","recordedAt":"2026-03-10T12:00:00Z","hasReceipt":false,"eventId":"ev1","eventTitle":"Peña de Primavera"}]}',
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    }
    const resp = await handler(input, init);
    if (url.pathname === "/api/finance/report.pdf") queries.push(url.search);
    return resp;
  });

  window.history.replaceState(null, "", "/caja/informe");
  render(<App />);
  const eventSelect = await screen.findByLabelText("Evento");
  await waitFor(() => expect(within(eventSelect).getByRole("option", { name: "Peña de Primavera" })).toBeTruthy());

  fireEvent.change(eventSelect, { target: { value: "ev1" } });
  chooseRange("2026-03-01", "2026-11-30");

  await waitFor(() => expect(queries).toContain("?from=2026-03-01&to=2026-11-30&eventId=ev1"));
  const summary = await screen.findByRole("region", { name: "Saldos" });
  expect(summary.textContent).toContain("Peña de Primavera");
  expect(within(summary).getByText("Saldo neto").nextElementSibling?.textContent).toBe("$ 90.071.992.547.409,93");
  const eventSection = screen.getByRole("region", { name: "Totales por evento" });
  expect(eventSection.textContent).toContain("$ 90.071.992.547.409,95");
  expect(screen.getByRole("link", { name: "Descargar CSV" }).getAttribute("href")).toBe("/api/finance/report.csv?from=2026-03-01&to=2026-11-30&eventId=ev1");
  expect(eventReport.netCents).toBe(9007199254740993);
  expect(sent.length).toBeGreaterThan(0);
});

test("R4 unknown or hidden Event filter shows accessible not_found error", async () => {
  mockApi({
    "GET /auth/me": ok(me()),
    "GET /finance/events": ok([{ id: "ev-hidden", schoolYearId: "sy1", title: "Oculto", startsOn: "2026-10-01", endsOn: "2026-10-01" }]),
    "GET /finance/report": [ok(report), fail(404, "not_found")],
  });
  window.history.replaceState(null, "", "/caja/informe");
  render(<App />);
  const eventSelect = await screen.findByLabelText("Evento");
  await waitFor(() => expect(within(eventSelect).getByRole("option", { name: "Oculto" })).toBeTruthy());

  fireEvent.change(eventSelect, { target: { value: "ev-hidden" } });
  chooseRange("2026-03-01", "2026-11-30");
  const message = await screen.findByText("No encontramos lo que buscabas.");
  expect(message.closest("[aria-live]")).toBeTruthy();
});
