import { NavLink, Outlet } from "react-router";
import logoUrl from "../../../assets/brand/kaizen-gaucho-logo.webp";
import { Greeting } from "../features/auth/Greeting";
import { LogoutButton } from "../features/auth/LogoutButton";
import { CAPTURE_INPUT_ID } from "../features/inbox/CaptureForm";
import { useInboxItems } from "../features/inbox/queries";
import { strings } from "../shared/lib/i18n";
import "./AppShell.css";

function focusCapture() {
  document.getElementById(CAPTURE_INPUT_ID)?.focus();
}

/** Marco de la app privada: barra lateral en escritorio, barra inferior y botón "+" en móvil. */
export function AppShell() {
  const inbox = useInboxItems();

  return (
    <div className="app-shell">
      <aside className="app-sidebar">
        <div className="app-brand">
          <img src={logoUrl} alt="" width={32} height={32} />
          <span>{strings.appName}</span>
        </div>
        <button type="button" className="app-capture" onClick={focusCapture}>
          {strings.shell.capture}
        </button>
        <nav aria-label={strings.shell.nav} className="app-nav">
          <NavLink to="/" end className="app-nav-item">
            {strings.shell.inbox}
            {/* El espacio hace que el nombre accesible sea "Inbox 3", no "Inbox3". */}
            {inbox.data && (
              <>
                {" "}
                <span className="app-nav-count">{inbox.data.count}</span>
              </>
            )}
          </NavLink>
          <button type="button" disabled className="app-nav-item is-disabled">
            {strings.shell.today}
          </button>
          <button type="button" disabled className="app-nav-item is-disabled">
            {strings.shell.kanban}
          </button>
          <button type="button" disabled className="app-nav-item is-disabled">
            {strings.shell.projects}
          </button>
          <button type="button" disabled className="app-nav-item is-disabled app-nav-guide">
            {strings.shell.guide}
          </button>
        </nav>
      </aside>
      <main className="app-main">
        <header className="app-session">
          <Greeting />
          <LogoutButton />
        </header>
        <Outlet />
      </main>
      <button
        type="button"
        className="app-fab"
        aria-label={strings.shell.captureFab}
        onClick={focusCapture}
      >
        +
      </button>
    </div>
  );
}
