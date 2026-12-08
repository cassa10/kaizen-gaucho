import { Link } from "react-router";
import { strings } from "../shared/lib/i18n";

export function NotFoundPage() {
  return (
    <main>
      <h1>{strings.notFound.title}</h1>
      <Link to="/">{strings.notFound.backHome}</Link>
    </main>
  );
}
