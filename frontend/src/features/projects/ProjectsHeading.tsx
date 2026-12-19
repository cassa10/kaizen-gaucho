import { OPTIONAL } from "../../state/optionalQuery";
import { strings } from "../../shared/lib/i18n";
import { useMe } from "../auth/queries";

export function ProjectsHeading() {
  const timeZone = useMe(OPTIONAL).data?.timezone;
  return (
    <header className="projects-heading">
      <h1>{strings.shell.projects}</h1>
      {timeZone && (
        <p>{new Intl.DateTimeFormat("es-AR", { dateStyle: "full", timeZone }).format()}</p>
      )}
    </header>
  );
}
