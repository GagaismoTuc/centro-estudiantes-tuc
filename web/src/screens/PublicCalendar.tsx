import { useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import { call } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { errorMessage } from "../api/errors.ts";
import type { components } from "../api/schema.gen.ts";
import { Icon } from "../components/Icon.tsx";
import { EVENT_CATEGORIES, eventCategoryLabel, formatEventDateRange, formatEventTimeRange, isUpcomingEvent, type EventCategory } from "../lib/events.ts";
import { Link } from "../lib/router.tsx";

type PublicEvent = components["schemas"]["PublicEvent"];
type PublicSchoolYear = components["schemas"]["PublicSchoolYear"];

type FeedState =
  | { status: "idle" }
  | { status: "loading" }
  | { status: "error"; code: string }
  | { status: "ready"; events: PublicEvent[] };

function PublicEventCard({ ev, slug, yearId }: { ev: PublicEvent; slug: string; yearId: string }) {
  const timeRange = formatEventTimeRange(ev.startTime, ev.endTime);
  const yearParam = `ciclo=${encodeURIComponent(yearId)}`;
  const scheduleHref = `/escuela/${encodeURIComponent(slug)}/cronogramas?${yearParam}&evento=${encodeURIComponent(ev.id)}`;
  const rankingHref = ev.stageId
    ? `/escuela/${encodeURIComponent(slug)}/ranking?${yearParam}&etapa=${encodeURIComponent(ev.stageId)}`
    : null;

  return (
    <li className="calendar-card">
      <div className="calendar-card__header">
        <div>
          <h3 className="calendar-card__title">
            <bdi>{ev.title}</bdi>
          </h3>
          <p className="calendar-card__meta">
            <span>{formatEventDateRange(ev.startsOn, ev.endsOn)}</span>
            {timeRange && <span>{timeRange}</span>}
            {ev.location && (
              <span>
                <bdi>{ev.location}</bdi>
              </span>
            )}
          </p>
        </div>
        <div className="calendar-card__badges">
          <span className="badge">{eventCategoryLabel(ev.category)}</span>
          {ev.status === "cancelled" && (
            <span className="badge" data-tone="error">
              Cancelado
            </span>
          )}
          {ev.awardsPoints && (
            <span className="badge" data-tone="ok">
              Suma puntos para el ranking
            </span>
          )}
        </div>
      </div>

      {ev.description && (
        <p className="calendar-card__desc">
          <bdi>{ev.description}</bdi>
        </p>
      )}

      {ev.status === "cancelled" && ev.cancellationReason && (
        <p className="calendar-card__cancel-reason">
          <strong>Motivo de cancelación:</strong> <bdi>{ev.cancellationReason}</bdi>
        </p>
      )}

      {(ev.hasSchedule || rankingHref) && (
        <div className="calendar-card__actions">
          {ev.hasSchedule && (
            <Link className="button button--secondary button--small" to={scheduleHref}>
              Ver cronograma <Icon name="arrow" />
            </Link>
          )}
          {rankingHref && (
            <Link className="button button--secondary button--small" to={rankingHref}>
              Ver ranking <Icon name="arrow" />
            </Link>
          )}
        </div>
      )}
    </li>
  );
}

export function PublicCalendar({ slug, schoolYear }: { slug: string; schoolYear: PublicSchoolYear | null }) {
  const [feed, setFeed] = useState<FeedState>({ status: schoolYear ? "loading" : "idle" });
  const [categoryFilter, setCategoryFilter] = useState<"all" | EventCategory>("all");
  const requestSeqRef = useRef(0);

  const filterHeadingId = useId();
  const upcomingHeadingId = useId();
  const pastHeadingId = useId();

  const load = useCallback(async () => {
    const seq = ++requestSeqRef.current;
    if (!schoolYear) {
      setFeed({ status: "idle" });
      return;
    }
    setFeed({ status: "loading" });
    const result = await call(
      apiClient.GET("/public/schools/{slug}/events", {
        params: {
          path: { slug },
          query: { schoolYearId: schoolYear.id },
        },
      }),
    );
    if (seq !== requestSeqRef.current) return;
    if (result.ok) {
      const publicOnly = result.data.events.filter((ev) => ev.status === "published" || ev.status === "cancelled");
      setFeed({ status: "ready", events: publicOnly });
      return;
    }
    setFeed({ status: "error", code: result.code });
  }, [slug, schoolYear]);

  useEffect(() => {
    void load();
  }, [load]);

  const filtered = useMemo(() => {
    if (feed.status !== "ready") return [];
    if (categoryFilter === "all") return feed.events;
    return feed.events.filter((ev) => ev.category === categoryFilter);
  }, [feed, categoryFilter]);

  const upcoming = useMemo(() => filtered.filter((ev) => isUpcomingEvent(ev.endsOn)), [filtered]);
  const past = useMemo(() => filtered.filter((ev) => !isUpcomingEvent(ev.endsOn)), [filtered]);

  if (!schoolYear) {
    return (
      <section className="panel">
        <p className="muted">Todavía no hay ciclos lectivos publicados para mostrar el calendario.</p>
      </section>
    );
  }

  return (
    <>
      <section className="panel" aria-labelledby={filterHeadingId}>
        <h2 id={filterHeadingId}>Calendario anual</h2>
        <div className="filter-pills" role="group" aria-label="Filtrar por categoría">
          <button
            type="button"
            className="filter-pill"
            aria-pressed={categoryFilter === "all"}
            onClick={() => setCategoryFilter("all")}
          >
            Todas
          </button>
          {EVENT_CATEGORIES.map((item) => (
            <button
              key={item.value}
              type="button"
              className="filter-pill"
              aria-pressed={categoryFilter === item.value}
              onClick={() => setCategoryFilter(item.value)}
            >
              {item.label}
            </button>
          ))}
        </div>
      </section>

      {feed.status === "loading" && (
        <p className="loading" aria-busy="true">
          Cargando calendario…
        </p>
      )}

      {feed.status === "error" && (
        <section className="panel">
          <p className="lead">{errorMessage(feed.code)}</p>
          <div className="panel__actions">
            <button type="button" className="button button--primary" onClick={() => void load()}>
              Reintentar
            </button>
          </div>
        </section>
      )}

      {feed.status === "ready" && filtered.length === 0 && (
        <section className="panel">
          <p className="muted">
            {categoryFilter === "all"
              ? "No hay actividades publicadas para este ciclo lectivo."
              : `No hay actividades publicadas en la categoría «${eventCategoryLabel(categoryFilter)}».`}
          </p>
        </section>
      )}

      {feed.status === "ready" && upcoming.length > 0 && (
        <section className="panel" aria-labelledby={upcomingHeadingId}>
          <h2 id={upcomingHeadingId}>Próximas actividades</h2>
          <ul className="calendar-list">
            {upcoming.map((ev) => (
              <PublicEventCard key={ev.id} ev={ev} slug={slug} yearId={schoolYear.id} />
            ))}
          </ul>
        </section>
      )}

      {feed.status === "ready" && past.length > 0 && (
        <section className="panel" aria-labelledby={pastHeadingId}>
          <h2 id={pastHeadingId}>Actividades pasadas</h2>
          <ul className="calendar-list">
            {past.map((ev) => (
              <PublicEventCard key={ev.id} ev={ev} slug={slug} yearId={schoolYear.id} />
            ))}
          </ul>
        </section>
      )}
    </>
  );
}
