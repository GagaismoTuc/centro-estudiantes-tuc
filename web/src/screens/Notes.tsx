import { useEffect, useLayoutEffect, useRef, useState, type FormEvent } from "react";
import { call } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { downloadFile } from "../api/download.ts";
import { errorFields, errorMessage } from "../api/errors.ts";
import type { components } from "../api/schema.gen.ts";
import { useSession } from "../auth/session.tsx";
import { Field, FormStatus, SubmitButton, useFormErrors, type Status } from "../components/Form.tsx";
import { PageTitle, useDocumentTitle } from "../components/Page.tsx";

type Template = components["schemas"]["NoteTemplate"];
type IssuedNote = components["schemas"]["IssuedNote"];

const hint = "Obligatorio · Máximo 200 caracteres";
const invalid: Status = { tone: "error", text: "Revisá los campos marcados." };

function check(field: "recipient" | "subject") {
  return (value: string) => {
    if (!value.trim()) return errorMessage(`${field}_required`);
    return Array.from(value).length > 200 ? errorMessage(`${field}_too_long`) : null;
  };
}

export function Notes() {
  useDocumentTitle("Notas");
  const { refresh } = useSession();
  const form = useFormErrors();
  const [templates, setTemplates] = useState<Template[]>();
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
        if (result.code === "mfa_required" || result.code === "unauthenticated") void refresh();
        setStatus({ tone: "error", text: errorMessage(result.code) });
        form.failed(result.code);
      }
    });
    return () => {
      active = false;
      mounted.current = false;
    };
  }, [refresh]);

  function failed(code: string) {
    if (code === "mfa_required" || code === "unauthenticated") void refresh();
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
    if (busy || issued) return;
    if (!form.validate({ recipient: check("recipient"), subject: check("subject") })) {
      setStatus(invalid);
      return;
    }
    const body = {
      templateId: String(new FormData(event.currentTarget).get("templateId")),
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
    if (!result.ok) return failed(result.code);
    setIssued(result.data);
    setStatus({ tone: "ok", text: "La nota quedó emitida. Ya podés descargarla." });
  }

  async function download() {
    if (!issued || busy) return;
    setBusy(true);
    setStatus(null);
    try {
      const result = await downloadFile(`/notes/${encodeURIComponent(issued.id)}/docx`);
      if (!mounted.current) return;
      if (!result.ok) return failed(result.code);
      const url = URL.createObjectURL(result.blob);
      try {
        const link = document.createElement("a");
        link.href = url;
        link.download = `nota-${issued.number}-${issued.year}.docx`;
        link.click();
      } finally {
        URL.revokeObjectURL(url);
      }
    } catch {
      if (mounted.current) failed("network");
    } finally {
      if (mounted.current) setBusy(false);
    }
  }

  return (
    <>
      <header className="page-header"><PageTitle>Notas</PageTitle></header>
      <section className="panel">
        <FormStatus {...form.statusProps} status={status} />
        {issued ? (
          <>
            <h2 className="section-title">Nota N° {issued.number}/{issued.year}</h2>
            <div className="panel__actions">
              <button ref={firstAction} type="button" className="button button--primary" disabled={busy} onClick={() => void download()}>
                Descargar DOCX
              </button>
              <button type="button" className="button button--secondary" disabled={busy} onClick={() => {
                setIssued(undefined);
                setStatus(null);
                form.clear();
              }}>Emitir otra nota</button>
            </div>
          </>
        ) : templates?.length ? (
          <form {...form.formProps} onSubmit={(event) => void issue(event)} onInput={() => setStatus(null)}>
            <h2 className="section-title">Nueva nota</h2>
            <p>Al emitirla se asigna un número y se guarda una copia que no se puede modificar.</p>
            <div className="field">
              <label htmlFor="note-template">Plantilla</label>
              <select id="note-template" name="templateId" disabled={busy}>
                {templates.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
              </select>
            </div>
            <Field {...form.field("recipient")} label="Destinatario" hint={hint} aria-required="true" readOnly={busy} />
            <Field {...form.field("subject")} label="Asunto" hint={hint} aria-required="true" readOnly={busy} />
            <SubmitButton pending={busy}>Emitir nota</SubmitButton>
          </form>
        ) : !status && <p role="status">{templates ? "No hay plantillas disponibles." : "Cargando plantillas…"}</p>}
      </section>
    </>
  );
}
