import { useCallback, useEffect, useId, useState } from "react";
import { call } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { errorMessage } from "../api/errors.ts";
import type { components } from "../api/schema.gen.ts";
import { Icon, type IconName } from "../components/Icon.tsx";
import { BrandMark, PageTitle, useDocumentTitle } from "../components/Page.tsx";
import { ThemeSwitch } from "../components/ThemeSwitch.tsx";
import { formatDate } from "../lib/datetime.ts";

type PublicSchool = components["schemas"]["PublicSchool"];
type PublicSchoolYear = components["schemas"]["PublicSchoolYear"];

type PortalState =
  | { status: "loading" }
  | { status: "not_found" }
  | { status: "error"; code: string }
  | { status: "ready"; school: PublicSchool };

function initialYearId(years: PublicSchoolYear[]): string {
  const fromQuery = new URLSearchParams(window.location.search).get("ciclo");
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
  return <LoadedSchoolPortal slug={slug} />;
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
  const [state, setState] = useState<PortalState>({ status: "loading" });
  const [selectedYearId, setSelectedYearId] = useState("");
  const selectId = useId();
  const yearHeadingId = useId();
  const sectionsHeadingId = useId();

  useDocumentTitle(state.status === "ready" ? state.school.schoolName : state.status === "not_found" ? "Escuela no encontrada" : "Portal escolar");

  const load = useCallback(async () => {
    setState({ status: "loading" });
    const result = await call(apiClient.GET("/public/schools/{slug}", { params: { path: { slug } } }));
    if (result.ok) {
      setState({ status: "ready", school: result.data });
      setSelectedYearId(initialYearId(result.data.schoolYears));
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
  const selectedYear = school.schoolYears.find((y) => y.id === selectedYearId) ?? school.schoolYears[0] ?? null;

  function onYearChange(nextId: string) {
    setSelectedYearId(nextId);
    const url = new URL(window.location.href);
    url.searchParams.set("ciclo", nextId);
    window.history.replaceState(null, "", url.pathname + url.search);
  }

  const sections: { title: string; text: string; icon: IconName }[] = [
    {
      title: "Ranking",
      text: "Tabla de posiciones entre cursos y detalle de puntos auditados.",
      icon: "users",
    },
    {
      title: "Calendario",
      text: "Actividades publicadas y avisos del ciclo lectivo seleccionado.",
      icon: "calendar",
    },
    {
      title: "Cronogramas",
      text: "Horarios, espacios y cruces por jornada con actualización liviana.",
      icon: "home",
    },
  ];
  if (school.publicAccountabilityEnabled) {
    sections.push({
      title: "Rendición",
      text: "Resúmenes financieros publicados por la comisión directiva, sin datos personales.",
      icon: "wallet",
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

        <section className="panel" aria-labelledby={yearHeadingId}>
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
        </section>

        <section aria-labelledby={sectionsHeadingId}>
          <h2 id={sectionsHeadingId} className="section-title">
            Secciones del portal
          </h2>
          <ul className="cards">
            {sections.map((section) => (
              <li key={section.title}>
                <div className="card card--muted">
                  <span className="card__icon">
                    <Icon name={section.icon} />
                  </span>
                  <h3 className="card__title">{section.title}</h3>
                  <span className="card__text">{section.text}</span>
                  <span className="badge">Próximamente</span>
                </div>
              </li>
            ))}
          </ul>
        </section>

        <p className="muted small">
          Portal público sin inicio de sesión. No se muestran nombres personales ni datos de estudiantes menores de edad.
        </p>
      </main>
    </div>
  );
}
