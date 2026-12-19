import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { expect, onTestFinished, test, vi } from "vitest";
import { App } from "./App.tsx";
import { fail, me, mockApi, ok, sentTo, type Reply } from "./test/api.ts";

const officer = me({ role: "student", roles: ["student", "officer"], mfa: "satisfied" });
const catalog = {
  templates: [
    { id: "solicitud", name: "Solicitud", own: false, systemFields: ["destinatario", "asunto"], freeFields: [] },
    { id: "invitacion", name: "Invitación", own: false, systemFields: ["destinatario", "asunto"], freeFields: [] },
    { id: "informe", name: "Informe", own: false, systemFields: ["destinatario", "asunto"], freeFields: [] },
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
    "GET /notes/student-center-name": ok({ name: null }),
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

const ownTemplate = { id: "t1", name: "Membrete", own: true, systemFields: ["fecha"], freeFields: ["fehca"] };

async function chooseDocx(name = "Mi centro.docx") {
  // #173: Use the same File and FormData implementation as Request; Node serializes jsdom files as empty blobs.
  const { File: NodeFile } = await vi.importActual<{ File: typeof File }>("node:buffer");
  const form = await new Response(new URLSearchParams()).formData();
  vi.stubGlobal("FormData", form.constructor);
  onTestFinished(() => { vi.unstubAllGlobals(); });
  const input = screen.getByLabelText<HTMLInputElement>("Archivo DOCX");
  fireEvent.change(input, { target: { files: [new NodeFile(["example"], name)] } });
  return input;
}

test("R11 uploads an edited template name, shows both field groups and issues from it", async () => {
  const sent = openNotes({
    "POST /notes/templates": ok(ownTemplate, 201),
    "POST /notes": ok({ ...note, templateId: "t1" }, 201),
  });
  await screen.findByRole("button", { name: "Subir plantilla" });
  expect(screen.queryByText("Retirar plantilla")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Subir plantilla" }));
  await chooseDocx();
  expect(screen.getByLabelText<HTMLInputElement>("Nombre de la plantilla").value).toBe("Mi centro");
  fill("Nombre de la plantilla", "Membrete");
  fireEvent.click(screen.getByRole("button", { name: "Guardar plantilla" }));
  await screen.findByText("Campos del sistema: fecha");
  expect(screen.getByText("Campos libres: fehca")).toBeTruthy();
  const upload = sentTo(sent, "POST /notes/templates");
  expect(upload).toHaveLength(1);
  expect(upload[0]?.contentType).toMatch(/^multipart\/form-data; boundary=/);
  expect(upload[0]?.body).toContain("Membrete");
  expect(upload[0]?.body).toContain("Mi centro.docx");
  expect(upload[0]?.body).toContain("example");
  expect(screen.getByLabelText<HTMLSelectElement>("Plantilla").value).toBe("t1");
  fill("Destinatario", "Dirección");
  fill("Asunto", "Pedido");
  fill("fehca", "Prueba");
  submit();
  await screen.findByText("Nota N° 12/2026");
  expect(sentTo(sent, "POST /notes")[0]?.body).toEqual({
    templateId: "t1", recipient: "Dirección", subject: "Pedido", freeFields: { fehca: "Prueba" },
  });
});

test("R11 replaces without leaking old values and withdraws only after confirmation", async () => {
  const sent = openNotes({
    "GET /notes/templates": ok({ templates: [
      ...catalog.templates, ownTemplate, { ...ownTemplate, id: "t2", name: "Otra" },
    ] }),
    "PUT /notes/templates/t1": ok({ ...ownTemplate, systemFields: ["numero"] }),
    "DELETE /notes/templates/t1": ok(undefined, 204),
  });
  const select = await screen.findByLabelText<HTMLSelectElement>("Plantilla");
  fireEvent.change(select, { target: { value: "t1" } });
  fill("fehca", "Original");
  fireEvent.click(screen.getByRole("button", { name: "Reemplazar archivo" }));
  await chooseDocx("Nueva.docx");
  fireEvent.click(screen.getByRole("button", { name: "Guardar reemplazo" }));
  await screen.findByText("Campos del sistema: numero");
  expect(sentTo(sent, "PUT /notes/templates/t1")[0]?.body).toContain("Nueva.docx");
  expect(screen.getByLabelText<HTMLInputElement>("fehca").value).toBe("");
  expect(Array.from(select.options, option => option.value)).toEqual(["solicitud", "invitacion", "informe", "t1", "t2"]);
  fireEvent.click(screen.getByRole("button", { name: "Retirar plantilla" }));
  const dialog = screen.getByRole("dialog");
  expect(sentTo(sent, "DELETE /notes/templates/t1")).toHaveLength(0);
  fireEvent.click(within(dialog).getByRole("button", { name: "Retirar" }));
  await waitFor(() => expect(select.value).toBe("solicitud"));
  expect(screen.queryByRole("option", { name: "Membrete" })).toBeNull();
  expect(sentTo(sent, "DELETE /notes/templates/t1")).toHaveLength(1);
});

test("R11 upload rejection marks and focuses the file, leaving the catalog unchanged", async () => {
  const sent = openNotes({ "POST /notes/templates": fail(422, "note_template_repeats") });
  fireEvent.click(await screen.findByRole("button", { name: "Subir plantilla" }));
  const file = await chooseDocx();
  fireEvent.click(screen.getByRole("button", { name: "Guardar plantilla" }));
  await waitFor(() => expect(file.getAttribute("aria-invalid")).toBe("true"));
  expect(document.activeElement).toBe(file);
  expect(file.getAttribute("aria-describedby")?.split(" ").map(id => document.getElementById(id)?.textContent).join(" ")).toContain("Quitá las marcas");
  expect(screen.getByText(/Revisá el archivo marcado/).closest('[aria-live="polite"]')).toBeTruthy();
  expect(sentTo(sent, "POST /notes/templates")).toHaveLength(1);
  expect(screen.getAllByRole("option")).toHaveLength(3);
});

test("R11 an oversized issue focuses the selected template and keeps the draft", async () => {
  openNotes({
    "GET /notes/templates": ok({ templates: [ownTemplate] }),
    "POST /notes": fail(422, "docx_archive_limit"),
  });
  const select = await screen.findByLabelText("Plantilla");
  fill("Destinatario", "Dirección");
  fill("Asunto", "Pedido");
  submit();
  await waitFor(() => expect(document.activeElement).toBe(select));
  expect(select.getAttribute("aria-invalid")).toBe("true");
  expect(document.getElementById(select.getAttribute("aria-describedby")!)?.textContent).toContain("límite");
  expect(screen.getByLabelText<HTMLInputElement>("Asunto").value).toBe("Pedido");
});

test.each(["solicitud", "t1"])("R7 downloads template %s as DOCX and releases the URL", async id => {
  const path = `GET /notes/templates/${id}/docx`;
  const sent = openNotes({
    "GET /notes/templates": ok({ templates: [...catalog.templates, ownTemplate] }),
    [path]: ok("template"),
  });
  const select = await screen.findByLabelText("Plantilla");
  fireEvent.change(select, { target: { value: id } });
  const create = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:template");
  const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
  const revoke = vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
  try {
    fireEvent.click(screen.getByRole("button", { name: "Descargar plantilla" }));
    await waitFor(() => expect(revoke).toHaveBeenCalledWith("blob:template"));
    expect(click.mock.contexts[0]).toMatchObject({ download: "plantilla.docx", href: "blob:template" });
    expect(sentTo(sent, path)).toHaveLength(1);
  } finally {
    click.mockRestore();
    create.mockRestore();
    revoke.mockRestore();
  }
});

test("R8 a denied template download clears the catalog even when session refresh fails", async () => {
  const sent = openNotes({
    "GET /auth/me": [ok(officer), fail(503, "unavailable")],
    "GET /notes/templates": ok({ templates: [ownTemplate] }),
    "GET /notes/templates/t1/docx": fail(403, "forbidden"),
  });
  fireEvent.click(await screen.findByRole("button", { name: "Descargar plantilla" }));
  await screen.findByText("No tenés permiso para hacer esto.");
  expect(screen.queryByText(/Membrete/)).toBeNull();
  expect(screen.queryByText("Subir plantilla")).toBeNull();
  expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
});

test("R11 a blank name focuses the marked input without uploading", async () => {
  const sent = openNotes();
  fireEvent.click(await screen.findByRole("button", { name: "Subir plantilla" }));
  await chooseDocx();
  fill("Nombre de la plantilla", "   ");
  fireEvent.click(screen.getByRole("button", { name: "Guardar plantilla" }));
  const input = screen.getByLabelText("Nombre de la plantilla");
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(document.activeElement).toBe(input);
  expect(sentTo(sent, "POST /notes/templates")).toHaveLength(0);
});

test("R5 a rejected replacement keeps the draft and supports a corrected file", async () => {
  const sent = openNotes({
    "GET /notes/templates": ok({ templates: [ownTemplate] }),
    "PUT /notes/templates/t1": [fail(422, "invalid_template"), ok({ ...ownTemplate, freeFields: ["detalle"] })],
  });
  const draft = await screen.findByLabelText<HTMLInputElement>("fehca");
  fill("fehca", "Borrador");
  fireEvent.click(screen.getByText("Reemplazar archivo"));
  const input = await chooseDocx("Primera.docx");
  fireEvent.click(screen.getByText("Guardar reemplazo"));
  await screen.findByText(/No se pudo leer la plantilla/);
  expect(document.activeElement).toBe(input);
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(screen.getByLabelText<HTMLSelectElement>("Plantilla").value).toBe("t1");
  expect(screen.queryByText("Plantilla guardada.")).toBeNull();
  expect(draft.value).toBe("Borrador");
  expect(draft.readOnly).toBe(true);
  await chooseDocx("Corregida.docx");
  fireEvent.click(screen.getByText("Guardar reemplazo"));
  await screen.findByText("Plantilla guardada.");
  expect(screen.getByLabelText<HTMLInputElement>("detalle").value).toBe("");
  expect(sentTo(sent, "PUT /notes/templates/t1")[1]?.body).toContain("Corregida.docx");
});

test("R11 losing a replacement response blocks issuing from stale fields", async () => {
  const sent = openNotes({ "GET /notes/templates": ok({ templates: [ownTemplate] }) });
  await screen.findByText("Reemplazar archivo");
  fill("fehca", "Borrador");
  fireEvent.click(screen.getByText("Reemplazar archivo"));
  await chooseDocx();
  vi.mocked(fetch).mockRejectedValueOnce(new TypeError("connection lost"));
  fireEvent.click(screen.getByText("Guardar reemplazo"));
  const warning = await screen.findByText(/Se cortó la conexión/);
  expect(screen.getByLabelText<HTMLInputElement>("fehca").value).toBe("Borrador");
  expect(screen.getByLabelText<HTMLSelectElement>("Plantilla").disabled).toBe(true);
  expect(screen.queryByText("Guardar reemplazo")).toBeNull();
  expect(screen.getByRole<HTMLButtonElement>("button", { name: "Emitir nota" }).disabled).toBe(true);
  expect(warning.closest('[aria-live="polite"]')).toBe(document.activeElement);
  expect(screen.getByRole("button", { name: "Recargar plantillas" })).toBeTruthy();
  submit();
  expect(sentTo(sent, "POST /notes")).toHaveLength(0);
});

test("R5 replacement does not validate a hidden name", async () => {
  const sent = openNotes({
    "GET /notes/templates": ok({ templates: [ownTemplate] }),
    "PUT /notes/templates/t1": ok(ownTemplate),
  });
  fireEvent.click(await screen.findByText("Reemplazar archivo"));
  await chooseDocx(".docx");
  fireEvent.click(screen.getByText("Guardar reemplazo"));
  await screen.findByText("Plantilla guardada.");
  const put = sentTo(sent, "PUT /notes/templates/t1");
  expect(put).toHaveLength(1);
  expect(put[0]?.body).toContain("example");
  expect(put[0]?.body).not.toContain('name="name"');
});

test("R11 invalid recipient gets focus after an archive error", async () => {
  const sent = openNotes({
    "POST /notes/templates": ok(ownTemplate, 201),
    "POST /notes": fail(422, "docx_archive_limit"),
  });
  fireEvent.click(await screen.findByText("Subir plantilla"));
  await chooseDocx();
  fireEvent.click(screen.getByText("Guardar plantilla"));
  await screen.findByText("Campos libres: fehca");
  fill("Destinatario", "Dirección");
  fill("Asunto", "Pedido");
  submit();
  await screen.findByText(/La nota supera el límite/);
  fill("Destinatario", "");
  submit();
  const recipient = screen.getByLabelText("Destinatario");
  expect(recipient.getAttribute("aria-invalid")).toBe("true");
  expect(document.activeElement).toBe(recipient);
  expect(sentTo(sent, "POST /notes")).toHaveLength(1);
});

const centerLabel = "Nombre del centro de estudiantes";
const saveCenter = () => screen.getByRole("button", { name: "Guardar nombre" });

test("an Officer sets the unset center name once at 120 trimmed code points and changes it", async () => {
  const name = "😀".repeat(120);
  const sent = openNotes({
    "PUT /notes/student-center-name": [ok({ name }), ok({ name: "Centro Norte" })],
  });
  const input = await screen.findByLabelText<HTMLInputElement>(centerLabel);
  expect(input.value).toBe("");
  expect(screen.getByText("Todavía no se configuró el nombre.")).toBeTruthy();
  expect(document.getElementById(input.id + "-hint")?.textContent).toContain("Máximo 120 caracteres");
  fill("Destinatario", "Dirección");
  fill(centerLabel, `\u0085 ${name}  `);
  fireEvent.click(saveCenter());
  expect(saveCenter().hasAttribute("disabled")).toBe(true);
  fireEvent.submit(input.form!);
  const saved = await screen.findByText("Se guardó el nombre del centro.");
  expect(saved.closest("[aria-live]")).toBeTruthy();
  expect(input.value).toBe(name);
  expect(screen.queryByText("Todavía no se configuró el nombre.")).toBeNull();
  fill(centerLabel, "Centro Norte");
  fireEvent.click(saveCenter());
  await screen.findByText("Centro Norte");
  expect(sentTo(sent, "PUT /notes/student-center-name").map(r => r.body)).toEqual([{ name }, { name: "Centro Norte" }]);
  expect(screen.getByDisplayValue("Dirección")).toBeTruthy();
  expect(sentTo(sent, "GET /notes")).toHaveLength(1);
  expect(sentTo(sent, "POST /notes")).toHaveLength(0);
});

test.each([
  ["name_required", " \u0085 ", "Escribí un nombre."],
  ["name_too_long", "😀".repeat(121), "El nombre puede tener hasta 120 caracteres."],
] as const)("center %s is announced and focused locally and on 422 without replacing the saved name", async (code, value, message) => {
  const sent = openNotes({
    "GET /notes/student-center-name": ok({ name: "Centro Sur" }),
    "PUT /notes/student-center-name": fail(422, code),
  });
  const input = await screen.findByLabelText<HTMLInputElement>(centerLabel);
  expect(input.value).toBe("Centro Sur");
  for (const draft of [value, "Centro Norte"]) {
    fill(centerLabel, draft);
    expect(input.hasAttribute("aria-invalid")).toBe(false);
    fireEvent.click(saveCenter());
    const error = await screen.findByText(message);
    expect(error.closest("[aria-live]")).toBeTruthy();
    expect(document.activeElement).toBe(input);
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(input.getAttribute("aria-describedby")).toContain(error.closest("[id]")?.id);
    expect(input.value).toBe(draft);
    expect(screen.getByText("Centro Sur")).toBeTruthy();
    expect(sentTo(sent, "PUT /notes/student-center-name").map(r => r.body)).toEqual(draft === value ? [] : [{ name: "Centro Norte" }]);
  }
});

test("a failed center save retains the draft for retry and the previous name", async () => {
  openNotes({
    "GET /notes/student-center-name": ok({ name: "Centro Sur" }),
    "PUT /notes/student-center-name": [fail(500, "internal"), ok({ name: "Centro Norte" })],
  });
  const input = await screen.findByLabelText<HTMLInputElement>(centerLabel);
  fill(centerLabel, "Centro Norte");
  fireEvent.click(saveCenter());
  const error = await screen.findByText(/Algo salió mal/);
  expect(document.activeElement).toBe(error.closest("[aria-live]"));
  expect(screen.getByText("Centro Sur")).toBeTruthy();
  expect(input.value).toBe("Centro Norte");
  fireEvent.click(saveCenter());
  await screen.findByText("Centro Norte");
  expect(screen.queryByText(/Algo salió mal/)).toBeNull();
});

test("a center load failure does not masquerade as unset or block issuing and reading notes", async () => {
  openNotes({ "GET /notes/student-center-name": fail(500, "internal") });
  const error = await screen.findByText(/Algo salió mal/);
  expect(document.activeElement).toBe(error.closest("[aria-live]"));
  expect(screen.queryByLabelText(centerLabel)).toBeNull();
  expect(screen.queryByText("Todavía no se configuró el nombre.")).toBeNull();
  expect(screen.getByLabelText("Destinatario")).toBeTruthy();
  expect(screen.getByText("Todavía no se emitieron notas.")).toBeTruthy();
});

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
    "GET /notes/student-center-name": ok({ name: "Centro Sur" }),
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
  expect(screen.queryByText("Centro Sur")).toBeNull();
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
    "GET /notes/student-center-name": ok({ name: "C".repeat(120) }),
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
  expect(screen.queryByText("Subir plantilla")).toBeNull();
  expect(screen.queryByText("Descargar plantilla")).toBeNull();
  expect(await screen.findByText("C".repeat(120))).toBeTruthy();
  expect(screen.queryByLabelText(centerLabel)).toBeNull();
  expect(screen.queryByRole("button", { name: "Guardar nombre" })).toBeNull();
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
      .toEqual(["GET /notes/student-center-name", "GET /notes", "GET /notes/n0/docx", "GET /notes/n0/docx"]);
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
  expect(screen.queryByLabelText(centerLabel)).toBeNull();
  expect(screen.queryByRole("button", { name: /Descargar DOCX/ })).toBeNull();
});

test.each(["GET", "PUT"])("denied center %s clears private Notes data even if refresh fails", async method => {
  const sent = openNotes({
    "GET /auth/me": [ok(officer), fail(503, "unavailable")],
    "GET /notes": ok({ notes: [previous] }),
    "GET /notes/student-center-name": method === "GET" ? fail(403, "forbidden") : ok({ name: "Centro Sur" }),
    "PUT /notes/student-center-name": fail(403, "forbidden"),
  });
  if (method === "PUT") {
    await screen.findByText(previous.subject);
    await screen.findByText("Centro Sur");
    fill(centerLabel, "Centro Norte");
    fireEvent.click(saveCenter());
  }
  const error = await screen.findByText("No tenés permiso para hacer esto.");
  expect(document.activeElement).toBe(error.closest("[aria-live]"));
  await waitFor(() => expect(sentTo(sent, "GET /auth/me")).toHaveLength(2));
  expect(screen.queryByText(previous.subject)).toBeNull();
  expect(screen.queryByText("Centro Sur")).toBeNull();
  expect(screen.queryByLabelText(centerLabel)).toBeNull();
  expect(screen.queryByLabelText("Destinatario")).toBeNull();
});

test("losing Officer authority restores only the saved name and register for a remaining reader", async () => {
  const sent = openNotes({
    "GET /auth/me": [ok(officer), ok(me({ role: "school_admin", mfa: "satisfied" }))],
    "GET /notes": ok({ notes: [previous] }),
    "GET /notes/student-center-name": [ok({ name: "Centro Sur" }), ok({ name: "Centro Este" })],
    "PUT /notes/student-center-name": fail(403, "forbidden"),
  });
  await screen.findByText("Centro Sur");
  fill(centerLabel, "Centro Norte");
  fireEvent.click(saveCenter());
  await screen.findByText("Centro Este");
  expect(screen.queryByLabelText(centerLabel)).toBeNull();
  expect(screen.queryByLabelText("Destinatario")).toBeNull();
  expect(await screen.findByText(previous.subject)).toBeTruthy();
  expect(sentTo(sent, "PUT /notes/student-center-name")).toHaveLength(1);
});

test("expired second factor on the center name sends the reader to verification", async () => {
  openNotes({
    "GET /auth/me": [ok(officer), ok({ ...officer, mfa: "pending" })],
    "GET /notes/student-center-name": fail(403, "mfa_required"),
  });
  await screen.findByRole("heading", { name: /Verificá que sos vos/ });
  expect(screen.queryByText("Registro de notas")).toBeNull();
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

test.each(["issue result", "register"])("R7 %s offers PDF and keeps DOCX usable after a 503", async (source) => {
  const register = source === "register";
  const item = register ? previous : note;
  const suffix = register ? " de la nota 12/2025" : "";
  const pdfPath = `GET /notes/${item.id}/pdf`;
  const docxPath = `GET /notes/${item.id}/docx`;
  const sent = openNotes({
    "GET /notes": ok({ notes: register ? [previous] : [] }),
    "POST /notes": ok(note, 201),
    [pdfPath]: [fail(503, "pdf_unavailable"), ok("pdf")],
    [docxPath]: ok("docx"),
  });
  if (!register) {
    await screen.findByLabelText("Destinatario");
    fill("Destinatario", note.recipient);
    fill("Asunto", note.subject);
    submit();
  }
  const docx = await screen.findByRole("button", { name: "Descargar DOCX" + suffix });
  const pdf = within(docx.parentElement!).getByRole("button", { name: "Descargar PDF" + suffix });
  fireEvent.click(pdf);
  const message = await screen.findByText("No pudimos generar el PDF. Probá de nuevo en unos minutos.");
  const announcement = message.closest('[aria-live="polite"]');
  expect(announcement).toBeTruthy();
  expect(document.activeElement).toBe(announcement);
  expect(docx.hasAttribute("disabled")).toBe(false);
  const create = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:issued");
  const revoke = vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
  const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
  try {
    fireEvent.click(docx);
    await waitFor(() => expect(click).toHaveBeenCalledTimes(1));
    fireEvent.click(pdf);
    await waitFor(() => expect(click).toHaveBeenCalledTimes(2));
    expect(click.mock.contexts.map(link => (link as HTMLAnchorElement).download))
      .toEqual([`nota-12-${item.year}.docx`, `nota-12-${item.year}.pdf`]);
    expect(revoke).toHaveBeenCalledTimes(2);
    expect(sentTo(sent, pdfPath)).toHaveLength(2);
    expect(sentTo(sent, docxPath)).toHaveLength(1);
    expect(sentTo(sent, "POST /notes")).toHaveLength(register ? 0 : 1);
    expect(message.isConnected).toBe(false);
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
