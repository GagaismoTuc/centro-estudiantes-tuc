import { useEffect, useRef, useState, type FormEvent } from "react";
import { call, invalidatesPrivateData } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { errorMessage } from "../api/errors.ts";
import { Field, FormStatus, SubmitButton, useFormErrors, type Status } from "../components/Form.tsx";
import { trimOfficerText } from "../components/OfficerField.tsx";

const path = "/notes/student-center-name";

type Props = { editable: boolean; onDenied: (code: string) => void };

export function StudentCenterName({ editable, onDenied }: Props) {
  const form = useFormErrors();
  const [name, setName] = useState<string | null>();
  const [draft, setDraft] = useState("");
  const [status, setStatus] = useState<Status>(null);
  const [busy, setBusy] = useState(false);
  const mounted = useRef(false);

  function show(value: string | null) {
    setName(value);
    setDraft(value ?? "");
  }

  function failed(code: string) {
    if (invalidatesPrivateData(code)) return onDenied(code);
    if (code === "name_required" || code === "name_too_long") {
      form.validate({ name: () => errorMessage(code) });
      return;
    }
    setStatus({ tone: "error", text: errorMessage(code) });
    form.failed(code);
  }

  useEffect(() => {
    mounted.current = true;
    let active = true;
    void call(apiClient.GET(path)).then(result => {
      if (!active) return;
      if (result.ok) show(result.data.name);
      else failed(result.code);
    });
    return () => {
      active = false;
      mounted.current = false;
    };
  }, []);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const name = trimOfficerText(draft);
    if (!name) return failed("name_required");
    if (Array.from(name).length > 120) return failed("name_too_long");
    setBusy(true);
    setStatus(null);
    const result = await call(apiClient.PUT(path, { body: { name } }));
    if (!mounted.current) return;
    setBusy(false);
    if (!result.ok) return failed(result.code);
    show(result.data.name);
    setStatus({ tone: "ok", text: "Se guardó el nombre del centro." });
  }

  return (
    <section className="panel student-center-name" aria-labelledby="center-title">
      <h2 className="section-title" id="center-title">Centro de estudiantes</h2>
      <FormStatus {...form.statusProps} status={status} />
      {name === undefined && !status && <p role="status">Cargando nombre del centro…</p>}
      {name === null && <p>Todavía no se configuró el nombre.</p>}
      {name && <p>Nombre actual: <bdi>{name}</bdi></p>}
      {editable && name !== undefined && (
        <form {...form.formProps} onSubmit={save}>
          <div aria-live="polite">
            <Field {...form.field("name")} label="Nombre del centro de estudiantes"
              hint="Obligatorio · Máximo 120 caracteres" aria-required="true" readOnly={busy}
              value={draft} onChange={event => {
                setDraft(event.target.value);
                setStatus(null);
              }} />
          </div>
          <SubmitButton pending={busy}>Guardar nombre</SubmitButton>
        </form>
      )}
    </section>
  );
}
