import { Suspense, useRef, useState, type MouseEvent } from "react";
import { flushSync } from "react-dom";
import { useIsDesktop } from "../shared/lib/useIsDesktop";
import { ThemePicker } from "../shared/ui/ThemePicker";
import { Icon } from "../shared/ui/Icon";
import { Skeleton } from "../shared/ui/Skeleton";
import { NavLink, Outlet, useLocation } from "react-router";
import logoUrl from "../../../assets/brand/kaizen-gaucho-logo.webp";
import { Greeting } from "../features/auth/Greeting";
import { LogoutButton } from "../features/auth/LogoutButton";
import { CaptureDialog } from "../features/inbox/CaptureDialog";
import { CAPTURE_INPUT_ID } from "../features/inbox/CaptureForm";
import { useInboxCount, useInboxItems } from "../features/inbox/queries";
import { useReminderCounts, type ReminderCounts } from "../features/reminders/queries";
import { ReviewDrafts } from "../features/review/ReviewDrafts";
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
  ["learning", "/aprendizaje"],
  ["reminders", "/recordatorios"],
  ["review", "/revision"],
  ["settings", "/configuracion"],
] as const;

const mobileSecondary = secondary.filter(([name]) => name !== "habits" && name !== "reminders");

/** Nombre accesible de Recordatorios con los totales exactos (RN-62). Sin nada que mostrar, no hay nombre aparte: queda el texto del enlace. */
function remindersLabel(counts: ReminderCounts | undefined, name: string): string | undefined {
  const parts: string[] = [];
  if (counts && counts.overdue > 0) parts.push(strings.shell.remindersOverdue(counts.overdue));
  if (counts && counts.upcoming > 0) parts.push(strings.shell.remindersUpcoming(counts.upcoming));
  return parts.length > 0 ? `${name}: ${parts.join(", ")}` : undefined;
}

/** Badge de Recordatorios (RN-62): un solo número, vencidos más próximos. Rojo si hay algún vencido y amarillo si no; un total en cero no se muestra. Topa en "99+". */
function ReminderBadge({ counts }: { counts: ReminderCounts | undefined }) {
  const overdue = counts?.overdue ?? 0;
  const total = overdue + (counts?.upcoming ?? 0);
  if (total === 0) return null;
  const tone = overdue > 0 ? "overdue" : "upcoming";
  return (
    <span aria-hidden="true" className={`app-reminders-badge app-reminders-badge-${tone}`}>
      {total > 99 ? "99+" : String(total)}
    </span>
  );
}

/** Ícono de Recordatorios con su badge en la esquina superior derecha: así va en la barra móvil. */
function RemindersIcon({ counts }: { counts: ReminderCounts | undefined }) {
  return (
    <span className="app-reminders-icon">
      <Icon name="reminders" />
      <ReminderBadge counts={counts} />
    </span>
  );
}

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
  const settings = useSettings(OPTIONAL);
  const reminderCounts = useReminderCounts(OPTIONAL);
  // Con la última consulta fallida no se muestra un número que no se pudo confirmar.
  const counts = reminderCounts.isError ? undefined : reminderCounts.data;
  const remindersName = remindersLabel(counts, strings.shell.reminders);
  // En la barra del móvil el texto visible es "Avisos" en los anchos angostos: el nombre accesible lo incluye (WCAG 2.5.3).
  const remindersBarName = remindersLabel(counts, strings.shell.remindersBarName);
  const { pathname, key } = useLocation();
  // La lista solo se pide en su pantalla. Mientras carga, el menú sigue con el último número conocido.
  const onInbox = pathname === "/";
  const inboxList = useInboxItems({ ...OPTIONAL, enabled: onInbox });
  const inboxCounter = useInboxCount({ ...OPTIONAL, enabled: !onInbox });
  const inboxCount = ((onInbox && inboxList.data) || inboxCounter.data)?.count;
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
    if (onInbox) {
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
        <NavLink
          key={name}
          to={to}
          className="app-nav-item"
          aria-label={name === "reminders" ? remindersName : undefined}
        >
          {name === "learning" ? (
            <span aria-hidden="true" className="app-nav-emoji">
              📘
            </span>
          ) : (
            <Icon name={name} />
          )}
          {strings.shell[name]}
          {name === "reminders" && <ReminderBadge counts={counts} />}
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
            {inboxCount !== undefined && (
              <>
                {" "}
                <span className="app-nav-count">{inboxCount}</span>
              </>
            )}
          </NavLink>
          <NavLink to="/hoy" className="app-nav-item">
            <Icon name="today" />
            {strings.shell.today}
          </NavLink>
          {!desktop && (
            <NavLink to="/recordatorios" className="app-nav-item" aria-label={remindersBarName}>
              <RemindersIcon counts={counts} />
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
          <ReviewDrafts>
            <Suspense fallback={<Skeleton label={strings.shell.loadingScreen} />}>
              <Outlet />
            </Suspense>
          </ReviewDrafts>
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
