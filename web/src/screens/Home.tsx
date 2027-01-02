import { useState } from "react";
import { call } from "../api/call.ts";
import { apiClient } from "../api/client.ts";
import { errorMessage } from "../api/errors.ts";
import { canReadNotes, hasRole, roleLabels, useMe } from "../auth/session.tsx";
import { FormStatus, type Status } from "../components/Form.tsx";
import { Icon } from "../components/Icon.tsx";
import { PageTitle, type Task, useDocumentTitle } from "../components/Page.tsx";
import { formatLongDate, fromLocalInput } from "../lib/datetime.ts";
import { Link } from "../lib/router.tsx";
import { illustrations, Schoolyard, Wave } from "./Patio.tsx";
import "./patio.css";

declare const __PATIO_PREVIEW__: {
  title: string;
  startsOn: string;
  startTime: string;
  endTime: string;
  location: string;
  description: string;
} | undefined;

function eventDate(day: string) {
  const instant = fromLocalInput(day + "T12:00");
  const weekday = new Date(instant).toLocaleDateString("es-AR", { weekday: "long", timeZone: "UTC" });
  return weekday.charAt(0).toUpperCase() + weekday.slice(1) + " " + formatLongDate(instant);
}

function VerifyEmailBanner({ email }: { email: string }) {
  const [status, setStatus] = useState<Status>(null);
  const [pending, setPending] = useState(false);

  async function send() {
    setPending(true);
    const result = await call(apiClient.POST("/auth/email/verification"));
    setPending(false);
    setStatus(
      result.ok
        ? { tone: "ok", text: `Te enviamos un enlace nuevo a ${email}. Vence en 48 horas.` }
        : { tone: "error", text: errorMessage(result.code) },
    );
  }

  return (
    <section className="banner" aria-labelledby="verify-title">
      <Icon name="mail" />
      <div className="banner__body">
        <h2 id="verify-title">Verificá tu mail</h2>
        <p>
          Cuando creaste la cuenta te enviamos un enlace a <bdi>{email}</bdi>. Abrilo para poder ingresar con un enlace y
          recuperar tu contraseña si la olvidás.
        </p>
        <p className="muted small">¿No lo encontrás? Revisá el correo no deseado. Si pedís otro, el enlace anterior deja de servir.</p>
        <FormStatus status={status} />
      </div>
      <button type="button" className="button button--secondary" disabled={pending} onClick={() => void send()}>
        Reenviar
      </button>
    </section>
  );
}

export function Home() {
  useDocumentTitle("Inicio");
  const me = useMe();
  const officer = hasRole(me, "officer");
  const admin = hasRole(me, "school_admin");
  const fair = (officer || admin) && typeof __PATIO_PREVIEW__ !== "undefined" ? __PATIO_PREVIEW__ : null;
  const shortcuts: Omit<Task, "icon">[] = [];
  if (admin) {
    shortcuts.push({ title: "Padrón", text: "Cargá el padrón y entregá códigos de acceso.", to: "/padron" });
  }
  if (officer || admin) {
    shortcuts.push({ title: "Calendario", text: "Revisá las actividades y los avisos del ciclo.", to: "/calendario" });
  }
  const tasks: (Task & { icon: keyof typeof illustrations })[] = [];
  if (me.role !== null) {
    tasks.push(
      { title: "Elección", text: "Consultá el estado de la elección.", icon: "ballot", to: "/eleccion" },
      {
        title: "Caja",
        text: officer ? "Registrá ingresos y gastos del centro." : "Consultá las rendiciones de cuentas del centro.",
        icon: "wallet",
        to: "/caja",
      },
    );
  }
  if (canReadNotes(me)) {
    tasks.push({
      title: "Notas",
      text: officer ? "Prepará notas y descargalas en Word." : "Consultá el registro y descargá las notas en Word.",
      icon: "note",
      to: "/notas",
    });
  }
  if (officer || admin) {
    tasks.push({ title: "Ranking", text: "Revisá los puntos por curso y etapa.", icon: "trophy", to: "/ranking" });
  }

  return (
    <>
      <p className="patio__school page-header__school">
        {me.tenantName !== null && me.role ? (
          <>
            <bdi>{me.tenantName}</bdi><span className="visually-hidden"> · </span>{roleLabels(me)}
          </>
        ) : (
          "Sin escuela"
        )}
      </p>
      <div className="patio">
        <div className="patio__feature">
          <div className="patio__copy">
            {shortcuts.map(({ title, text, to }) => (
              <Link key={to} to={to} className="patio__shortcut" aria-label={title} aria-describedby={to.slice(1)}>
                <strong>{title}</strong>
                <svg viewBox="0 0 20 20" aria-hidden="true">
                  <path d="M3 17 17 3M4 3h13v13" stroke="currentColor" strokeWidth="2.5" fill="none" />
                </svg>
                <span className="visually-hidden" id={to.slice(1)}>{text}</span>
              </Link>
            ))}
            <PageTitle>{fair ? fair.title : "¡Hola!"}</PageTitle>
            {fair && (
              <>
                <time dateTime={fair.startsOn}>{eventDate(fair.startsOn)}</time>
                <p className="patio__when">{fair.startTime} a {fair.endTime} <span>{fair.location}</span></p>
                <p className="patio__invite">{fair.description}</p>
              </>
            )}
          </div>
          <Schoolyard />
          <Wave />
        </div>

        {!me.emailVerified && <VerifyEmailBanner email={me.email} />}

        {me.role === null && (
          <section className="banner" aria-labelledby="no-school-title">
            <Icon name="alert" />
            <div className="banner__body">
              <h2 id="no-school-title">Todavía no estás en ninguna escuela</h2>
              <p>Si tu escuela te dio un código de acceso, canjealo para sumarte.</p>
            </div>
            <Link className="button button--primary" to="/alta">
              Canjear código
            </Link>
          </section>
        )}

        {tasks.length > 0 && (
          <section className="patio__dock" aria-labelledby="modules-title">
            <h2 id="modules-title" className="visually-hidden">Accesos rápidos</h2>
            {tasks.map(({ title, text, icon, to }) => (
              <Link key={to} to={to} className="patio__task" aria-label={title} aria-describedby={icon}>
                {illustrations[icon]}
                <strong>{title}</strong>
                <span id={icon}>{text}</span>
              </Link>
            ))}
          </section>
        )}
      </div>
    </>
  );
}
