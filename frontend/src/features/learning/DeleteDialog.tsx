import type { UseMutationResult } from "@tanstack/react-query";
import { useEffect, useRef, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { SlowNotice, Spinner } from "../../shared/ui/Pending";
import "./ResourcesPage.css";

/** Confirmación de baja de una lectura o una nota. Cancelar tiene el foco inicial. */
export function DeleteDialog({
  id,
  title,
  texts: t,
  remove,
  returnFocusTo,
  onClose,
}: {
  id: string;
  title: string;
  texts: { remove: string; removeConsequence: string; removeError: string };
  remove: UseMutationResult<void, Error, string>;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}) {
  const showError = useErrorDialog();
  const pending = remove.isPending;
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  const cancel = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    cancel.current?.focus();
  }, []);

  function confirm() {
    const run = () => remove.mutateAsync(id).then(onClose);
    run().catch((failure: unknown) => {
      showError(failure, { title: t.removeError, retry: run });
    });
  }

  return (
    <dialog
      {...dialog}
      aria-labelledby="item-delete-title"
      aria-describedby="item-delete-text"
      className="resource-dialog resource-delete-dialog"
    >
      <span className="resource-delete-icon">
        <Icon name="trash" />
      </span>
      <h2 id="item-delete-title">{strings.learning.removeTitle(title)}</h2>
      <p id="item-delete-text">{t.removeConsequence}</p>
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
