import { useEffect, useId, useRef, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { SlowNotice, Spinner } from "../../shared/ui/Pending";

interface CloseProjectDialogProps {
  openActions: number;
  pending: boolean;
  returnFocusTo: RefObject<HTMLElement | null>;
  onConfirm: () => void;
  onClose: () => void;
}

/** Confirmación de cierre con acciones abiertas. Al cerrarse devuelve el foco al select de estado. */
export function CloseProjectDialog({
  openActions,
  pending,
  returnFocusTo,
  onConfirm,
  onClose,
}: CloseProjectDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const id = useId();

  useEffect(() => {
    const dialog = dialogRef.current;
    const opener = returnFocusTo.current;
    dialog?.showModal();
    return () => {
      dialog?.close();
      opener?.focus();
    };
  }, [returnFocusTo]);

  return (
    <dialog
      ref={dialogRef}
      className="project-dialog"
      aria-labelledby={`${id}-heading`}
      onCancel={(event) => {
        // Esc llega como cancel: no cierra mientras el cambio de estado va en vuelo.
        event.preventDefault();
        if (!pending) onClose();
      }}
    >
      <h2 id={`${id}-heading`} className="project-dialog-title">
        {strings.projectDetail.closeDialog.title}
      </h2>
      <p>{strings.projectDetail.closeDialog.question(openActions)}</p>
      <div className="project-dialog-actions">
        <button
          type="button"
          className="project-save"
          disabled={pending}
          aria-busy={pending}
          onClick={onConfirm}
        >
          {pending && <Spinner />}
          {strings.projectDetail.closeDialog.confirm}
        </button>
        <button type="button" className="project-cancel" disabled={pending} onClick={onClose}>
          {strings.projects.cancel}
        </button>
      </div>
      <SlowNotice pending={pending} />
    </dialog>
  );
}
