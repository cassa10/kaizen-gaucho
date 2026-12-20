import { Navigate, Outlet, useLocation } from "react-router";
import { refreshAccessToken } from "../api/client";
import { strings } from "../shared/lib/i18n";
import { Notice } from "../shared/ui/Notice";
import { Skeleton } from "../shared/ui/Skeleton";
import { useSession } from "../state/session";

/** Ruta privada: sin sesión manda a /login y recuerda a dónde se quería ir. */
export function RequireAuth() {
  const session = useSession();
  const location = useLocation();
  if (session.status === "loading") return <SessionLoading />;
  if (session.status === "unavailable") return <SessionUnavailable />;
  if (session.status === "anonymous") {
    const from = location.pathname + location.search;
    return <Navigate to="/login" replace state={{ from }} />;
  }
  return <Outlet />;
}

/** Login: con sesión manda a la ruta que se había pedido, o a la home. */
export function PublicOnly() {
  const session = useSession();
  const location = useLocation();
  if (session.status === "loading") return <SessionLoading />;
  if (session.status === "unavailable") return <SessionUnavailable />;
  if (session.status === "authenticated") {
    return <Navigate to={readFrom(location.state)} replace />;
  }
  return <Outlet />;
}

function SessionLoading() {
  return (
    <main>
      <Skeleton label={strings.session.loading} rows={3} />
    </main>
  );
}

function SessionUnavailable() {
  return (
    <main>
      <Notice role="alert">{strings.session.unavailable}</Notice>
      <button
        type="button"
        onClick={() => {
          void refreshAccessToken();
        }}
      >
        {strings.session.retry}
      </button>
    </main>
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
