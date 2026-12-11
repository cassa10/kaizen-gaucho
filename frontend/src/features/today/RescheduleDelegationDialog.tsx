import { useId, useState, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { wallClock } from "../inbox/time";
import { useRescheduleDelegation, type WaitingDelegation } from "./queries";

interface RescheduleDelegationDialogProps {
  item: WaitingDelegation;
  timeZone: string;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

/** Reprograma la fecha de seguimiento de una delegada: la persona no cambia. Al cerrarse devuelve el foco al botón que lo abrió. */
export function RescheduleDelegationDialog({
  item,
  timeZone,
  returnFocusTo,
  onClose,
}: RescheduleDelegationDialogProps) {
  const id = useId();
  // El día de la cuenta (no el de UTC) y AAAA-MM-DD, que es lo que pide el input date y lo que se manda.
  const [followUpDate, setFollowUpDate] = useState(wallClock(item.follow_up_date, timeZone).date);
  const reschedule = useRescheduleDelegation();
  const modal = useModalDialog({ returnFocusTo, onClose, pending: reschedule.isPending });
  const incomplete = followUpDate === "";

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
    <dialog {...modal} className="reminder-dialog" aria-labelledby={`${id}-heading`}>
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
