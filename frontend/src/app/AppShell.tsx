import { useRef, useState, type MouseEvent } from "react";
import { NavLink, Outlet, useLocation } from "react-router";
import logoUrl from "../../../assets/brand/kaizen-gaucho-logo.webp";
import { Greeting } from "../features/auth/Greeting";
import { LogoutButton } from "../features/auth/LogoutButton";
import { CaptureDialog } from "../features/inbox/CaptureDialog";
import { CAPTURE_INPUT_ID } from "../features/inbox/CaptureForm";
import { useInboxItems } from "../features/inbox/queries";
import { useSettings } from "../features/settings/queries";
import { strings } from "../shared/lib/i18n";
import "./AppShell.css";

/** RN-40: el enlace propio solo vale si es una URL https absoluta; si no, queda undefined y rige la guía del build. */
function ownGuideUrl(url: string | null | undefined): string | undefined {
  if (!url) return undefined;
  try {
    return new URL(url).protocol === "https:" ? url : undefined;
  } catch {
    return undefined;
  }
}

/** Marco de la app privada: barra lateral en escritorio, barra inferior y botón "+" en móvil. */
export function AppShell() {
  const inbox = useInboxItems();
  const settings = useSettings();
  const { pathname } = useLocation();
  // El diálogo queda atado a la ruta donde se abrió: al navegar (p. ej. Atrás) se cierra solo.
  const [captureFrom, setCaptureFrom] = useState<string | null>(null);
  const captureOpen = captureFrom === pathname;
  const openerRef = useRef<HTMLElement | null>(null);
  // RN-40: el enlace propio de la cuenta gana a la guía del build; sin ninguno, el acceso queda deshabilitado.
  const guideUrl =
    ownGuideUrl(settings.data?.notebooklm_url) ?? (import.meta.env.VITE_GUIDE_URL ?? "").trim();

  // En el Inbox se enfoca el campo y se lo pulsa; en el resto de las pantallas se abre el diálogo.
  function openCapture(event: MouseEvent<HTMLElement>) {
    if (pathname === "/") {
      const input = document.getElementById(CAPTURE_INPUT_ID);
      if (!input) return;
      input.focus();
      input.classList.remove("is-pulsing");
      input.getBoundingClientRect(); // fuerza el reflow para que la animación se repita en cada click
      input.classList.add("is-pulsing");
      return;
    }
    openerRef.current = event.currentTarget;
    setCaptureFrom(pathname);
  }

  return (
    <div className="app-shell">
      <aside className="app-sidebar">
        <div className="app-brand">
          <img src={logoUrl} alt="" width={32} height={32} />
          <span>{strings.appName}</span>
        </div>
        <button type="button" className="app-capture" onClick={openCapture}>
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
          <NavLink to="/hoy" className="app-nav-item">
            {strings.shell.today}
          </NavLink>
          <NavLink to="/kanban" className="app-nav-item">
            {strings.shell.kanban}
          </NavLink>
          <NavLink to="/proyectos" className="app-nav-item">
            {strings.shell.projects}
          </NavLink>
          <NavLink to="/recordatorios" className="app-nav-item">
            {strings.shell.reminders}
          </NavLink>
          <NavLink to="/revision" className="app-nav-item">
            {strings.shell.review}
          </NavLink>
          <NavLink to="/configuracion" className="app-nav-item">
            {strings.shell.settings}
          </NavLink>
          {guideUrl ? (
            <a
              href={guideUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="app-nav-item app-nav-guide"
            >
              {strings.shell.guide}
            </a>
          ) : (
            <button type="button" disabled className="app-nav-item is-disabled app-nav-guide">
              {strings.shell.guide}
            </button>
          )}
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
        onClick={openCapture}
      >
        +
      </button>
      {captureOpen && (
        <CaptureDialog
          returnFocusTo={openerRef}
          onClose={() => {
            setCaptureFrom(null);
          }}
        />
      )}
    </div>
  );
}
