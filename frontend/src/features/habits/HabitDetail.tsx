import { useEffect, useId, useRef } from "react";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { HabitProgressBar } from "./HabitCard";
import { HabitChart } from "./HabitChart";
import { HabitToday } from "./HabitToday";
import type { TrackedHabit } from "./queries";

const t = strings.habits;

export function HabitDetail({
  habit,
  date,
  desktop,
  onEdit,
  onRemove,
}: {
  habit: TrackedHabit;
  date: string;
  desktop: boolean;
  onEdit: (button: HTMLButtonElement) => void;
  onRemove: (button: HTMLButtonElement) => void;
}) {
  const menuId = useId();
  const menuButton = useRef<HTMLButtonElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (!desktop) heading.current?.focus();
  }, [desktop]);

  const { name, frequency, goal_days: goal, completed_days: days } = habit;
  const title = desktop ? (
    <h2 id="habit-detail-title">{name}</h2>
  ) : (
    <h1 id="habit-detail-title" ref={heading} tabIndex={-1}>
      {name}
    </h1>
  );

  return (
    <section className="habit-detail" aria-labelledby="habit-detail-title">
      <header className="habit-detail-header">
        {title}
        <div className="habit-detail-actions">
          <button
            type="button"
            className="habit-button"
            aria-haspopup={desktop ? "dialog" : undefined}
            onClick={(event) => {
              onEdit(event.currentTarget);
            }}
          >
            {t.edit}
          </button>
          <button
            ref={menuButton}
            type="button"
            className="habit-button habit-more"
            aria-label={t.actionsFor(name)}
            popoverTarget={menuId}
          >
            <Icon name="more" />
          </button>
          <div id={menuId} popover="auto" className="habit-menu">
            <button
              type="button"
              className="habit-button"
              aria-haspopup="dialog"
              popoverTarget={menuId}
              popoverTargetAction="hide"
              onClick={() => {
                const button = menuButton.current;
                if (button) onRemove(button);
              }}
            >
              <Icon name="trash" />
              {t.remove}
            </button>
          </div>
        </div>
      </header>
      <p className="habit-detail-frequency">
        {goal} {t.goalUnits(frequency, goal)}
      </p>
      <div className="habit-detail-summary">
        <div>
          <strong>{t.progress(days, goal)}</strong>
          <p>{t.currentPeriod[frequency]}</p>
        </div>
        <HabitToday habit={habit} date={date} detail />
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
      <HabitChart key={frequency} habit={habit} desktop={desktop} />
    </section>
  );
}
