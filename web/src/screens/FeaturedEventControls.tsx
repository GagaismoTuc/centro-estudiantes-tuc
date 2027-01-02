import { useId, useLayoutEffect, useRef, useState, type FormEvent } from "react";
import type { components } from "../api/schema.gen.ts";
import { FormStatus, SubmitButton, type Status } from "../components/Form.tsx";
import { formatDate, fromLocalInput } from "../lib/datetime.ts";

type CalendarEvent = components["schemas"]["CalendarEvent"];

type Props = {
  events: CalendarEvent[];
  onSave: (eventId: string | null) => Promise<string | null>;
};

function eligibleEvents(events: CalendarEvent[]) {
  const now = Date.now();
  return events.filter((event) => {
    if (event.status !== "published") return false;
    const end = fromLocalInput(`${event.endsOn}T${event.endTime || "24:00"}`);
    return Date.parse(end) > now;
  });
}

export function FeaturedEventControls({ events, onSave }: Props) {
  const id = useId();
  const [draft, setDraft] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const [status, setStatus] = useState<Status>(null);
  const statusRef = useRef<HTMLDivElement>(null);
  const options = eligibleEvents(events);
  const saved = options.find((event) => event.featured)?.id ?? "";
  const selected = draft && !options.some((event) => event.id === draft) ? saved : (draft ?? saved);
  const failed = status?.tone === "error";

  useLayoutEffect(() => {
    if (status) statusRef.current?.focus();
  }, [status]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const pick = options.find((item) => item.id === selected);
    setPending(true);
    setStatus(null);
    const error = await onSave(pick?.id ?? null);
    setPending(false);
    setDraft(null);
    if (error) {
      setStatus({ tone: "error", text: error });
      return;
    }
    setStatus({ tone: "ok", text: pick ? `Destacamos «${pick.title}» en Inicio.` : "Volvimos a la selección automática." });
  }

  return (
    <form className="panel" noValidate onSubmit={(event) => void submit(event)}>
      <div className="field">
        <label htmlFor={id}>Evento destacado en Inicio</label>
        <p className="field__hint" id={`${id}-hint`}>
          Elegí un evento publicado o dejá la selección automática para mostrar el que esté en curso o el próximo.
        </p>
        <select
          id={id}
          name="eventId"
          disabled={pending}
          value={selected}
          aria-invalid={failed || undefined}
          aria-describedby={failed ? `${id}-hint ${id}-error` : `${id}-hint`}
          onChange={(event) => {
            setDraft(event.target.value);
            setStatus(null);
          }}
        >
          <option value="">Automática</option>
          {options.map((event) => (
            <option key={event.id} value={event.id}>
              {formatDate(event.startsOn)} · {event.title}
            </option>
          ))}
        </select>
      </div>
      <div className="panel__actions">
        <SubmitButton pending={pending}>Guardar selección</SubmitButton>
      </div>
      {failed ? (
        <div className="form-status" data-tone="error" role="alert" id={`${id}-error`} tabIndex={-1} ref={statusRef}>
          <p>{status.text}</p>
        </div>
      ) : (
        <FormStatus status={status} ref={statusRef} />
      )}
    </form>
  );
}
