import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Spinner } from "../../shared/ui/Pending";
import { getSessionId } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { useIsSettingHabitToday, useSetHabitToday, type TrackedHabit } from "./queries";

const t = strings.habits;

export function HabitToday({
  habit,
  date,
  detail = false,
}: {
  habit: TrackedHabit;
  date: string;
  detail?: boolean;
}) {
  const { id, name, completed_today: completed } = habit;
  const save = useSetHabitToday(id);
  const pending = useIsSettingHabitToday(id);
  const showError = useErrorDialog();
  const completionIcon = detail ? "undo" : "check";

  function toggle() {
    if (pending) return;
    const sessionId = getSessionId();
    const run = (signal?: AbortSignal) =>
      save.mutateAsync({ date, completed: !completed, sessionId, signal });
    void run().catch((failure: unknown) => {
      if (sessionId === getSessionId()) {
        showError(failure, { title: t.completionError, retry: run });
      }
    });
  }

  return (
    <>
      <div className="habit-today-action">
        {detail && completed && (
          <span className="habit-done-today">
            <Icon name="check" /> {t.doneToday}
          </span>
        )}
        <button
          type="button"
          className="habit-button habit-today"
          data-completed={completed}
          aria-label={detail ? undefined : t.todayFor(name)}
          aria-pressed={detail ? undefined : completed}
          aria-disabled={pending}
          aria-busy={pending}
          onClick={toggle}
        >
          {pending ? (
            <Spinner />
          ) : (
            (completed || !detail) && <Icon name={completed ? completionIcon : "plus"} />
          )}
          {detail ? (completed ? t.undoToday : t.markToday) : t.today}
        </button>
      </div>
      <ActionError
        error={save.error}
        className="habit-completion-error"
        text={(error) =>
          error instanceof HttpError && error.code === "habit-day-changed"
            ? t.dayChanged
            : t.completionError
        }
      />
    </>
  );
}
