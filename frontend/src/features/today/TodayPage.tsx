import { useState, useSyncExternalStore } from "react";
import { Link } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { Skeleton } from "../../shared/ui/Skeleton";
import { formatDay } from "../inbox/time";
import { useWeeklyReviews } from "../review/queries";
import { PlanSection } from "./PlanSection";
import { useToday } from "./queries";
// Los avisos y los modales de reprogramar usan estos estilos, que la carga por ruta trae solo con Recordatorios.
import "../reminders/RemindersPage.css";
import "./TodayPage.css";
import { OPTIONAL } from "../../state/optionalQuery";

const GOALS_ID = "today-goals";
const WIDE_TODAY = "(min-width: 64rem)";

function subscribeWideToday(onChange: () => void) {
  const media = window.matchMedia(WIDE_TODAY);
  media.addEventListener("change", onChange);
  return () => {
    media.removeEventListener("change", onChange);
  };
}

/** Hoy: el plan del día con sus Recordatorios / En Espera, el ritual y las metas. */
export function TodayPage() {
  const today = useToday();
  const wide = useSyncExternalStore(
    subscribeWideToday,
    () => window.matchMedia(WIDE_TODAY).matches,
  );
  const [ritualSlot, setRitualSlot] = useState<HTMLDivElement | null>(null);
  const waiting = today.data?.waiting ?? [];

  return (
    <div className="today">
      <h1 className="today-title">{strings.today.title}</h1>
      {today.isPending && <Skeleton label={strings.today.loading} rows={4} />}
      {today.data && (
        <p className="today-date">
          <time dateTime={today.data.date}>{formatDay(today.data.date)}</time>
        </p>
      )}
      <div className="today-layout">
        <div className="today-main">
          {today.data && (
            <PlanSection
              today={today.data.date}
              waiting={waiting}
              waitingTomorrow={today.data.waiting_tomorrow}
              ritualSlot={wide ? ritualSlot : null}
            />
          )}
          {today.data && waiting.length === 0 && (
            <p className="today-empty">{strings.today.empty}</p>
          )}
        </div>
        <div className="today-tracking">
          {wide && <div ref={setRitualSlot} className="today-ritual-slot" />}
          {today.data && <GoalsSection />}
        </div>
      </div>
    </div>
  );
}

/** Metas de la semana en curso (RN-50), solo lectura: se editan en la Revisión semanal. La semana la manda el servidor. */
function GoalsSection() {
  const reviews = useWeeklyReviews("current", OPTIONAL);
  if (!reviews.data) return null;
  const { current_week_start: current, reviews: saved } = reviews.data;
  const goals = saved.find((review) => review.week_start === current)?.goals ?? [];

  return (
    <section aria-labelledby={GOALS_ID} className="today-section">
      <h2 id={GOALS_ID} className="today-section-title">
        {strings.today.goals.title}
      </h2>
      {goals.length === 0 ? (
        <p className="today-empty">
          {strings.today.goals.empty} <Link to="/revision">{strings.today.goals.link}</Link>
        </p>
      ) : (
        <ul className="today-list">
          {goals.map((goal, index) => (
            <li key={index} className="today-row today-goal">
              <p className="today-row-title">{goal.title}</p>
              <span className="today-row-meta">{strings.today.goals.progress(goal.progress)}</span>
              <progress
                className="today-progress"
                aria-label={goal.title}
                value={goal.progress}
                max={100}
              />
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
