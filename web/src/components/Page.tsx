import { useEffect, useId, useRef, type ReactNode } from "react";
import { Icon, type IconName } from "./Icon.tsx";
import { hasNavigated, Link } from "../lib/router.tsx";

const SITE = "Centro de Estudiantes Tuc";

/** Sets the tab title, front-loaded with the page topic. */
export function useDocumentTitle(title: string) {
  useEffect(() => {
    document.title = `${title} · ${SITE}`;
  }, [title]);
}

/**
 * The page's single h1. After a client-side navigation it takes focus, so keyboard
 * and screen reader users start at the new content instead of the old link.
 */
export function PageTitle({ children, eyebrow }: { children: ReactNode; eyebrow?: string }) {
  const ref = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (hasNavigated()) ref.current?.focus();
  }, []);
  return (
    <div className="page-title">
      {eyebrow && <p className="eyebrow">{eyebrow}</p>}
      <h1 ref={ref} tabIndex={-1}>
        {children}
      </h1>
    </div>
  );
}

export function BrandMark() {
  return (
    <svg className="brand-mark" viewBox="0 0 40 40" aria-hidden="true" focusable="false">
      <path fill="var(--sun)" d="M10 1h15l7 7v17H10z" />
      <path fill="var(--cream)" d="M25 1v7h7z" />
      <path fill="none" stroke="var(--navy)" strokeWidth="3" d="m15 12 4 4 7-7" />
      <path fill="var(--blue)" d="M2 20h36v14H14l-9 6v-6H2z" />
      <path stroke="var(--cream)" strokeWidth="3" d="M8 24h24" />
    </svg>
  );
}

export function Wordmark() {
  return <span className="wordmark">Centro de Estudiantes <span>Tuc</span></span>;
}

export type Task = { title: string; text: string; icon: IconName; to: string; illustration?: ReactNode };

export function TaskList({ tasks }: { tasks: Task[] }) {
  const id = useId();
  return (
    <ul className="tasks">
      {tasks.map(({ title, text, icon, to, illustration }, index) => (
        <li key={to}>
          <Link className="task" to={to} aria-label={title} aria-describedby={`${id}-${index}`}>
            {illustration ?? <Icon name={icon} />}
            <div>
              <h3>{title}</h3>
              <p id={`${id}-${index}`}>{text}</p>
            </div>
            <Icon name="arrow" />
          </Link>
        </li>
      ))}
    </ul>
  );
}
