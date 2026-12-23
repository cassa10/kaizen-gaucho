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
  onSuggestion,
}: {
  habit: TrackedHabit;
  date: string;
  selected: boolean;
  archived: boolean;
  onSuggestion: (link: HTMLElement) => void;
}) {
  const { id, name, emoji, frequency, goal_days: goal, completed_days: days, suggestion } = habit;

  return (
    <li className="habit-card" data-selected={selected}>
      <div className="habit-card-label">
        <h3>
          <Link
            to={`${archived ? "/habitos/archivados" : "/habitos"}/${id}`}
            aria-current={selected ? "true" : undefined}
          >
            {/* Fuera del nombre accesible: el enlace se llama como el hábito. */}
            {emoji && (
              <span aria-hidden="true">
                {emoji}
                {"\u00a0"}
              </span>
            )}
            {name}
          </Link>
        </h3>
        <p>
          {goal} {t.goalUnits(frequency, goal)}
        </p>
        {suggestion && (
          <p>
            {/* Va por encima del enlace de la tarjeta (::after lo cubre entero). */}
            <Link
              to={`/habitos/${id}/editar`}
              state={{ from: "habits", focus: "goal" }}
              className="habit-suggestion-link"
              aria-label={t.suggestionFor(name)}
              onClick={(event) => {
                onSuggestion(event.currentTarget);
              }}
            >
              {t.suggestion}
            </Link>
          </p>
        )}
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
