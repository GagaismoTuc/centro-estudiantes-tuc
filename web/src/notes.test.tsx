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
  const sent = mockApi({ "GET /auth/me": ok(officer), "GET /notes/templates": ok(catalog), ...routes });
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
});

test("an Officer opens Notes from Home, issues once and downloads the returned number", async () => {
  const sent = openNotes({
    "POST /notes": ok(note, 201),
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
