import { useCallback, useEffect, useId, useRef, useState, type FormEvent } from "react";
import { call } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { errorMessage } from "../api/errors.ts";
import type { components } from "../api/schema.gen.ts";
import { hasRole, useMe, useSession } from "../auth/session.tsx";
import { ConfirmDialog } from "../components/ConfirmDialog.tsx";
import { Field, FormStatus, SubmitButton, useFormErrors, type Status } from "../components/Form.tsx";
import { PageTitle, useDocumentTitle } from "../components/Page.tsx";
import { formatDateTime } from "../lib/datetime.ts";

type SchoolYear = components["schemas"]["SchoolYear"];
type SchoolYearsResponse = components["schemas"]["SchoolYearsResponse"];

export function SchoolYears() {
  useDocumentTitle("Ciclos lectivos");
  const me = useMe();
  const { refresh } = useSession();

  const [data, setData] = useState<SchoolYearsResponse | null | undefined>(undefined);
  const [loadStatus, setLoadStatus] = useState<Status>(null);

  const [name, setName] = useState("");
  const [creating, setCreating] = useState(false);
  const [createStatus, setCreateStatus] = useState<Status>(null);
  const createForm = useFormErrors();
  const [createStatusFocusSeq, setCreateStatusFocusSeq] = useState(0);

  const [closingTarget, setClosingTarget] = useState<SchoolYear | null>(null);
  const [closingBusy, setClosingBusy] = useState(false);
  const [closeStatus, setCloseStatus] = useState<Status>(null);
  const closeStatusRef = useRef<HTMLDivElement>(null);
  const closeButtonRefs = useRef<Record<string, HTMLButtonElement | null>>({});
  const pendingCloseFocus = useRef<{ type: "status" } | { type: "button"; id: string } | null>(null);
  const [closeFocusSeq, setCloseFocusSeq] = useState(0);

  const createHeadingId = useId();
  const listHeadingId = useId();

  useEffect(() => {
    if (createStatusFocusSeq > 0) {
      document.getElementById(createForm.statusProps.id)?.focus();
    }
  }, [createStatusFocusSeq, createForm.statusProps.id]);

  useEffect(() => {
    const target = pendingCloseFocus.current;
    if (!target || closingTarget !== null) return;
    pendingCloseFocus.current = null;
    if (target.type === "status") {
      closeStatusRef.current?.focus();
    } else {
      closeButtonRefs.current[target.id]?.focus();
    }
  }, [closeFocusSeq, closingTarget]);

  const handleAuthCode = useCallback(
    (code: string) => {
      if (code === "mfa_required" || code === "unauthenticated") {
        void refresh();
      }
    },
    [refresh],
  );

  const load = useCallback(async () => {
    const result = await call(apiClient.GET("/school-years"));
    if (result.ok) {
      setData(result.data);
      setLoadStatus(null);
      return;
    }
    handleAuthCode(result.code);
    setData(null);
    setLoadStatus({ tone: "error", text: errorMessage(result.code, "school-year") });
  }, [handleAuthCode]);

  useEffect(() => {
    void load();
  }, [load, me]);

  const canManage = Boolean(data?.canManage && (hasRole(me, "officer") || hasRole(me, "school_admin")));
  const showAdminFallbackNote = hasRole(me, "school_admin") && !hasRole(me, "officer");

  async function submitCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (
      !createForm.validate({
        name: (v) =>
          !v.trim()
            ? "Escribí un nombre para el ciclo lectivo."
            : v.trim().length > 80
              ? "El nombre puede tener hasta 80 caracteres."
              : null,
      })
    ) {
      setCreateStatus(null);
      return;
    }
    setCreating(true);
    setCreateStatus(null);
    const result = await call(apiClient.POST("/school-years", { body: { name: name.trim() } }));
    setCreating(false);
    if (result.ok) {
      setName("");
      createForm.clear();
      setCreateStatus({ tone: "ok", text: `Creamos el ciclo lectivo «${result.data.name}».` });
      setCreateStatusFocusSeq((n) => n + 1);
      await load();
      return;
    }
    handleAuthCode(result.code);
    setCreateStatus({ tone: "error", text: errorMessage(result.code, "school-year") });
    createForm.failed(result.code);
  }

  async function confirmClose() {
    if (!closingTarget || closingBusy) return;
    const target = closingTarget;
    setClosingTarget(null);
    setClosingBusy(true);
    setCloseStatus(null);
    const result = await call(apiClient.POST("/school-years/{id}/close", { params: { path: { id: target.id } } }));
    setClosingBusy(false);
    if (result.ok) {
      setCloseStatus({
        tone: "ok",
        text: `Cerramos el ciclo lectivo «${result.data.name}». Sus registros quedaron archivados.`,
      });
      pendingCloseFocus.current = { type: "status" };
      setCloseFocusSeq((n) => n + 1);
      await load();
      return;
    }
    handleAuthCode(result.code);
    setCloseStatus({ tone: "error", text: errorMessage(result.code, "school-year") });
    pendingCloseFocus.current = { type: "status" };
    setCloseFocusSeq((n) => n + 1);
  }

  return (
    <>
      <header className="page-header">
        <div>
          <PageTitle eyebrow="Vida estudiantil">Ciclos lectivos</PageTitle>
          <p className="page-header__school">
            Cada ciclo anual agrupa cursos, calendario, ranking y cronogramas sin depender del mandato de la comisión.
          </p>
        </div>
      </header>

      {data && showAdminFallbackNote && (
        <p className="muted" role="note">
          {data.canManage
            ? "Sin comisión directiva activa: podés crear y cerrar ciclos lectivos como respaldo."
            : "Solo lectura: cuando hay una comisión directiva activa, sus integrantes administran los ciclos lectivos."}
        </p>
      )}

      {canManage && (
        <section className="panel" aria-labelledby={createHeadingId}>
          <h2 id={createHeadingId}>Nuevo ciclo lectivo</h2>
          <form method="post" action="/ciclos" {...createForm.formProps} onSubmit={(e) => void submitCreate(e)}>
            <Field
              {...createForm.field("name")}
              label="Nombre del ciclo lectivo"
              hint="Por ejemplo «2026». Solo puede haber un ciclo lectivo activo a la vez."
              maxLength={80}
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
            <FormStatus status={createStatus} {...createForm.statusProps} />
            <SubmitButton pending={creating}>Crear ciclo lectivo</SubmitButton>
          </form>
        </section>
      )}

      {!canManage && createStatus && <FormStatus status={createStatus} />}

      <section className="panel" aria-labelledby={listHeadingId}>
        <h2 id={listHeadingId}>Ciclos registrados</h2>
        <FormStatus status={loadStatus ?? closeStatus} ref={closeStatusRef} />
        {data === undefined && <p className="muted">Cargando…</p>}
        {data && data.schoolYears.length === 0 && <p className="muted">Todavía no crearon ningún ciclo lectivo.</p>}
        {data && data.schoolYears.length > 0 && (
          <ul className="school-year-list">
            {data.schoolYears.map((y) => (
              <li key={y.id} className="school-year-item">
                <div className="school-year-item__info">
                  <div className="school-year-item__title">
                    <strong>
                      <bdi>{y.name}</bdi>
                    </strong>
                    <span className="badge" data-tone={y.status === "active" ? "ok" : undefined}>
                      {y.status === "active" ? "Activo" : "Cerrado"}
                    </span>
                  </div>
                  <p className="muted small">
                    {y.status === "closed" && y.closedAt
                      ? `Cerrado el ${formatDateTime(y.closedAt)}`
                      : `Creado el ${formatDateTime(y.createdAt)}`}
                  </p>
                </div>
                {y.status === "active" && canManage && (
                  <button
                    ref={(el) => {
                      closeButtonRefs.current[y.id] = el;
                    }}
                    type="button"
                    className="button button--secondary button--small"
                    disabled={closingBusy}
                    onClick={() => setClosingTarget(y)}
                  >
                    Cerrar ciclo lectivo
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>

      {closingTarget && (
        <ConfirmDialog
          title="¿Cerrar este ciclo lectivo?"
          confirmLabel="Confirmar cierre"
          onCancel={() => {
            const targetId = closingTarget.id;
            pendingCloseFocus.current = { type: "button", id: targetId };
            setClosingTarget(null);
            setCloseFocusSeq((n) => n + 1);
          }}
          onConfirm={() => void confirmClose()}
        >
          <p>
            Vas a cerrar el ciclo lectivo <strong><bdi>{closingTarget.name}</bdi></strong>. Sus registros pasarán a modo solo
            lectura.
          </p>
        </ConfirmDialog>
      )}
    </>
  );
}
