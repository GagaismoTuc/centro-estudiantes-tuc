import { describe, expect, test } from "vitest";
import contract from "../../../openapi/openapi.yaml?raw";
import { errorFields, errorMessage } from "./errors.ts";

// Error codes the contract names in backticks (`invalid_credentials`), minus the
// backticked words that are states, token purposes or CSV columns, plus the two
// one-word codes the snake_case pattern cannot tell apart from prose.
const notErrorCodes = ["enrollment_required", "not_required", "reset_password", "sign_in", "verify_email", "document_number", "full_name", "no_votes", "no_lists"];
const codes = [
  ...new Set([...contract.matchAll(/`([a-z]+(?:_[a-z]+)+)`/g)].map((m) => m[1] as string)),
  "unauthenticated",
  "forbidden",
].filter((code) => !notErrorCodes.includes(code));

describe("errorMessage", () => {
  test("the contract lists the codes the UI must translate", () => {
    expect(codes).toEqual(
      expect.arrayContaining(["invalid_credentials", "too_many_attempts", "email_in_use", "mfa_required", "weak_password"]),
    );
  });

  test.each(codes)("%s has its own Spanish message that never shows the raw code", (code) => {
    const message = errorMessage(code);
    expect(message).not.toContain(code);
    expect(message).not.toBe(errorMessage("something_unknown"));
  });

  test("Note templates explain how to keep fields without repeating rows", () => {
    expect(errorMessage("note_template_repeats")).toBe(
      "Las notas no admiten filas ni párrafos repetibles. Quitá las marcas como {{#lista}} y {{/lista}}, conservá los campos como {{nombre}} y volvé a subir el archivo.",
    );
  });

  test("unknown codes and server errors fall back to a generic message", () => {
    expect(errorMessage("something_unknown")).toBe("Algo salió mal de nuestro lado. Probá de nuevo en un rato.");
  });

  test("too many attempts says to wait about 15 minutes (A13)", () => {
    expect(errorMessage("too_many_attempts")).toContain("15 minutos");
  });

  test("a wrong recovery code has its own copy that does not mention the app (A7)", () => {
    expect(errorMessage("invalid_code", "mfa-recovery")).not.toContain("app");
    expect(errorMessage("invalid_code", "mfa-recovery")).not.toBe(errorMessage("invalid_code", "mfa"));
  });
});

describe("election_frozen", () => {
  test("in the lists it says the lists can no longer change; elsewhere it keeps the commission message (S4)", () => {
    expect(errorMessage("election_frozen", "election-list")).toBe("La votación ya empezó: las listas no se pueden cambiar.");
    expect(errorMessage("election_frozen")).toBe("La elección ya abrió: no se puede cambiar el Centro de estudiantes.");
  });
});

describe("shared error messages", () => {
  test("preserves contact and finance messages for shared error codes", () => {
    expect(errorMessage("description_required")).toBe("Escrib\u00ed una descripci\u00f3n para el precio de referencia.");
    expect(errorMessage("description_required", "finance")).toBe("Escrib\u00ed una descripci\u00f3n.");
    expect(errorMessage("invalid_amount")).toBe("Ingres\u00e1 un monto mayor a cero.");
    expect(errorMessage("invalid_amount", "finance")).toBe("Ingres\u00e1 un monto positivo con hasta dos decimales.");
    expect(errorMessage("invalid_date")).toBe("Ingres\u00e1 una fecha v\u00e1lida.");
    expect(errorMessage("invalid_date", "finance")).toBe("Eleg\u00ed una fecha v\u00e1lida.");
  });

  test("maps calendar event contextual messages and field hints", () => {
    expect(errorMessage("invalid_category", "event")).toBe("Eleg\u00ed una categor\u00eda v\u00e1lida para el evento.");
    expect(errorMessage("invalid_range", "event")).toBe("Revis\u00e1 las fechas: la fecha de fin no puede ser anterior a la de inicio.");
    expect(errorFields("invalid_title")).toEqual(["title"]);
    expect(errorFields("invalid_time")).toEqual(["startTime", "endTime"]);
  });
});

describe("ranking context and field mapping", () => {
  test("translates shared and ranking-specific errors cleanly", () => {
    expect(errorMessage("course_exists", "ranking")).toMatch(/Ya existe un curso con ese nombre/i);
    expect(errorMessage("course_archived", "ranking")).toMatch(/archivado/i);
    expect(errorMessage("school_year_closed", "ranking")).toMatch(/ciclo lectivo.*cerrado/i);
    expect(errorMessage("no_active_school_year", "ranking")).toMatch(/ciclo lectivo activo/i);
    expect(errorMessage("invalid_points", "ranking")).toMatch(/puntos/i);
    expect(errorMessage("future_date", "ranking")).toMatch(/futura/i);
    expect(errorMessage("already_reversed", "ranking")).toMatch(/revertido/i);
    expect(errorMessage("cannot_reverse_reversal", "ranking")).toMatch(/reversión/i);
    expect(errorMessage("forbidden", "ranking")).toMatch(/permiso/i);
  });

  test("maps ranking server errors to target field names", () => {
    expect(errorFields("invalid_name")).toContain("name");
    expect(errorFields("invalid_color")).toContain("color");
    expect(errorFields("invalid_badge")).toContain("badge");
    expect(errorFields("invalid_points")).toContain("points");
    expect(errorFields("invalid_date")).toContain("occurredOn");
    expect(errorFields("future_date")).toContain("occurredOn");
    expect(errorFields("reason_required")).toContain("reason");
    expect(errorFields("invalid_detail")).toContain("detail");
    expect(errorFields("invalid_description")).toContain("description");
  });
});
