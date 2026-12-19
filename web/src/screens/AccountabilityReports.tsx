import { useEffect, useId, useRef, useState } from "react";
import { call, invalidatesPrivateData } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { downloadFile } from "../api/download.ts";
import { errorMessage } from "../api/errors.ts";
import { moneyRequest } from "../api/money.ts";
import type { components } from "../api/schema.gen.ts";
import { hasRole, useMe, useSession } from "../auth/session.tsx";
import { ConfirmDialog } from "../components/ConfirmDialog.tsx";
import { Field, FormStatus, useFormErrors, type Status } from "../components/Form.tsx";
import { PageTitle, useDocumentTitle } from "../components/Page.tsx";
import { Link } from "../lib/router.tsx";
import { formatDate, formatDateTime, todayArgentina } from "../lib/datetime.ts";
import { formatPesos } from "../lib/money.ts";

type Summary = components["schemas"]["AccountabilityReportSummary"];
type Total = Omit<components["schemas"]["FinanceCategoryTotal"], "totalCents"> & { totalCents: string };
type Entry = Omit<components["schemas"]["AccountabilityEntry"], "amountCents"> & { amountCents: string };
type DueTotal = Omit<components["schemas"]["AccountabilityDueTotal"], "amountCents"> & { amountCents: string };
type EventTotal = Omit<components["schemas"]["AccountabilityEventTotal"], "incomeCents" | "expenseCents" | "netCents">
  & { incomeCents: string; expenseCents: string; netCents: string };
// moneyRequest keeps every *Cents value as an exact decimal string (int64 beyond 2^53).
type Report = Summary & { openingCents: string; closingCents: string; totals: Total[]; dues: DueTotal[]; eventTotals?: EventTotal[]; entries: Entry[] };
type Preview = { from: string; to: string; term: string; openingCents: string; closingCents: string; incomeCents: string; expenseCents: string; entries: unknown[] };

const NOTICE = "Una vez publicada no se puede cambiar.";
const period = (r: { from: string; to: string }) => `Del ${formatDate(r.from)} al ${formatDate(r.to)}`;
const csvHref = (id: string) => `/api/finance/accountability-reports/${encodeURIComponent(id)}.csv`;

function VisibilityButton({ initial, report, onError }: {
  initial: boolean;
  report?: Summary;
  onError: (code: string | null) => void;
}) {
  const [saved, setSaved] = useState<boolean>();
  const enabled = saved ?? initial;
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState<Status>(null);
  const button = useRef<HTMLButtonElement>(null);
  const request = useRef<AbortController | null>(null);
  const restore = useRef(false);
  useEffect(() => () => request.current?.abort(), []);
  useEffect(() => {
    if (!restore.current) return;
    restore.current = false;
    button.current?.focus();
  });
  const label = report ? "Compartir rendición" : "Habilitar rendiciones en el portal";
  const description = report && `${report.term} · ${period(report)} · Publicada el ${formatDateTime(report.publishedAt)}`;

  async function save() {
    if (request.current) return;
    const controller = new AbortController();
    request.current = controller;
    const { signal } = controller;
    setConfirming(false);
    restore.current = true;
    setBusy(true);
    setStatus(null);
    const result = report
      ? await call(apiClient.PUT("/finance/accountability-reports/{id}/visibility", {
          params: { path: { id: report.id } }, body: { publicVisible: !enabled }, signal,
        }))
      : await call(apiClient.PUT("/school-portal-settings", { body: { publicAccountabilityEnabled: !enabled }, signal }));
    if (signal.aborted) return;
    request.current = null;
    setBusy(false);
    if (result.ok) {
      setSaved("publicVisible" in result.data ? result.data.publicVisible : result.data.publicAccountabilityEnabled);
      setStatus({ tone: "ok", text: "Visibilidad guardada." });
    } else {
      onError(result.code);
    }
  }

  return <>
    <button type="button" ref={button} className="button button--secondary"
      aria-label={description ? `${label}: ${description}` : label}
      aria-pressed={enabled} aria-disabled={busy}
      onClick={() => {
        if (busy) return;
        onError(null);
        setStatus(null);
        if (enabled) void save();
        else setConfirming(true);
      }}>
      {label}: {busy ? "Guardando…" : enabled ? "Sí" : "No"}
    </button>
    <FormStatus status={status} />
    {confirming && <ConfirmDialog title={label} confirmLabel="Confirmar"
      onConfirm={() => void save()} onCancel={() => { restore.current = true; setConfirming(false); }}>
      {description && <p style={{ overflowWrap: "anywhere" }}>{description}</p>}
      <p>{report ? "Esta rendición se mostrará si la escuela habilita las rendiciones en el portal."
        : "Se mostrarán todas las rendiciones marcadas para compartir, incluso las anteriores."}</p>
      <p>Cualquier persona podrá ver la gestión, las fechas, los saldos y los totales por categoría y evento.
        Revisá que la gestión, las categorías y los eventos no incluyan datos personales.</p>
    </ConfirmDialog>}
  </>;
}

/** "Caja → Rendiciones": the published Financial accountability reports; Officers publish new ones. */
export function AccountabilityReports() {
  useDocumentTitle("Rendiciones de cuentas");
  const me = useMe();
  const { refresh } = useSession();
  const isOfficer = hasRole(me, "officer");
  const canSetVisibility = isOfficer && me.mfa === "satisfied";
  const { tenantId, userId } = me;
  const [grant, setGrant] = useState<{ tenantId: string; userId: string; enabled: boolean } | null>(null);
  const settings = canSetVisibility && grant?.tenantId === tenantId && grant.userId === userId ? grant : null;
  const settingsMessage = useRef<HTMLDivElement>(null);
  const [settingsError, setSettingsError] = useState<Status>(null);
  useEffect(() => {
    if (settingsError) settingsMessage.current?.focus();
  }, [settingsError]);
  function visibilityError(code: string | null) {
    if (code) {
      if (invalidatesPrivateData(code)) setGrant(null);
      authError(code);
    }
    setSettingsError(code ? { tone: "error", text: "No pudimos confirmar el cambio. " + errorMessage(code, "finance") } : null);
  }
  const listRequest = useRef(0);
  useEffect(() => {
    setGrant(null);
    if (!canSetVisibility || !tenantId) return;
    const controller = new AbortController();
    void call(apiClient.GET("/school-portal-settings", { signal: controller.signal })).then(result => {
      if (controller.signal.aborted) return;
      if (result.ok) setGrant({ tenantId, userId, enabled: result.data.publicAccountabilityEnabled });
      else {
        authError(result.code);
        setSettingsError({ tone: "error", text: errorMessage(result.code, "finance") });
      }
    });
    return () => controller.abort();
  }, [canSetVisibility, tenantId, userId]);
  const [list, setList] = useState<Summary[] | null | undefined>(undefined);
  const [listStatus, setListStatus] = useState<Status>(null);
  const [open, setOpen] = useState<Report | null>(null);
  const ids = useId();

  function authError(code: string) {
    if (code === "mfa_required" || code === "unauthenticated") void refresh();
  }

  async function load() {
    const version = ++listRequest.current;
    const result = await moneyRequest<Summary[]>("/finance/accountability-reports");
    if (version !== listRequest.current) return;
    if (result.ok) { setList(result.data); return; }
    authError(result.code);
    setList(null);
    setListStatus({ tone: "error", text: errorMessage(result.code, "finance") });
  }
  useEffect(() => { void load(); return () => { listRequest.current++; }; }, []);

  async function show(id: string) {
    const result = await moneyRequest<Report>(`/finance/accountability-reports/${encodeURIComponent(id)}`);
    if (result.ok) { setOpen(result.data); setListStatus(null); return; }
    authError(result.code);
    setListStatus({ tone: "error", text: errorMessage(result.code, "finance") });
  }

  return <>
    <header className="page-header"><PageTitle>Rendiciones de cuentas</PageTitle></header>
    <p><Link to="/caja">Volver a Caja</Link></p>
    <FormStatus status={settingsError} ref={settingsMessage} />
    {settings && <section className="panel" aria-labelledby={`${ids}-visibility`}>
      <h2 id={`${ids}-visibility`}>Portal público</h2>
      <p>Solo se ven los resúmenes que marcás para compartir si también habilitás las rendiciones en el portal.
        Deshabilitar esta opción no borra la selección ni modifica las rendiciones.</p>
      <div className="panel__actions">
        <VisibilityButton initial={settings.enabled} onError={visibilityError} />
      </div>
    </section>}
    {isOfficer && <PublishPanel published={list ?? []} onPublished={(report) => { setOpen(report); void load(); }} authError={authError} />}
    <section className="panel" aria-labelledby={`${ids}-list`}>
      <h2 id={`${ids}-list`}>Rendiciones publicadas</h2>
      <FormStatus status={listStatus} />
      {list === undefined && <p>Cargando...</p>}
      {list && list.length === 0 && <p>Todavía no se publicó ninguna rendición.</p>}
      {list && list.length > 0 && <ul>{list.map((r) => <li key={r.id}>
        <strong>{r.term}</strong><br />
        <span>{period(r)}</span><br />
        <span>Publicada por {r.publishedBy}</span>
        <div className="panel__actions">
          <button type="button" className="button button--secondary" onClick={() => void show(r.id)}>Ver</button>
          <a className="button button--secondary" href={csvHref(r.id)} download>Descargar CSV</a>
          {settings && <VisibilityButton report={r} initial={r.publicVisible} onError={visibilityError} />}
        </div>
      </li>)}</ul>}
    </section>
    {open && <ReportView key={open.id} report={open} />}
  </>;
}

/**
 * Officer-only form: choose the period and Term, preview it with the notice, then confirm and publish.
 * Duplicates stay allowed (spec #29); the preview only warns about one of the same Term and period.
 */
function PublishPanel({ published, onPublished, authError }: { published: Summary[]; onPublished: (report: Report) => void; authError: (code: string) => void }) {
  const [term, setTerm] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState(todayArgentina);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [status, setStatus] = useState<Status>(null);
  const [busy, setBusy] = useState(false);
  const sending = useRef(false);
  const [confirming, setConfirming] = useState(false);
  const publishButton = useRef<HTMLButtonElement>(null);
  // Set before a render that unmounts the focused control: Cancelar refocuses Publicar,
  // a successful publish focuses the message (CS-9).
  const focusAfter = useRef<"publish" | "status" | null>(null);
  const form = useFormErrors();
  const ids = useId();
  useEffect(() => {
    const target = focusAfter.current;
    focusAfter.current = null;
    if (target === "publish") publishButton.current?.focus();
    else if (target === "status") form.statusProps.ref.current?.focus();
  });
  const duplicate = preview && published.find((r) => r.term === preview.term && r.from === preview.from && r.to === preview.to);

  async function showPreview() {
    if (!form.validate({
      term: (v) => !v.trim() ? "Escribí la gestión, por ejemplo «Gestión 2026»." : null,
      from: (v) => !v ? "Elegí la fecha de inicio." : null,
      to: (v) => !v ? "Elegí la fecha de fin." : v > todayArgentina() ? "La fecha no puede ser futura." : from && v < from ? "La fecha «Hasta» no puede ser anterior a «Desde»." : null,
    })) return;
    setBusy(true); setStatus(null);
    const result = await moneyRequest<Omit<Preview, "term">>(`/finance/report?${new URLSearchParams({ from, to })}`);
    setBusy(false);
    if (result.ok) { setPreview({ ...result.data, term: term.trim() }); return; }
    authError(result.code);
    setStatus({ tone: "error", text: errorMessage(result.code, "finance") });
    form.failed(result.code);
  }

  async function publish() {
    if (!preview || sending.current) return;
    sending.current = true;
    setBusy(true); setStatus(null);
    const result = await moneyRequest<Report>("/finance/accountability-reports", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ from: preview.from, to: preview.to, term: preview.term }),
    });
    sending.current = false;
    setBusy(false);
    if (result.ok) {
      focusAfter.current = "status";
      setPreview(null);
      setStatus({ tone: "ok", text: "Rendición publicada." });
      onPublished(result.data);
      return;
    }
    authError(result.code);
    setPreview(null);
    setStatus({ tone: "error", text: errorMessage(result.code, "finance") });
    form.failed(result.code);
  }

  // Any change to the form discards the preview: what is published is what was previewed.
  const edit = (set: (value: string) => void) => (event: { target: { value: string } }) => { set(event.target.value); setPreview(null); };

  return <section className="panel" aria-labelledby={`${ids}-publish`}>
    <h2 id={`${ids}-publish`}>Publicar una rendición</h2>
    <form {...form.formProps} onSubmit={(event) => { event.preventDefault(); void showPreview(); }}>
      <Field label="Gestión" hint="Por ejemplo «Gestión 2026»." {...form.field("term")} value={term} onChange={edit(setTerm)} />
      <Field label="Desde" type="date" {...form.field("from")} value={from} onChange={edit(setFrom)} />
      <Field label="Hasta" type="date" {...form.field("to")} value={to} onChange={edit(setTo)} />
      <div className="panel__actions">
        <button className="button button--secondary" disabled={busy}>Vista previa</button>
      </div>
    </form>
    <FormStatus status={status} {...form.statusProps} />
    {preview && <div aria-labelledby={`${ids}-preview`} role="region">
      <h3 id={`${ids}-preview`}>Vista previa</h3>
      <p><strong>{preview.term}</strong> {"—"} {period(preview)}</p>
      <dl className="report-summary">
        <div><dt>Saldo inicial</dt><dd>{formatPesos(preview.openingCents)}</dd></div>
        <div><dt>Total de ingresos</dt><dd>{formatPesos(preview.incomeCents)}</dd></div>
        <div><dt>Total de gastos</dt><dd>{formatPesos(preview.expenseCents)}</dd></div>
        <div><dt>Saldo final</dt><dd>{formatPesos(preview.closingCents)}</dd></div>
      </dl>
      <p>{preview.entries.length === 1 ? "1 movimiento" : `${preview.entries.length} movimientos`} en el período.</p>
      {duplicate && <p role="note">Ya hay una rendición de esta gestión y período, publicada el {formatDateTime(duplicate.publishedAt)}.</p>}
      <p role="note"><strong>{NOTICE}</strong></p>
      <div className="panel__actions">
        <button ref={publishButton} type="button" className="button button--primary" disabled={busy} onClick={() => setConfirming(true)}>Publicar</button>
      </div>
    </div>}
    {preview && confirming && <ConfirmDialog
      title="Publicar la rendición"
      confirmLabel="Publicar"
      onConfirm={() => { setConfirming(false); void publish(); }}
      onCancel={() => { focusAfter.current = "publish"; setConfirming(false); }}
    >
      <p><strong>{preview.term}</strong> {"—"} {period(preview)}</p>
      <p><strong>{NOTICE}</strong></p>
    </ConfirmDialog>}
  </section>;
}

/** One published report: balances, totals per Category and per Due, and its Entries as published. */
function ReportView({ report }: { report: Report }) {
  const ids = useId();
  const { refresh } = useSession();
  const [pdfStatus, setPdfStatus] = useState<Status>(null);
  const [pdfBusy, setPdfBusy] = useState(false);
  const pdfForm = useFormErrors();
  const mounted = useRef(false);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  async function downloadPdf() {
    setPdfBusy(true); setPdfStatus(null);
    try {
      const result = await downloadFile(`/finance/accountability-reports/${encodeURIComponent(report.id)}.pdf`);
      if (!mounted.current) return;
      if (!result.ok) {
        const { code } = result;
        if (code === "mfa_required" || code === "unauthenticated") void refresh();
        setPdfStatus({ tone: "error", text: errorMessage(code, "finance") });
        pdfForm.failed(code);
        return;
      }
      const url = URL.createObjectURL(result.blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = /filename="([^";]+)"/.exec(result.headers.get("Content-Disposition") ?? "")?.[1] ?? "rendicion-de-cuentas.pdf";
      link.click(); URL.revokeObjectURL(url);
    } catch {
      if (!mounted.current) return;
      setPdfStatus({ tone: "error", text: errorMessage("network", "finance") });
      pdfForm.failed("network");
    } finally { if (mounted.current) setPdfBusy(false); }
  }
  const totals = (direction: "income" | "expense", title: string) => {
    const rows = report.totals.filter((t) => t.direction === direction);
    if (rows.length === 0) return null;
    return <>
      <h3 id={`${ids}-${direction}`}>{title}</h3>
      <ul className="report-list" aria-labelledby={`${ids}-${direction}`}>
        {rows.map((t) => <li key={t.categoryId}><span>{t.name}</span><span>{formatPesos(t.totalCents)}</span></li>)}
      </ul>
    </>;
  };
  return <section className="panel" aria-labelledby={`${ids}-title`}>
    <h2 id={`${ids}-title`}>{report.term}</h2>
    <p>{period(report)}. Publicada por {report.publishedBy}.</p>
    <dl className="report-summary">
      <div><dt>Saldo inicial</dt><dd>{formatPesos(report.openingCents)}</dd></div>
      <div><dt>Saldo final</dt><dd>{formatPesos(report.closingCents)}</dd></div>
    </dl>
    {totals("income", "Ingresos")}
    {totals("expense", "Gastos")}
    {report.dues.length > 0 && <>
      <h3 id={`${ids}-dues`}>Cuotas</h3>
      <ul className="report-list" aria-labelledby={`${ids}-dues`}>
        {report.dues.map((d) => <li key={d.dueId}><span>{d.name}</span><span>{d.paidCount} de {d.totalCount} pagaron al {formatDate(report.to)}</span></li>)}
      </ul>
    </>}
    {(report.eventTotals?.length ?? 0) > 0 && <>
      <h3 id={`${ids}-events`}>Totales por evento</h3>
      <ul className="report-list" aria-labelledby={`${ids}-events`}>
        {report.eventTotals!.map((et) => (
          <li key={et.eventId}>
            <span>{et.eventTitle}</span>
            <span>Ingresos {formatPesos(et.incomeCents)} {"—"} Gastos {formatPesos(et.expenseCents)} {"—"} Neto {formatPesos(et.netCents)}</span>
          </li>
        ))}
      </ul>
    </>}
    <h3 id={`${ids}-entries`}>Movimientos</h3>
    {report.entries.length === 0 ? <p>No hubo movimientos en el período.</p> : <ul aria-labelledby={`${ids}-entries`}>{report.entries.map((e) => <li key={e.id}>
      <strong>{e.description}</strong> {"—"} {formatPesos(e.amountCents)} ({e.direction === "income" ? "Ingreso" : "Gasto"})<br />
      <span>{e.category} {"—"} {formatDate(e.date)}</span>
    </li>)}</ul>}
    <FormStatus status={pdfStatus} {...pdfForm.statusProps} />
    <p><a className="button button--secondary" href={csvHref(report.id)} download>Descargar CSV</a> {" "}
      <button type="button" className="button button--secondary" disabled={pdfBusy} onClick={() => void downloadPdf()}>Descargar PDF</button></p>
  </section>;
}
