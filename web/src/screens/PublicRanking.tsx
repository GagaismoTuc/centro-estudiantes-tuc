import { useEffect, useId, useMemo, useRef, useState, type CSSProperties } from "react";
import { call } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { errorMessage } from "../api/errors.ts";
import type { components } from "../api/schema.gen.ts";
import { formatDate } from "../lib/datetime.ts";
import { formatPoints, formatRank, sanitizeHexColor } from "../lib/ranking.ts";

type PublicCourseBreakdownResponse = components["schemas"]["PublicCourseBreakdownResponse"];
type PublicCourseSummary = components["schemas"]["PublicCourseSummary"];
type PublicPointEntry = components["schemas"]["PublicPointEntry"];
type PublicRankingResponse = components["schemas"]["PublicRankingResponse"];
type PublicSchoolYear = components["schemas"]["PublicSchoolYear"];

interface BreakdownState {
  status: "loading" | "ready" | "error";
  data?: PublicCourseBreakdownResponse;
  error?: string;
}

function PublicEntryItem({ entry }: { entry: PublicPointEntry }) {
  return (
    <li className="ranking-breakdown__entry">
      <div className="ranking-breakdown__entry-top">
        <span className="muted small">{formatDate(entry.occurredOn)}</span>
        <span
          className={`ranking-breakdown__points ${
            entry.points < 0 ? "ranking-points--neg" : "ranking-points--pos"
          }`}
        >
          {formatPoints(entry.points)}
        </span>
      </div>
      <p className="ranking-breakdown__reason">
        <bdi>{entry.reason}</bdi>
      </p>
      {entry.detail && (
        <p className="muted small">
          <bdi>{entry.detail}</bdi>
        </p>
      )}
      {(entry.reversedByEntryId || entry.reversesEntryId) && (
        <div className="ranking-breakdown__badges">
          {entry.reversedByEntryId && <span className="badge">Revertido</span>}
          {entry.reversesEntryId && <span className="badge">Reversa</span>}
        </div>
      )}
    </li>
  );
}

function PublicCourseChip({ course }: { course: Pick<PublicCourseSummary, "name" | "color" | "badge"> }) {
  const safeColor = sanitizeHexColor(course.color);
  const style = safeColor ? ({ "--course-color": safeColor } as CSSProperties) : undefined;
  return (
    <span className="ranking-course-chip" style={style}>
      {safeColor && <span className="ranking-course-swatch" aria-hidden="true" />}
      <span className="ranking-course-chip__name">
        <bdi>{course.name}</bdi>
      </span>
      {course.badge && (
        <span className="badge ranking-course-chip__badge">
          <bdi>{course.badge}</bdi>
        </span>
      )}
    </span>
  );
}

export function PublicRanking({
  slug,
  schoolYear,
}: {
  slug: string;
  schoolYear: PublicSchoolYear | null;
}) {
  const baseId = useId();
  const headingId = `${baseId}-heading`;
  const [ranking, setRanking] = useState<PublicRankingResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [expandedCourses, setExpandedCourses] = useState<Record<string, boolean>>({});
  const [breakdowns, setBreakdowns] = useState<Record<string, BreakdownState>>({});
  const requestSeqRef = useRef(0);
  const breakdownSeqRef = useRef(0);

  const highlightedStageId = useMemo(() => {
    if (typeof window === "undefined") return "";
    return new URLSearchParams(window.location.search).get("etapa")?.trim() ?? "";
  }, [typeof window !== "undefined" ? window.location.search : ""]);

  useEffect(() => {
    setExpandedCourses({});
    setBreakdowns({});
    breakdownSeqRef.current += 1;

    if (!schoolYear) {
      setRanking(null);
      setLoading(false);
      setError(null);
      return;
    }

    const yearId = schoolYear.id;
    const seq = ++requestSeqRef.current;
    setLoading(true);
    setError(null);

    async function load() {
      const res = await call(
        apiClient.GET("/public/schools/{slug}/ranking", {
          params: { path: { slug }, query: { schoolYearId: yearId } },
        }),
      );
      if (seq !== requestSeqRef.current) return;
      setLoading(false);
      if (!res.ok) {
        setRanking(null);
        setError(errorMessage(res.code, "ranking"));
        return;
      }
      setRanking(res.data);
    }

    void load();
  }, [slug, schoolYear?.id]);

  const champions = useMemo(() => {
    if (!schoolYear || schoolYear.status !== "closed" || !ranking) return [];
    const flagged = ranking.standings.filter((s) => s.isChampion);
    if (flagged.length > 0) return flagged;
    if (schoolYear.championCourseIds.length === 0) return [];
    const ids = new Set(schoolYear.championCourseIds);
    return ranking.standings.filter((s) => ids.has(s.course.id));
  }, [schoolYear, ranking]);

  const highlightedStage = useMemo(() => {
    if (!highlightedStageId || !ranking) return null;
    return ranking.stages.find((st) => st.id === highlightedStageId) ?? null;
  }, [highlightedStageId, ranking]);

  async function toggleBreakdown(courseId: string) {
    const nextExpanded = !expandedCourses[courseId];
    setExpandedCourses((prev) => ({ ...prev, [courseId]: nextExpanded }));
    if (!nextExpanded || !schoolYear) return;

    const existing = breakdowns[courseId];
    if (existing?.status === "ready" || existing?.status === "loading") return;

    const seqSnapshot = breakdownSeqRef.current;
    setBreakdowns((prev) => ({ ...prev, [courseId]: { status: "loading" } }));
    const res = await call(
      apiClient.GET("/public/schools/{slug}/ranking/courses/{courseId}", {
        params: { path: { slug, courseId }, query: { schoolYearId: schoolYear.id } },
      }),
    );
    if (seqSnapshot !== breakdownSeqRef.current) return;
    if (!res.ok) {
      setBreakdowns((prev) => ({
        ...prev,
        [courseId]: { status: "error", error: errorMessage(res.code, "ranking") },
      }));
      return;
    }
    setBreakdowns((prev) => ({
      ...prev,
      [courseId]: { status: "ready", data: res.data },
    }));
  }

  return (
    <section className="panel" aria-labelledby={headingId}>
      <h2 id={headingId}>Ranking intercursos</h2>

      {!schoolYear && (
        <p className="muted">Todavía no hay ciclos lectivos publicados para mostrar posiciones.</p>
      )}

      {schoolYear && loading && !ranking && !error && (
        <p className="muted">Cargando ranking…</p>
      )}

      {schoolYear && error && (
        <div className="form-status" data-tone="error" role="alert">
          <p>{error}</p>
        </div>
      )}

      {schoolYear && ranking && (
        <div className="ranking-stack">
          {champions.length > 0 && (
            <div
              className="ranking-champion-banner"
              role="region"
              aria-label={champions.length === 1 ? "Campeón del ciclo" : "Campeones del ciclo"}
            >
              <p className="ranking-champion-banner__label">
                {champions.length === 1 ? "Campeón del ciclo" : "Campeones del ciclo"}
              </p>
              <div className="ranking-champion-banner__names">
                {champions.map((c) => (
                  <PublicCourseChip key={c.course.id} course={c.course} />
                ))}
              </div>
            </div>
          )}

          {highlightedStage && (
            <p className="ranking-notice" role="status">
              Etapa destacada: <strong><bdi>{highlightedStage.name}</bdi></strong>
            </p>
          )}

          {ranking.standings.length === 0 ? (
            <p className="muted">Todavía no hay cursos con puntaje en este ciclo lectivo.</p>
          ) : (
            <ol className="ranking-board">
              {ranking.standings.map((standing) => {
                const courseId = standing.course.id;
                const safeColor = sanitizeHexColor(standing.course.color);
                const style = safeColor
                  ? ({ "--course-color": safeColor } as CSSProperties)
                  : undefined;
                const isExpanded = Boolean(expandedCourses[courseId]);
                const breakdown = breakdowns[courseId];
                const panelId = `${baseId}-breakdown-${courseId}`;

                return (
                  <li
                    key={courseId}
                    className="ranking-board__item ranking-board__item--expandable"
                    data-top={standing.rank <= 3 ? String(standing.rank) : undefined}
                    style={style}
                  >
                    <div className="ranking-board__summary">
                      <span className="ranking-board__rank">{formatRank(standing.rank)}</span>
                      <div className="ranking-board__course">
                        <PublicCourseChip course={standing.course} />
                        {standing.isChampion && (
                          <span className="badge" data-tone="ok">
                            Campeón
                          </span>
                        )}
                      </div>
                      <div className="ranking-board__right">
                        <span
                          className={`ranking-board__points ${
                            standing.totalPoints < 0 ? "ranking-points--neg" : "ranking-points--pos"
                          }`}
                        >
                          {formatPoints(standing.totalPoints)}
                        </span>
                        <button
                          type="button"
                          className="button button--secondary button--small"
                          aria-expanded={isExpanded}
                          aria-controls={panelId}
                          onClick={() => void toggleBreakdown(courseId)}
                        >
                          {isExpanded ? "Ocultar detalle" : "Ver detalle"}
                          <span className="visually-hidden"> de {standing.course.name}</span>
                        </button>
                      </div>
                    </div>

                    {isExpanded && (
                      <div id={panelId} className="ranking-breakdown">
                        {breakdown?.status === "loading" && (
                          <p className="muted small">Cargando desglose de puntos…</p>
                        )}
                        {breakdown?.status === "error" && (
                          <div className="form-status" data-tone="error" role="alert">
                            <p>{breakdown.error}</p>
                          </div>
                        )}
                        {breakdown?.status === "ready" && breakdown.data && (
                          <>
                            {breakdown.data.stages.length === 0 ? (
                              <p className="muted small">
                                Este curso todavía no tiene movimientos registrados.
                              </p>
                            ) : (
                              <div className="ranking-breakdown__stages">
                                {breakdown.data.stages.map((st) => (
                                  <div
                                    key={st.stage.id}
                                    className="ranking-breakdown__stage"
                                    data-highlighted={
                                      highlightedStageId && st.stage.id === highlightedStageId
                                        ? "true"
                                        : undefined
                                    }
                                  >
                                    <div className="ranking-breakdown__stage-head">
                                      <h3>
                                        <bdi>{st.stage.name}</bdi>
                                      </h3>
                                      <span
                                        className={
                                          st.subtotalPoints < 0
                                            ? "ranking-points--neg"
                                            : "ranking-points--pos"
                                        }
                                      >
                                        {formatPoints(st.subtotalPoints)}
                                      </span>
                                    </div>

                                    {st.stageEntries.length > 0 && (
                                      <div className="ranking-breakdown__group">
                                        <p className="muted small">Movimientos generales de etapa</p>
                                        <ul className="ranking-breakdown__entries">
                                          {st.stageEntries.map((entry) => (
                                            <PublicEntryItem key={entry.id} entry={entry} />
                                          ))}
                                        </ul>
                                      </div>
                                    )}

                                    {st.disciplines.map((disc) => (
                                      <div
                                        key={disc.discipline.id}
                                        className="ranking-breakdown__group"
                                      >
                                        <div className="ranking-breakdown__disc-head">
                                          <h4>
                                            <bdi>{disc.discipline.name}</bdi>
                                          </h4>
                                          <span
                                            className={`small ${
                                              disc.subtotalPoints < 0
                                                ? "ranking-points--neg"
                                                : "ranking-points--pos"
                                            }`}
                                          >
                                            {formatPoints(disc.subtotalPoints)}
                                          </span>
                                        </div>
                                        {disc.entries.length > 0 && (
                                          <ul className="ranking-breakdown__entries">
                                            {disc.entries.map((entry) => (
                                              <PublicEntryItem key={entry.id} entry={entry} />
                                            ))}
                                          </ul>
                                        )}
                                      </div>
                                    ))}
                                  </div>
                                ))}
                              </div>
                            )}
                          </>
                        )}
                      </div>
                    )}
                  </li>
                );
              })}
            </ol>
          )}
        </div>
      )}
    </section>
  );
}
