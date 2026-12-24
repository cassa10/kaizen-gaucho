import type { RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { DeleteDialog } from "./DeleteDialog";
import { useRemoveReading, type Reading } from "./readingQueries";

export function ReadingDeleteDialog({
  reading,
  returnFocusTo,
  onClose,
}: {
  reading: Reading;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}) {
  return (
    <DeleteDialog
      id={reading.id}
      title={reading.title}
      texts={strings.readings}
      remove={useRemoveReading()}
      returnFocusTo={returnFocusTo}
      onClose={onClose}
    />
  );
}
