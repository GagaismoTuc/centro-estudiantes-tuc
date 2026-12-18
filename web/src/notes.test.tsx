import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import { App } from "./App.tsx";
import { fail, me, mockApi, ok, sentTo, type Reply } from "./test/api.ts";

const officer = me({ role: "student", roles: ["student", "officer"], mfa: "satisfied" });
const catalog = {
  templates: [
    { id: "solicitud", name: "Solicitud", systemFields: ["destinatario", "asunto"], freeFields: [] },
    { id: "invitacion", name: "Invitación", systemFields: ["destinatario", "asunto"], freeFields: [] },
    { id: "informe", name: "Informe", systemFields: ["destinatario", "asunto"], freeFields: [] },
  ],
};
const note = {
  id: "n1", number: 12, year: 2026, issuedOn: "2026-11-28", issuedBy: "u1",
  templateId: "invitacion", recipient: "Dirección", subject: "Feria de ciencias",
};

function openNotes(routes: Record<string, Reply | Reply[]> = {}, path = "/notas") {
  const sent = mockApi({
    "GET /auth/me": ok(officer),
    "GET /notes/templates": ok(catalog),
    "GET /notes": ok({ notes: [] }),
    ...routes,
  });
  window.history.replaceState(null, "", path);
  render(<App />);
  return sent;
}

function fill(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

function submit() {
  fireEvent.click(screen.getByRole("button", { name: "Emitir nota" }));
}

test("catalog failure focuses the announced error", async () => {
  openNotes({ "GET /notes/templates": fail(500, "internal") });
  const error = await screen.findByText(/Algo salió mal/);
  expect(document.activeElement).toBe(error.closest('[aria-live="polite"]'));
});

test("a student cannot open Notes directly or fetch the catalog", async () => {
  const sent = openNotes({ "GET /auth/me": ok(me()) });
  await screen.findByRole("heading", { name: "¡Hola!" });
  expect(window.location.pathname).toBe("/");
  expect(screen.queryByText("Notas")).toBeNull();
  expect(sentTo(sent, "GET /notes/templates")).toHaveLength(0);
  expect(sent.filter(({ path }) => path.startsWith("/notes"))).toEqual([]);
});

test.each([
  ["non-member", me({ role: null, tenantId: null, tenantName: null })],
  ["commission member", me({ mfa: "satisfied" })],
] as const)("%s cannot enter Notes or send Note requests", async (_, user) => {
  const sent = openNotes({
    "GET /auth/me": ok(user),
    "GET /electoral-commission": ok({ isMember: true }),
  });
  await screen.findByRole("heading", { name: "¡Hola!" });
  if (user.role) await screen.findByRole("link", { name: "Centro de estudiantes" });
  expect(window.location.pathname).toBe("/");
  expect(screen.queryByText("Notas")).toBeNull();
  expect(sent.filter(({ path }) => path.startsWith("/notes"))).toEqual([]);
});

test("an admin who is also an Officer can still issue and see the register", async () => {
  openNotes({
    "GET /auth/me": ok(me({ role: "school_admin", roles: ["school_admin", "officer"], mfa: "satisfied" })),
  });
  await screen.findByText("Todavía no se emitieron notas.");
  expect(await screen.findByRole("button", { name: "Emitir nota" })).toBeTruthy();
});

test("an expired second factor on the register sends a reader back to verification", async () => {
  const sent = openNotes({
    "GET /auth/me": [ok(me({ role: "veedor", mfa: "satisfied" })), ok(me({ role: "veedor", mfa: "pending" }))],
    "GET /notes": fail(403, "mfa_required"),
  });
  await screen.findByRole("heading", { name: /Verificá que sos vos/ });
  expect(sentTo(sent, "GET /notes")).toHaveLength(1);
  expect(sentTo(sent, "GET /notes/templates")).toHaveLength(0);
  expect(screen.queryByText("Registro de notas")).toBeNull();
});

const previous = {
  ...note, id: "n0", year: 2025, issuedOn: "2025-01-01",
  issuedBy: "00000000-0000-4000-8000-000000000017", recipient: "Biblioteca", subject: "Encuentro",
};

test.each(["forbidden", "mfa_required"] as const)("a %s download hides private rows even if session reload fails", async (code) => {
  const sent = openNotes({
    "GET /auth/me": [ok(me({ role: "veedor", mfa: "satisfied" })), fail(503, "unavailable")],
    "GET /notes": ok({ notes: [previous] }),
    "GET /notes/n0/docx": fail(403, code),
  });
  fireEvent.click(await screen.findByRole("button", { name: "Descargar DOCX de la nota 12/2025" }));
  if (code === "forbidden") {
    const error = await screen.findByText("No tenés permiso para hacer esto.");
    expect(document.activeElement).toBe(error.closest('[aria-live="polite"]'));
  } else {
    await screen.findByRole("heading", { name: "No pudimos cargar la página" });
  }
  await waitFor(() => expect(sentTo(sent, "GET /auth/me")).toHaveLength(2));
  expect(screen.queryByText(previous.subject)).toBeNull();
  expect(screen.queryByRole("button", { name: /Descargar DOCX/ })).toBeNull();
  expect(sentTo(sent, "GET /notes/templates")).toHaveLength(0);
});

test("the Officer register lists each Board's notes with civil dates beside issuance", async () => {
  openNotes({ "GET /notes": ok({ notes: [note, previous] }) });
  await screen.findByLabelText("Destinatario");
  const register = within(screen.getByRole("region", { name: "Registro de notas" }));
  await register.findByText(previous.subject);
  const rows = register.getAllByRole("listitem");
  expect(rows).toHaveLength(2);
  for (const [i, item, date] of [[0, note, "28/11/2026"], [1, previous, "01/01/2025"]] as const) {
    const row = within(rows[i]!);
    expect(row.getByRole("heading", { name: `N° 12/${item.year}` })).toBeTruthy();
    expect(row.getByText(date).getAttribute("datetime")).toBe(item.issuedOn);
    for (const value of [item.recipient, item.subject, item.issuedBy]) expect(row.getByText(value)).toBeTruthy();
    expect(row.getByRole("button", { name: `Descargar DOCX de la nota 12/${item.year}` })).toBeTruthy();
  }
});

test.each(["school_admin", "veedor"] as const)("%s opens read-only Notes and retries a previous Board download", async (role) => {
  const sent = openNotes({
    "GET /auth/me": ok(me({ role, mfa: "satisfied" })),
    "GET /notes": ok({ notes: [note, previous] }),
    "GET /notes/n0/docx": [fail(500, "internal"), ok("stored")],
  }, "/");
  const nav = await screen.findByRole("navigation", { name: "Principal" });
  const link = within(nav).getByRole("link", { name: "Notas" });
  expect(link.getAttribute("href")).toBe("/notas");
  const card = within(screen.getByRole("main")).getByRole("link", { name: /Notas/ });
  expect(card.getAttribute("href")).toBe("/notas");
  expect(card.textContent).not.toContain("Prepará");
  fireEvent.click(role === "veedor" ? link : card);
  const download = await screen.findByRole("button", { name: "Descargar DOCX de la nota 12/2025" });
  expect(screen.getByRole("heading", { name: "Registro de notas" })).toBeTruthy();
  expect(screen.queryByText("Nueva nota")).toBeNull();
  expect(screen.queryByLabelText("Plantilla")).toBeNull();
  expect(screen.queryByRole("button", { name: /Emitir/ })).toBeNull();
  fireEvent.click(download);
  const error = await screen.findByText(/Algo salió mal/);
  expect(document.activeElement).toBe(error.closest('[aria-live="polite"]'));
  const create = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:old");
  const revoke = vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
  const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
  try {
    fireEvent.click(download);
    await waitFor(() => expect(click).toHaveBeenCalledTimes(1));
    expect(click.mock.contexts[0]).toMatchObject({ download: "nota-12-2025.docx", href: "blob:old" });
    expect(revoke).toHaveBeenCalledWith("blob:old");
    expect(screen.queryByText(/Algo salió mal/)).toBeNull();
    expect(sent.filter(({ path }) => path.startsWith("/notes")).map(({ method, path }) => method + " " + path))
      .toEqual(["GET /notes", "GET /notes/n0/docx", "GET /notes/n0/docx"]);
  } finally {
    click.mockRestore();
    revoke.mockRestore();
    create.mockRestore();
  }
});

test("denied issue and failed refresh hide previously loaded rows", async () => {
  const sent = openNotes({
    "GET /auth/me": [ok(officer), fail(503, "unavailable")],
    "GET /notes": ok({ notes: [previous] }),
    "POST /notes": fail(403, "forbidden"),
  });
  await screen.findByText(previous.subject);
  await screen.findByLabelText("Destinatario");
  fill("Destinatario", "Demo");
  fill("Asunto", "Pedido");
  submit();
  await waitFor(() => expect(sentTo(sent, "GET /auth/me")).toHaveLength(2));
  expect(sentTo(sent, "POST /notes")).toHaveLength(1);
  await waitFor(() => expect(screen.queryByText(previous.subject)).toBeNull());
  expect(screen.queryByRole("button", { name: /Descargar DOCX/ })).toBeNull();
});

test("secondary reader survives 404 then loses access", async () => {
  const sent = openNotes({
    "GET /auth/me": [
      ok(me({ roles: ["student", "school_admin"], mfa: "satisfied" })),
      ok(me()),
    ],
    "GET /notes": ok({ notes: [previous] }),
    "GET /notes/n0/docx": [fail(404, "not_found"), fail(403, "forbidden")],
  });
  const btn = await screen.findByRole("button", { name: /Descargar DOCX/ });
  fireEvent.click(btn);
  await waitFor(() => expect(btn.hasAttribute("disabled")).toBe(false));
  expect(screen.getByText(previous.subject)).toBeTruthy();
  fireEvent.click(btn);
  await screen.findByText("¡Hola!");
  expect(screen.queryByText(previous.subject)).toBeNull();
  expect(sentTo(sent, "GET /notes/templates")).toHaveLength(0);
});

test("enrollment blocks direct Notes route", async () => {
  const sent = openNotes({
    "GET /auth/me": ok({ ...officer, mfa: "enrollment_required" }),
  });
  await waitFor(() => expect(location.pathname).toBe("/seguridad/activar"));
  expect(sent.filter(({ path }) => path.startsWith("/notes"))).toEqual([]);
});

test("a secondary reading role still sees the empty register after losing Officer authority", async () => {
  const sent = openNotes({
    "GET /auth/me": [ok(officer), ok(me({ roles: ["student", "school_admin"], mfa: "satisfied" }))],
    "GET /notes/templates": fail(403, "forbidden"),
  });
  await screen.findByText("Todavía no se emitieron notas.");
  await waitFor(() => expect(sentTo(sent, "GET /auth/me")).toHaveLength(2));
  await waitFor(() => expect(screen.queryByText(/Cargando plantillas|Nueva nota|No tenés permiso/)).toBeNull());
  expect(screen.getByRole("heading", { name: "Registro de notas" })).toBeTruthy();
  expect(sentTo(sent, "GET /notes/templates")).toHaveLength(1);
  expect(sentTo(sent, "POST /notes")).toHaveLength(0);
});

test("a refused register reload removes a former Officer without another reading role", async () => {
  const sent = openNotes({
    "GET /auth/me": [ok(officer), ok(me())],
    "GET /notes": fail(403, "forbidden"),
  });
  await screen.findByRole("heading", { name: "¡Hola!" });
  expect(screen.queryByText("Notas")).toBeNull();
  expect(sentTo(sent, "GET /notes")).toHaveLength(1);
});

test("pending two-factor verification blocks all Note requests", async () => {
  const sent = openNotes({ "GET /auth/me": ok(me({ role: "veedor", mfa: "pending" })) });
  await screen.findByRole("heading", { name: /Verificá que sos vos/ });
  expect(sent.filter(({ path }) => path.startsWith("/notes"))).toEqual([]);
});

test("register failure focuses an announced message without blocking issuance", async () => {
  openNotes({ "GET /notes": fail(500, "internal") });
  const error = await screen.findByText(/Algo salió mal/);
  expect(document.activeElement).toBe(error.closest('[aria-live="polite"]'));
  expect(screen.queryByText("Todavía no se emitieron notas.")).toBeNull();
  expect(await screen.findByLabelText("Destinatario")).toBeTruthy();
});

test("an Officer opens Notes from Home, issues once and downloads the returned number", async () => {
  const sent = openNotes({
    "POST /notes": ok(note, 201),
    "GET /notes": [ok({ notes: [] }), ok({ notes: [note] })],
    "GET /notes/n1/docx": [fail(500, "internal"), ok("docx")],
  }, "/");
  const nav = await screen.findByRole("navigation", { name: "Principal" });
  expect(within(nav).getByRole("link", { name: "Notas" }).getAttribute("href")).toBe("/notas");
  fireEvent.click(within(screen.getByRole("main")).getByRole("link", { name: /Notas/ }));
  const select = await screen.findByRole("combobox", { name: "Plantilla" });
  expect(within(select).getAllByRole("option").map((item) => item.textContent)).toEqual(["Solicitud", "Invitación", "Informe"]);
  fireEvent.change(select, { target: { value: "invitacion" } });
  fill("Destinatario", note.recipient);
  fill("Asunto", note.subject);
  submit();
  await screen.findByText("Nota N° 12/2026");
  expect(sentTo(sent, "POST /notes")[0]?.body).toEqual({
    templateId: "invitacion", recipient: note.recipient, subject: note.subject,
  });
  const download = screen.getByRole("button", { name: "Descargar DOCX" });
  await screen.findByRole("button", { name: "Descargar DOCX de la nota 12/2026" });
  expect(document.activeElement).toBe(download);
  fireEvent.click(download);
  await waitFor(() => expect(document.activeElement?.closest('[aria-live="polite"]')?.textContent).toContain("Algo salió mal"));
  const create = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:note");
  const revoke = vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
  let filename = "";
  const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
    filename = this.download;
  });
  try {
    fireEvent.click(download);
    await waitFor(() => expect(filename).toBe("nota-12-2026.docx"));
    expect(revoke).toHaveBeenCalledWith("blob:note");
    expect(sentTo(sent, "GET /notes/n1/docx")).toHaveLength(2);
    expect(sentTo(sent, "POST /notes")).toHaveLength(1);
  } finally {
    create.mockRestore();
    revoke.mockRestore();
    click.mockRestore();
  }
});

const customTemplates = {
  templates: [
    { ...catalog.templates[0], freeFields: ["detalle"] },
    { ...catalog.templates[1], freeFields: ["recipient", "motivo"] },
  ],
};

test("free fields belong to the selected template and do not replace system values", async () => {
  const sent = openNotes({
    "GET /notes/templates": ok(customTemplates),
    "POST /notes": ok(note, 201),
  });
  const template = await screen.findByLabelText("Plantilla");
  fill("detalle", "Primera plantilla");
  fill("Destinatario", note.recipient);
  fill("Asunto", note.subject);
  fireEvent.change(template, { target: { value: "invitacion" } });
  expect(screen.queryByLabelText("detalle")).toBeNull();
  expect(screen.queryByLabelText("destinatario")).toBeNull();
  expect(screen.queryByLabelText("asunto")).toBeNull();
  expect(screen.getAllByText("Opcional · Máximo 2000 caracteres")).toHaveLength(2);
  const value = "😀".repeat(2000);
  fill("recipient", value);
  submit();
  await screen.findByText("Nota N° 12/2026");
  expect(sentTo(sent, "POST /notes").map(r => r.body)).toEqual([{
    templateId: "invitacion", recipient: note.recipient, subject: note.subject,
    freeFields: { recipient: value, motivo: "" },
  }]);
});

test.each(["local", "server"])("overlong free field is announced and focused (%s)", async source => {
  const sent = openNotes({
    "GET /notes/templates": ok(customTemplates),
    "POST /notes": { status: 400, body: { error: "field_too_long", field: "motivo" } },
  });
  fireEvent.change(await screen.findByLabelText("Plantilla"), { target: { value: "invitacion" } });
  fill("Destinatario", note.recipient);
  fill("Asunto", note.subject);
  const input = screen.getByLabelText("motivo");
  fill("motivo", source === "local" ? "😀".repeat(2001) : "Revisar");
  submit();
  const error = await screen.findByText("El campo no puede superar los 2000 caracteres.");
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(input.getAttribute("aria-describedby")).toContain(error.closest("[id]")?.id);
  expect(document.activeElement).toBe(input);
  expect(screen.getByText("Revisá los campos marcados.").closest("[aria-live]")).toBeTruthy();
  expect(sentTo(sent, "POST /notes")).toHaveLength(source === "local" ? 0 : 1);
});

test("a lost issuance response warns against a duplicate without resubmitting", async () => {
  const sent = openNotes({ "POST /notes": fail(503, "network") });
  await screen.findByLabelText("Destinatario");
  fill("Destinatario", "Dirección");
  fill("Asunto", "Pedido");
  submit();
  const warning = await screen.findByText(/La nota podría haberse emitido/);
  expect(document.activeElement).toBe(warning.closest("[aria-live]"));
  expect(sentTo(sent, "POST /notes")).toHaveLength(1);
});

test("required fields announce errors and focus the first invalid field without issuing", async () => {
  const sent = openNotes();
  const recipient = await screen.findByLabelText("Destinatario");
  const subject = screen.getByLabelText("Asunto");
  expect(screen.getAllByText("Obligatorio · Máximo 200 caracteres")).toHaveLength(2);
  submit();
  expect(document.activeElement).toBe(recipient);
  for (const field of [recipient, subject]) {
    expect(field.getAttribute("aria-required")).toBe("true");
    expect(field.getAttribute("aria-invalid")).toBe("true");
    expect(field.getAttribute("aria-describedby")).toContain(field.id + "-error");
  }
  expect(screen.getByText("Revisá los campos marcados.").closest("[aria-live]")).toBeTruthy();
  fill("Destinatario", "A".repeat(200) + " ");
  fill("Asunto", "😀".repeat(201));
  submit();
  expect(screen.getByText("El destinatario no puede superar los 200 caracteres.")).toBeTruthy();
  expect(screen.getByText("El asunto no puede superar los 200 caracteres.")).toBeTruthy();
  fill("Destinatario", "😀".repeat(200));
  submit();
  expect(recipient.hasAttribute("aria-invalid")).toBe(false);
  expect(document.activeElement).toBe(subject);
  expect(sentTo(sent, "POST /notes")).toHaveLength(0);
});

test.each([
  ["recipient_required", "Destinatario", "Escribí el destinatario."],
  ["recipient_too_long", "Destinatario", "El destinatario no puede superar los 200 caracteres."],
  ["subject_required", "Asunto", "Escribí el asunto."],
  ["subject_too_long", "Asunto", "El asunto no puede superar los 200 caracteres."],
] as const)("server error %s is announced and focused inline", async (code, label, message) => {
  const sent = openNotes({ "POST /notes": fail(422, code) });
  await screen.findByLabelText("Destinatario");
  fill("Destinatario", "😀".repeat(200));
  fill("Asunto", "B");
  submit();
  const input = screen.getByLabelText(label);
  await waitFor(() => expect(input.getAttribute("aria-invalid")).toBe("true"));
  expect(document.activeElement).toBe(input);
  expect(input.getAttribute("aria-describedby")).toContain(input.id + "-error");
  expect(document.getElementById(input.id + "-error")?.textContent).toContain(message);
  expect(screen.getByText("Revisá los campos marcados.").closest("[aria-live]")).toBeTruthy();
  expect(sentTo(sent, "POST /notes")).toHaveLength(1);
});
