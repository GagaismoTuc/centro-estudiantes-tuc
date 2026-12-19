import { useEffect, useLayoutEffect, useRef, useState, type FormEvent } from "react";
import { apiClient } from "../api/client.ts";
import { call, invalidatesPrivateData } from "../api/call.ts";
import { downloadFile } from "../api/download.ts";
import { errorMessage } from "../api/errors.ts";
import type { components } from "../api/schema.gen.ts";
import { ConfirmDialog } from "../components/ConfirmDialog.tsx";
import { Field, FormStatus, useFormErrors, type Status } from "../components/Form.tsx";

type Template = components["schemas"]["NoteTemplate"];
type Action = "upload" | "replace" | "withdraw";
type Props = {
  template: Template;
  busy: boolean;
  setBusy: (value: boolean) => void;
  onDenied: (code: string) => void;
  onChange: (item?: Template) => void;
  onEditing: (value: boolean) => void;
};

const fileErrors: Record<string, string> = {
  empty_file: "Elegí un archivo DOCX que no esté vacío.",
  unsupported_media_type: "Guardá el documento como Word (.docx) sin macros. No alcanza con cambiarle el nombre.",
  docx_archive_limit: "El documento supera el límite al descomprimirse. Reducí las imágenes o quitá contenido.",
  docx_unsafe_template: "Quitá los vínculos externos y los campos que insertan contenido de otros archivos.",
  invalid_template: "No se pudo leer la plantilla. Volvé a guardarla como DOCX e intentá de nuevo.",
  note_template_repeats: errorMessage("note_template_repeats"),
  file_too_large: errorMessage("file_too_large"),
};

export function TemplateManager({ template, busy, setBusy, onDenied, onChange, onEditing }: Props) {
  const form = useFormErrors();
  const [action, setAction] = useState<Action>();
  const [file, setFile] = useState<File>();
  const [name, setName] = useState("");
  const [status, setStatus] = useState<Status>(null);
  const [uncertain, setUncertain] = useState(false);
  const mounted = useRef(false);
  const fileInput = useRef<HTMLInputElement>(null);
  const edited = useRef(false);
  const replacing = action === "replace";
  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);
  useLayoutEffect(() => {
    if (action === "upload" || action === "replace") fileInput.current?.focus();
  }, [action]);

  function show(next?: Action) {
    setAction(next);
    setFile(undefined);
    setName("");
    edited.current = false;
    setStatus(null);
    form.clear();
    onEditing(!!next);
  }

  function failed(code: string) {
    if (invalidatesPrivateData(code)) return onDenied(code);
    if (code === "network" && action) {
      setUncertain(true);
      onEditing(true);
      setStatus({
        tone: "error",
        text: "Se cortó la conexión. El cambio podría haberse guardado. Copiá tu borrador antes de recargar la página para comprobarlo.",
      });
    } else {
      setStatus({ tone: "error", text: errorMessage(code) });
    }
    form.failed(code);
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const fileError = !file || !file.size ? fileErrors.empty_file : file.size > 10 * 1024 * 1024 ? fileErrors.file_too_large : null;
    if (!form.validate({
      file: () => fileError ?? null,
      ...(!replacing && { name: () => name.trim() ? null : "Escribí un nombre para la plantilla." }),
    }) || !file) {
      setStatus({ tone: "error", text: "Revisá los campos marcados." });
      return;
    }
    setBusy(true);
    setStatus(null);
    const data = new FormData();
    if (!replacing) data.append("name", name.trim());
    data.append("file", file);
    const bodySerializer = () => data;
    const result = replacing
      ? await call(apiClient.PUT("/notes/templates/{templateId}", {
          params: { path: { templateId: template.id } }, body: { file: file.name }, bodySerializer,
        }))
      : await call(apiClient.POST("/notes/templates", { body: { file: file.name, name }, bodySerializer }));
    if (!mounted.current) return;
    setBusy(false);
    if (!result.ok) {
      const message = fileErrors[result.code];
      if (message) {
        form.validate({ file: () => message });
        setStatus({ tone: "error", text: "Revisá el archivo marcado." });
      } else if (result.code === "name_required" && !replacing) {
        form.validate({ name: () => "Escribí un nombre para la plantilla." });
        setStatus({ tone: "error", text: "Revisá el nombre marcado." });
      } else failed(result.code);
      return;
    }
    show();
    onChange(result.data);
  }

  async function withdraw() {
    setAction(undefined);
    setBusy(true);
    const result = await call(apiClient.DELETE("/notes/templates/{templateId}", {
      params: { path: { templateId: template.id } },
    }));
    if (!mounted.current) return;
    setBusy(false);
    onEditing(false);
    if (!result.ok) return failed(result.code);
    onChange();
  }

  async function download() {
    setStatus(null);
    setBusy(true);
    const result = await downloadFile(`/notes/templates/${encodeURIComponent(template.id)}/docx`);
    if (!mounted.current) return;
    setBusy(false);
    if (!result.ok) return failed(result.code);
    const url = URL.createObjectURL(result.blob);
    try {
      const link = document.createElement("a");
      link.href = url;
      link.download = "plantilla.docx";
      link.click();
    } finally {
      URL.revokeObjectURL(url);
    }
  }

  return (
    <section className="template-manager" aria-labelledby="templates-title">
      <h3 id="templates-title">Plantillas</h3>
      <FormStatus {...form.statusProps} status={status} />
      {uncertain ? (
        <button type="button" className="button button--secondary" onClick={() => window.location.reload()}>
          Recargar plantillas
        </button>
      ) : action === "upload" || replacing ? (
        <form {...form.formProps} aria-labelledby="template-action" onSubmit={save}>
          <h4 id="template-action">{replacing ? `Reemplazar ${template.name}` : "Subir plantilla"}</h4>
          <Field {...form.field("file")} ref={fileInput} type="file" accept=".docx" label="Archivo DOCX"
            hint="Hasta 10 MiB. Usá campos como {{fecha}} o {{detalle}}." disabled={busy}
            onChange={event => {
              const chosen = event.currentTarget.files?.[0];
              setFile(chosen);
              if (!replacing && !edited.current) setName(chosen?.name.replace(/\.[^.]+$/, "") ?? "");
              setStatus(null);
            }} />
          {!replacing && <Field {...form.field("name")} label="Nombre de la plantilla" value={name} readOnly={busy}
            onChange={event => { edited.current = true; setName(event.target.value); setStatus(null); }} />}
          <div className="panel__actions">
            <button className="button button--primary" disabled={busy} type="submit">
              {replacing ? "Guardar reemplazo" : "Guardar plantilla"}
            </button>
            <button className="button button--secondary" disabled={busy} type="button" onClick={() => show()}>Cancelar</button>
          </div>
        </form>
      ) : (
        <>
          <p>Plantilla seleccionada: {template.name}</p>
          {template.own && <>
            <p>Campos del sistema: {template.systemFields.join(", ") || "ninguno"}</p>
            <p>Campos libres: {template.freeFields.join(", ") || "ninguno"}</p>
          </>}
          <div className="panel__actions">
            <button className="button button--secondary" type="button" disabled={busy} onClick={download}>Descargar plantilla</button>
            <button className="button button--secondary" type="button" disabled={busy} onClick={() => show("upload")}>Subir plantilla</button>
            {template.own && <>
              <button className="button button--secondary" type="button" disabled={busy} onClick={() => show("replace")}>Reemplazar archivo</button>
              <button className="button button--secondary" type="button" disabled={busy} onClick={() => show("withdraw")}>Retirar plantilla</button>
            </>}
          </div>
          {action === "withdraw" && <ConfirmDialog title="¿Retirar plantilla?" confirmLabel="Retirar"
            onConfirm={() => void withdraw()} onCancel={() => show()}>
            Ya no vas a poder emitir notas con {template.name}. Las notas emitidas no cambian.
          </ConfirmDialog>}
        </>
      )}
    </section>
  );
}
