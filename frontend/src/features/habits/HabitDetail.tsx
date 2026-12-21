import { useEffect, useRef } from "react";
import { strings } from "../../shared/lib/i18n";
import { HabitProgressBar } from "./HabitCard";
import { HabitChart } from "./HabitChart";
import { HabitToday } from "./HabitToday";
import type { TrackedHabit } from "./queries";

const t = strings.habits;

export function HabitDetail({
  habit,
  date,
  desktop,
}: {
  habit: TrackedHabit;
  date: string;
  desktop: boolean;
}) {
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
      {title}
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
      <HabitChart habit={habit} desktop={desktop} />
    </section>
  );
}
