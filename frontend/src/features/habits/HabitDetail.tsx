import { useEffect, useRef } from "react";
import { Link } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { Spinner } from "../../shared/ui/Pending";
import { getSessionId } from "../../state/session";
import { HabitProgressBar } from "./HabitCard";
import { HabitChart } from "./HabitChart";
import { HabitToday } from "./HabitToday";
import { useChangeHabitLifecycle, type TrackedHabit } from "./queries";

const t = strings.habits;

export function HabitDetail({
  habit,
  date,
  desktop,
  archived,
  onArchiveChange,
  onEdit,
  onSuggestion,
  onRemove,
}: {
  habit: TrackedHabit;
  date: string;
  desktop: boolean;
  archived: boolean;
  onArchiveChange: () => void;
  onEdit: (button: HTMLButtonElement) => void;
  onSuggestion: (link: HTMLElement) => void;
  onRemove: (button: HTMLButtonElement) => void;
}) {
  const archive = useChangeHabitLifecycle(habit.id, archived ? "unarchive" : "archive");
  const archiveError = archived ? t.unarchiveError : t.archiveError;
  const archiveLabel = archived ? t.unarchive : t.archive;
  const pendingLabel = archived ? t.unarchiving : t.archiving;
  const showError = useErrorDialog();
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (!desktop) heading.current?.focus();
  }, [desktop]);

  function changeArchiveState() {
    const sessionId = getSessionId();
    const run = async () => {
      await archive.mutateAsync(sessionId);
      if (sessionId === getSessionId()) onArchiveChange();
    };
    void run().catch((error: unknown) => {
      showError(error, { title: archiveError, retry: run });
    });
  }

  const { name, emoji, frequency, goal_days: goal, completed_days: days } = habit;
  // El emoji va fuera del nombre accesible, igual que en la tarjeta.
  const nameWithEmoji = (
    <>
      {emoji && (
        <span aria-hidden="true">
          {emoji}
          {"\u00a0"}
        </span>
      )}
      {name}
    </>
  );
  const title = desktop ? (
    <h2 id="habit-detail-title">{nameWithEmoji}</h2>
  ) : (
    <h1 id="habit-detail-title" ref={heading} tabIndex={-1}>
      {nameWithEmoji}
    </h1>
  );

  return (
    <section className="habit-detail" aria-labelledby="habit-detail-title">
      <header className="habit-detail-header">
        {title}
        <div className="habit-detail-actions">
          {!archived && (
            <button
              type="button"
              className="habit-button"
              disabled={archive.isPending}
              aria-haspopup={desktop ? "dialog" : undefined}
              onClick={(event) => {
                onEdit(event.currentTarget);
              }}
            >
              <Icon name="pencil" />
              {t.edit}
            </button>
          )}
          <button
            type="button"
            className="habit-button"
            disabled={archive.isPending}
            aria-busy={archive.isPending}
            onClick={changeArchiveState}
          >
            {archive.isPending ? <Spinner /> : <Icon name={archived ? "unarchive" : "archive"} />}
            {archive.isPending ? pendingLabel : archiveLabel}
          </button>
          {archived && (
            <button
              type="button"
              className="habit-button habit-remove"
              disabled={archive.isPending}
              aria-haspopup="dialog"
              onClick={(event) => {
                onRemove(event.currentTarget);
              }}
            >
              <Icon name="trash" />
              {t.remove}
            </button>
          )}
        </div>
      </header>
      <ActionError error={archive.error} text={() => archiveError} />
      <p className="habit-detail-frequency">
        {goal} {t.goalUnits(frequency, goal)}
      </p>
      {habit.reminder_time && (
        <p>
          {t.reminderDetail(habit.reminder_time)} {t.reminderHint}
        </p>
      )}
      <div className="habit-detail-summary">
        <div>
          <strong>{t.progress(days, goal)}</strong>
          <p>{archived ? t.archivedProgress : t.currentPeriod[frequency]}</p>
        </div>
        {!archived && <HabitToday habit={habit} date={date} detail />}
        <HabitProgressBar habit={habit} />
      </div>
      {habit.next_goal && (
        <Notice>
          {t.goalStarts(
            habit.next_goal.goal_days,
            habit.next_goal.frequency,
            new Date(habit.next_goal.starts_on),
          )}
        </Notice>
      )}
      {habit.suggestion && (
        <p>
          {t.suggestionDetail(habit.suggestion.completed_days, habit.suggestion.expected_days)}{" "}
          <Link
            to={`/habitos/${habit.id}/editar`}
            state={{ from: "habits", focus: "goal" }}
            className="habit-suggestion-link"
            onClick={(event) => {
              onSuggestion(event.currentTarget);
            }}
          >
            {t.suggestion}
          </Link>
        </p>
      )}
      <HabitChart key={frequency} habit={habit} desktop={desktop} />
    </section>
  );
}
