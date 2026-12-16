import { useEffect, useId, useRef, useState } from "react";
import { call } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { downloadFile } from "../api/download.ts";
import { errorMessage } from "../api/errors.ts";
import { moneyRequest } from "../api/money.ts";
import type { components } from "../api/schema.gen.ts";
import { useSession } from "../auth/session.tsx";
import { Field, FormStatus, useFormErrors, type Status } from "../components/Form.tsx";
import { PageTitle, useDocumentTitle } from "../components/Page.tsx";
import { Link } from "../lib/router.tsx";
import { formatDate, todayArgentina } from "../lib/datetime.ts";
import { formatPesos } from "../lib/money.ts";

type Entry = Omit<components["schemas"]["FinanceEntry"], "amountCents"> & { amountCents: string };
type Total = Omit<components["schemas"]["FinanceCategoryTotal"], "totalCents"> & { totalCents: string };
type EventTotal = Omit<components["schemas"]["AccountabilityEventTotal"], "incomeCents" | "expenseCents" | "netCents">
  & { incomeCents: string; expenseCents: string; netCents: string };
type FinanceEventOption = components["schemas"]["FinanceEventOption"];
// moneyRequest keeps every *Cents value as an exact decimal string (int64 beyond 2^53).
type Report = Omit<components["schemas"]["FinanceReport"], "entries" | "totals" | "openingCents" | "closingCents" | "incomeCents" | "expenseCents" | "netCents" | "eventTotals">
  & { entries: Entry[]; totals: Total[]; openingCents: string; closingCents: string; incomeCents: string; expenseCents: string; netCents?: string; eventTotals?: EventTotal[] };

const query = (from: string, to: string, eventId: string) => {
  const params = new URLSearchParams();
  if (from) params.set("from", from);
  if (to) params.set("to", to);
  if (eventId) params.set("eventId", eventId);
  return `?${params.toString()}`;
};

/** "Caja → Informe": the fund report for a date range and optional Event filter, computed on request. */
export function FundReport() {
  useDocumentTitle("Informe de caja");
  const { refresh } = useSession();
  const [from, setFrom] = useState(() => `${todayArgentina().slice(0, 8)}01`);
  const [to, setTo] = useState(todayArgentina);
  const [events, setEvents] = useState<FinanceEventOption[]>([]);
  const [eventId, setEventId] = useState("");
  const [report, setReport] = useState<Report | null | undefined>(undefined);
  const [status, setStatus] = useState<Status>(null);
  const [busy, setBusy] = useState(false);
  const [pdfBusy, setPdfBusy] = useState(false);
  const latest = useRef(0);
  const form = useFormErrors();
  const ids = useId();

  async function load(start: string, end: string, evId: string, submitted: boolean) {
    const request = ++latest.current;
    setBusy(true); setStatus(null);
    const result = await moneyRequest<Report>(`/finance/report${query(start, end, evId)}`);
    if (request !== latest.current) return;
    setBusy(false);
    if (result.ok) { setReport(result.data); return; }
    if (result.code === "mfa_required" || result.code === "unauthenticated") void refresh();
    setReport(null);
    setStatus({ tone: "error", text: errorMessage(result.code, "finance") });
    if (submitted) form.failed(result.code);
  }
  // The default range loads once on arrival; later queries load when asked.
  const initial = useRef({ from, to });
  useEffect(() => {
    void load(initial.current.from, initial.current.to, "", false);
    let cancelled = false;
    void call(apiClient.GET("/finance/events")).then((res) => {
      if (!cancelled && res.ok) setEvents(res.data);
    });
    return () => { cancelled = true; };
  }, []);

  function submit() {
    const allowAllDatesForEvent = Boolean(eventId && !from && !to);
    if (!allowAllDatesForEvent && !form.validate({
      from: (v) => !v ? "Elegí la fecha de inicio." : null,
      to: (v) => !v ? "Elegí la fecha de fin." : from && v < from ? "La fecha «Hasta» no puede ser anterior a «Desde»." : null,
    })) return;
    void load(from, to, eventId, true);
  }

  async function downloadPdf() {
    setPdfBusy(true); setStatus(null);
    try {
      const result = await downloadFile(`/finance/report.pdf${query(from, to, eventId)}`);
      if (!result.ok) {
        const { code } = result;
        if (code === "mfa_required" || code === "unauthenticated") void refresh();
        setStatus({ tone: "error", text: errorMessage(code, "finance") });
        form.failed(code);
        return;
      }
      const url = URL.createObjectURL(result.blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = from && to ? `informe-de-caja-${from}-a-${to}.pdf` : `informe-de-caja-evento-${eventId}.pdf`;
      link.click();
      URL.revokeObjectURL(url);
    } catch {
      setStatus({ tone: "error", text: errorMessage("network", "finance") });
      form.failed("network");
    } finally {
      setPdfBusy(false);
    }
  }

  const valid = (!!from && !!to && from <= to) || (!!eventId && !from && !to);
  const names = new Map(report?.totals.map((t) => [t.categoryId, t.name]));
  const totals = (direction: "income" | "expense", title: string, none: string) => {
    const rows = report?.totals.filter((t) => t.direction === direction) ?? [];
    return <>
      <h3 id={`${ids}-${direction}`}>{title}</h3>
      {rows.length === 0 ? <p>{none}</p> : <ul className="report-list" aria-labelledby={`${ids}-${direction}`}>
        {rows.map((t) => <li key={t.categoryId}><span>{t.name}</span><span>{formatPesos(t.totalCents)}</span></li>)}
      </ul>}
    </>;
  };

  return <>
    <header className="page-header"><PageTitle>Informe de caja</PageTitle></header>
    <p><Link to="/caja">Volver a Caja</Link></p>
    <section className="panel">
      <form {...form.formProps} onSubmit={(event) => { event.preventDefault(); submit(); }}>
        <Field label="Desde" type="date" {...form.field("from")} value={from} onChange={(event) => setFrom(event.target.value)} />
        <Field label="Hasta" type="date" {...form.field("to")} value={to} onChange={(event) => setTo(event.target.value)} />
        <div className="field">
          <label htmlFor={`${ids}-event`}>Evento</label>
          <select id={`${ids}-event`} value={eventId} onChange={(event) => setEventId(event.target.value)}>
            <option value="">Todos los eventos</option>
            {events.map((ev) => <option key={ev.id} value={ev.id}>{ev.title}</option>)}
          </select>
        </div>
        <div className="panel__actions">
          <button className="button button--primary" disabled={busy}>Ver informe</button>
          {valid && <a className="button button--secondary" href={`/api/finance/report.csv${query(from, to, eventId)}`} download>Descargar CSV</a>}
          {valid && <button type="button" className="button button--secondary" disabled={pdfBusy} onClick={() => void downloadPdf()}>Descargar PDF</button>}
        </div>
      </form>
      <FormStatus status={status} {...form.statusProps} />
    </section>
    {report === undefined && <p>Cargando...</p>}
    {report && <>
      <section className="panel" aria-labelledby={`${ids}-summary`}>
        <h2 id={`${ids}-summary`}>Saldos</h2>
        {report.eventTitle && <p>Evento: <strong>{report.eventTitle}</strong></p>}
        {report.from && report.to && <p>Del {formatDate(report.from)} al {formatDate(report.to)}</p>}
        <dl className="report-summary">
          <div><dt>Saldo inicial</dt><dd>{formatPesos(report.openingCents)}</dd></div>
          <div><dt>Total de ingresos</dt><dd>{formatPesos(report.incomeCents)}</dd></div>
          <div><dt>Total de gastos</dt><dd>{formatPesos(report.expenseCents)}</dd></div>
          {report.netCents !== undefined && <div><dt>Saldo neto</dt><dd>{formatPesos(report.netCents)}</dd></div>}
          <div><dt>Saldo final</dt><dd>{formatPesos(report.closingCents)}</dd></div>
        </dl>
      </section>
      <section className="panel" aria-labelledby={`${ids}-totals`}>
        <h2 id={`${ids}-totals`}>{"Totales por categoría"}</h2>
        {totals("income", "Ingresos", "Sin ingresos en el rango.")}
        {totals("expense", "Gastos", "Sin gastos en el rango.")}
      </section>
      {(report.eventTotals?.length ?? 0) > 0 && (
        <section className="panel" aria-labelledby={`${ids}-events`}>
          <h2 id={`${ids}-events`}>Totales por evento</h2>
          <ul className="report-list" aria-labelledby={`${ids}-events`}>
            {report.eventTotals!.map((et) => (
              <li key={et.eventId}>
                <span>{et.eventTitle}</span>
                <span>Ingresos {formatPesos(et.incomeCents)} {"—"} Gastos {formatPesos(et.expenseCents)} {"—"} Neto {formatPesos(et.netCents)}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
      <section className="panel" aria-labelledby={`${ids}-entries`}>
        <h2 id={`${ids}-entries`}>Movimientos del rango</h2>
        {report.entries.length === 0 ? <p>No hay movimientos entre esas fechas.</p> : <ul>{report.entries.map((entry) => <li key={entry.id}>
          <strong>{entry.description}</strong> {"—"} {formatPesos(entry.amountCents)} ({entry.direction === "income" ? "Ingreso" : "Gasto"})<br />
          <span>{names.get(entry.categoryId)} {"—"} {formatDate(entry.date)}{entry.eventTitle ? ` — Evento: ${entry.eventTitle}` : ""}</span><br />
          Registrado por {entry.recordedBy}
        </li>)}</ul>}
      </section>
    </>}
  </>;
}
