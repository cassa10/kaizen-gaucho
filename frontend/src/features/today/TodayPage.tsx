import { useRef, useState, useSyncExternalStore, type MouseEvent, type ReactNode } from "react";
import { Link } from "react-router";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { ContextBadge } from "../../shared/ui/ContextBadge";
import { Icon } from "../../shared/ui/Icon";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Skeleton } from "../../shared/ui/Skeleton";
import { useMe } from "../auth/queries";
import { DELEGATE_CONTEXT_CODE } from "../delegation/DelegationFields";
import { useContexts } from "../inbox/queries";
import { formatDay, formatInstantDay, formatWhen } from "../inbox/time";
import { useCompleteNextAction } from "../projects/queries";
import { RescheduleDialog } from "../reminders/RescheduleDialog";
import { useWeeklyReviews } from "../review/queries";
import { PlanSection } from "./PlanSection";
import { RescheduleDateDialog } from "./RescheduleDateDialog";
import { RescheduleDelegationDialog } from "./RescheduleDelegationDialog";
import {
  isWaitingDelegation,
  isWaitingReminder,
  isWaitingStale,
  isWaitingWeek,
  useToday,
  type WaitingDelegation,
  type WaitingReminder,
} from "./queries";
// Los avisos y los modales de reprogramar usan estos estilos, que la carga por ruta trae solo con Recordatorios.
import "../reminders/RemindersPage.css";
import "./TodayPage.css";
import { OPTIONAL } from "../../state/optionalQuery";

type TodayAction = components["schemas"]["TodayAction"];
type WaitingItem = components["schemas"]["WaitingItem"];
type Context = components["schemas"]["Context"];

const OVERDUE_ID = "today-overdue";
const DUE_TODAY_ID = "today-due";
const WAITING_ID = "today-waiting";
const REMINDERS_ID = "today-reminders";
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
  // Los recordatorios tienen bloque propio (RN-38): no se repiten en En Espera. El orden es el del servidor.
  const reminders = waiting.filter(isWaitingReminder);
  const inWaiting = waiting.filter((item) => item.kind !== "reminder");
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
          {reminders.length > 0 && (
            <TrackedSection
              id={REMINDERS_ID}
              title={strings.reminders.title}
              icon={<Icon name="reminders" />}
              items={reminders}
            />
          )}
          {today.data && (
            <PlanSection today={today.data.date} ritualSlot={wide ? ritualSlot : null} />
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
          {inWaiting.length > 0 && (
            <TrackedSection
              id={WAITING_ID}
              title={strings.today.waiting.title}
              icon={<Icon name="clock" />}
              items={inWaiting}
            />
          )}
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

/** Píldora del contexto de una fila (RN-51). Sin contextos cargados no se muestra. */
function RowContext({ context }: { context: Context | undefined }) {
  return context ? <ContextBadge name={context.name} color={context.color} /> : null;
}

interface TrackedSectionProps {
  id: string;
  title: string;
  icon: ReactNode;
  items: WaitingItem[];
}

/** Recordatorios o En Espera (delegadas, de la semana y estancadas), en el orden que manda el servidor (RN-36, RN-37, RN-38). Se pliega como el ritual de la mañana: arranca abierto y no se recuerda entre visitas. */
function TrackedSection({ id, title, icon, items }: TrackedSectionProps) {
  const [open, setOpen] = useState(true);
  // El contador avisa lo más grave que hay: con el bloque plegado es la única señal.
  const worst = items.some((item) => item.due_status === "overdue") ? "overdue" : "upcoming";
  const me = useMe(OPTIONAL);
  const complete = useCompleteNextAction();
  const contexts = useContexts(OPTIONAL).data;
  // Las delegadas llevan la píldora de Delegar; el resto, la de su contexto.
  const contextOf = (item: WaitingItem) =>
    contexts?.find((context) =>
      item.kind === "delegated"
        ? context.code === DELEGATE_CONTEXT_CODE
        : context.id === item.context_id,
    );
  const showError = useErrorDialog();
  const [rescheduling, setRescheduling] = useState<WaitingReminder | null>(null);
  const [delegating, setDelegating] = useState<WaitingDelegation | null>(null);
  const openerRef = useRef<HTMLElement | null>(null);
  // Sin la zona de la cuenta no se muestra ni se reprograma la fecha ni la hora: no se usa la del navegador.
  const timeZone = me.data?.timezone;
  const completingId = complete.isPending ? complete.variables : null;

  function completeItem(id: string) {
    const run = () => complete.mutateAsync(id);
    run().catch((error: unknown) => {
      showError(error, { title: strings.today.waiting.errors.completeTitle, retry: run });
    });
  }

  return (
    <>
      <section aria-labelledby={id} className="today-section">
        <h2 className="today-section-title today-section-title-toggle">
          <button
            type="button"
            className="today-section-toggle"
            aria-expanded={open}
            aria-controls={`${id}-content`}
            onClick={() => {
              setOpen(!open);
            }}
          >
            {icon}
            <span id={id}>{title}</span>{" "}
            <span className={`reminder-badge reminder-badge-${worst} today-section-count`}>
              {items.length}
            </span>{" "}
            <span className="plan-visually-hidden">{strings.reminders[worst]}</span>
          </button>
        </h2>
        <div id={`${id}-content`} hidden={!open}>
          <ul className="today-list">
            {items.map((item) => {
              if (isWaitingDelegation(item)) {
                return (
                  <WaitingRow
                    key={item.id}
                    item={item}
                    context={contextOf(item)}
                    meta={
                      timeZone === undefined
                        ? null
                        : strings.today.waiting.delegatedTo(
                            item.delegated_to,
                            formatInstantDay(item.follow_up_date, timeZone),
                          )
                    }
                    rescheduleDisabled={timeZone === undefined}
                    completing={completingId === item.id}
                    onReschedule={(event) => {
                      openerRef.current = event.currentTarget;
                      setDelegating(item);
                    }}
                    onComplete={() => {
                      completeItem(item.id);
                    }}
                  />
                );
              }
              if (isWaitingReminder(item)) {
                return (
                  <WaitingRow
                    key={item.id}
                    item={item}
                    context={contextOf(item)}
                    meta={
                      timeZone === undefined ? null : (
                        <time dateTime={item.reminder_at}>
                          {formatWhen(item.reminder_at, timeZone)}
                        </time>
                      )
                    }
                    rescheduleDisabled={timeZone === undefined}
                    completing={completingId === item.id}
                    onReschedule={(event) => {
                      openerRef.current = event.currentTarget;
                      setRescheduling(item);
                    }}
                    onComplete={() => {
                      completeItem(item.id);
                    }}
                  />
                );
              }
              // week y stale no se reprograman (RN-38): solo Completar.
              if (isWaitingWeek(item)) {
                return (
                  <WaitingRow
                    key={item.id}
                    item={item}
                    context={contextOf(item)}
                    meta={
                      timeZone === undefined ? null : (
                        <time dateTime={item.action_date}>
                          {formatInstantDay(item.action_date, timeZone)}
                        </time>
                      )
                    }
                    completing={completingId === item.id}
                    onComplete={() => {
                      completeItem(item.id);
                    }}
                  />
                );
              }
              if (isWaitingStale(item)) {
                return (
                  <WaitingRow
                    key={item.id}
                    item={item}
                    context={contextOf(item)}
                    meta={strings.today.waiting.pendingSince(item.days_pending)}
                    completing={completingId === item.id}
                    onComplete={() => {
                      completeItem(item.id);
                    }}
                  />
                );
              }
              return null;
            })}
          </ul>
        </div>
        <ActionError
          error={complete.error}
          text={() => strings.today.waiting.errors.complete}
          className="today-error"
        />
      </section>
      {delegating && timeZone !== undefined && (
        <RescheduleDelegationDialog
          key={delegating.id}
          item={delegating}
          timeZone={timeZone}
          returnFocusTo={openerRef}
          onClose={() => {
            setDelegating(null);
          }}
        />
      )}
      {rescheduling && timeZone !== undefined && (
        <RescheduleDialog
          key={rescheduling.id}
          reminder={rescheduling}
          timeZone={timeZone}
          returnFocusTo={openerRef}
          onClose={() => {
            setRescheduling(null);
          }}
        />
      )}
    </>
  );
}

interface WaitingRowProps {
  item: WaitingItem;
  context: Context | undefined;
  meta: ReactNode;
  // Sin onReschedule no hay botón Reprogramar: week y stale solo se completan.
  rescheduleDisabled?: boolean;
  completing: boolean;
  onReschedule?: (event: MouseEvent<HTMLButtonElement>) => void;
  onComplete: () => void;
}

function WaitingRow({
  item,
  context,
  meta,
  rescheduleDisabled,
  completing,
  onReschedule,
  onComplete,
}: WaitingRowProps) {
  // Lo que no está vencido (hoy, esta semana o con aviso activo) está próximo a vencer (RN-38).
  const status = item.due_status === "overdue" ? "overdue" : "upcoming";

  return (
    <li className="today-row today-waiting-row">
      <div className="today-row-body">
        <p className="today-row-title">{item.title}</p>
        <span className="today-row-meta">
          <span className={`reminder-badge reminder-badge-${status}`}>
            <Icon name={status} />
            {strings.reminders[status]}
          </span>{" "}
          <RowContext context={context} /> {meta}
        </span>
      </div>
      <div className="today-waiting-actions">
        {onReschedule && (
          <button
            type="button"
            className="today-button"
            disabled={rescheduleDisabled}
            aria-label={strings.today.waiting.rescheduleFor(item.title)}
            title={strings.today.waiting.reschedule}
            onClick={onReschedule}
          >
            <Icon name="reschedule" />
          </button>
        )}
        <button
          type="button"
          className="today-button"
          disabled={completing}
          aria-label={strings.today.waiting.completeFor(item.title)}
          onClick={onComplete}
        >
          <Icon name="check" />
          {strings.today.waiting.complete}
        </button>
      </div>
    </li>
  );
}
