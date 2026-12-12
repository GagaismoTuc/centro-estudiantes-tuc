import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";
import { App } from "./App.tsx";
import { fail, me, mockApi, ok, sentTo } from "./test/api.ts";

const officerMe = me({ role: "officer", mfa: "satisfied" });
const adminMe = me({ role: "school_admin", mfa: "satisfied" });
const studentMe = me({ role: "student", mfa: "not_required" });

const y2026Active = {
  id: "sy-2026",
  name: "2026",
  status: "active" as const,
  closedAt: null,
  championCourseIds: [],
  createdAt: "2026-03-01T12:00:00Z",
};

const y2026Closed = {
  ...y2026Active,
  status: "closed" as const,
  closedAt: "2026-12-10T18:30:00Z",
};

function renderCiclos() {
  window.history.replaceState(null, "", "/ciclos");
  return render(<App />);
}

describe("School years management (/ciclos)", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  test.each([
    ["officer", "satisfied", true],
    ["school_admin", "satisfied", true],
    ["student", "not_required", false],
  ] as const)("navigation shows Ciclos lectivos for %s: %s", async (role, mfa, shown) => {
    mockApi({
      "GET /auth/me": ok(me({ role, mfa })),
    });
    window.history.replaceState(null, "", "/");
    render(<App />);
    const nav = await screen.findByRole("navigation", { name: "Principal" });
    expect(within(nav).queryByRole("link", { name: "Ciclos lectivos" }) !== null).toBe(shown);
  });

  test("validates blank name with noValidate, sets aria-invalid and focuses input, then creates active year", async () => {
    const sent = mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": [ok({ schoolYears: [], canManage: true }), ok({ schoolYears: [y2026Active], canManage: true })],
      "POST /school-years": ok(y2026Active, 201),
    });

    renderCiclos();
    const input = (await screen.findByLabelText("Nombre del ciclo lectivo")) as HTMLInputElement;
    const form = input.closest("form")!;
    expect(form.noValidate).toBe(true);

    fireEvent.click(screen.getByRole("button", { name: "Crear ciclo lectivo" }));
    expect(await screen.findByText(/Escribí un nombre/i)).toBeTruthy();
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(input);
    expect(sentTo(sent, "POST /school-years")).toHaveLength(0);

    fireEvent.change(input, { target: { value: " 2026 " } });
    fireEvent.click(screen.getByRole("button", { name: "Crear ciclo lectivo" }));

    expect(await screen.findByText(/Creamos el ciclo lectivo/i)).toBeTruthy();
    expect(sentTo(sent, "POST /school-years")[0]?.body).toEqual({ name: "2026" });
    expect(screen.getByText("2026")).toBeTruthy();
    expect(screen.getByText("Activo")).toBeTruthy();
  });

  test("closes an active year via ConfirmDialog (never window.confirm) with accessible focus restore", async () => {
    const confirmSpy = vi.spyOn(window, "confirm");
    const sent = mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": [ok({ schoolYears: [y2026Active], canManage: true }), ok({ schoolYears: [y2026Closed], canManage: true })],
      "POST /school-years/sy-2026/close": ok(y2026Closed),
    });

    renderCiclos();
    const closeBtn = await screen.findByRole("button", { name: "Cerrar ciclo lectivo" });
    closeBtn.focus();
    fireEvent.click(closeBtn);

    const dialog = await screen.findByRole("dialog", { name: "¿Cerrar este ciclo lectivo?" });
    expect(dialog.textContent).toContain("2026");
    expect(confirmSpy).not.toHaveBeenCalled();

    fireEvent.click(within(dialog).getByRole("button", { name: "Cancelar" }));
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "¿Cerrar este ciclo lectivo?" })).toBeNull());
    expect(document.activeElement).toBe(closeBtn);
    expect(sentTo(sent, "POST /school-years/sy-2026/close")).toHaveLength(0);

    fireEvent.click(closeBtn);
    const confirmDialog = await screen.findByRole("dialog", { name: "¿Cerrar este ciclo lectivo?" });
    fireEvent.click(within(confirmDialog).getByRole("button", { name: "Confirmar cierre" }));

    expect(await screen.findByText(/Cerramos el ciclo lectivo/i)).toBeTruthy();
    expect(sentTo(sent, "POST /school-years/sy-2026/close")).toHaveLength(1);
    expect(screen.getByText("Cerrado")).toBeTruthy();
    expect(document.activeElement).not.toBe(document.body);
  });

  test("maps server conflict errors and manages focus onto field or FormStatus", async () => {
    mockApi({
      "GET /auth/me": ok(officerMe),
      "GET /school-years": ok({ schoolYears: [], canManage: true }),
      "POST /school-years": [fail(409, "school_year_exists"), fail(409, "school_year_active_exists")],
    });

    renderCiclos();
    const input = (await screen.findByLabelText("Nombre del ciclo lectivo")) as HTMLInputElement;
    fireEvent.change(input, { target: { value: "2026" } });
    fireEvent.click(screen.getByRole("button", { name: "Crear ciclo lectivo" }));

    expect(await screen.findByText("Ya existe un ciclo lectivo con ese nombre en la escuela.")).toBeTruthy();
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(input);

    fireEvent.change(input, { target: { value: "2027" } });
    fireEvent.click(screen.getByRole("button", { name: "Crear ciclo lectivo" }));
    const activeErr = await screen.findByText("Ya hay un ciclo lectivo activo en la escuela. Cerralo antes de crear uno nuevo.");
    expect(activeErr).toBeTruthy();
    expect(document.activeElement).toBe(activeErr.closest('[aria-live="polite"]'));
  });

  test("respects school_admin headless fallback (canManage=true) vs read-only with active Board (canManage=false)", async () => {
    mockApi({
      "GET /auth/me": ok(adminMe),
      "GET /school-years": ok({ schoolYears: [y2026Active], canManage: false }),
    });
    const first = renderCiclos();
    expect(await screen.findByText(/Solo lectura/i)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Crear ciclo lectivo" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Cerrar ciclo lectivo" })).toBeNull();
    first.unmount();

    mockApi({
      "GET /auth/me": ok(adminMe),
      "GET /school-years": ok({ schoolYears: [y2026Active], canManage: true }),
    });
    renderCiclos();
    expect(await screen.findByRole("button", { name: "Cerrar ciclo lectivo" })).toBeTruthy();
    expect(screen.getByText(/Sin comisión directiva activa/i)).toBeTruthy();
  });

  test("reloads /auth/me and removes management controls when outgoing Officer receives 403 forbidden", async () => {
    const sent = mockApi({
      "GET /auth/me": [ok(officerMe), ok(studentMe)],
      "GET /school-years": [ok({ schoolYears: [], canManage: true }), ok({ schoolYears: [], canManage: false })],
      "POST /school-years": fail(403, "forbidden"),
    });

    renderCiclos();
    const input = await screen.findByLabelText("Nombre del ciclo lectivo");
    fireEvent.change(input, { target: { value: "2026" } });
    fireEvent.click(screen.getByRole("button", { name: "Crear ciclo lectivo" }));

    const forbiddenMsg = await screen.findByText("No tenés permiso para hacer esto.");
    await waitFor(() => expect(screen.queryByRole("button", { name: "Crear ciclo lectivo" })).toBeNull());
    expect(sentTo(sent, "GET /auth/me")).toHaveLength(2);
    expect(document.activeElement).toBe(forbiddenMsg.closest(".form-status"));
  });
});
