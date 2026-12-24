import { useRef, useState, useSyncExternalStore } from "react";
import { Link } from "react-router";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import { Skeleton } from "../../shared/ui/Skeleton";
import { useMe } from "../auth/queries";
import { useContexts } from "../inbox/queries";
import { formatDay } from "../inbox/time";
import { useWeeklyReviews } from "../review/queries";
import { PlanSection } from "./PlanSection";
import { RescheduleDateDialog } from "./RescheduleDateDialog";
import { useToday } from "./queries";
import { RowContext } from "./TrackedSection";
// Los avisos y los modales de reprogramar usan estos estilos, que la carga por ruta trae solo con Recordatorios.
import "../reminders/RemindersPage.css";
import "./TodayPage.css";
import { OPTIONAL } from "../../state/optionalQuery";

type TodayAction = components["schemas"]["TodayAction"];

const OVERDUE_ID = "today-overdue";
const DUE_TODAY_ID = "today-due";
const GOALS_ID = "today-goals";
const WIDE_TODAY = "(min-width: 64rem)";

function subscribeWideToday(onChange: () => void) {
  const media = window.matchMedia(WIDE_TODAY);
  media.addEventListener("change", onChange);
  return () => {
    media.removeEventListener("change", onChange);
  };
}

/** Para hoy: vencidas arriba, las de hoy abajo. El vencimiento lo decide el servidor (ADR-0011). */
export function TodayPage() {
  const today = useToday();
  const wide = useSyncExternalStore(
    subscribeWideToday,
    () => window.matchMedia(WIDE_TODAY).matches,
  );
  const [ritualSlot, setRitualSlot] = useState<HTMLDivElement | null>(null);
  const actions = today.data?.actions ?? [];
  const waiting = today.data?.waiting ?? [];
  const overdue = actions.filter((action) => action.due_status === "overdue");
  const dueToday = actions.filter((action) => action.due_status !== "overdue");
  // La fecha se muestra y se edita en la zona de la cuenta, nunca en la del navegador.
  const timeZone = useMe(OPTIONAL).data?.timezone;
  const [rescheduling, setRescheduling] = useState<TodayAction | null>(null);
  const openerRef = useRef<HTMLElement | null>(null);

  function reschedule(action: TodayAction, opener: HTMLElement) {
    openerRef.current = opener;
    setRescheduling(action);
  }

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
          {today.data && actions.length === 0 && waiting.length === 0 && (
            <p className="today-empty">{strings.today.empty}</p>
          )}
          {overdue.length > 0 && (
            <TodaySection
              id={OVERDUE_ID}
              title={strings.today.earlier}
              actions={overdue}
              timeZone={timeZone}
              onReschedule={reschedule}
            />
          )}
          {dueToday.length > 0 && (
            <TodaySection
              id={DUE_TODAY_ID}
              title={strings.today.label}
              actions={dueToday}
              timeZone={timeZone}
              onReschedule={reschedule}
            />
          )}
        </div>
        <div className="today-tracking">
          {wide && <div ref={setRitualSlot} className="today-ritual-slot" />}
          {today.data && <GoalsSection />}
        </div>
      </div>
      {rescheduling && timeZone !== undefined && (
        <RescheduleDateDialog
          key={rescheduling.id}
          action={rescheduling}
          timeZone={timeZone}
          returnFocusTo={openerRef}
          onClose={() => {
            setRescheduling(null);
          }}
        />
      )}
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

interface TodaySectionProps {
  id: string;
  title: string;
  actions: TodayAction[];
  /** Sin la zona de la cuenta no se reprograma. */
  timeZone: string | undefined;
  onReschedule: (action: TodayAction, opener: HTMLElement) => void;
}

function TodaySection({ id, title, actions, timeZone, onReschedule }: TodaySectionProps) {
  const contexts = useContexts(OPTIONAL).data;
  return (
    <section aria-labelledby={id} className="today-section">
      <h2 id={id} className="today-section-title">
        {title}
      </h2>
      <ul className="today-list">
        {actions.map((action) => (
          <li key={action.id} className="today-row">
            <div className="today-row-body">
              <p className="today-row-title">{action.title}</p>
              <span className="today-row-meta">
                <RowContext context={contexts?.find((c) => c.id === action.context_id)} />{" "}
                {action.segment_name}
              </span>
            </div>
            <button
              type="button"
              className="today-button today-icon-button"
              disabled={timeZone === undefined}
              aria-label={strings.today.reschedule.labelFor(action.title)}
              title={strings.today.reschedule.label}
              onClick={(event) => {
                onReschedule(action, event.currentTarget);
              }}
            >
              <Icon name="reschedule" />
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
