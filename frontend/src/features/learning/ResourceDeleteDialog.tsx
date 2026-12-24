import { useEffect, useRef, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { SlowNotice, Spinner } from "../../shared/ui/Pending";
import { OPTIONAL } from "../../state/optionalQuery";
import { useNotes } from "./noteQueries";
import { useRemoveResource, type Resource } from "./resourceQueries";
import "./ResourcesPage.css";

const t = strings.learning;

export function ResourceDeleteDialog({
  resource,
  returnFocusTo,
  onClose,
  onDeleted,
}: {
  resource: Resource;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
  onDeleted: () => void;
}) {
  const remove = useRemoveResource();
  const showError = useErrorDialog();
  const notes =
    useNotes(OPTIONAL).data?.notes.filter(
      (note) => note.place.type === "resource" && note.place.id === resource.id,
    ).length ?? 0;
  const pending = remove.isPending;
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  const cancel = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    cancel.current?.focus();
  }, []);

  function confirm() {
    const run = () => remove.mutateAsync(resource.id).then(onDeleted);
    run().catch((failure: unknown) => {
      showError(failure, { title: t.removeError, retry: run });
    });
  }

  return (
    <dialog
      {...dialog}
      aria-labelledby="resource-delete-title"
      aria-describedby="resource-delete-text"
      className="resource-dialog resource-delete-dialog"
    >
      <span className="resource-delete-icon">
        <Icon name="trash" />
      </span>
      <h2 id="resource-delete-title">{t.removeTitle(resource.name)}</h2>
      <p id="resource-delete-text">
        {notes > 0 && `${strings.notes.kept(notes)} `}
        {t.removeConsequence}
      </p>
      {!resource.archived && <p className="resource-delete-hint">{t.removeArchive}</p>}
      <ActionError error={remove.error} text={() => t.removeError} />
      <div className="resource-delete-actions">
        <button
          ref={cancel}
          type="button"
          className="resource-button is-outline"
          disabled={pending}
          onClick={onClose}
        >
          {t.cancel}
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
