import { useState } from "react";
import { strings } from "../../shared/lib/i18n";
import { useOnline } from "../../shared/lib/useOnline";
import { Icon } from "../../shared/ui/Icon";
import { Skeleton } from "../../shared/ui/Skeleton";
import { useHabitProgress, type HabitPeriod, type TrackedHabit } from "./queries";
import "./HabitChart.css";

const t = strings.habits;
const views = ["weekly", "monthly"] as const;
type View = (typeof views)[number];

const shortWeek = new Intl.DateTimeFormat("es-AR", {
  day: "numeric",
  month: "short",
  timeZone: "UTC",
});
const shortMonth = new Intl.DateTimeFormat("es-AR", { month: "short", timeZone: "UTC" });
const fullWeek = new Intl.DateTimeFormat("es-AR", { dateStyle: "long", timeZone: "UTC" });
const fullMonth = new Intl.DateTimeFormat("es-AR", {
  month: "long",
  year: "numeric",
  timeZone: "UTC",
});

function PeriodChart({ periods, view }: { periods: HabitPeriod[]; view: View }) {
  const peak = Math.max(
    1,
    ...periods.map((period) => Math.max(period.completed_days, period.goal_days ?? 0)),
  );
  const step = Math.ceil(peak / 4);
  const max = Math.ceil(peak / step) * step;
  const percent = (value: number) => `${String((value / max) * 100)}%`;
  const ticks = Array.from({ length: max / step + 1 }, (_, index) => index * step);
  const goals = [
    ...new Set(periods.flatMap(({ goal_days }) => (goal_days === null ? [] : [goal_days]))),
  ];
  const varyingGoals = goals.length > 1;

  return (
    <figure className="habit-chart">
      <figcaption>{t.completedDays}</figcaption>
      <div className="habit-chart-plot">
        <div className="habit-chart-axis" aria-hidden="true">
          {ticks.map((value) => (
            <div className="habit-chart-tick" key={value} style={{ bottom: percent(value) }}>
              <span>{value}</span>
            </div>
          ))}
        </div>
        <ol className="habit-chart-periods" role="list">
          {periods.map(({ starts_on, completed_days, goal_days, in_progress }) => {
            const date = new Date(starts_on);
            const shortLabel = (view === "weekly" ? shortWeek : shortMonth)
              .format(date)
              .replace(".", "");
            const label =
              view === "weekly" ? t.weekOf(fullWeek.format(date)) : fullMonth.format(date);
            return (
              <li key={starts_on} className={in_progress ? "habit-chart-current" : undefined}>
                <div className="habit-chart-column" aria-hidden="true">
                  {goal_days !== null && (
                    <span
                      className="habit-chart-goal-line"
                      style={{ bottom: percent(goal_days) }}
                    />
                  )}
                  <span className="habit-chart-bar" style={{ height: percent(completed_days) }} />
                  <span
                    className="habit-chart-count"
                    data-inside={completed_days / max >= 0.2}
                    style={{ bottom: percent(completed_days) }}
                  >
                    {completed_days}
                  </span>
                </div>
                <time dateTime={starts_on}>
                  <span aria-hidden="true">{shortLabel}</span>
                  {varyingGoals && goal_days !== null && (
                    <span aria-hidden="true" className="habit-chart-goal-value">
                      {goal_days}
                    </span>
                  )}
                  <span className="visually-hidden">
                    {label} · {t.days(completed_days)}
                    {goal_days !== null && ` · ${t.goal} ${t.days(goal_days)}`}
                    {in_progress && ` · ${t.current}`}
                  </span>
                </time>
              </li>
            );
          })}
        </ol>
      </div>
      <div className="habit-chart-legend">
        {goals.length > 0 && (
          <span className="habit-chart-goal-key">
            {varyingGoals ? t.goal : `${t.goal} · ${t.days(goals[0])}`}
          </span>
        )}
        <span className="habit-chart-current-key">{t.current}</span>
      </div>
    </figure>
  );
}

export function HabitChart({ habit, desktop }: { habit: TrackedHabit; desktop: boolean }) {
  const [view, setView] = useState<View>(habit.frequency);
  const progress = useHabitProgress(habit.id);
  const data = progress.data;
  const online = useOnline();
  const onStreak = !!data && data.streak.current > 0 && !data.streak.paused;

  return (
    <section className="habit-tracking" aria-label={t.tracking}>
      {desktop ? <h3>{t.tracking}</h3> : <h2>{t.tracking}</h2>}
      {progress.isPending && <Skeleton label={t.loadingProgress} />}
      {progress.isError && !data && (
        <div className="habit-chart-message">
          <p role="alert">{t.progressError}</p>
          {online && (
            <button
              type="button"
              className="habit-button"
              aria-disabled={progress.isFetching}
              aria-busy={progress.isFetching}
              onClick={() => {
                if (!progress.isFetching) void progress.refetch();
              }}
            >
              {strings.errors.retry}
            </button>
          )}
        </div>
      )}
      {data &&
        (data.has_records ? (
          <>
            <dl className="habit-streak">
              <div>
                <dt>{t.bestStreak}</dt>
                <dd>
                  {t.streakPeriods(data.streak.best)}
                  {onStreak && data.streak.current === data.streak.best && (
                    <span aria-hidden="true"> 🎉</span>
                  )}
                </dd>
              </div>
              <div>
                <dt>{t.currentStreak}</dt>
                <dd>
                  {t.streakPeriods(data.streak.current)}
                  {onStreak && <span aria-hidden="true"> 🔥</span>}
                </dd>
                {data.streak.paused && <dd className="habit-streak-paused">{t.streakPaused}</dd>}
              </div>
            </dl>
            <div className="habit-chart-views" role="group" aria-label={t.periodPicker}>
              {views.map((period) => (
                <button
                  type="button"
                  key={period}
                  aria-pressed={view === period}
                  onClick={() => {
                    setView(period);
                  }}
                >
                  {t.periods[period]}
                </button>
              ))}
            </div>
            <PeriodChart periods={data[view]} view={view} />
          </>
        ) : (
          <div className="habit-chart-message">
            <span className="habit-empty-icon">
              <Icon name="habits" />
            </span>
            <p>{t.trackingEmpty}</p>
            <p>{t.trackingEmptyDetail}</p>
          </div>
        ))}
    </section>
  );
}
