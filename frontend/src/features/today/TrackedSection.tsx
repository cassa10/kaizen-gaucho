import { useEffect, useRef, useState, type MouseEvent, type ReactNode } from "react";
import { useLocation } from "react-router";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { ContextBadge } from "../../shared/ui/ContextBadge";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { OPTIONAL } from "../../state/optionalQuery";
import { useMe } from "../auth/queries";
import { DELEGATE_CONTEXT_CODE } from "../delegation/DelegationFields";
import { useContexts } from "../inbox/queries";
import { formatInstantDay, formatWhen } from "../inbox/time";
import { useCompleteNextAction } from "../projects/queries";
import { RescheduleDialog } from "../reminders/RescheduleDialog";
import {
  isWaitingDelegation,
  isWaitingReminder,
  isWaitingStale,
  isWaitingWeek,
  WAITING_ID,
  type WaitingDelegation,
  type WaitingReminder,
  type WaitingScheduled,
} from "./queries";
import { RescheduleDateDialog } from "./RescheduleDateDialog";
import { RescheduleDelegationDialog } from "./RescheduleDelegationDialog";

type WaitingItem = components["schemas"]["WaitingItem"];
type Context = components["schemas"]["Context"];

/** Píldora del contexto de una fila (RN-51). Sin contextos cargados no se muestra. */
function RowContext({ context }: { context: Context | undefined }) {
  return context ? <ContextBadge name={context.name} color={context.color} /> : null;
}

/** Última navegación que ya ubicó el bloque: al cambiar de día se vuelve a montar y no tiene que robar el foco otra vez. */
let locatedKey: string | undefined;

/** Recordatorios / En Espera del día que se mira en el plan (recordatorios, delegadas, con fecha y estancadas), en el orden que manda el servidor (RN-36, RN-37, RN-38). Se pliega como el ritual de la mañana: arranca abierto y no se recuerda entre visitas. */
export function TrackedSection({ items }: { items: WaitingItem[] }) {
  const [open, setOpen] = useState(true);
  const toggleRef = useRef<HTMLButtonElement>(null);
  const { hash, key } = useLocation();
  // El enlace de la Revisión semanal abre Hoy en este bloque. Si el foco ya está en otro control, no se lo mueve.
  useEffect(() => {
    if (hash !== `#${WAITING_ID}` || locatedKey === key) return;
    locatedKey = key;
    if (document.activeElement !== document.body) return;
    toggleRef.current?.focus({ preventScroll: true });
    toggleRef.current?.scrollIntoView();
  }, [hash, key]);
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
  const [dating, setDating] = useState<WaitingScheduled | null>(null);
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
      <section aria-labelledby={WAITING_ID} className="today-section plan-waiting">
        <h3 className="plan-subtitle">
          <button
            ref={toggleRef}
            type="button"
            className="today-section-toggle"
            aria-expanded={open}
            aria-controls={`${WAITING_ID}-content`}
            onClick={() => {
              setOpen(!open);
            }}
          >
            <Icon name="reminders" />
            <span id={WAITING_ID}>{strings.today.waiting.title}</span>{" "}
            <span className={`reminder-badge reminder-badge-${worst} today-section-count`}>
              {items.length}
            </span>{" "}
            <span className="plan-visually-hidden">{strings.reminders[worst]}</span>
          </button>
        </h3>
        <div id={`${WAITING_ID}-content`} hidden={!open}>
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
                    rescheduleDisabled={timeZone === undefined}
                    completing={completingId === item.id}
                    onReschedule={(event) => {
                      openerRef.current = event.currentTarget;
                      setDating(item);
                    }}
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
                    rescheduleDisabled={timeZone === undefined}
                    completing={completingId === item.id}
                    onReschedule={(event) => {
                      openerRef.current = event.currentTarget;
                      setDating(item);
                    }}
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
      {dating && timeZone !== undefined && (
        <RescheduleDateDialog
          key={dating.id}
          action={dating}
          timeZone={timeZone}
          returnFocusTo={openerRef}
          onClose={() => {
            setDating(null);
          }}
        />
      )}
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
  rescheduleDisabled: boolean;
  completing: boolean;
  onReschedule: (event: MouseEvent<HTMLButtonElement>) => void;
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
  // Lo que no está vencido (hoy, mañana o con aviso activo) está próximo a vencer (RN-38).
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
