import { useId, useState, type RefObject } from "react";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { editFailure, isEditConflict, useEditNextAction } from "../actions/queries";
import { wallClock } from "../inbox/time";

interface RescheduleDateDialogProps {
  action: components["schemas"]["TodayAction"];
  timeZone: string;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

/** Reprograma la fecha de una acción de Para hoy (RN-60); vacía, queda sin fecha. El título y la descripción van como estaban. */
export function RescheduleDateDialog({
  action,
  timeZone,
  returnFocusTo,
  onClose,
}: RescheduleDateDialogProps) {
  const id = useId();
  // El día de la cuenta (no el de UTC) y AAAA-MM-DD, que es lo que pide el input date y lo que se manda.
  const [date, setDate] = useState(() =>
    action.action_date ? wallClock(action.action_date, timeZone).date : "",
  );
  const [incomplete, setIncomplete] = useState(false);
  const edit = useEditNextAction();
  const showError = useErrorDialog();
  const pending = edit.isPending;
  const changed = isEditConflict(edit.error);
  const modal = useModalDialog({ returnFocusTo, onClose, pending });

  function submit(input: HTMLInputElement) {
    if (pending || changed) return;
    // Una fecha a medio escribir da value "" y se leería como sin fecha.
    if (input.validity.badInput) {
      setIncomplete(true);
      return;
    }
    const body = {
      title: action.title,
      description: action.description ?? "",
      updated_at: action.updated_at,
      action_date: date || null,
    };
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
    const run = () => edit.mutateAsync({ id: action.id, body }).then(onClose);
    run().catch((error: unknown) => {
      showError(error, { title: strings.today.errors.setTitle, retry: run });
    });
  }

  return (
    <dialog {...modal} className="reminder-dialog" aria-labelledby={`${id}-heading`}>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          const input = event.currentTarget.querySelector("input");
          if (input) submit(input);
        }}
      >
        <h2 id={`${id}-heading`} className="reminder-dialog-title">
          {strings.today.reschedule.label}
        </h2>
        <p className="reminder-dialog-item">{action.title}</p>
        <PendingFieldset pending={pending}>
          <div className="reminder-field">
            <label htmlFor={`${id}-date`}>{strings.actions.edit.dateLabel}</label>
            <input
              id={`${id}-date`}
              type="date"
              aria-describedby={`${id}-hint`}
              value={date}
              onChange={(event) => {
                setDate(event.target.value);
                setIncomplete(event.target.validity.badInput);
              }}
            />
            <p id={`${id}-hint`}>{strings.today.reschedule.hint}</p>
          </div>
        </PendingFieldset>
        {incomplete && <p role="alert">{strings.actions.edit.errors.incomplete}</p>}
        <ActionError error={edit.error} text={editFailure} className="today-error" />
        <div className="reminder-dialog-actions">
          <button type="button" className="reminder-button" disabled={pending} onClick={onClose}>
            {strings.inbox.cancel}
          </button>
          <button type="submit" className="reminder-primary" disabled={pending || changed}>
            {pending && <Spinner />}
            {pending ? strings.inbox.saving : strings.inbox.save}
          </button>
        </div>
        <SlowNotice pending={pending} />
      </form>
    </dialog>
  );
}
