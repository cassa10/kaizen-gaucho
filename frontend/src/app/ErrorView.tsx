import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { Link, useLocation, useNavigate, useRouteError } from "react-router";
import logoUrl from "../../../assets/brand/kaizen-gaucho-logo.webp";
import { classifyError } from "../shared/lib/classifyError";
import { strings } from "../shared/lib/i18n";
import { Icon } from "../shared/ui/Icon";
import { Notice } from "../shared/ui/Notice";
import { Spinner } from "../shared/ui/Pending";
import { RouteModuleError } from "./lazyRoute";
import "./ErrorView.css";

/** errorElement de las rutas: un error de render o de carga nunca deja la pantalla en blanco. */
export function ErrorView() {
  const location = useLocation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  // Un 429 no es una falla de la pantalla sino un aviso: dice que hay que esperar. Cualquier otro error, el texto común.
  const error = useRouteError();
  const moduleFailed = error instanceof RouteModuleError;
  const info = classifyError(error);
  // Qué control está recuperando: ambos se bloquean hasta que termina, así un segundo toque no lanza otra recuperación.
  const [recovering, setRecovering] = useState<"retry" | "home" | null>(null);
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  // Una consulta que falló sin datos y quedó sin pantalla no se reintenta sola al volver a montarse (con throwOnError, TanStack no la pide de nuevo): se descarta apenas aparece este error, así volver a la pantalla, por donde sea, la pide de nuevo.
  useEffect(() => {
    queryClient.removeQueries({
      type: "inactive",
      predicate: (query) => query.state.status === "error" && query.state.data === undefined,
    });
  }, [queryClient]);

  // Si el render se rompió por datos corruptos en la caché, volver a montar con ellos rompe otra vez.
  // Las inactivas (las de la pantalla que se cayó) se vacían. Las activas son las del marco, que sigue montado: conservan lo que muestran y se vuelven a pedir, así un dato envenenado que comparten con la pantalla se reemplaza sin que el menú pierda su conteo.
  async function recover(kind: "retry" | "home", go: () => void) {
    setRecovering(kind);
    await queryClient.resetQueries({ type: "inactive" });
    await queryClient.refetchQueries({ type: "active" });
    // Si la persona ya se fue a otra pantalla mientras tanto, no se la trae de vuelta.
    if (!mounted.current) return;
    go();
    setRecovering(null);
  }

  return (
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
        {strings.errors.view.title}
      </h1>
      {info.kind === "rate-limited" ? (
        <Notice>{info.message}</Notice>
      ) : (
        <p>
          {moduleFailed
            ? strings.errors.view.moduleFailed
            : info.kind === "timeout"
              ? strings.errors.loadTimeout
              : strings.errors.view.body}
        </p>
      )}
      <div className="error-view-actions">
        {/* Se recuperan las consultas y se navega a la misma URL con replace: el router queda sin el error y la vista se vuelve a montar con datos nuevos. */}
        <button
          type="button"
          className="error-view-primary"
          disabled={recovering !== null}
          aria-busy={recovering === "retry"}
          onClick={() => {
            // React conserva el import rechazado. Recargar vuelve a pedir el HTML y sus módulos.
            if (moduleFailed) {
              setRecovering("retry");
              window.location.reload();
              return;
            }
            void recover("retry", () => {
              void navigate(location, { replace: true });
            });
          }}
        >
          {recovering === "retry" && <Spinner />}
          {moduleFailed
            ? strings.errors.view.reload
            : recovering === "retry"
              ? strings.errors.retrying
              : strings.errors.retry}
        </button>
        <Link
          to="/"
          className="error-view-secondary"
          aria-disabled={recovering !== null}
          aria-busy={recovering === "home"}
          onClick={(event) => {
            // Un clic con modificador (ctrl, cmd, shift, alt) o que no es el principal abre el enlace aparte: no es de esta pantalla.
            if (
              event.button !== 0 ||
              event.metaKey ||
              event.ctrlKey ||
              event.shiftKey ||
              event.altKey
            ) {
              return;
            }
            event.preventDefault();
            if (recovering !== null) return;
            void recover("home", () => {
              void navigate("/");
            });
          }}
        >
          {recovering === "home" && <Spinner />}
          {strings.errors.view.home}
        </Link>
      </div>
    </section>
  );
}
