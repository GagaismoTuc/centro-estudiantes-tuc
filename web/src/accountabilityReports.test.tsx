import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "./App.tsx";
import { fail, me, mockApi, ok, renderStrict, sentTo, settle } from "./test/api.ts";

afterEach(() => vi.useRealTimers());

const published = { id: "r1", from: "2025-03-01", to: "2025-11-30", term: "Gestión 2025", publicVisible: false, publishedBy: "Dario Ficticio", publishedAt: "2026-03-02T15:00:00Z" };
const fundReport = {
  from: "2026-03-01", to: "2026-11-30",
  openingCents: 100000, closingCents: 130000, incomeCents: 50000, expenseCents: -20000,
  totals: [], entries: [{ id: "e1" }, { id: "e2" }],
};
const copy = {
  id: "r2", from: "2026-03-01", to: "2026-11-30", term: "Gestión 2026", publicVisible: false, publishedBy: "Ana Ficticia", publishedAt: "2026-11-30T15:00:00Z",
  openingCents: 100000, closingCents: 130000,
  totals: [{ categoryId: "c1", name: "Ventas", direction: "income", totalCents: 50000 }],
  dues: [{ dueId: "d1", name: "Cuota de noviembre", dueDate: "2026-11-15", amountCents: 200000, paidCount: 312, totalCount: 470 }],
  entries: [{ id: "e1", date: "2026-03-01", direction: "income", categoryId: "c1", category: "Ventas", description: "Kiosco de marzo", amountCents: 50000, recordedBy: "Ana Ficticia", reversed: false }],
};
const officer = me({ role: "officer", mfa: "satisfied" });

const settings = "GET /school-portal-settings";
const schoolPut = "PUT /school-portal-settings";
const reportPut = "PUT /finance/accountability-reports/r1/visibility";
const reportLabel = /Compartir rendición: Gestión 2025/;
const schoolLabel = "Habilitar rendiciones en el portal";

test("R4 R5 confirms each public opt-in and keeps the report selection independent of the school", async () => {
  const sent = mockApi({
    "GET /auth/me": ok(officer),
    "GET /finance/accountability-reports": ok([published]),
    [settings]: ok({ publicAccountabilityEnabled: false }),
    [schoolPut]: [ok({ publicAccountabilityEnabled: true }), ok({ publicAccountabilityEnabled: false })],
    [reportPut]: [ok({ publicVisible: true }), ok({ publicVisible: false })],
  });
  open();
  const school = await screen.findByRole("button", { name: schoolLabel, pressed: false });
  const report = await screen.findByRole("button", { name: reportLabel, pressed: false });
  fireEvent.click(report);
  fireEvent.click(within(screen.getByRole("dialog")).getByText("Cancelar"));
  await waitFor(() => expect(document.activeElement).toBe(report));
  expect(sentTo(sent, reportPut)).toHaveLength(0);
  for (const [button, route] of [[report, reportPut], [school, schoolPut]] as const) {
    fireEvent.click(button);
    const dialog = within(screen.getByRole("dialog"));
    expect(dialog.getByText(/Cualquier persona/)).toBeTruthy();
    expect(sentTo(sent, route)).toHaveLength(0);
    fireEvent.click(dialog.getByRole("button", { name: "Confirmar" }));
    await waitFor(() => expect(button.getAttribute("aria-pressed")).toBe("true"));
    expect(document.activeElement).toBe(button);
  }
  fireEvent.click(school);
  await waitFor(() => expect(school.getAttribute("aria-pressed")).toBe("false"));
  expect(report.getAttribute("aria-pressed")).toBe("true");
  fireEvent.click(report);
  await waitFor(() => expect(report.getAttribute("aria-pressed")).toBe("false"));
  expect(sentTo(sent, schoolPut).map(s => s.body)).toEqual([{ publicAccountabilityEnabled: true }, { publicAccountabilityEnabled: false }]);
  expect(sentTo(sent, reportPut).map(s => s.body)).toEqual([{ publicVisible: true }, { publicVisible: false }]);
});

test("R4 a late identical Officer session keeps the school switch on first load", async () => {
  const sent = mockApi({
    "GET /auth/me": ok(officer),
    "GET /finance/accountability-reports": ok([]),
    [settings]: ok({ publicAccountabilityEnabled: false }),
  });
  const respond = vi.mocked(fetch).getMockImplementation()!;
  let release!: () => void;
  const second = new Promise<void>(resolve => { release = resolve; });
  let sessions = 0;
  vi.mocked(fetch).mockImplementation(async (input, init) => {
    if ((input as Request).url.endsWith("/auth/me") && ++sessions === 2) await second;
    return respond(input, init);
  });
  window.history.replaceState(null, "", "/caja/rendiciones");
  renderStrict(<App />);
  await screen.findByRole("button", { name: schoolLabel, pressed: false });
  await act(async () => { release(); });
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
  expect(screen.getByText("Todavía no se publicó ninguna rendición.")).toBeTruthy();
  expect(screen.getByRole("button", { name: schoolLabel, pressed: false })).toBeTruthy();
  expect(sentTo(sent, schoolPut)).toHaveLength(0);
});

test("R4 a no-Board admin with MFA sees reports without visibility or publication controls", async () => {
  const sent = mockApi({
    "GET /auth/me": ok(me({ role: "school_admin", mfa: "satisfied" })),
    "GET /finance/accountability-reports": ok([published]),
    [settings]: ok({ publicAccountabilityEnabled: true }),
  });
  open();
  await screen.findByText("Gestión 2025");
  expect(screen.queryByRole("region", { name: "Publicar una rendición" })).toBeNull();
  expect(screen.queryByRole("button", { name: schoolLabel })).toBeNull();
  expect(screen.queryByRole("button", { name: reportLabel })).toBeNull();
  for (const route of [settings, schoolPut, reportPut]) expect(sentTo(sent, route)).toHaveLength(0);
});

test.each([
  ["admin", ok(me({ role: "school_admin", mfa: "satisfied" }))],
  ["unavailable", fail(503, "internal")],
] as const)("R4 revokes both controls after denied sharing and a session refresh: %s", async (_, next) => {
  const sent = mockApi({
    "GET /auth/me": [ok(officer), next],
    "GET /finance/accountability-reports": ok([published]),
    [settings]: ok({ publicAccountabilityEnabled: true }),
    [reportPut]: fail(403, "forbidden"),
  });
  open();
  fireEvent.click(await screen.findByRole("button", { name: reportLabel }));
  expect(sentTo(sent, reportPut)).toHaveLength(0);
  fireEvent.click(within(screen.getByRole("dialog")).getByText("Confirmar"));
  await screen.findByText(/No pudimos confirmar/);
  await settle();
  expect(sentTo(sent, reportPut).map(x => x.body)).toEqual([{ publicVisible: true }]);
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
  expect(screen.queryByRole("button", { name: schoolLabel })).toBeNull();
  expect(screen.queryByRole("button", { name: reportLabel })).toBeNull();
});

test("R4 Officer without satisfied MFA cannot request visibility settings", async () => {
  const sent = mockApi({
    "GET /auth/me": ok(me({ role: "officer", mfa: "not_required" })),
    "GET /finance/accountability-reports": ok([published]),
  });
  open();
  await screen.findByText(/Dario Ficticio/);
  expect(sentTo(sent, settings)).toHaveLength(0);
});

test("R4 a failed Officer PUT keeps the confirmed value and focuses the error", async () => {
  mockApi({
    "GET /auth/me": ok(officer),
    "GET /finance/accountability-reports": ok([{ ...published, publicVisible: true }]),
    [settings]: ok({ publicAccountabilityEnabled: true }),
    [reportPut]: fail(500, "server_error"),
  });
  open();
  const report = await screen.findByRole("button", { name: reportLabel, pressed: true });
  fireEvent.click(report);
  const message = await screen.findByText(/No pudimos confirmar el cambio/);
  await waitFor(() => expect(document.activeElement).toBe(message.closest("[aria-live]")));
  expect(report.getAttribute("aria-pressed")).toBe("true");
});

test("R4 a denied settings read grants no controls to an Officer", async () => {
  const sent = mockApi({
    "GET /auth/me": ok(officer),
    "GET /finance/accountability-reports": ok([published]),
    [settings]: fail(403, "forbidden"),
  });
  open();
  await screen.findByText("Gestión 2025");
  await waitFor(() => expect(sentTo(sent, "GET /auth/me")).toHaveLength(2));
  expect(screen.queryByRole("button", { name: schoolLabel })).toBeNull();
  expect(screen.queryByRole("button", { name: reportLabel })).toBeNull();
});

test.each(["mfa_required", "forbidden"])("R4 a visibility PUT rejected with %s refreshes authority once", async code => {
  const sent = mockApi({
    "GET /auth/me": [ok(officer), ok(code === "mfa_required" ? { ...officer, mfa: "pending" } : me())],
    "GET /finance/accountability-reports": ok([published]),
    [settings]: ok({ publicAccountabilityEnabled: true }),
    [schoolPut]: fail(403, code),
  });
  open();
  fireEvent.click(await screen.findByRole("button", { name: schoolLabel, pressed: true }));
  await waitFor(() => expect(screen.queryByRole("button", { name: schoolLabel })).toBeNull());
  expect(sentTo(sent, schoolPut).map(s => s.body)).toEqual([{ publicAccountabilityEnabled: false }]);
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
  if (code === "mfa_required") await waitFor(() => expect(window.location.pathname).toBe("/seguridad/verificar"));
  else {
    const error = await screen.findByText(/No pudimos confirmar el cambio/);
    await waitFor(() => expect(document.activeElement).toBe(error.closest("[aria-live]")));
    expect(screen.queryByRole("button", { name: reportLabel })).toBeNull();
  }
});

function open() {
  window.history.replaceState(null, "", "/caja/rendiciones");
  render(<App />);
}

/** Pins Argentina's today, so «Hasta» 30/11/2026 is not in the future. */
function today(instant = "2026-11-30T15:00:00Z") {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(instant));
}

/** Publicar in the preview, then the confirmation's own Publicar. */
async function publishConfirmed() {
  fireEvent.click(within(await screen.findByRole("region", { name: "Vista previa" })).getByRole("button", { name: "Publicar" }));
  fireEvent.click(within(await screen.findByRole("dialog", { name: "Publicar la rendición" })).getByRole("button", { name: "Publicar" }));
}

function fillAndPreview(term: string, from: string, to: string) {
  fireEvent.change(screen.getByLabelText(/^Gestión/), { target: { value: term } });
  fireEvent.change(screen.getByLabelText("Desde"), { target: { value: from } });
  fireEvent.change(screen.getByLabelText("Hasta"), { target: { value: to } });
  fireEvent.click(screen.getByRole("button", { name: "Vista previa" }));
}

test("R9 lists the published reports with period, Gestión and who published, and opens one with its CSV and its paid count up to the end", async () => {
  const sent = mockApi({ "GET /auth/me": ok(me()), "GET /finance/accountability-reports": ok([published]), "GET /finance/accountability-reports/r1": ok({ ...copy, ...published }) });
  open();
  const list = await screen.findByRole("region", { name: "Rendiciones publicadas" });
  const item = (await within(list).findByText("Gestión 2025")).closest("li")!;
  expect(item.textContent).toContain("Del 01/03/2025 al 30/11/2025");
  expect(item.textContent).toContain("Publicada por Dario Ficticio");
  expect(sentTo(sent, settings)).toHaveLength(0);
  expect(screen.queryByRole("button", { name: schoolLabel })).toBeNull();
  expect(screen.queryByRole("button", { name: reportLabel })).toBeNull();
  expect(within(item).getByRole("link", { name: "Descargar CSV" }).getAttribute("href")).toBe("/api/finance/accountability-reports/r1.csv");
  expect(screen.queryByRole("region", { name: "Publicar una rendición" })).toBeNull();

  fireEvent.click(within(item).getByRole("button", { name: "Ver" }));
  const view = await screen.findByRole("region", { name: "Gestión 2025" });
  expect(within(view).getByText("Cuota de noviembre").nextElementSibling?.textContent).toBe("312 de 470 pagaron al 30/11/2025");
  expect(within(view).getByText("Saldo final").nextElementSibling?.textContent).toBe("$ 1.300,00");
  expect(within(view).getByText("Kiosco de marzo")).toBeTruthy();
});

test("R9 an Officer previews the period with the notice before publishing it", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-11-30T15:00:00Z"));
  const sent = mockApi({
    "GET /auth/me": ok(officer), [settings]: ok({ publicAccountabilityEnabled: false }),
    "GET /finance/accountability-reports": [ok([]), ok([copy])],
    "GET /finance/report": ok(fundReport),
    "POST /finance/accountability-reports": ok(copy, 201),
  });
  open();
  await screen.findByRole("region", { name: "Publicar una rendición" });
  expect(screen.queryByText("Una vez publicada no se puede cambiar.")).toBeNull();
  fillAndPreview("  Gestión 2026 ", "2026-03-01", "2026-11-30");
  const preview = await screen.findByRole("region", { name: "Vista previa" });
  expect(within(preview).getByText("Una vez publicada no se puede cambiar.")).toBeTruthy();
  expect(within(preview).getByText("Saldo final").nextElementSibling?.textContent).toBe("$ 1.300,00");
  expect(preview.textContent).toContain("Gestión 2026 — Del 01/03/2026 al 30/11/2026");
  expect(sentTo(sent, "POST /finance/accountability-reports")).toHaveLength(0);

  await publishConfirmed();
  await screen.findByText("Rendición publicada.");
  expect(sentTo(sent, "POST /finance/accountability-reports").map((s) => s.body)).toEqual([{ from: "2026-03-01", to: "2026-11-30", term: "Gestión 2026" }]);
  const list = screen.getByRole("region", { name: "Rendiciones publicadas" });
  expect((await within(list).findByText("Gestión 2026")).closest("li")!.textContent).toContain("Publicada por Ana Ficticia");
  expect(screen.queryByRole("region", { name: "Vista previa" })).toBeNull();
});

test("R9 editing the form after the preview discards it", async () => {
  today();
  mockApi({ "GET /auth/me": ok(officer), [settings]: ok({ publicAccountabilityEnabled: false }), "GET /finance/accountability-reports": ok([]), "GET /finance/report": ok(fundReport) });
  open();
  await screen.findByRole("region", { name: "Publicar una rendición" });
  fillAndPreview("Gestión 2026", "2026-03-01", "2026-11-30");
  await screen.findByRole("region", { name: "Vista previa" });
  fireEvent.change(screen.getByLabelText("Desde"), { target: { value: "2026-04-01" } });
  expect(screen.queryByRole("region", { name: "Vista previa" })).toBeNull();
});

test("R5 Publicar is disabled while sending, so a double click publishes once", async () => {
  today();
  let release: (value: Response) => void = () => {};
  const sent = mockApi({ "GET /auth/me": ok(officer), [settings]: ok({ publicAccountabilityEnabled: false }), "GET /finance/accountability-reports": ok([]), "GET /finance/report": ok(fundReport) });
  const routed = vi.mocked(fetch).getMockImplementation()!;
  vi.mocked(fetch).mockImplementation(async (input, init) => {
    const request = input as Request;
    if (request.method !== "POST") return routed(input, init);
    sent.push({ method: "POST", path: new URL(request.url).pathname.replace(/^\/api/, ""), body: JSON.parse(await request.text()), contentType: null, href: "" });
    return new Promise<Response>((resolve) => { release = resolve; });
  });
  open();
  await screen.findByRole("region", { name: "Publicar una rendición" });
  fillAndPreview("Gestión 2026", "2026-03-01", "2026-11-30");
  const publish = within(await screen.findByRole("region", { name: "Vista previa" })).getByRole("button", { name: "Publicar" });
  await publishConfirmed();
  await waitFor(() => expect((publish as HTMLButtonElement).disabled).toBe(true));
  fireEvent.click(publish);
  expect(sentTo(sent, "POST /finance/accountability-reports")).toHaveLength(1);
  release(new Response(JSON.stringify(copy), { status: 201, headers: { "Content-Type": "application/json" } }));
  await screen.findByText("Rendición publicada.");
  expect(sentTo(sent, "POST /finance/accountability-reports")).toHaveLength(1);
});

test("R9 a blank Gestión is announced, marked and focused, and nothing is sent", async () => {
  const sent = mockApi({ "GET /auth/me": ok(officer), [settings]: ok({ publicAccountabilityEnabled: false }), "GET /finance/accountability-reports": ok([]) });
  open();
  await screen.findByRole("region", { name: "Publicar una rendición" });
  fillAndPreview("   ", "2026-03-01", "2026-11-30");
  const term = screen.getByLabelText(/^Gestión/);
  await waitFor(() => expect(document.activeElement).toBe(term));
  expect(term.getAttribute("aria-invalid")).toBe("true");
  expect(screen.getByText("Escribí la gestión, por ejemplo «Gestión 2026».")).toBeTruthy();
  expect(sentTo(sent, "GET /finance/report")).toHaveLength(0);
});

test("R9 a future end the server rejects is announced on Hasta", async () => {
  today();
  mockApi({
    "GET /auth/me": ok(officer), [settings]: ok({ publicAccountabilityEnabled: false }),
    "GET /finance/accountability-reports": ok([]),
    "GET /finance/report": ok(fundReport),
    "POST /finance/accountability-reports": fail(422, "future_date"),
  });
  open();
  await screen.findByRole("region", { name: "Publicar una rendición" });
  fillAndPreview("Gestión 2026", "2026-03-01", "2026-11-30");
  await publishConfirmed();
  await screen.findByText("La fecha no puede ser futura.");
  const to = screen.getByLabelText("Hasta");
  await waitFor(() => expect(document.activeElement).toBe(to));
  expect(to.getAttribute("aria-invalid")).toBe("true");
});

test("R2 the preview warns about a Rendición of the same Gestión and period, and Publicar stays allowed", async () => {
  today();
  const earlier = { id: "r3", from: "2026-03-01", to: "2026-11-30", term: "Gestión 2026", publicVisible: false, publishedBy: "Ana Ficticia", publishedAt: "2026-11-21T01:30:00Z" };
  const sent = mockApi({
    "GET /auth/me": ok(officer), [settings]: ok({ publicAccountabilityEnabled: false }),
    "GET /finance/accountability-reports": ok([published, earlier]),
    "GET /finance/report": [ok({ ...fundReport, from: "2026-04-01" }), ok(fundReport)],
    "POST /finance/accountability-reports": ok(copy, 201),
  });
  open();
  await screen.findByText("Del 01/03/2026 al 30/11/2026");
  const warning = "Ya hay una rendición de esta gestión y período, publicada el 20/11/2026 22:30.";
  fillAndPreview("Gestión 2026", "2026-04-01", "2026-11-30");
  await screen.findByRole("region", { name: "Vista previa" });
  expect(screen.queryByText(warning)).toBeNull();

  fillAndPreview("Gestión 2026", "2026-03-01", "2026-11-30");
  const preview = await screen.findByRole("region", { name: "Vista previa" });
  expect(within(preview).getByText(warning)).toBeTruthy();
  await publishConfirmed();
  await screen.findByText("Rendición publicada.");
  expect(sentTo(sent, "POST /finance/accountability-reports").map((s) => s.body)).toEqual([{ from: "2026-03-01", to: "2026-11-30", term: "Gestión 2026" }]);
});

test("R3 Publicar asks in a ConfirmDialog that repeats the notice; Cancelar publishes nothing", async () => {
  today();
  const sent = mockApi({
    "GET /auth/me": ok(officer), [settings]: ok({ publicAccountabilityEnabled: false }),
    "GET /finance/accountability-reports": ok([]),
    "GET /finance/report": ok(fundReport),
    "POST /finance/accountability-reports": ok(copy, 201),
  });
  open();
  await screen.findByRole("region", { name: "Publicar una rendición" });
  fillAndPreview("Gestión 2026", "2026-03-01", "2026-11-30");
  const publish = within(await screen.findByRole("region", { name: "Vista previa" })).getByRole("button", { name: "Publicar" });
  publish.focus();
  fireEvent.click(publish);
  let dialog = await screen.findByRole("dialog", { name: "Publicar la rendición" });
  expect(within(dialog).getByText("Una vez publicada no se puede cambiar.")).toBeTruthy();
  fireEvent.click(within(dialog).getByRole("button", { name: "Cancelar" }));
  expect(screen.queryByRole("dialog")).toBeNull();
  await waitFor(() => expect(document.activeElement).toBe(publish));
  expect(sentTo(sent, "POST /finance/accountability-reports")).toHaveLength(0);
  expect(screen.getByRole("region", { name: "Vista previa" })).toBeTruthy();

  fireEvent.click(publish);
  dialog = await screen.findByRole("dialog", { name: "Publicar la rendición" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Publicar" }));
  const message = (await screen.findByText("Rendición publicada.")).closest("[aria-live]");
  await waitFor(() => expect(document.activeElement).toBe(message));
  expect(sentTo(sent, "POST /finance/accountability-reports")).toHaveLength(1);
});

test("R4 a Hasta of tomorrow is a field error before asking for the preview", async () => {
  today("2026-11-20T15:00:00Z");
  const sent = mockApi({ "GET /auth/me": ok(officer), [settings]: ok({ publicAccountabilityEnabled: false }), "GET /finance/accountability-reports": ok([]), "GET /finance/report": ok(fundReport) });
  open();
  await screen.findByRole("region", { name: "Publicar una rendición" });
  fillAndPreview("Gestión 2026", "2026-03-01", "2026-11-21");
  const to = screen.getByLabelText("Hasta");
  await waitFor(() => expect(document.activeElement).toBe(to));
  expect(to.getAttribute("aria-invalid")).toBe("true");
  expect(document.getElementById(to.getAttribute("aria-describedby") ?? "")?.textContent).toBe("La fecha no puede ser futura.");
  expect(sentTo(sent, "GET /finance/report")).toHaveLength(0);
  expect(screen.queryByRole("region", { name: "Vista previa" })).toBeNull();

  fillAndPreview("Gestión 2026", "2026-03-01", "2026-11-20");
  await screen.findByRole("region", { name: "Vista previa" });
  expect(sentTo(sent, "GET /finance/report")).toHaveLength(1);
});

test("R4 downloading a published PDF reports converter failures", async () => {
  mockApi({ "GET /auth/me": ok(me()), "GET /finance/accountability-reports": ok([published]), "GET /finance/accountability-reports/r1": ok({ ...copy, ...published }), "GET /finance/accountability-reports/r1.pdf": fail(503, "pdf_unavailable") });
  open();
  fireEvent.click(await screen.findByRole("button", { name: "Ver" }));
  const view = await screen.findByRole("region", { name: "Gesti\u00f3n 2025" });
  fireEvent.click(within(view).getByRole("button", { name: "Descargar PDF" }));
  const message = await within(view).findByText("No pudimos generar el PDF. Prob\u00e1 de nuevo en unos minutos.");
  await waitFor(() => expect(document.activeElement).toBe(message.closest("[aria-live]")));
});


test("R1 downloads the PDF of the opened accountability report", async () => {
 const sent = mockApi({ "GET /auth/me": ok(me()), "GET /finance/accountability-reports": ok([published]), "GET /finance/accountability-reports/r1": ok({ ...copy, ...published }), "GET /finance/accountability-reports/r1.pdf": ok("pdf") });
 const handler = vi.mocked(fetch).getMockImplementation()!;
 vi.mocked(fetch).mockImplementation(async (input, init) => {
   const response = await handler(input, init);
   if (new URL((input as Request).url).pathname !== "/api/finance/accountability-reports/r1.pdf") return response;
   return new Response("%PDF-1.4", { headers: { "Content-Type": "application/pdf", "Content-Disposition": 'attachment; filename="rendicion-de-cuentas-gestion-2025-2025-03-01-a-2025-11-30.pdf"' } });
 });
 const create = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:report");
 const revoke = vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
 let downloaded: HTMLAnchorElement | undefined;
 const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) { downloaded = this; });
 open(); fireEvent.click(await screen.findByRole("button", { name: "Ver" }));
 const view = await screen.findByRole("region", { name: "Gesti\u00f3n 2025" });
 fireEvent.click(within(view).getByRole("button", { name: "Descargar PDF" }));
 await waitFor(() => expect(click).toHaveBeenCalled());
 expect(sentTo(sent, "GET /finance/accountability-reports/r1.pdf")).toHaveLength(1);
 expect(downloaded?.download).toBe("rendicion-de-cuentas-gestion-2025-2025-03-01-a-2025-11-30.pdf");
 expect(revoke).toHaveBeenCalledWith("blob:report");
 create.mockRestore(); revoke.mockRestore(); click.mockRestore();
});


test("switching reports clears the previous PDF error", async () => {
  mockApi({ "GET /auth/me": ok(me()), "GET /finance/accountability-reports": ok([published, copy]), "GET /finance/accountability-reports/r1": ok({ ...copy, ...published }), "GET /finance/accountability-reports/r2": ok(copy), "GET /finance/accountability-reports/r1.pdf": fail(503, "pdf_unavailable") });
  open();
  const list = await screen.findByRole("region", { name: "Rendiciones publicadas" });
  const items = await within(list).findAllByRole("listitem");
  fireEvent.click(within(items[0]!).getByRole("button", { name: "Ver" }));
  const first = await screen.findByRole("region", { name: "Gesti\u00f3n 2025" });
  fireEvent.click(within(first).getByRole("button", { name: "Descargar PDF" }));
  await within(first).findByText("No pudimos generar el PDF. Prob\u00e1 de nuevo en unos minutos.");
  fireEvent.click(within(items[1]!).getByRole("button", { name: "Ver" }));
  const second = await screen.findByRole("region", { name: "Gesti\u00f3n 2026" });
  expect(within(second).queryByText("No pudimos generar el PDF. Prob\u00e1 de nuevo en unos minutos.")).toBeNull();
});

test("R5 renders frozen per-Event breakdown when eventTotals is present", async () => {
  const withEvents = {
    ...copy,
    eventTotals: [
      { eventId: "ev1", eventTitle: "Peña de Primavera", incomeCents: 50000, expenseCents: -10000, netCents: 40000 },
    ],
  };
  mockApi({
    "GET /auth/me": ok(me()),
    "GET /finance/accountability-reports": ok([published]),
    "GET /finance/accountability-reports/r1": ok({ ...withEvents, ...published }),
  });
  open();
  fireEvent.click(await screen.findByRole("button", { name: "Ver" }));
  const view = await screen.findByRole("region", { name: "Gesti\u00f3n 2025" });
  const eventsList = within(view).getByRole("list", { name: "Totales por evento" });
  expect(eventsList.textContent).toContain("Peña de Primavera");
  expect(eventsList.textContent).toContain("$ 500,00");
  expect(eventsList.textContent).toContain("-$ 100,00");
  expect(eventsList.textContent).toContain("$ 400,00");
});
