import { useEffect, useState, type ReactNode } from "react";
import { call } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import type { components } from "../api/schema.gen.ts";
import { hasRole, useMe } from "../auth/session.tsx";
import { Icon } from "../components/Icon.tsx";
import { PageTitle } from "../components/Page.tsx";
import { formatLongDate, fromLocalInput } from "../lib/datetime.ts";
import { Link } from "../lib/router.tsx";
import { Schoolyard, Wave, type Scene } from "./Patio.tsx";

type Featured = components["schemas"]["FeaturedEventResponse"];
type EventDetails = components["schemas"]["FeaturedEvent"];

function sceneFor(event?: EventDetails): Scene {
  switch (event?.category) {
    case "cultural": return "books";
    case "deportiva": return event.sport === "football" ? "football" : "sports";
    case "solidaria": return "solidarity";
    case "recreativa": return "kite";
    default: return "school";
  }
}

function eventDate(day: string) {
  const instant = fromLocalInput(day + "T12:00");
  const weekday = new Date(instant).toLocaleDateString("es-AR", { weekday: "long", timeZone: "UTC" });
  return weekday.charAt(0).toUpperCase() + weekday.slice(1) + " " + formatLongDate(instant);
}

function EventDetails({ event }: { event: EventDetails }) {
  const { startsOn, endsOn, startTime, endTime, location } = event;
  const range = endsOn && endsOn !== startsOn;
  const hours = startTime && endTime ? `${startTime} a ${endTime}`
    : startTime ? `Desde las ${startTime}` : endTime ? `Hasta las ${endTime}` : null;
  return (
    <div className="patio__details">
      {startsOn && <time dateTime={startsOn}>{eventDate(startsOn)}{range && startTime && ` · ${startTime}`}</time>}
      {range && <time dateTime={endsOn}>Hasta el {eventDate(endsOn).toLowerCase()}{endTime && ` · ${endTime}`}</time>}
      {!range && hours && <p>{hours}</p>}
      {location && <p><bdi>{location}</bdi></p>}
    </div>
  );
}

export function HomeFeature({ children, hasCalendarShortcut }: { children: ReactNode; hasCalendarShortcut: boolean }) {
  const me = useMe();
  const member = Boolean(me.role && me.tenantId);
  const [data, setData] = useState<Featured>();
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (!member) return;
    let request: AbortController | undefined;
    let timer: number | undefined;
    let expiresAt = Infinity;

    function schedule(at: number) {
      window.clearTimeout(timer);
      if (!Number.isFinite(at)) return;
      const delay = Math.min(2_147_483_647, Math.max(0, at - Date.now()));
      timer = window.setTimeout(() => {
        if (Date.now() < at) schedule(at);
        else void refresh();
      }, delay);
    }

    async function refresh() {
      request?.abort();
      request = new AbortController();
      const { signal } = request;
      if (expiresAt <= Date.now()) {
        setData(undefined);
        expiresAt = Infinity;
        window.clearTimeout(timer);
      } else {
        schedule(expiresAt);
      }

      const result = await call(apiClient.GET("/featured-event", { signal, cache: "no-store" }));
      if (signal.aborted) return;
      setFailed(!result.ok);
      if (!result.ok) {
        window.clearTimeout(timer);
        expiresAt = Infinity;
        setData(undefined);
        return;
      }

      const { event } = result.data;
      expiresAt = event?.endsOn
        ? Date.parse(fromLocalInput(`${event.endsOn}T${event.endTime ?? "00:00"}`)) + (event.endTime ? 0 : 86_400_000)
        : Infinity;
      const now = Date.now();
      if (expiresAt <= now) {
        const { privateCalendar, publicSlug } = result.data;
        setData(publicSlug ? { privateCalendar, publicSlug } : { privateCalendar });
        schedule(now + 60_000);
        return;
      }
      setData(result.data);
      const startsAt = event?.startsOn ? Date.parse(fromLocalInput(`${event.startsOn}T${event.startTime ?? "00:00"}`)) : 0;
      schedule(startsAt > now ? Math.min(startsAt, expiresAt) : expiresAt);
    }

    function onVisibility() {
      if (document.visibilityState === "visible") void refresh();
    }
    document.addEventListener("visibilitychange", onVisibility);
    void refresh();
    return () => {
      document.removeEventListener("visibilitychange", onVisibility);
      window.clearTimeout(timer);
      request?.abort();
    };
  }, [member]);

  const privateAccess = me.mfa === "satisfied" && (hasCalendarShortcut || hasRole(me, "veedor"));
  const base = data?.privateCalendar
    ? (privateAccess ? "" : null)
    : data?.publicSlug ? `/escuela/${encodeURIComponent(data.publicSlug)}` : null;
  const event = base !== null ? data?.event : undefined;
  const scene = sceneFor(event);
  const fixture = scene === "football" && event?.hasSchedule;
  const action = base !== null && (event || !hasCalendarShortcut);

  return (
    <div className="patio__feature" data-accent={scene}>
      <div className="patio__copy">
        {children}
        <div aria-live="polite">
          <PageTitle>{event ? <bdi>{event.title}</bdi> : "¡Hola!"}</PageTitle>
          {event && <EventDetails event={event} />}
          {failed && <p>No pudimos cargar la actividad destacada.</p>}
        </div>
        {action && (
          <Link className="button button--primary patio__action"
            to={fixture ? `${base}/eventos/${encodeURIComponent(event.id)}/cronograma` : `${base}/calendario`}>
            {fixture ? "Ver fixture" : "Ver calendario"}
            <Icon name="arrow" />
          </Link>
        )}
      </div>
      <Schoolyard scene={scene} />
      <Wave />
    </div>
  );
}
