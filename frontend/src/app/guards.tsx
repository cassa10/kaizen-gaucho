import { Suspense, useState } from "react";
import { Navigate, Outlet, useLocation } from "react-router";
import logoUrl from "../../../assets/brand/kaizen-gaucho-logo.webp";
import { refreshAccessToken } from "../api/client";
import { strings } from "../shared/lib/i18n";
import { useDelayed } from "../shared/lib/useDelayed";
import { Icon } from "../shared/ui/Icon";
import { Spinner } from "../shared/ui/Pending";
import { Skeleton } from "../shared/ui/Skeleton";
import { useSession } from "../state/session";
import { PublicLayout } from "./PublicLayout";
import "../shared/ui/brand.css";
import "./ErrorView.css";

/** Ruta privada: sin sesión manda a /login y recuerda a dónde se quería ir. */
export function RequireAuth() {
  const session = useSession();
  const location = useLocation();
  if (session.status === "loading") return <SessionBoot />;
  if (session.status === "unavailable") return <SessionUnavailable />;
  if (session.status === "anonymous") {
    const from = location.pathname + location.search;
    return <Navigate to="/login" replace state={{ from }} />;
  }
  return (
    <Suspense fallback={<SessionLoading label={strings.shell.loadingScreen} />}>
      <Outlet />
    </Suspense>
  );
}

/** Login: con sesión manda a la ruta que se había pedido, o a la home. Sin servicio muestra el formulario con el aviso (LoginPage). */
export function PublicOnly() {
  const session = useSession();
  const location = useLocation();
  if (session.status === "loading") return <SessionBoot />;
  if (session.status === "authenticated") {
    return <Navigate to={readFrom(location.state)} replace />;
  }
  return <Outlet />;
}

/** Mientras se resuelve la sesión: la misma pantalla que index.html, así no hay salto entre el HTML y React. Después, las rutas privadas siguen con el esqueleto del shell (ADR-0024). */
function SessionBoot() {
  // Igual que Skeleton: el texto entra en el turno siguiente, así los lectores de pantalla lo anuncian.
  const announced = useDelayed(true, 0);
  return (
    <main className="boot">
      <p role="status" className="visually-hidden">
        {announced && strings.session.loading}
      </p>
      <span className="brand-mark" aria-hidden="true" />
    </main>
  );
}

function SessionLoading({ label }: { label: string }) {
  return (
    <main>
      <Skeleton label={label} rows={3} />
    </main>
  );
}

/** Pantalla de reintento de las rutas privadas. Mientras reintenta la sesión sigue en unavailable: la pantalla no se desmonta ni parpadea. */
function SessionUnavailable() {
  const [retrying, setRetrying] = useState(false);
  async function retry() {
    // aria-disabled y no disabled: un botón deshabilitado pierde el foco mientras corre.
    if (retrying) return;
    setRetrying(true);
    await refreshAccessToken();
    setRetrying(false);
  }

  return (
    <PublicLayout>
      <main>
        <section className="error-view" role="alert">
          <div className="error-view-brand">
            <span
              className="error-view-mark"
              role="img"
              aria-label={strings.appName}
              style={{ maskImage: `url(${logoUrl})` }}
            />
          </div>
          <h1>
            <Icon name="overdue" />
            {strings.session.unavailableTitle}
          </h1>
          <p>{strings.session.unavailableBody}</p>
          <div className="error-view-actions">
            <button
              type="button"
              className="error-view-primary"
              aria-disabled={retrying}
              aria-busy={retrying}
              onClick={() => {
                void retry();
              }}
            >
              {retrying && <Spinner />}
              {retrying ? strings.errors.retrying : strings.session.retry}
            </button>
          </div>
        </section>
      </main>
    </PublicLayout>
  );
}

const ORIGIN = "http://localhost";

/** Solo rutas internas: "//host" y "/\host" el navegador los resuelve como otro origen. */
function isInternalPath(path: string): boolean {
  try {
    return path.startsWith("/") && new URL(path, ORIGIN).origin === ORIGIN;
  } catch {
    return false;
  }
}

function readFrom(state: unknown): string {
  if (typeof state === "object" && state !== null && "from" in state) {
    const { from } = state;
    if (typeof from === "string" && isInternalPath(from)) return from;
  }
  return "/";
}
