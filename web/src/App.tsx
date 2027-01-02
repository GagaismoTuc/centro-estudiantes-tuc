import { useLayoutEffect, useRef, type JSX } from "react";
import { errorMessage } from "./api/errors.ts";
import { canReadNotes, hasRole, homeFor, SessionProvider, useSession } from "./auth/session.tsx";
import { AppShell } from "./components/AppShell.tsx";
import { AuthLayout } from "./components/AuthLayout.tsx";
import { useDocumentTitle } from "./components/Page.tsx";
import { captureFragmentToken } from "./lib/fragment.ts";
import { destinationFor, readNext, safeNext, withNext } from "./lib/next.ts";
import { Redirect, usePathname, usePathnameSelector } from "./lib/router.tsx";
import { Claim } from "./screens/Claim.tsx";
import { Invitation } from "./screens/Invitation.tsx";
import { CommissionPanel } from "./screens/CommissionPanel.tsx";
import { Election } from "./screens/Election.tsx";
import { Calculator } from "./screens/Calculator.tsx";
import { ContactHeadings } from "./screens/ContactHeadings.tsx";
import { Contacts } from "./screens/Contacts.tsx";
import { SharedDirectory } from "./screens/SharedDirectory.tsx";
import { Home } from "./screens/Home.tsx";
import { EventBudgets } from "./screens/EventBudgets.tsx";
import { Finance } from "./screens/Finance.tsx";
import { FundReport } from "./screens/FundReport.tsx";
import { AccountabilityReports } from "./screens/AccountabilityReports.tsx";
import { Dues } from "./screens/Dues.tsx";
import { MfaEnroll } from "./screens/MfaEnroll.tsx";
import { MfaVerify } from "./screens/MfaVerify.tsx";
import { Members } from "./screens/Members.tsx";
import { Notes } from "./screens/Notes.tsx";
import { ResetPassword } from "./screens/ResetPassword.tsx";
import { PublicSchoolPortal } from "./screens/PublicSchoolPortal.tsx";
import { Calendar } from "./screens/Calendar.tsx";
import { EventSchedule } from "./screens/EventSchedule.tsx";
import { Ranking } from "./screens/Ranking.tsx";
import { SchoolYears } from "./screens/SchoolYears.tsx";
import { SignIn } from "./screens/SignIn.tsx";
import { Roster } from "./screens/Roster.tsx";
import { NotFound, Security } from "./screens/Simple.tsx";
import { VerifyEmail } from "./screens/VerifyEmail.tsx";

function publicSchoolSlug(path: string): string | null {
  if (path === "/escuela" || path === "/escuela/") return "";
  if (!path.startsWith("/escuela/")) return null;
  const rest = path.slice("/escuela/".length);
  const slash = rest.indexOf("/");
  const raw = slash === -1 ? rest : rest.slice(0, slash);
  try {
    return decodeURIComponent(raw);
  } catch {
    return raw;
  }
}

export function App() {
  // Before any request: move an emailed `#token=` out of the address bar.
  captureFragmentToken();
  const portalSlug = usePathnameSelector(publicSchoolSlug);
  if (portalSlug !== null) {
    return <PublicSchoolPortal slug={portalSlug} />;
  }
  return (
    <SessionProvider>
      <Routes />
    </SessionProvider>
  );
}

const publicRoutes: Record<string, () => JSX.Element> = {
  "/ingresar": SignIn,
  "/alta": Claim,
  "/invitacion": Invitation,
  "/verificar": VerifyEmail,
  "/restablecer": ResetPassword,
};

const shellRoutes: Record<string, { page: string; Screen: () => JSX.Element }> = {
  "/": { page: "Inicio", Screen: Home },
  "/caja": { page: "Caja", Screen: Finance },
  "/caja/informe": { page: "Informe", Screen: FundReport },
  "/caja/rendiciones": { page: "Rendiciones", Screen: AccountabilityReports },
  "/cuotas": { page: "Cuotas", Screen: Dues },
  "/padron": { page: "Padrón", Screen: Roster },
  "/miembros": { page: "Miembros", Screen: Members },
  "/eleccion": { page: "Elección", Screen: Election },
  "/centro-de-estudiantes": { page: "Centro de estudiantes", Screen: CommissionPanel },
  "/ciclos": { page: "Ciclos lectivos", Screen: SchoolYears },
  "/calendario": { page: "Calendario", Screen: Calendar },
  "/ranking": { page: "Ranking intercursos", Screen: () => <Ranking /> },
  "/presupuestos": { page: "Presupuestos", Screen: EventBudgets },
  "/calculadora": { page: "Calculadora", Screen: Calculator },
  "/contactos": { page: "Contactos", Screen: Contacts },
  "/contactos/compartido": { page: "Directorio compartido", Screen: SharedDirectory },
  "/contactos/rubros": { page: "Rubros", Screen: ContactHeadings },
  "/notas": { page: "Notas", Screen: Notes },
  "/seguridad": { page: "Seguridad", Screen: Security },
};

function Routes() {
  const path = usePathname();
  const { session } = useSession();

  if (session.status === "loading") {
    return (
      <p className="loading" aria-busy="true">
        Cargando…
      </p>
    );
  }

  const Public = publicRoutes[path];
  if (Public) return <Public />;
  const isMfaRoute = path === "/seguridad/activar" || path === "/seguridad/verificar";
  const nextFromHere = isMfaRoute ? readNext(window.location.search) : safeNext(path + window.location.search);
  if (session.status === "error") return <SessionError code={session.code} />;
  if (session.status === "anon") return <Redirect to={withNext("/ingresar", nextFromHere)} />;

  // Two-factor comes first: until it is done, the only place to go is its screen.
  const me = session.me;
  const home = homeFor(me);
  if (isMfaRoute || home !== "/") {
    if (path !== home) return <Redirect to={destinationFor(home, nextFromHere)} />;
    return home === "/seguridad/activar" ? <MfaEnroll /> : <MfaVerify />;
  }
  if (path === "/notas" && !canReadNotes(me)) return <Redirect to="/" />;
  if (path === "/centro-de-estudiantes" && hasRole(me, "veedor")) return <Redirect to="/eleccion" />;
  if ((path === "/padron" || path === "/miembros") && !hasRole(me, "school_admin")) return <Redirect to="/" />;
  if ((path === "/eleccion" || path === "/centro-de-estudiantes" || path === "/cuotas" || path === "/ciclos" || path === "/calendario" || path === "/ranking") && me.role === null) return <Redirect to="/" />;

  const eventId = /^\/eventos\/([^/]+)\/cronograma\/?$/.exec(path)?.[1];
  if (eventId) {
    if (me.role === null) return <Redirect to="/" />;
    return <AppShell page="Cronograma"><EventSchedule key={eventId} id={eventId} /></AppShell>;
  }

  const route = shellRoutes[path];
  return (
    <AppShell page={route?.page ?? "No encontrada"}>{route ? <route.Screen /> : <NotFound />}</AppShell>
  );
}

function SessionError({ code }: { code: string }) {
  useDocumentTitle("No pudimos cargar la página");
  const message = useRef<HTMLParagraphElement>(null);
  useLayoutEffect(() => {
    message.current?.focus();
  }, []);
  const { refresh } = useSession();
  return (
    <AuthLayout>
      <div className="page-title">
        <h1>No pudimos cargar la página</h1>
      </div>
      <p className="lead" role="alert" tabIndex={-1} ref={message}>
        No pudimos verificar tu sesión. <span>{errorMessage(code)}</span>
      </p>
      <button type="button" className="button button--primary button--block" onClick={() => void refresh()}>
        Reintentar
      </button>
    </AuthLayout>
  );
}
