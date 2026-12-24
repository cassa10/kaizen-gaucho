import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { createPortal } from "react-dom";
import { Link } from "react-router";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ActionError } from "../../shared/ui/ActionError";
import { ContextBadge } from "../../shared/ui/ContextBadge";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Skeleton } from "../../shared/ui/Skeleton";
import { DELEGATE_CONTEXT_CODE } from "../delegation/DelegationFields";
import { HttpError, useContexts } from "../inbox/queries";
import { addDays, formatDay } from "../inbox/time";
import { ROCK_CONTEXT_CODE, useKanban } from "../kanban/queries";
import { DEFAULT_MAX_SECONDARY, useSettings } from "../settings/queries";
import { planFailure, useDailyPlan, usePutDailyPlan } from "./dailyPlanQueries";
import { SecondRockDialog } from "./SecondRockDialog";
import { TrackedSection } from "./TrackedSection";
import "./PlanSection.css";
import { OPTIONAL } from "../../state/optionalQuery";

type DailyPlanView = components["schemas"]["DailyPlanView"];
type DailyPlanInput = components["schemas"]["DailyPlanInput"];
type DailyPlanItem = components["schemas"]["DailyPlanItem"];
type Context = components["schemas"]["Context"];
type Ritual = components["schemas"]["DailyPlanRitual"];
type RitualStep = keyof Ritual;
type KanbanFilters = components["schemas"]["KanbanFilters"];
type WaitingItem = components["schemas"]["WaitingItem"];
type PickedAction = Pick<components["schemas"]["NextAction"], "id" | "title">;

const PLAN_TITLE_ID = "today-plan";
// El orden es el del ritual. free_time va indentada bajo calendar.
const RITUAL_STEPS: RitualStep[] = [
  "calendar",
  "free_time",
  "inbox",
  "waiting",
  "weekly_priorities",
  "next_actions",
];
// Sin filtros: el listado ofrece todas las abiertas, no solo las del filtro guardado del tablero. Las de proyectos En Pausa también (RN-46).
const ALL_ACTIONS: KanbanFilters = { segment_id: null, project_id: null, show_paused: true };

const copy = strings.today.plan;

function emptyPlan(date: string): DailyPlanView {
  const ritual = {
    calendar: false,
    free_time: false,
    inbox: false,
    waiting: false,
    weekly_priorities: false,
    next_actions: false,
  };
  return { date, rock: null, secondary: [], ritual };
}

interface PlanSectionProps {
  /** Hoy del usuario, como lo manda el servidor en /today (ADR-0011): el cliente no calcula hoy. */
  today: string;
  /** Recordatorios / En Espera de hoy y de mañana, como los separa el servidor (RN-38). */
  waiting: WaitingItem[];
  waitingTomorrow: WaitingItem[];
  /** En escritorio el ritual va en la columna derecha, con el mismo estado del plan. */
  ritualSlot?: HTMLDivElement | null;
}

/** Plan del día: una Roca, hasta el máximo de secundarias del usuario y el ritual de la mañana. Se edita el de hoy y el de mañana. */
export function PlanSection({ today, waiting, waitingTomorrow, ritualSlot }: PlanSectionProps) {
  // La fecha que se mira se queda aunque "hoy" avance (pestaña abierta de un día a otro): pasa a solo lectura.
  const [date, setDate] = useState(today);
  const tomorrow = addDays(today, 1);
  // Un día que ya pasó no muestra el bloque.
  const dayWaiting = date === today ? waiting : date === tomorrow ? waitingTomorrow : [];

  return (
    <section aria-labelledby={PLAN_TITLE_ID} className="plan">
      <h2 id={PLAN_TITLE_ID} className="plan-title">
        {copy.title}
      </h2>
      <div role="group" aria-label={copy.day} className="plan-days">
        <button
          type="button"
          className="plan-button plan-day"
          aria-pressed={date === today}
          onClick={() => {
            setDate(today);
          }}
        >
          {copy.today}
        </button>
        <button
          type="button"
          className="plan-button plan-day"
          aria-pressed={date === tomorrow}
          onClick={() => {
            setDate(tomorrow);
          }}
        >
          {copy.tomorrow}
        </button>
      </div>
      <p className="plan-date">{copy.forDate(formatDay(date))}</p>
      {/* La clave reinicia el listado, el modal y el aviso al cambiar de día. */}
      <PlanBody
        key={date}
        date={date}
        editable={date === today || date === tomorrow}
        waiting={dayWaiting}
        ritualSlot={ritualSlot}
      />
    </section>
  );
}

interface PlanBodyProps {
  date: string;
  editable: boolean;
  waiting: WaitingItem[];
  ritualSlot?: HTMLDivElement | null;
}

function PlanBody({ date, editable, waiting, ritualSlot }: PlanBodyProps) {
  const planQuery = useDailyPlan(date);
  // En paralelo con el plan: así el editor suele abrir ya con el máximo de la cuenta.
  useSettings(OPTIONAL);
  // Un 404 es un usuario sin fila: se ve como un plan vacío, no como un error.
  const notFound = planQuery.error instanceof HttpError && planQuery.error.status === 404;
  const plan = planQuery.data ?? (notFound ? emptyPlan(date) : undefined);
  if (plan)
    return (
      <PlanEditor
        date={date}
        editable={editable}
        waiting={waiting}
        plan={plan}
        ritualSlot={ritualSlot}
      />
    );
  return planQuery.isPending ? <Skeleton label={copy.loading} rows={2} /> : null;
}

interface PlanEditorProps extends PlanBodyProps {
  plan: DailyPlanView;
}

function PlanEditor({ date, editable, waiting, plan, ritualSlot }: PlanEditorProps) {
  const put = usePutDailyPlan(date);
  const showError = useErrorDialog();
  const maxSecondary = useSettings(OPTIONAL).data?.max_secondaries ?? DEFAULT_MAX_SECONDARY;
  const contexts = useContexts(OPTIONAL).data;
  const rockContext = contexts?.find((context) => context.code === ROCK_CONTEXT_CODE);
  const [ritualOpen, setRitualOpen] = useState(false);
  const ritualId = useId();
  const completedSteps = RITUAL_STEPS.filter((step) => plan.ritual[step]).length;
  const [picking, setPicking] = useState<"rock" | "secondary" | null>(null);
  const [candidate, setCandidate] = useState<PickedAction | null>(null);
  // El botón que abrió el listado o el modal: ahí vuelve el foco al cerrarse.
  const openerRef = useRef<HTMLElement | null>(null);
  const secondaryTitleRef = useRef<HTMLHeadingElement>(null);
  const lastFocusedRef = useRef<HTMLElement | null>(null);
  const wasBusyRef = useRef(false);
  const secondaryIds = plan.secondary.map((item) => item.id);
  // Con un guardado en vuelo el plan que se ve es el viejo: los controles esperan, así ningún cambio pisa a otro ni se descarta.
  const busy = put.isPending;

  useEffect(() => {
    if (busy) {
      wasBusyRef.current = true;
      return;
    }
    if (!wasBusyRef.current) return;
    wasBusyRef.current = false;
    // Un control deshabilitado pierde el foco (y uno que se quita, también). Vuelve al último que lo tenía; si ya no está (se quitó la acción o se llenó el cupo de secundarias), va al encabezado Secundarias.
    if (document.activeElement !== document.body) return;
    const last = lastFocusedRef.current;
    (last?.isConnected ? last : secondaryTitleRef.current)?.focus();
  }, [busy]);

  /** El PUT lleva siempre el plan completo: los valores actuales con el cambio encima. */
  function save(change: Partial<DailyPlanInput>) {
    const body = {
      rock_id: plan.rock?.id ?? null,
      secondary_ids: secondaryIds,
      ritual: plan.ritual,
      ...change,
    };
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
    const run = () => put.mutateAsync(body);
    run().catch((error: unknown) => {
      showError(error, { title: copy.errors.saveTitle, retry: run });
    });
  }

  function toggleStep(step: RitualStep, checked: boolean) {
    const ritual = { ...plan.ritual, [step]: checked };
    // Tiempo libre cuelga del calendario: sin calendario el servidor lo rechaza (422).
    if (step === "calendar" && !checked) ritual.free_time = false;
    save({ ritual });
  }

  function openPicker(target: "rock" | "secondary", opener: HTMLElement) {
    openerRef.current = opener;
    setPicking(target);
  }

  function pick(action: PickedAction) {
    const target = picking;
    setPicking(null);
    if (target === "secondary") save({ secondary_ids: [...secondaryIds, action.id] });
    // Con una Roca ya puesta, la segunda pide decidir qué pasa con la anterior.
    else if (plan.rock) setCandidate(action);
    else save({ rock_id: action.id });
  }

  const ritual = (
    <div className="plan-ritual-panel" aria-busy={busy}>
      <h3 className="plan-ritual-heading">
        <button
          type="button"
          className="plan-ritual-toggle"
          aria-labelledby={`${ritualId}-title`}
          aria-describedby={`${ritualId}-count`}
          aria-expanded={ritualOpen}
          aria-controls={ritualId}
          onClick={() => {
            setRitualOpen(!ritualOpen);
          }}
        >
          <span id={`${ritualId}-title`}>{copy.ritual.legend}</span>
          <span className="plan-ritual-progress">
            <span id={`${ritualId}-count`}>
              {copy.ritual.progress(completedSteps, RITUAL_STEPS.length)}
            </span>
            <progress
              className="today-progress"
              value={completedSteps}
              max={RITUAL_STEPS.length}
              aria-hidden="true"
            />
          </span>
        </button>
      </h3>
      <div id={ritualId} hidden={!ritualOpen}>
        <fieldset className="plan-ritual">
          <legend className="plan-visually-hidden">{copy.ritual.legend}</legend>
          {RITUAL_STEPS.map((step) => (
            <label
              key={step}
              className={step === "free_time" ? "plan-step plan-step-sub" : "plan-step"}
            >
              <input
                type="checkbox"
                checked={plan.ritual[step]}
                disabled={!editable || busy || (step === "free_time" && !plan.ritual.calendar)}
                onChange={(event) => {
                  toggleStep(step, event.target.checked);
                }}
              />
              {copy.ritual[step]}
            </label>
          ))}
        </fieldset>
      </div>
    </div>
  );

  return (
    <div
      className="plan-body"
      aria-busy={busy}
      onFocus={(event) => {
        lastFocusedRef.current = event.target;
      }}
    >
      {!editable && <p className="plan-hint">{copy.readOnly}</p>}
      <div className="plan-block plan-rock">
        <h3 className="plan-subtitle">
          {/* La palabra Roca es la píldora de su contexto (RN-51); sin contextos cargados, texto. */}
          {rockContext ? <ContextBadge name={copy.rock} color={rockContext.color} /> : copy.rock}{" "}
          {copy.rockCount(plan.rock ? 1 : 0)}
        </h3>
        {plan.rock ? (
          <PlanItemRow
            item={plan.rock}
            disabled={busy}
            onRemove={
              editable
                ? () => {
                    save({ rock_id: null });
                  }
                : undefined
            }
          />
        ) : (
          <p className="plan-hint">{copy.noRock}</p>
        )}
        {editable && (
          <button
            type="button"
            className="plan-button"
            disabled={busy}
            onClick={(event) => {
              openPicker("rock", event.currentTarget);
            }}
          >
            {plan.rock ? copy.chooseAnotherRock : copy.chooseRock}
          </button>
        )}
      </div>
      {waiting.length > 0 && <TrackedSection items={waiting} />}
      <div className="plan-block">
        {/* tabIndex -1: al terminar un guardado el foco cae acá si el control que lo pidió desapareció. */}
        <h3 ref={secondaryTitleRef} tabIndex={-1} className="plan-subtitle plan-subtitle-ruled">
          <Icon name="list" />
          {copy.secondary(plan.secondary.length, maxSecondary)}
        </h3>
        {plan.secondary.length === 0 ? (
          <p className="plan-hint">{copy.noSecondary}</p>
        ) : (
          <ul className="plan-list">
            {plan.secondary.map((item) => (
              <li key={item.id}>
                <PlanItemRow
                  item={item}
                  context={contexts?.find((context) => context.id === item.context_id)}
                  disabled={busy}
                  onRemove={
                    editable
                      ? () => {
                          save({ secondary_ids: secondaryIds.filter((id) => id !== item.id) });
                        }
                      : undefined
                  }
                />
              </li>
            ))}
          </ul>
        )}
        {editable && plan.secondary.length < maxSecondary && (
          <button
            type="button"
            className="plan-button"
            disabled={busy}
            onClick={(event) => {
              openPicker("secondary", event.currentTarget);
            }}
          >
            {copy.addSecondary}
          </button>
        )}
      </div>
      {picking && (
        <ActionPicker
          title={picking === "rock" ? copy.pickRock : copy.pickSecondary}
          onlyRock={picking === "rock"}
          excluded={new Set([...(plan.rock ? [plan.rock.id] : []), ...secondaryIds])}
          disabled={busy}
          returnFocusTo={openerRef}
          onPick={pick}
          onCancel={() => {
            setPicking(null);
          }}
        />
      )}
      {ritualSlot ? createPortal(ritual, ritualSlot) : ritual}
      {busy && (
        <p role="status" className="plan-hint">
          {copy.saving}
        </p>
      )}
      <ActionError error={put.error} text={planFailure} className="plan-error" />
      {candidate && plan.rock && (
        <SecondRockDialog
          currentTitle={plan.rock.title}
          nextTitle={candidate.title}
          secondaryFull={plan.secondary.length >= maxSecondary}
          returnFocusTo={openerRef}
          onReplace={() => {
            setCandidate(null);
            save({ rock_id: candidate.id });
          }}
          onUseSecondary={() => {
            setCandidate(null);
            save({ secondary_ids: [...secondaryIds, candidate.id] });
          }}
          onClose={() => {
            setCandidate(null);
          }}
        />
      )}
    </div>
  );
}

interface PlanItemRowProps {
  item: DailyPlanItem;
  /** La píldora del contexto; la Roca no la lleva (su encabezado ya lo dice). */
  context?: Context;
  disabled: boolean;
  onRemove: (() => void) | undefined;
}

function PlanItemRow({ item, context, disabled, onRemove }: PlanItemRowProps) {
  return (
    <div className="plan-item">
      <p className="plan-item-title">{item.title}</p>
      {context && <ContextBadge name={context.name} color={context.color} />}
      {item.done && <span className="plan-done">{copy.done}</span>}
      {onRemove && (
        <button
          type="button"
          className="plan-button plan-icon-button"
          disabled={disabled}
          aria-label={copy.removeFor(item.title)}
          title={copy.remove}
          onClick={onRemove}
        >
          <Icon name="trash" />
        </button>
      )}
    </div>
  );
}

interface ActionPickerProps {
  title: string;
  /** Selector de la Roca: solo acciones del contexto Roca (RN-52). Las secundarias ofrecen cualquiera. */
  onlyRock: boolean;
  excluded: ReadonlySet<string>;
  /** Con un guardado en vuelo no se puede elegir: Cancelar sigue activo. */
  disabled: boolean;
  returnFocusTo: RefObject<HTMLElement | null>;
  onPick: (action: PickedAction) => void;
  onCancel: () => void;
}

/** Acciones abiertas del tablero (la misma consulta de Kanban), sin recordatorios ni delegadas (RN-35, RN-38), que todavía no están en el plan; para la Roca, solo las del contexto Roca (RN-52). */
function ActionPicker({
  title,
  onlyRock,
  excluded,
  disabled,
  returnFocusTo,
  onPick,
  onCancel,
}: ActionPickerProps) {
  const board = useKanban(ALL_ACTIONS, OPTIONAL);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const id = useId();
  // Cancelar y Esc cierran aun con un guardado en vuelo: no manda nada.
  const modal = useModalDialog({ returnFocusTo, onClose: onCancel, pending: false });

  // Después de showModal (el efecto del hook corre antes): el foco arranca en el título.
  useEffect(() => {
    headingRef.current?.focus();
  }, []);

  const actions = (board.data ?? [])
    .filter((group) =>
      onlyRock
        ? group.context.code === ROCK_CONTEXT_CODE
        : group.context.code !== DELEGATE_CONTEXT_CODE,
    )
    .flatMap((group) => group.actions.map((action) => ({ action, context: group.context })))
    .filter(({ action }) => !action.done && !action.is_reminder && !excluded.has(action.id));

  return (
    <dialog {...modal} className="plan-dialog" aria-labelledby={`${id}-heading`}>
      <h2 ref={headingRef} tabIndex={-1} id={`${id}-heading`} className="plan-dialog-title">
        {title}
      </h2>
      {board.isPending && <Skeleton label={copy.pickerLoading} rows={3} />}
      {board.isError && (
        <p role="alert" className="plan-error">
          {copy.pickerError}
        </p>
      )}
      {board.data && actions.length === 0 && (
        <p className="plan-hint">
          {onlyRock ? (
            <>
              {copy.rockPickerEmpty} <Link to="/kanban">{copy.rockPickerEmptyLink}</Link>.
            </>
          ) : (
            copy.pickerEmpty
          )}
        </p>
      )}
      {actions.length > 0 && (
        <ul className="plan-list plan-pick-list">
          {actions.map(({ action, context }) => {
            // El nombre de la opción es solo la acción; contexto y segmento van en su descripción.
            const metaId = `${id}-${action.id}`;
            return (
              <li key={action.id}>
                <button
                  type="button"
                  className="plan-button plan-pick"
                  disabled={disabled}
                  aria-labelledby={`${metaId}-title`}
                  aria-describedby={metaId}
                  onClick={() => {
                    onPick(action);
                  }}
                >
                  <span id={`${metaId}-title`} className="plan-pick-title">
                    {action.title}
                  </span>
                  <span id={metaId} className="plan-pick-meta">
                    <ContextBadge name={context.name} color={context.color} />
                    {action.segment_name && (
                      <span className="plan-hint">{action.segment_name}</span>
                    )}
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
      <div className="plan-dialog-actions">
        <button type="button" className="plan-button" onClick={onCancel}>
          {copy.cancel}
        </button>
      </div>
    </dialog>
  );
}
