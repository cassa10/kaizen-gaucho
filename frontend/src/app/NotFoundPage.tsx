import logoUrl from "../../../assets/brand/kaizen-gaucho-logo.webp";
import "./NotFoundPage.css";
import { Link } from "react-router";
import { strings } from "../shared/lib/i18n";

export function NotFoundPage() {
  return (
    <main className="not-found">
      <span
        className="not-found-mark"
        role="img"
        aria-label={strings.appName}
        style={{ maskImage: `url(${logoUrl})` }}
      />
      <h1>
        <span>404</span>
        {strings.notFound.title}
      </h1>
      <Link to="/">{strings.notFound.backHome}</Link>
    </main>
  );
}
