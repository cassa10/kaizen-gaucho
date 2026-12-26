import type { RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { OPTIONAL } from "../../state/optionalQuery";
import { useAreas } from "../planning/areaQueries";
import { useGoals } from "../planning/goalQueries";
import { LinkDialog } from "../projects/LinkDialog";
import type { LinkProjectBody } from "../projects/queries";

const copy = strings.review.goals;

interface GoalLinkDialogProps {
  current: LinkProjectBody;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
  onSave: (body: LinkProjectBody) => void;
}

/** El diálogo de vínculo de proyectos, escribiendo en el borrador de la revisión. */
export function GoalLinkDialog(props: GoalLinkDialogProps) {
  const areas = useAreas(OPTIONAL);
  const goals = useGoals(OPTIONAL);
  if (!areas.data || !goals.data) return null;
  return (
    <LinkDialog
      {...props}
      areas={areas.data.areas}
      goals={goals.data.goals}
      title={copy.links}
      saveLabel={copy.ready}
      hint={copy.draftHint}
    />
  );
}
