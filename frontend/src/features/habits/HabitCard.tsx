import { Link } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import { HabitToday } from "./HabitToday";
import type { TrackedHabit } from "./queries";

const t = strings.habits;

export function HabitProgressBar({ habit }: { habit: TrackedHabit }) {
  return (
    <progress
      className="habit-progress"
      aria-label={t.progressFor(habit.name)}
      value={Math.min(habit.completed_days, habit.goal_days)}
      max={habit.goal_days}
    />
  );
}

export function HabitCard({
  habit,
  date,
  selected,
  archived,
}: {
  habit: TrackedHabit;
  date: string;
  selected: boolean;
  archived: boolean;
}) {
  const { id, name, frequency, goal_days: goal, completed_days: days } = habit;

  return (
    <li className="habit-card" data-selected={selected}>
      <div className="habit-card-label">
        <h3>
          <Link
            to={`${archived ? "/habitos/archivados" : "/habitos"}/${id}`}
            aria-current={selected ? "true" : undefined}
          >
            {name}
          </Link>
        </h3>
        <p>
          {goal} {t.goalUnits(frequency, goal)}
        </p>
      </div>
      {!archived && <HabitToday habit={habit} date={date} />}
      <div className="habit-card-progress">
        <span>{t.progress(days, goal)}</span>
        <HabitProgressBar habit={habit} />
        <Icon name="next" />
      </div>
    </li>
  );
}
