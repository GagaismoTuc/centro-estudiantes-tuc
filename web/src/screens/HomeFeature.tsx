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
    const controller = new AbortController();
    void call(apiClient.GET("/featured-event", { signal: controller.signal, cache: "no-store" })).then(result => {
      if (controller.signal.aborted) return;
      if (result.ok) setData(result.data);
      else setFailed(true);
    });
    return () => controller.abort();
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
