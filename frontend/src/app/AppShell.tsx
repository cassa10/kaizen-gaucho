import { useRef, useState, type MouseEvent } from "react";
import { flushSync } from "react-dom";
import { useIsDesktop } from "../shared/lib/useIsDesktop";
import { ThemePicker } from "../shared/ui/ThemePicker";
import { Icon } from "../shared/ui/Icon";
import { NavLink, Outlet, useLocation } from "react-router";
import logoUrl from "../../../assets/brand/kaizen-gaucho-logo.webp";
import { Greeting } from "../features/auth/Greeting";
import { LogoutButton } from "../features/auth/LogoutButton";
import { CaptureDialog } from "../features/inbox/CaptureDialog";
import { CAPTURE_INPUT_ID } from "../features/inbox/CaptureForm";
import { useInboxItems } from "../features/inbox/queries";
import { useSettings } from "../features/settings/queries";
import { strings } from "../shared/lib/i18n";
import { OfflineNotice } from "./OfflineNotice";
import "./AppShell.css";
import { OPTIONAL } from "../state/optionalQuery";

/** RN-40: el enlace propio solo vale si es una URL https absoluta; si no, queda undefined y rige la guía del build. */
function ownGuideUrl(url: string | null | undefined): string | undefined {
  if (!url) return undefined;
  try {
    return new URL(url).protocol === "https:" ? url : undefined;
  } catch {
    return undefined;
  }
}

const secondary = [
  ["projects", "/proyectos"],
  ["planning", "/planificacion"],
  ["habits", "/habitos"],
  ["reminders", "/recordatorios"],
  ["review", "/revision"],
  ["settings", "/configuracion"],
] as const;

const mobileSecondary = secondary.filter(([name]) => name !== "habits" && name !== "reminders");

function Brand() {
  return (
    <div className="app-brand">
      <span aria-hidden="true" style={{ maskImage: `url(${logoUrl})` }} />
      {strings.appName}
    </div>
  );
}

/** Marco de la app privada: barra lateral en escritorio, barra inferior y botón "+" en móvil. */
export function AppShell() {
  // El marco no se cae por sus propias consultas: sin conteo o sin enlace a la guía, el menú queda igual.
  const inbox = useInboxItems(OPTIONAL);
  const settings = useSettings(OPTIONAL);
  const { pathname, key } = useLocation();
  const desktop = useIsDesktop();
  const [moreFrom, setMoreFrom] = useState<string | null>(null);
  const moreButton = useRef<HTMLButtonElement>(null);
  const moreTitle = useRef<HTMLHeadingElement>(null);
  const moreOpen = moreFrom === key && !desktop;
  if (moreFrom !== null && !moreOpen) setMoreFrom(null);

  function closeMore() {
    setMoreFrom(null);
    moreButton.current?.focus();
  }
  // El diálogo queda atado a la ruta donde se abrió: al navegar (p. ej. Atrás) se cierra solo.
  const [captureFrom, setCaptureFrom] = useState<string | null>(null);
  const captureOpen = captureFrom === pathname;
  const openerRef = useRef<HTMLElement | null>(null);
  // RN-40: el enlace propio de la cuenta gana a la guía del build; sin ninguno, el acceso queda deshabilitado.
  const guideUrl =
    ownGuideUrl(settings.data?.notebooklm_url) ?? (import.meta.env.VITE_GUIDE_URL ?? "").trim();

  // En el Inbox se enfoca el campo y se lo pulsa; en el resto de las pantallas se abre el diálogo.
  function openCapture(event: MouseEvent<HTMLElement>) {
    if (moreOpen)
      flushSync(() => {
        setMoreFrom(null);
      });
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

  const guide = (
    <>
      <Icon name="guide" />
      {strings.shell.guide}
      {!desktop && guideUrl && <Icon name="external" />}
    </>
  );
  const menu = desktop ? secondary : mobileSecondary;
  const sections = (
    <>
      {menu.map(([name, to]) => (
        <NavLink key={name} to={to} className="app-nav-item">
          <Icon name={name} />
          {strings.shell[name]}
          {!desktop && <Icon name="next" />}
        </NavLink>
      ))}
      {guideUrl ? (
        <a
          href={guideUrl}
          target="_blank"
          rel="noopener noreferrer"
          className="app-nav-item app-nav-guide"
        >
          {guide}
        </a>
      ) : (
        <button type="button" disabled className="app-nav-item app-nav-guide">
          {guide}
        </button>
      )}
    </>
  );
  return (
    <div
      className="app-shell"
      onKeyDown={(event) => {
        if (moreOpen && event.key === "Escape") closeMore();
      }}
    >
      <aside className="app-sidebar">
        {desktop && <Brand />}
        <button type="button" className="app-capture" onClick={openCapture}>
          {strings.shell.capture}
        </button>
        <nav aria-label={strings.shell.nav} className="app-nav">
          <NavLink to="/" end className="app-nav-item">
            <Icon name="inbox" />
            {strings.shell.inbox}
            {inbox.data && (
              <>
                {" "}
                <span className="app-nav-count">{inbox.data.count}</span>
              </>
            )}
          </NavLink>
          <NavLink to="/hoy" className="app-nav-item">
            <Icon name="today" />
            {strings.shell.today}
          </NavLink>
          {!desktop && (
            <NavLink to="/recordatorios" className="app-nav-item">
              <Icon name="reminders" />
              <span className="app-reminders-label">{strings.shell.reminders}</span>
              <span className="app-reminders-short">{strings.shell.remindersShort}</span>
            </NavLink>
          )}
          <button
            type="button"
            className="app-fab"
            aria-label={strings.shell.captureFab}
            onClick={openCapture}
          >
            <Icon name="plus" />
          </button>
          <NavLink to="/kanban" className="app-nav-item">
            <Icon name="kanban" />
            {strings.shell.kanban}
          </NavLink>
          {!desktop && (
            <NavLink to="/habitos" className="app-nav-item">
              <Icon name="habits" />
              {strings.shell.habits}
            </NavLink>
          )}
          {desktop ? (
            sections
          ) : (
            <button
              type="button"
              ref={moreButton}
              className="app-nav-item"
              aria-expanded={moreOpen}
              aria-current={
                menu.some(([, to]) => pathname === to || pathname.startsWith(`${to}/`))
                  ? "location"
                  : undefined
              }
              onClick={() => {
                if (moreOpen) closeMore();
                else {
                  flushSync(() => {
                    setMoreFrom(key);
                  });
                  moreTitle.current?.focus();
                }
              }}
            >
              <Icon name="more" />
              {strings.shell.more}
            </button>
          )}
        </nav>
      </aside>
      <main className="app-main">
        <header className="app-session">
          {!desktop && <Brand />}
          <ThemePicker compact />
          <Greeting />
          {desktop && <LogoutButton />}
        </header>
        {moreOpen && (
          <section className="app-more">
            <h1 tabIndex={-1} ref={moreTitle}>
              {strings.shell.more}
            </h1>
            <nav aria-label={strings.shell.more}>
              {sections}
              <LogoutButton />
            </nav>
          </section>
        )}
        {/* Conservamos el formulario y lo sacamos del recorrido del teclado mientras se ve Más. */}
        <div hidden={moreOpen}>
          <OfflineNotice />
          <Outlet />
        </div>
      </main>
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
