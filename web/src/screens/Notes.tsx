import { useEffect, useLayoutEffect, useRef, useState, type FormEvent } from "react";
import { call, invalidatesPrivateData } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { downloadFile } from "../api/download.ts";
import { errorFields, errorMessage } from "../api/errors.ts";
import type { components } from "../api/schema.gen.ts";
import { hasRole, useMe, useSession } from "../auth/session.tsx";
import { Field, FormStatus, useFormErrors, type Status } from "../components/Form.tsx";
import { PageTitle, useDocumentTitle } from "../components/Page.tsx";
import { formatDate } from "../lib/datetime.ts";
import { StudentCenterName } from "./StudentCenterName.tsx";
import { TemplateManager } from "./TemplateManager.tsx";
import "../notes.css";

type Template = components["schemas"]["NoteTemplate"];
type IssuedNote = components["schemas"]["IssuedNote"];

const hint = "Obligatorio · Máximo 200 caracteres";
const freeLimit = errorMessage("field_too_long");
const freeKey = (name: string) => `free:${name}`;
const checkFree = (value: string) => Array.from(value).length > 2000 ? freeLimit : null;
const invalid: Status = { tone: "error", text: "Revisá los campos marcados." };

function check(field: "recipient" | "subject") {
  return (value: string) => {
    if (!value.trim()) return errorMessage(`${field}_required`);
    return Array.from(value).length > 200 ? errorMessage(`${field}_too_long`) : null;
  };
}

export function Notes() {
  useDocumentTitle("Notas");
  const me = useMe();
  const [latest, setLatest] = useState("");
  const editable = hasRole(me, "officer");
  const scope = `${me.tenantId}:${me.userId}:${editable}`;
  const [denied, setDenied] = useState<{ scope: string; code: string }>();
  const { refresh } = useSession();
  const form = useFormErrors();
  const code = denied?.scope === scope ? denied.code : undefined;

  function onDenied(code: string) {
    setDenied({ scope, code });
    form.failed(code);
    if (code === "mfa_required" || code === "unauthenticated") void refresh();
  }

  return (
    <>
      <header className="page-header"><PageTitle>Notas</PageTitle></header>
      <FormStatus {...form.statusProps} status={code ? { tone: "error", text: errorMessage(code) } : null} />
      {!code && (
        <>
          {editable && <IssueNote key={scope} onIssued={setLatest} onDenied={onDenied} />}
          <StudentCenterName key={`${scope}:center`} editable={editable} onDenied={onDenied} />
          <NoteRegister key={`${scope}:${latest}`} onDenied={onDenied} />
        </>
      )}
    </>
  );
}

type NoteFormat = "docx" | "pdf";

async function downloadNote(issued: IssuedNote, format: NoteFormat, mounted: { current: boolean }) {
  try {
    const result = await downloadFile(`/notes/${encodeURIComponent(issued.id)}/${format}`);
    if (!mounted.current) return;
    if (!result.ok) return result.code;
    const url = URL.createObjectURL(result.blob);
    try {
      const link = document.createElement("a");
      link.href = url;
      link.download = `nota-${issued.number}-${issued.year}.${format}`;
      link.click();
    } finally {
      URL.revokeObjectURL(url);
    }
  } catch {
    return "network";
  }
}

type AccessProps = { onDenied: (code: string) => void };

function NoteRegister({ onDenied }: AccessProps) {
  const form = useFormErrors();
  const [notes, setNotes] = useState<IssuedNote[]>();
  const [status, setStatus] = useState<Status>(null);
  const [busy, setBusy] = useState(false);
  const mounted = useRef(false);

  function failed(code: string) {
    if (invalidatesPrivateData(code)) return onDenied(code);
    setStatus({ tone: "error", text: errorMessage(code) });
    form.failed(code);
  }

  useEffect(() => {
    mounted.current = true;
    let active = true;
    void call(apiClient.GET("/notes")).then((result) => {
      if (!active) return;
      if (result.ok) setNotes(result.data.notes);
      else failed(result.code);
    });
    return () => {
      active = false;
      mounted.current = false;
    };
  }, []);

  async function download(note: IssuedNote, format: NoteFormat) {
    if (busy) return;
    setBusy(true);
    setStatus(null);
    const code = await downloadNote(note, format, mounted);
    if (!mounted.current) return;
    setBusy(false);
    if (code) failed(code);
  }

  return (
    <section aria-labelledby="register-title">
      <h2 className="section-title" id="register-title">Registro de notas</h2>
      <FormStatus {...form.statusProps} status={status} />
      {!notes && !status && <p role="status">Cargando notas…</p>}
      {notes?.length === 0 && <p role="status">Todavía no se emitieron notas.</p>}
      {notes && notes.length > 0 && (
        <ul className="note-register">
          {notes.map((note) => (
            <li key={note.id} className="panel">
              <h3 className="section-title">N° {note.number}/{note.year}</h3>
              <p>Fecha: <time dateTime={note.issuedOn}>{formatDate(note.issuedOn)}</time></p>
              <p>Destinatario: <bdi>{note.recipient}</bdi></p>
              <p>Asunto: <bdi>{note.subject}</bdi></p>
              <p>Emitida por (ID de usuario): <bdi>{note.issuedBy}</bdi></p>
              <div className="panel__actions">
                {(["docx", "pdf"] as const).map(format => (
                  <button
                    key={format}
                    type="button"
                    className="button button--secondary"
                    aria-label={`Descargar ${format.toUpperCase()} de la nota ${note.number}/${note.year}`}
                    disabled={busy}
                    onClick={() => void download(note, format)}
                  >
                    Descargar {format.toUpperCase()}
                  </button>
                ))}
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function IssueNote({ onIssued, onDenied }: AccessProps & { onIssued: (id: string) => void }) {
  const form = useFormErrors();
  const [templates, setTemplates] = useState<Template[]>();
  const [editing, setEditing] = useState(false);
  const [revision, setRevision] = useState(0);
  const templateSelect = useRef<HTMLSelectElement>(null);
  const [templateError, setTemplateError] = useState("");
  useLayoutEffect(() => {
    if (templateError) templateSelect.current?.focus();
  }, [templateError]);

  useLayoutEffect(() => {
    if (revision) templateSelect.current?.focus();
  }, [revision]);
  const [selected, setSelected] = useState<string>();
  const template = templates?.find(item => item.id === selected) ?? templates?.[0];
  const names = template?.freeFields ?? [];
  const [issued, setIssued] = useState<IssuedNote>();
  const [status, setStatus] = useState<Status>(null);
  const [busy, setBusy] = useState(false);
  const mounted = useRef(false);
  const firstAction = useRef<HTMLButtonElement>(null);

  useLayoutEffect(() => {
    if (issued) firstAction.current?.focus();
  }, [issued]);

  useEffect(() => {
    mounted.current = true;
    let active = true;
    void call(apiClient.GET("/notes/templates")).then((result) => {
      if (!active) return;
      if (result.ok) {
        setTemplates(result.data.templates);
      } else {
        failed(result.code);
      }
    });
    return () => {
      active = false;
      mounted.current = false;
    };
  }, []);

  function failed(code: string) {
    if (invalidatesPrivateData(code)) return onDenied(code);
    const [field] = errorFields(code);
    if (field === "recipient" || field === "subject") {
      form.validate({ [field]: () => errorMessage(code) });
      setStatus(invalid);
      return;
    }
    setStatus({ tone: "error", text: errorMessage(code) });
    form.failed(code);
  }

  async function issue(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || editing || issued || !template) return;
    setTemplateError("");
    if (!form.validate({
      recipient: check("recipient"), subject: check("subject"),
      ...Object.fromEntries(names.map(name => [freeKey(name), checkFree])),
    })) {
      setStatus(invalid);
      return;
    }
    const body = {
      templateId: template.id,
      ...(names.length > 0 && {
        freeFields: Object.fromEntries(names.map(name => [name, form.value(freeKey(name))])),
      }),
      recipient: form.value("recipient"),
      subject: form.value("subject"),
    };
    setBusy(true);
    setStatus(null);
    const result = await call(apiClient.POST("/notes", { body }));
    if (!mounted.current) return;
    setBusy(false);
    if (!result.ok && result.code === "network") {
      setStatus({ tone: "error", text: "Se cortó la conexión. La nota podría haberse emitido. Verificalo antes de volver a emitirla." });
      form.failed(result.code);
      return;
    }
    if (!result.ok) {
      const { code, body } = result;
      if (code === "docx_archive_limit" || code === "not_found") {
        setTemplateError(code === "docx_archive_limit"
          ? "La nota supera el límite al completarla. Acortá los campos o elegí otra plantilla."
          : "Esta plantilla ya no está disponible. Elegí otra o actualizá la página.");
        return;
      }
      if (code === "field_too_long" && body && typeof body === "object" && "field" in body
        && typeof body.field === "string" && names.includes(body.field)) {
        form.validate({ [freeKey(body.field)]: () => freeLimit });
        setStatus(invalid);
        return;
      }
      return failed(code);
    }
    setIssued(result.data);
    onIssued(result.data.id);
    setStatus({ tone: "ok", text: "La nota quedó emitida. Ya podés descargarla." });
  }

  async function download(format: NoteFormat) {
    if (!issued || busy) return;
    setBusy(true);
    setStatus(null);
    const code = await downloadNote(issued, format, mounted);
    if (!mounted.current) return;
    setBusy(false);
    if (code) failed(code);
  }

  return (
    <section className="panel">
      <FormStatus {...form.statusProps} status={status} />
      {issued ? (
        <>
          <h2 className="section-title">Nota N° {issued.number}/{issued.year}</h2>
          <div className="panel__actions">
            <button ref={firstAction} type="button" className="button button--primary" disabled={busy} onClick={() => void download("docx")}>
              Descargar DOCX
            </button>
            <button type="button" className="button button--secondary" disabled={busy} onClick={() => void download("pdf")}>
              Descargar PDF
            </button>
            <button type="button" className="button button--secondary" disabled={busy} onClick={() => {
              setIssued(undefined);
              setSelected(undefined);
              setStatus(null);
              form.clear();
            }}>Emitir otra nota</button>
          </div>
        </>
      ) : templates && template ? (
        <>
          <form className="issue-note" aria-label="Nueva nota" {...form.formProps} onSubmit={(event) => void issue(event)} onInput={() => setStatus(null)}>
            <h2 className="section-title">Nueva nota</h2>
            <p>Al emitirla se asigna un número y se guarda una copia que no se puede modificar.</p>
            <div className="field">
              <label htmlFor="note-template">Plantilla</label>
              <select ref={templateSelect} id="note-template" name="templateId" disabled={busy || editing} value={template.id}
                aria-invalid={templateError ? true : undefined} aria-describedby={templateError ? "template-error" : undefined}
                onChange={event => {
                  setTemplateError("");
                  setSelected(event.target.value);
                  setStatus(null);
                  form.clear();
                }}>
                {templates.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
              </select>
              <div id="template-error" className="field__error form-status" data-tone="error" aria-live="polite">
                {templateError && <p>{templateError}</p>}
              </div>
            </div>
            <Field {...form.field("recipient")} label="Destinatario" hint={hint} aria-required="true" readOnly={busy} />
            <Field {...form.field("subject")} label="Asunto" hint={hint} aria-required="true" readOnly={busy} />
            {names.map(name => (
              <Field key={JSON.stringify([template.id, revision, name])} {...form.field(freeKey(name))} label={name}
                hint="Opcional · Máximo 2000 caracteres" readOnly={busy || editing} />
            ))}
            <button type="submit" className="button button--primary button--block" disabled={busy || editing}
              aria-busy={busy || undefined}>Emitir nota</button>
          </form>
          <TemplateManager key={template.id} template={template} busy={busy} setBusy={setBusy}
            onDenied={onDenied} onEditing={setEditing} onChange={item => {
              setTemplates(!item ? templates.filter(row => row.id !== template.id)
                : templates.some(row => row.id === item.id)
                  ? templates.map(row => row.id === item.id ? item : row)
                  : [...templates, item]);
              setSelected(item?.id);
              setTemplateError("");
              setRevision(value => value + 1);
              form.clear();
              setStatus({ tone: "ok", text: item ? "Plantilla guardada." : "Plantilla retirada." });
            }} />
        </>
      ) : !status && <p role="status">{templates ? "No hay plantillas disponibles." : "Cargando plantillas…"}</p>}
    </section>
  );
}
