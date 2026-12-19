import { useQueryClient } from "@tanstack/react-query";
import { Link, useLocation, useNavigate, useRouteError } from "react-router";
import logoUrl from "../../../assets/brand/kaizen-gaucho-logo.webp";
import { classifyError } from "../shared/lib/classifyError";
import { strings } from "../shared/lib/i18n";
import { Icon } from "../shared/ui/Icon";
import { Notice } from "../shared/ui/Notice";
import "./ErrorView.css";

/** errorElement de las rutas: un error de render o de carga nunca deja la pantalla en blanco. */
export function ErrorView() {
  const location = useLocation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  // Un 429 no es una falla de la pantalla sino un aviso: dice que hay que esperar. Cualquier otro error, el texto común.
  const info = classifyError(useRouteError());
  // Si el render se rompió por datos corruptos en la caché, volver a montar con ellos rompe otra vez; una consulta fallida tampoco se reintenta sola.
  // Las inactivas (las de la pantalla que se cayó) se vacían. Las activas son las del marco, que sigue montado: conservan lo que muestran y se vuelven a pedir, así un dato envenenado que comparten con la pantalla se reemplaza sin que el menú pierda su conteo.
  const recover = async () => {
    await queryClient.resetQueries({ type: "inactive" });
    await queryClient.refetchQueries({ type: "active" });
  };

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
        <p>{strings.errors.view.body}</p>
      )}
      <div className="error-view-actions">
        {/* Se recuperan las consultas y se navega a la misma URL con replace: el router queda sin el error y la vista se vuelve a montar con datos nuevos. */}
        <button
          type="button"
          className="error-view-primary"
          onClick={() => {
            void recover().then(() => navigate(location, { replace: true }));
          }}
        >
          {strings.errors.retry}
        </button>
        <Link
          to="/"
          className="error-view-secondary"
          onClick={(event) => {
            event.preventDefault();
            void recover().then(() => navigate("/"));
          }}
        >
          {strings.errors.view.home}
        </Link>
      </div>
    </section>
  );
}
