import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Spinner } from "../../shared/ui/Pending";
import { getSessionId } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { useSetHabitToday, type TrackedHabit } from "./queries";

const t = strings.habits;

export function HabitCard({ habit, date }: { habit: TrackedHabit; date: string }) {
  const {
    id,
    name,
    frequency,
    goal_days: goal,
    completed_today: completed,
    completed_days: days,
  } = habit;
  const save = useSetHabitToday(id);
  const showError = useErrorDialog();

  function toggle() {
    if (save.isPending) return;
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
    <li>
      <div className="habit-card-top">
        <div>
          <h3>{name}</h3>
          <p>
            {goal} {t.goalUnits(frequency, goal)}
          </p>
        </div>
        <button
          type="button"
          className="habit-button habit-today"
          aria-label={t.todayFor(name)}
          aria-pressed={completed}
          aria-disabled={save.isPending}
          aria-busy={save.isPending}
          onClick={toggle}
        >
          {save.isPending ? <Spinner /> : <Icon name={completed ? "check" : "plus"} />}
          {t.today}
        </button>
      </div>
      <div className="habit-card-progress">
        <span>{t.progress(days, goal)}</span>
        <progress aria-label={t.progressFor(name)} value={Math.min(days, goal)} max={goal} />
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
    </li>
  );
}
