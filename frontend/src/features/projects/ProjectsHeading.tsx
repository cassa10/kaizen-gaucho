import { useEffect, useRef } from "react";
import { useLocation } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { useMe } from "../auth/queries";
import { OPTIONAL } from "../../state/optionalQuery";

/** Llegar con focusHeading (tras eliminar un proyecto) pone el foco en el título: el detalle que lo tenía ya no existe. */
export function ProjectsHeading() {
  const timeZone = useMe(OPTIONAL).data?.timezone;
  const heading = useRef<HTMLHeadingElement>(null);
  const focusHeading = (useLocation().state as { focusHeading?: boolean } | null)?.focusHeading;
  useEffect(() => {
    if (focusHeading) heading.current?.focus();
  }, [focusHeading]);
  return (
    <header className="projects-heading">
      <h1 ref={heading} tabIndex={-1}>
        {strings.shell.projects}
      </h1>
      {timeZone && (
        <p>{new Intl.DateTimeFormat("es-AR", { dateStyle: "full", timeZone }).format()}</p>
      )}
    </header>
  );
}
