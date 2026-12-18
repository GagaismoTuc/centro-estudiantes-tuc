import { useEffect, useRef, useState } from "react";
import { errorMessage } from "../api/errors.ts";
import { moneyRequest, type MoneyResult } from "../api/money.ts";
import type { components } from "../api/schema.gen.ts";
import { formatDate, formatDateTime } from "../lib/datetime.ts";
import { formatPesos } from "../lib/money.ts";

type ExactCents<T> = { [K in keyof T]: K extends `${string}Cents` ? string : ExactCents<T[K]> };
type Summary = ExactCents<components["schemas"]["PublicAccountabilityReport"]>;

export function PublicAccountability({ slug, onEmpty }: { slug: string; onEmpty: () => void }) {
  const [reports, setReports] = useState<MoneyResult<Summary[]> | null>(null);
  const [attempt, setAttempt] = useState(0);
  const message = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    const controller = new AbortController();
    const path = `/public/schools/${encodeURIComponent(slug)}/accountability-reports`;
    void moneyRequest<Summary[]>(path, { signal: controller.signal, cache: "no-store" }).then(result => {
      if (controller.signal.aborted) return;
      if (result.ok ? !result.data.length : result.code === "not_found") onEmpty();
      else setReports(result);
    });
    return () => controller.abort();
  }, [slug, attempt, onEmpty]);
  useEffect(() => {
    if (attempt || (reports && !reports.ok)) message.current?.focus();
  }, [reports, attempt]);

  return <section className="panel" aria-label="Rendición">
    <h2>Rendición</h2>
    <p ref={reports?.ok ? message : undefined} tabIndex={-1}>La caja es continua. Acá ves todas las rendiciones públicas, sin importar el ciclo elegido.</p>
    {!reports && <p ref={message} tabIndex={-1} role="status">Cargando rendiciones…</p>}
    {reports && !reports.ok && <>
      <p ref={message} tabIndex={-1} role="alert">{errorMessage(reports.code)}</p>
      <button type="button" className="button button--secondary"
        onClick={() => { setReports(null); setAttempt(n => n + 1); }}>Reintentar</button>
    </>}
    {reports?.ok && reports.data.map((report, index) => (
      <article key={index} aria-label={report.term} style={{ overflowWrap: "anywhere" }}>
        <h3><bdi>{report.term}</bdi></h3>
        <p>Del {formatDate(report.from)} al {formatDate(report.to)} · Publicada el {formatDateTime(report.publishedAt)}</p>
        <dl className="report-summary">
          <div><dt>Saldo inicial</dt><dd>{formatPesos(report.openingCents)}</dd></div>
          <div><dt>Saldo final</dt><dd>{formatPesos(report.closingCents)}</dd></div>
        </dl>
        {report.totals.length > 0 && <>
          <h4>Totales por categoría</h4>
          <ul className="report-list">{report.totals.map((total, i) => (
            <li key={i}>
              <span>{total.direction === "income" ? "Ingreso" : "Gasto"} · <bdi>{total.name}</bdi></span>
              <span>{formatPesos(total.totalCents)}</span>
            </li>
          ))}</ul>
        </>}
        {report.eventTotals.length > 0 && <>
          <h4>Totales por evento</h4>
          <ul className="report-list">{report.eventTotals.map((event, i) => (
            <li key={i}>
              <bdi>{event.eventTitle}</bdi>
              <span>Ingresos {formatPesos(event.incomeCents)} · Gastos {formatPesos(event.expenseCents)} · Neto {formatPesos(event.netCents)}</span>
            </li>
          ))}</ul>
        </>}
      </article>
    ))}
  </section>;
}
