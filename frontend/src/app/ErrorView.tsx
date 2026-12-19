import { Link, useLocation, useNavigate } from "react-router";
import logoUrl from "../../../assets/brand/kaizen-gaucho-logo.webp";
import { strings } from "../shared/lib/i18n";
import { Icon } from "../shared/ui/Icon";
import "./ErrorView.css";

/** errorElement de las rutas: un error de render o de carga nunca deja la pantalla en blanco. */
export function ErrorView() {
  const location = useLocation();
  const navigate = useNavigate();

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
      <p>{strings.errors.view.body}</p>
      <div className="error-view-actions">
        {/* Navegar a la misma URL con replace deja al router sin el error y vuelve a montar la vista. */}
        <button
          type="button"
          className="error-view-primary"
          onClick={() => {
            void navigate(location, { replace: true });
          }}
        >
          {strings.errors.retry}
        </button>
        <Link to="/" className="error-view-secondary">
          {strings.errors.view.home}
        </Link>
      </div>
    </section>
  );
}
