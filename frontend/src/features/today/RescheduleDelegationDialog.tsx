import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { useRescheduleDelegation, type WaitingDelegation } from "./queries";

interface RescheduleDelegationDialogProps {
  item: WaitingDelegation;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

/** Reprograma la fecha de seguimiento de una delegada: la persona no cambia. Al cerrarse devuelve el foco al botón que lo abrió. */
export function RescheduleDelegationDialog({
  item,
  returnFocusTo,
  onClose,
}: RescheduleDelegationDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const id = useId();
  const [followUpDate, setFollowUpDate] = useState(item.follow_up_date);
  const reschedule = useRescheduleDelegation();
  const incomplete = followUpDate === "";

  useEffect(() => {
    const dialog = dialogRef.current;
    const opener = returnFocusTo.current;
    dialog?.showModal();
    return () => {
      dialog?.close();
      opener?.focus();
    };
  }, [returnFocusTo]);

  function submit() {
    if (incomplete || reschedule.isPending) return;
    reschedule.mutate(
      {
        id: item.id,
        contextId: item.context_id,
        delegatedTo: item.delegated_to,
        followUpDate,
      },
      { onSuccess: onClose },
    );
  }

  return (
    <dialog
      ref={dialogRef}
      className="reminder-dialog"
      aria-labelledby={`${id}-heading`}
      onCancel={(event) => {
        // Esc llega como cancel: el padre desmonta el diálogo, que cierra y devuelve el foco.
        // Con el pedido en vuelo no se cierra: el resultado se perdería de vista.
        event.preventDefault();
        if (!reschedule.isPending) onClose();
      }}
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <h2 id={`${id}-heading`} className="reminder-dialog-title">
          {strings.today.waiting.dialogTitle}
        </h2>
        <p className="reminder-dialog-item">{item.title}</p>
        <div className="reminder-field">
          <label htmlFor={`${id}-follow-up`}>{strings.delegation.followUpLabel}</label>
          <input
            id={`${id}-follow-up`}
            type="date"
            required
            value={followUpDate}
            onChange={(event) => {
              setFollowUpDate(event.target.value);
            }}
          />
        </div>
        {/* Contenedor siempre montado: los lectores de pantalla anuncian el texto que se agrega. */}
        <p role="alert">{reschedule.isError ? strings.today.waiting.errors.reschedule : ""}</p>
        <div className="reminder-dialog-actions">
          <button
            type="submit"
            className="reminder-primary"
            disabled={incomplete || reschedule.isPending}
          >
            {reschedule.isPending ? strings.inbox.saving : strings.inbox.save}
          </button>
          <button
            type="button"
            className="reminder-button"
            disabled={reschedule.isPending}
            onClick={onClose}
          >
            {strings.inbox.cancel}
          </button>
        </div>
      </form>
    </dialog>
  );
}
