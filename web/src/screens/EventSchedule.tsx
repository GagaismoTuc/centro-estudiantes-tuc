import { useEffect, useState, type FormEvent } from "react";
import { call } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { errorMessage } from "../api/errors.ts";
import type { components } from "../api/schema.gen.ts";
import { ConfirmDialog } from "../components/ConfirmDialog.tsx";
import { Field, FormStatus, useFormErrors, type Status } from "../components/Form.tsx";
import { PageTitle, useDocumentTitle } from "../components/Page.tsx";
import { formatDate } from "../lib/datetime.ts";
import { Link } from "../lib/router.tsx";
import { BlockSummary, blockStatuses } from "./PublicSchedule.tsx";

type Schema = components["schemas"];
type Schedule = Schema["EventScheduleResponse"];
type Block = Schema["ScheduleBlock"];
type Editor = { block?: Block; quick: boolean };
type Options = { courses: Schema["Course"][]; stages: Schema["RankingStage"][]; spaces: string[] };

function RankingLink({ block, courses }: { block: Block; courses: Options["courses"] }) {
  const participants = block.participantMode === "all" ? courses : block.courses;
  if (!block.stageId && !block.disciplineId && !participants.length) return null;
  const query = new URLSearchParams({ schoolYearId: block.schoolYearId });
  if (block.stageId) query.set("stageId", block.stageId);
  if (block.disciplineId) query.set("disciplineId", block.disciplineId);
  for (const course of participants) query.append("courseIds", course.id);
  return <Link className="button button--secondary" to={"/ranking?" + query}>Cargar puntos</Link>;
}

function focusAlert(node: HTMLParagraphElement | null) {
  node?.focus();
}

export function EventSchedule({ id }: { id: string }) {
  useDocumentTitle("Cronograma");
  const [schedule, setSchedule] = useState<Schedule>();
  const [options, setOptions] = useState<Options>();
  const [editor, setEditor] = useState<Editor>();
  const [removing, setRemoving] = useState<Block>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    const signal = controller.signal;
    async function load() {
      const result = await call(apiClient.GET("/events/{id}/schedule", { params: { path: { id } }, signal }));
      if (signal.aborted) return;
      if (!result.ok) return setError(errorMessage(result.code));
      setSchedule(result.data);
      if (!result.data.canManage) return;
      const years = await call(apiClient.GET("/school-years", { signal }));
      if (signal.aborted) return;
      if (!years.ok) return setError(errorMessage(years.code));
      const schoolYearId = result.data.event.schoolYearId;
      if (!years.data.schoolYears.some((year) => year.id === schoolYearId && year.status === "active")) return;
      const params = { query: { schoolYearId } };
      const [courses, stages, spaces] = await Promise.all([
        call(apiClient.GET("/courses", { params, signal })),
        call(apiClient.GET("/ranking/stages", { params, signal })),
        call(apiClient.GET("/schedule-spaces", { signal })),
      ]);
      if (signal.aborted) return;
      if (!courses.ok) return setError(errorMessage(courses.code));
      if (!stages.ok) return setError(errorMessage(stages.code));
      if (!spaces.ok) return setError(errorMessage(spaces.code));
      setOptions({
        courses: courses.data.courses.filter((course) => !course.archivedAt),
        stages: stages.data.stages, spaces: spaces.data.spaces,
      });
    }
    void load();
    return () => controller.abort();
  }, [id]);

  async function enable() {
    if (!schedule || busy) return;
    setBusy(true);
    setError("");
    const result = await call(apiClient.PATCH("/events/{id}/schedule", {
      params: { path: { id } }, body: { scheduleEnabled: true },
    }));
    setBusy(false);
    if (!result.ok) return setError(errorMessage(result.code));
    setSchedule({ ...schedule, event: result.data });
  }

  async function remove(blockId: string) {
    if (!schedule || busy) return;
    setRemoving(undefined);
    setBusy(true);
    setError("");
    const result = await call(apiClient.DELETE("/events/{id}/schedule/blocks/{blockId}", { params: { path: { id, blockId } } }));
    setBusy(false);
    if (!result.ok) return setError(errorMessage(result.code));
    setSchedule({ ...schedule, blocks: schedule.blocks.filter((b) => b.id !== blockId) });
  }

  function saved(block: Block) {
    if (!schedule || !options) return;
    const blocks = [...schedule.blocks.filter((b) => b.id !== block.id), block];
    blocks.sort((a, b) => a.day.localeCompare(b.day) || a.startTime.localeCompare(b.startTime));
    setSchedule({ ...schedule, blocks });
    if (block.space && !options.spaces.includes(block.space)) {
      setOptions({ ...options, spaces: [...options.spaces, block.space] });
    }
    setEditor(undefined);
    setError("");
  }

  return (
    <>
      <header className="page-header">
        <PageTitle eyebrow="Calendario">Cronograma</PageTitle>
        <Link to="/calendario">Volver al calendario</Link>
      </header>
      {error && <p role="alert" tabIndex={-1} ref={focusAlert}>{error}</p>}
      {!schedule && !error && <p role="status">Cargando cronograma…</p>}
      {schedule && <section className="panel">
        <h2 className="calendar-card__title">{schedule.event.title}</h2>
        {!schedule.event.scheduleEnabled ? (
          options ? <button type="button" className="button button--primary" disabled={busy} onClick={enable}>Activar cronograma</button>
            : <p>Este evento no tiene un cronograma activo.</p>
        ) : (
          <>
            {options && !editor && <button type="button" className="button button--primary" disabled={busy}
              onClick={() => setEditor({ quick: false })}>Agregar bloque</button>}
            {options && editor && !editor.block && <BlockForm event={schedule.event} editor={editor} options={options}
              onSave={saved} onCancel={() => setEditor(undefined)} />}
            {!schedule.blocks.length && !editor && <p>Todavía no hay bloques.</p>}
            <ul className="calendar-list">
              {schedule.blocks.map((block) => (
                <li key={block.id} className="calendar-card">
                  <span>{formatDate(block.day)}</span>
                  <BlockSummary block={block} />
                  {options && editor?.block?.id === block.id && <BlockForm event={schedule.event} editor={editor} options={options}
                    onSave={saved} onCancel={() => setEditor(undefined)} />}
                  {options && !editor && <div className="calendar-card__actions">
                    <button className="button button--primary" disabled={busy} onClick={() => setEditor({ block, quick: true })}>Cambio rápido</button>
                    <button className="button button--secondary" disabled={busy} onClick={() => setEditor({ block, quick: false })}>Editar bloque</button>
                    <button className="button button--secondary" disabled={busy} onClick={() => setRemoving(block)}>Eliminar bloque</button>
                    {block.status === "finished" && <RankingLink block={block} courses={options.courses} />}
                  </div>}
                </li>
              ))}
            </ul>
          </>
        )}
      </section>}
      {removing && <ConfirmDialog title="Eliminar bloque" confirmLabel="Eliminar" onConfirm={() => void remove(removing.id)}
        onCancel={() => setRemoving(undefined)}>¿Querés eliminar «{removing.title}» del cronograma?</ConfirmDialog>}
    </>
  );
}

function BlockForm({ event, editor: { block, quick }, options, onSave, onCancel }: {
  event: Schedule["event"];
  editor: Editor;
  options: Options;
  onSave: (block: Block) => void;
  onCancel: () => void;
}) {
  const form = useFormErrors();
  const [status, setStatus] = useState<(Status & { code?: string }) | null>(null);
  const errorId = (code: string) => status?.code === code ? form.statusProps.id : undefined;
  const [busy, setBusy] = useState(false);
  const [stage, setStage] = useState((block ? block.stageId : event.stageId) ?? "");
  const [all, setAll] = useState(block?.participantMode !== "courses");
  const [selectionError, setSelectionError] = useState(false);
  const disciplines = options.stages.find((item) => item.id === stage)?.disciplines ?? [];

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (busy) return;
    const data = new FormData(e.currentTarget);
    const read = (name: string) => String(data.get(name) ?? "").trim();
    setStatus(null);
    const valid = form.validate({
      title: (v) => !v.trim() || [...v.trim()].length > 200 ? "Escribí un título de hasta 200 caracteres." : null,
      day: (v) => v < event.startsOn || v > event.endsOn ? errorMessage("day_out_of_event_range") : null,
      startTime: (v) => !v ? "Indicá la hora de inicio." : null,
      endTime: (v) => v && v < read("startTime") ? errorMessage("invalid_time") : null,
      space: (v) => [...v.trim()].length > 200 ? errorMessage("invalid_space") : null,
      statusNote: (v) => [...v.trim()].length > 500 ? errorMessage("invalid_status_note") : null,
      pointsAtStake: (v) => v && (!Number.isInteger(Number(v)) || Number(v) < 1 || Number(v) > 1000000)
        ? "Ingresá un número entero de 1 a 1.000.000." : null,
    });
    if (!valid) {
      setStatus({ tone: "error", text: "Revisá los campos marcados." });
      return;
    }
    const courseIds = data.getAll("course").map(String);
    const active = block?.courses.filter((course) => !course.archived) ?? [];
    const sameCourses = !all && block?.participantMode === "courses" &&
      active.length === courseIds.length && active.every((course) => courseIds.includes(course.id));
    if (!quick && !all && !sameCourses && !courseIds.length) {
      setSelectionError(true);
      e.currentTarget.querySelector<HTMLInputElement>("[name=course]")?.focus();
      return;
    }
    const shift = read("shift");
    const timing = {
      day: read("day"), startTime: read("startTime"), endTime: read("endTime") || null,
      shift: (shift || null) as Block["shift"], space: read("space") || null,
      status: read("status") as Block["status"], statusNote: read("statusNote") || null,
    };
    const full: Schema["CreateScheduleBlockRequest"] = {
      ...timing, title: read("title"), participantMode: all ? "all" : "courses",
      ...(sameCourses ? {} : { courseIds }),
      stageId: stage || null, disciplineId: read("discipline") || null,
      pointsAtStake: read("pointsAtStake") ? Number(read("pointsAtStake")) : null,
    };
    setBusy(true);
    const id = event.id;
    const result = block
      ? await call(apiClient.PATCH("/events/{id}/schedule/blocks/{blockId}", {
          params: { path: { id, blockId: block.id } }, body: quick ? timing : full,
        }))
      : await call(apiClient.POST("/events/{id}/schedule/blocks", { params: { path: { id } }, body: full }));
    setBusy(false);
    if (result.ok) return onSave(result.data);
    setStatus({ tone: "error", code: result.code, text: errorMessage(result.code) });
    form.failed(result.code);
  }

  return (
    <form className="schedule-form" {...form.formProps} onSubmit={submit} aria-label={quick ? "Cambio rápido" : "Bloque"}>
      {!quick && <Field {...form.field("title")} label="Título" defaultValue={block?.title} />}
      <Field {...form.field("day")} invalidBy={errorId("day_out_of_event_range")} label="Día" type="date" min={event.startsOn} max={event.endsOn} defaultValue={block?.day ?? event.startsOn} />
      <Field {...form.field("startTime")} label="Inicio" type="time" defaultValue={block?.startTime} />
      <Field {...form.field("endTime")} label="Fin (opcional)" type="time" defaultValue={block?.endTime ?? ""} />
      <label className="field">Turno
        <select name="shift" defaultValue={block?.shift ?? ""}>
          <option value="">Sin turno</option><option value="morning">Mañana</option><option value="afternoon">Tarde</option>
        </select>
      </label>
      <Field {...form.field("space")} label="Espacio" list="schedule-spaces" defaultValue={block?.space} />
      <datalist id="schedule-spaces">{options.spaces.map((space) => <option key={space} value={space} />)}</datalist>
      <label className="field">Estado
        <select name="status" defaultValue={block?.status ?? "scheduled"}>
          {Object.entries(blockStatuses).map(([value, label]) => <option value={value} key={value}>{label}</option>)}
        </select>
      </label>
      <Field {...form.field("statusNote")} label="Nota de estado" defaultValue={block?.statusNote ?? ""} />
      {!quick && <>
        <fieldset aria-invalid={errorId("invalid_participants") ? true : undefined} aria-describedby={errorId("invalid_participants")}>
          <legend>Participantes</legend>
          {block?.courses.some((course) => course.archived) && (
            <p className="field__hint">Si cambiás los participantes, se quitarán los cursos archivados de este bloque.</p>
          )}
          <label><input type="checkbox" checked={all} disabled={!options.courses.length && all}
            onChange={(e) => { setAll(e.target.checked); setSelectionError(false); }} /> Todos los cursos</label>
          {!all && options.courses.map((course) => (
            <label key={course.id}>
              <input type="checkbox" name="course" value={course.id} defaultChecked={block?.courses.some((c) => c.id === course.id)}
                aria-invalid={selectionError || status?.code === "invalid_participants" || undefined}
                aria-describedby={selectionError ? "course-error" : errorId("invalid_participants")}
                onChange={() => setSelectionError(false)} />
              {course.name}
            </label>
          ))}
          {selectionError && <p role="alert" id="course-error">{errorMessage("invalid_participants")}</p>}
        </fieldset>
        <label className="field">Etapa
          <select aria-invalid={errorId("invalid_ranking_link") ? true : undefined} aria-describedby={errorId("invalid_ranking_link")}
            value={stage} onChange={(e) => setStage(e.target.value)}>
            <option value="">Sin etapa</option>
            {options.stages.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
          </select>
        </label>
        <label className="field">Disciplina
          <select aria-invalid={errorId("invalid_ranking_link") ? true : undefined} aria-describedby={errorId("invalid_ranking_link")}
            key={stage} name="discipline" disabled={!stage} defaultValue={stage === block?.stageId ? block?.disciplineId ?? "" : ""}>
            <option value="">Sin disciplina</option>
            {disciplines.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
          </select>
        </label>
        <Field {...form.field("pointsAtStake")} label="Puntos en juego" inputMode="numeric" defaultValue={block?.pointsAtStake ?? ""} />
      </>}
      <div role="alert"><FormStatus {...form.statusProps} status={status} /></div>
      <div className="calendar-card__actions">
        <button className="button button--primary" disabled={busy} type="submit">Guardar bloque</button>
        <button className="button button--secondary" disabled={busy} type="button" onClick={onCancel}>Cancelar</button>
      </div>
    </form>
  );
}
