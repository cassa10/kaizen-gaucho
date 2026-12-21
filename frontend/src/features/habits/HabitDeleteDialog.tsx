import { useEffect, useRef, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { SlowNotice, Spinner } from "../../shared/ui/Pending";
import { getSessionId } from "../../state/session";
import { useChangeHabitLifecycle, type TrackedHabit } from "./queries";

const t = strings.habits;

export function HabitDeleteDialog({
  habit,
  returnFocusTo,
  onClose,
  onDeleted,
}: {
  habit: TrackedHabit;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
  onDeleted: () => void;
}) {
  const remove = useChangeHabitLifecycle(habit.id, "delete");
  const showError = useErrorDialog();
  const pending = remove.isPending;
  const dialog = useModalDialog({ pending, returnFocusTo, onClose });
  const cancel = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    cancel.current?.focus();
  }, []);

  function confirm() {
    const sessionId = getSessionId();
    const run = async () => {
      await remove.mutateAsync(sessionId);
      if (sessionId === getSessionId()) onDeleted();
    };
    void run().catch((error: unknown) => {
      showError(error, { title: t.removeError, retry: run });
    });
  }

  return (
    <dialog
      {...dialog}
      className="habit-delete-dialog"
      aria-labelledby="habit-delete-title"
      aria-describedby="habit-delete-description"
    >
      <span className="habit-delete-icon">
        <Icon name="trash" />
      </span>
      <h2 id="habit-delete-title">{t.removeTitle(habit.name)}</h2>
      <p id="habit-delete-description">{t.removeConsequence}</p>
      <ActionError error={remove.error} text={() => t.removeError} />
      <div className="habit-delete-actions">
        <button
          ref={cancel}
          type="button"
          className="habit-button"
          disabled={pending}
          onClick={onClose}
        >
          <Icon name="close" />
          {t.cancel}
        </button>
        <button
          type="button"
          className="habit-button destructive"
          aria-busy={pending}
          disabled={pending}
          onClick={confirm}
        >
          {pending ? <Spinner /> : <Icon name="trash" />}
          {pending ? t.removing : t.remove}
        </button>
      </div>
      <SlowNotice pending={pending} />
    </dialog>
  );
}
