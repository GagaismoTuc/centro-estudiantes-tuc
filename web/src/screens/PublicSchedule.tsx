import { useEffect, useState } from "react";
import { call, type Result } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { errorMessage } from "../api/errors.ts";
import type { components } from "../api/schema.gen.ts";
import { formatDate } from "../lib/datetime.ts";
import { formatEventTimeRange } from "../lib/events.ts";

type Feed = components["schemas"]["PublicEventScheduleResponse"];
type Block = components["schemas"]["PublicScheduleBlock"];

export const blockStatuses = {
  scheduled: "Programado",
  in_progress: "En curso",
  finished: "Finalizado",
  rescheduled: "Reprogramado",
};

export function BlockSummary({ block }: { block: Block }) {
  const names = block.courses.map((course) => course.name);
  const participants = block.participantMode === "all" ? "Todos los cursos" : names.join(names.length === 2 ? " vs. " : ", ");
  return (
    <>
      <div className="calendar-card__header">
        <strong>{formatEventTimeRange(block.startTime, block.endTime)}</strong>
        <span className="badge" data-tone={block.status === "finished" ? "ok" : undefined}>
          {blockStatuses[block.status]}
        </span>
      </div>
      <h3 className="calendar-card__title"><bdi>{block.title}</bdi></h3>
      <p className="calendar-card__desc"><bdi>{participants}</bdi></p>
      <div className="calendar-card__meta">
        {block.shift && <span>{block.shift === "morning" ? "Mañana" : "Tarde"}</span>}
        {block.space && <bdi>{block.space}</bdi>}
        {block.pointsAtStake != null && <span>{block.pointsAtStake === 1 ? "1 punto" : block.pointsAtStake + " puntos"} en juego</span>}
      </div>
      {block.statusNote && <p className="calendar-card__cancel-reason"><bdi>{block.statusNote}</bdi></p>}
    </>
  );
}

export function PublicSchedule({ slug, eventId, onYear }: {
  slug: string;
  eventId: string;
  onYear: (yearId: string | null) => void;
}) {
  const [feed, setFeed] = useState<Result<Feed>>();
  const [refresh, setRefresh] = useState(0);
  const [loading, setLoading] = useState(true);
  const [day, setDay] = useState("");
  const [shift, setShift] = useState("");

  useEffect(() => () => onYear(null), [onYear]);

  useEffect(() => {
    const controller = new AbortController();
    void call(apiClient.GET("/public/schools/{slug}/events/{eventId}/schedule", {
      params: { path: { slug, eventId } }, signal: controller.signal,
    })).then((result) => {
      if (controller.signal.aborted) return;
      onYear(result.ok ? result.data.event.schoolYearId : null);
      setFeed(result);
      setLoading(false);
    });
    return () => controller.abort();
  }, [slug, eventId, refresh, onYear]);

  const blocks = feed?.ok ? feed.data.blocks : [];
  const days = [...new Set(blocks.map((block) => block.day))].sort();
  const current = days.includes(day) ? day : days[0];
  const visible = blocks.filter((block) => block.day === current && (!shift || block.shift === shift));

  return (
    <section className="panel" aria-label="Cronograma" aria-busy={loading}>
      <div className="calendar-card__header">
        <h2 className="calendar-card__title">{feed?.ok ? feed.data.event.title : "Cronograma"}</h2>
        <button className="button button--primary" type="button" disabled={loading}
          onClick={() => { setLoading(true); setRefresh((n) => n + 1); }}>
          {loading ? "Actualizando…" : "Actualizar"}
        </button>
      </div>
      {feed && !feed.ok && <p role="alert">{feed.code === "not_found" ? "Este cronograma no está disponible." : errorMessage(feed.code)}</p>}
      {feed?.ok && (days.length === 0 ? <p>Todavía no hay actividades en este cronograma.</p> : (
        <>
          <div className="portal-year-row">
            <label className="field">Día
              <select value={current} onChange={(e) => setDay(e.target.value)}>
                {days.map((date) => <option key={date} value={date}>{formatDate(date)}</option>)}
              </select>
            </label>
            <label className="field">Turno
              <select value={shift} onChange={(e) => setShift(e.target.value)}>
                <option value="">Todos</option>
                <option value="morning">Mañana</option>
                <option value="afternoon">Tarde</option>
              </select>
            </label>
          </div>
          {visible.length === 0 && <p role="status">No hay actividades en ese turno. Elegí otro turno o día.</p>}
          <ul className="calendar-list">
            {visible.map((block) => <li className="calendar-card" key={block.id}><BlockSummary block={block} /></li>)}
          </ul>
        </>
      ))}
    </section>
  );
}
