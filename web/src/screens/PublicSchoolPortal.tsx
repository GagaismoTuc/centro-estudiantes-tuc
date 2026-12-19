import { useCallback, useEffect, useId, useRef, useState } from "react";
import { call } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { errorMessage } from "../api/errors.ts";
import type { components } from "../api/schema.gen.ts";
import { Icon, type IconName } from "../components/Icon.tsx";
import { BrandMark, PageTitle, useDocumentTitle } from "../components/Page.tsx";
import { ThemeSwitch } from "../components/ThemeSwitch.tsx";
import { formatDate } from "../lib/datetime.ts";
import { Link, navigate, usePathname, usePathnameSelector } from "../lib/router.tsx";
import { PublicAccountability } from "./PublicAccountability.tsx";
import { PublicCalendar } from "./PublicCalendar.tsx";
import { PublicSchedule } from "./PublicSchedule.tsx";
import { PublicRanking } from "./PublicRanking.tsx";

type PublicSchool = components["schemas"]["PublicSchool"];
type PublicSchoolYear = components["schemas"]["PublicSchoolYear"];
type PortalView = "home" | "calendario" | "cronogramas" | "ranking" | "rendicion" | "unknown";

function portalView(pathname: string): PortalView {
  if (!pathname.startsWith("/escuela/")) return "home";
  const rest = pathname.slice("/escuela/".length);
  const slash = rest.indexOf("/");
  if (slash === -1) return "home";
  const sub = rest.slice(slash);
  if (sub === "" || sub === "/") return "home";
  if (sub === "/rendicion" || sub === "/rendicion/") return "rendicion";
  if (sub === "/calendario" || sub === "/calendario/") return "calendario";
  if (sub === "/cronogramas" || sub.startsWith("/cronogramas/")) return "cronogramas";
  if (sub === "/ranking" || sub.startsWith("/ranking/")) return "ranking";
  return "unknown";
}

type PortalState =
  | { status: "loading" }
  | { status: "not_found" }
  | { status: "error"; code: string }
  | { status: "ready"; school: PublicSchool };

function initialYearId(years: PublicSchoolYear[], search: string): string {
  const fromQuery = new URLSearchParams(search).get("ciclo");
  if (fromQuery && years.some((y) => y.id === fromQuery)) {
    return fromQuery;
  }
  return years.find((y) => y.status === "active")?.id ?? years[0]?.id ?? "";
}

function PortalHeader() {
  return (
    <header className="portal-header">
      <div className="portal-brand">
        <BrandMark />
        <span className="portal-brand__title">Centro de Estudiantes</span>
      </div>
      <ThemeSwitch />
    </header>
  );
}

/** Public unauthenticated School portal rendered outside SessionProvider (ADR 0008). */
export function PublicSchoolPortal({ slug }: { slug: string }) {
  if (!slug) {
    return <MissingSchool />;
  }
  return <LoadedSchoolPortal key={slug} slug={slug} />;
}

function MissingSchool() {
  useDocumentTitle("Escuela no encontrada");
  return (
    <div className="portal">
      <a className="skip-link" href="#contenido">
        Saltar al contenido
      </a>
      <PortalHeader />
      <main id="contenido" className="portal-main" tabIndex={-1}>
        <header className="page-header">
          <PageTitle eyebrow="Portal público">No encontramos esta escuela</PageTitle>
        </header>
        <section className="panel">
          <p>
            Esta dirección no corresponde a ninguna escuela con portal público activo. Revisá el enlace con tu centro de
            estudiantes.
          </p>
        </section>
      </main>
    </div>
  );
}

function LoadedSchoolPortal({ slug }: { slug: string }) {
  const pathname = usePathname();
  const eventId = /^\/escuela\/[^/]+\/eventos\/([^/]+)\/cronograma\/?$/.exec(pathname)?.[1];
  const view = eventId ? "cronogramas" : portalView(pathname);
  const [state, setState] = useState<PortalState>({ status: "loading" });
  const search = usePathnameSelector(() => window.location.search);
  const [scheduleYear, setScheduleYear] = useState<{ eventId: string; yearId: string } | null>(null);
  const onScheduleYear = useCallback((yearId: string | null) => {
    setScheduleYear(eventId && yearId ? { eventId, yearId } : null);
  }, [eventId]);
  const hideReports = useCallback(() => {
    setState(current => current.status === "ready"
      ? { ...current, school: { ...current.school, publicAccountabilityEnabled: false } }
      : current);
  }, []);
  const missingSection = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (view === "rendicion") missingSection.current?.focus();
  }, [state, view]);
  const selectId = useId();
  const yearHeadingId = useId();
  const sectionsHeadingId = useId();

  useDocumentTitle(
    state.status === "ready"
      ? view === "calendario"
        ? `Calendario · ${state.school.schoolName}`
        : view === "ranking"
          ? `Ranking · ${state.school.schoolName}`
          : view === "rendicion" && state.school.publicAccountabilityEnabled
            ? `Rendición · ${state.school.schoolName}`
            : state.school.schoolName
      : state.status === "not_found"
        ? "Escuela no encontrada"
        : "Portal escolar",
  );

  const portalRequest = useRef(0);
  const load = useCallback(async () => {
    const version = ++portalRequest.current;
    setState({ status: "loading" });
    const result = await call(apiClient.GET("/public/schools/{slug}", { params: { path: { slug } } }));
    if (version !== portalRequest.current) return;
    if (result.ok) {
      setState({ status: "ready", school: result.data });
      return;
    }
    if (result.code === "not_found") {
      setState({ status: "not_found" });
      return;
    }
    setState({ status: "error", code: result.code });
  }, [slug]);

  useEffect(() => {
    void load();
    return () => { portalRequest.current++; };
  }, [load]);

  if (state.status === "not_found") {
    return <MissingSchool />;
  }

  if (state.status === "loading") {
    return (
      <div className="portal">
        <a className="skip-link" href="#contenido">
          Saltar al contenido
        </a>
        <PortalHeader />
        <main id="contenido" className="portal-main" tabIndex={-1}>
          <p className="loading" aria-busy="true">
            Cargando…
          </p>
        </main>
      </div>
    );
  }

  if (state.status === "error") {
    return (
      <div className="portal">
        <a className="skip-link" href="#contenido">
          Saltar al contenido
        </a>
        <PortalHeader />
        <main id="contenido" className="portal-main" tabIndex={-1}>
          <header className="page-header">
            <PageTitle eyebrow="Portal público">No pudimos cargar el portal</PageTitle>
          </header>
          <section className="panel">
            <p className="lead">{errorMessage(state.code)}</p>
            <div className="panel__actions">
              <button type="button" className="button button--primary" onClick={() => void load()}>
                Reintentar
              </button>
            </div>
          </section>
        </main>
      </div>
    );
  }

  const { school } = state;
  const selectedYearId = eventId
    ? (scheduleYear?.eventId === eventId ? scheduleYear.yearId : new URLSearchParams(search).get("ciclo") ?? "")
    : initialYearId(school.schoolYears, search);
  const selectedYear = school.schoolYears.find((y) => y.id === selectedYearId) ?? null;
  const encodedSlug = encodeURIComponent(slug);
  const yearQuery = selectedYear ? `?ciclo=${encodeURIComponent(selectedYear.id)}` : "";
  const homeHref = `/escuela/${encodedSlug}${yearQuery}`;
  const calendarHref = `/escuela/${encodedSlug}/calendario${yearQuery}`;
  const rankingHref = `/escuela/${encodedSlug}/ranking${yearQuery}`;
  const scheduleHref = `/escuela/${encodedSlug}/cronogramas${yearQuery}`;
  const reportsHref = `/escuela/${encodedSlug}/rendicion${yearQuery}`;

  function onYearChange(nextId: string) {
    const url = new URL(window.location.href);
    url.searchParams.set("ciclo", nextId);
    url.searchParams.delete("etapa");
    navigate((eventId ? `/escuela/${encodedSlug}/cronogramas` : url.pathname) + url.search, { replace: true });
  }

  const sections: { title: string; text: string; icon: IconName; to?: string }[] = [
    {
      title: "Ranking",
      text: "Tabla de posiciones entre cursos y detalle de puntos auditados.",
      icon: "trophy",
      to: rankingHref,
    },
    {
      title: "Calendario",
      text: "Actividades publicadas y avisos del ciclo lectivo seleccionado.",
      icon: "calendar",
      to: calendarHref,
    },
    {
      title: "Cronogramas",
      text: "Elegí un evento del calendario para ver los horarios, espacios y cruces.",
      icon: "calendar",
      to: scheduleHref,
    },
  ];
  if (school.publicAccountabilityEnabled) {
    sections.push({
      title: "Rendición",
      text: "Resúmenes financieros publicados por la comisión directiva, sin datos personales.",
      icon: "wallet",
      to: reportsHref,
    });
  }

  return (
    <div className="portal">
      <a className="skip-link" href="#contenido">
        Saltar al contenido
      </a>
      <PortalHeader />
      <main id="contenido" className="portal-main" tabIndex={-1}>
        <header className="page-header">
          <div>
            <PageTitle eyebrow="Portal público">
              <bdi>{school.schoolName}</bdi>
            </PageTitle>
          </div>
        </header>

        <nav aria-label="Portal público" className="portal-nav">
          <Link to={homeHref} className="portal-nav__item" aria-current={view === "home" ? "page" : undefined}>
            Inicio
          </Link>
          <Link to={rankingHref} className="portal-nav__item" aria-current={view === "ranking" ? "page" : undefined}>
            Ranking
          </Link>
          <Link to={calendarHref} className="portal-nav__item" aria-current={view === "calendario" ? "page" : undefined}>
            Calendario
          </Link>
          <Link to={scheduleHref} className="portal-nav__item" aria-current={view === "cronogramas" ? "page" : undefined}>
            Cronogramas
          </Link>
          {school.publicAccountabilityEnabled && (
            <Link to={reportsHref} className="portal-nav__item" aria-current={view === "rendicion" ? "page" : undefined}>
              Rendición
            </Link>
          )}
        </nav>

        {(!eventId || selectedYear) && <section className="panel" aria-labelledby={yearHeadingId}>
          <h2 id={yearHeadingId}>Estado del ciclo</h2>
          {school.schoolYears.length === 0 ? (
            <p className="muted">Todavía no hay ciclos lectivos publicados para esta escuela.</p>
          ) : (
            selectedYear && (
              <>
                <div className="portal-year-row">
                  <div className="field portal-year-select">
                    <label htmlFor={selectId}>Ciclo lectivo</label>
                    <select id={selectId} value={selectedYear.id} onChange={(e) => onYearChange(e.target.value)}>
                      {school.schoolYears.map((y) => (
                        <option key={y.id} value={y.id}>
                          {y.name} {y.status === "active" ? "(Vigente)" : "(Cerrado)"}
                        </option>
                      ))}
                    </select>
                  </div>
                  <span className="badge" data-tone={selectedYear.status === "active" ? "ok" : undefined}>
                    {selectedYear.status === "active" ? "Activo" : "Cerrado"}
                  </span>
                </div>
                {selectedYear.status === "active" ? (
                  <p className="muted">Ciclo lectivo vigente de la escuela.</p>
                ) : (
                  <p className="muted">
                    Archivo histórico cerrado
                    {selectedYear.closedAt ? ` el ${formatDate(selectedYear.closedAt.slice(0, 10))}` : ""}. Sus registros
                    son de solo lectura.
                  </p>
                )}
              </>
            )
          )}
        </section>}

        {view === "home" && (
          <>
            {selectedYear && <PublicRanking key={selectedYearId} slug={slug} schoolYear={selectedYear} />}

            <section aria-labelledby={sectionsHeadingId}>
              <h2 id={sectionsHeadingId} className="section-title">
                Secciones del portal
              </h2>
              <ul className="cards">
                {sections.map((section) => (
                  <li key={section.title}>
                    {section.to ? (
                      <Link to={section.to} className="card card--link">
                        <span className="card__icon">
                          <Icon name={section.icon} />
                        </span>
                        <h3 className="card__title">{section.title}</h3>
                        <span className="card__text">{section.text}</span>
                        <span className="card__cta">
                          Abrir <Icon name="arrow" />
                        </span>
                      </Link>
                    ) : (
                      <div className="card card--muted">
                        <span className="card__icon">
                          <Icon name={section.icon} />
                        </span>
                        <h3 className="card__title">{section.title}</h3>
                        <span className="card__text">{section.text}</span>
                        <span className="badge">Próximamente</span>
                      </div>
                    )}
                  </li>
                ))}
              </ul>
            </section>
          </>
        )}

        {view === "ranking" && <PublicRanking key={selectedYearId} slug={slug} schoolYear={selectedYear} />}

        {view === "calendario" && <PublicCalendar key={selectedYearId} slug={slug} schoolYear={selectedYear} />}

        {view === "cronogramas" && (eventId ? (
          <PublicSchedule key={pathname} slug={slug} eventId={eventId} onYear={onScheduleYear} />
        ) : (
          <PublicCalendar key={selectedYearId} slug={slug} schoolYear={selectedYear} />
        ))}

        {view === "rendicion" && school.publicAccountabilityEnabled && (
          <PublicAccountability slug={slug} onEmpty={hideReports} />
        )}

        {(view === "unknown" || (view === "rendicion" && !school.publicAccountabilityEnabled)) && (
          <section className="panel">
            <h2 ref={missingSection} tabIndex={-1}>No encontramos esta sección</h2>
            <p className="muted">Podés volver al inicio del portal escolar o abrir el calendario.</p>
            <div className="panel__actions">
              <Link className="button button--secondary button--small" to={calendarHref}>
                Ver calendario
              </Link>
              <Link className="button button--secondary button--small" to={homeHref}>
                Ir al inicio
              </Link>
            </div>
          </section>
        )}

        <p className="muted small">
          Portal público sin inicio de sesión. No se muestran nombres personales ni datos de estudiantes menores de edad.
        </p>
      </main>
    </div>
  );
}
