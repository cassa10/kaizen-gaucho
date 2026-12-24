import { useId, useState, type RefObject } from "react";
import { classifyError } from "../../shared/lib/classifyError";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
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
  const showError = useErrorDialog();
  const info = reschedule.isError ? classifyError(reschedule.error) : undefined;
  const modal = useModalDialog({ returnFocusTo, onClose, pending: reschedule.isPending });
  const incomplete = followUpDate === "";

  function submit() {
    if (incomplete || reschedule.isPending) return;
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
    const run = () =>
      reschedule
        .mutateAsync({
          id: item.id,
          contextId: item.context_id,
          delegatedTo: item.delegated_to,
          followUpDate,
        })
        .then(onClose);
    run().catch((error: unknown) => {
      showError(error, { title: strings.today.waiting.errors.rescheduleTitle, retry: run });
    });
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
        <PendingFieldset pending={reschedule.isPending}>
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
        </PendingFieldset>
        {/* Contenedor siempre montado: los lectores de pantalla anuncian el texto que se agrega. */}
        <p role="alert">
          {info?.display === "form" ? strings.today.waiting.errors.reschedule : ""}
        </p>
        {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
        <div className="reminder-dialog-actions">
          <button
            type="button"
            className="reminder-button"
            disabled={reschedule.isPending}
            onClick={onClose}
          >
            {strings.inbox.cancel}
          </button>
          <button
            type="submit"
            className="reminder-primary"
            disabled={incomplete || reschedule.isPending}
          >
            {reschedule.isPending && <Spinner />}
            {reschedule.isPending ? strings.inbox.saving : strings.inbox.save}
          </button>
        </div>
        <SlowNotice pending={reschedule.isPending} />
      </form>
    </dialog>
  );
}
