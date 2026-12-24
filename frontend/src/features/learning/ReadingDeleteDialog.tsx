import { useEffect, useRef, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { SlowNotice, Spinner } from "../../shared/ui/Pending";
import { useRemoveReading, type Reading } from "./readingQueries";
import "./ResourcesPage.css";

const t = strings.readings;

/** Cancelar tiene el foco inicial. */
export function ReadingDeleteDialog({
  reading,
  returnFocusTo,
  onClose,
}: {
  reading: Reading;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}) {
  const remove = useRemoveReading();
  const showError = useErrorDialog();
  const pending = remove.isPending;
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  const cancel = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    cancel.current?.focus();
  }, []);

  function confirm() {
    const run = () => remove.mutateAsync(reading.id).then(onClose);
    run().catch((failure: unknown) => {
      showError(failure, { title: t.removeError, retry: run });
    });
  }

  return (
    <dialog
      {...dialog}
      aria-labelledby="reading-delete-title"
      aria-describedby="reading-delete-text"
      className="resource-dialog resource-delete-dialog"
    >
      <span className="resource-delete-icon">
        <Icon name="trash" />
      </span>
      <h2 id="reading-delete-title">{strings.learning.removeTitle(reading.title)}</h2>
      <p id="reading-delete-text">{t.removeConsequence}</p>
      <ActionError error={remove.error} text={() => t.removeError} />
      <div className="resource-delete-actions">
        <button
          ref={cancel}
          type="button"
          className="resource-button is-outline"
          disabled={pending}
          onClick={onClose}
        >
          {strings.learning.cancel}
        </button>
        <button
          type="button"
          className="resource-button is-danger"
          aria-busy={pending}
          disabled={pending}
          onClick={confirm}
        >
          {pending && <Spinner />}
          {t.remove}
        </button>
      </div>
      <SlowNotice pending={pending} />
    </dialog>
  );
}
