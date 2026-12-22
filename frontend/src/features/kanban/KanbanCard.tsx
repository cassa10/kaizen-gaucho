import { useEffect, useEffectEvent, useId, useRef, useState, type RefObject } from "react";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { ContextBadge } from "../../shared/ui/ContextBadge";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { SlowNotice, Spinner } from "../../shared/ui/Pending";
import { keepTabInside } from "../../shared/lib/modal";
import type { EditTarget } from "../actions/EditActionDialog";
import { useMe } from "../auth/queries";
import { DELEGATE_CONTEXT_CODE } from "../delegation/DelegationFields";
import { addDays, formatInstantDay, wallClock } from "../inbox/time";
import { useSetToday, useToday } from "../today/queries";
import type { MoveRequest } from "./dnd";
import { todayFailure } from "./queries";
import { useDraggableCard } from "./useCardDnd";
import { OPTIONAL } from "../../state/optionalQuery";

type Action = components["schemas"]["KanbanBoard"]["groups"][number]["actions"][number];
type Context = components["schemas"]["Context"];

interface KanbanCardProps {
  action: Action;
  projectTitle: string | undefined;
  // Todas las columnas del tablero: el menú ofrece las demás.
  columns: Context[];
  selection?: { checked: boolean; onToggle: () => void };
  // Mientras su movimiento va en vuelo: sin menú ni arrastre.
  moving: boolean;
  focused: boolean;
  onFocused: () => void;
  onMove: (request: MoveRequest) => void;
  onSomeday: (id: string, someday: true) => void;
  // El panel de edición lo monta el tablero: sobrevive a que la tarjeta salga de pantalla.
  onEdit: (target: EditTarget, returnFocusTo: RefObject<HTMLElement | null>) => void;
}

/** Tarjeta de una acción. Se arrastra desde su asa; el menú "Mover a columna…" es la vía de teclado. */
export function KanbanCard({
  action,
  projectTitle,
  columns,
  selection,
  moving,
  focused,
  onFocused,
  onMove,
  onSomeday,
  onEdit,
}: KanbanCardProps) {
  const [choosing, setChoosing] = useState(false);
  const menuId = useId();
  const menuButton = useRef<HTMLButtonElement>(null);
  const cardRef = useRef<HTMLLIElement>(null);
  const handleRef = useRef<HTMLSpanElement>(null);
  const [dragging, setDragging] = useState(false);
  const finishFocus = useEffectEvent(onFocused);
  useDraggableCard(cardRef, handleRef, action.id, action.context_id, setDragging, moving, onMove);
  const setToday = useSetToday();
  const showError = useErrorDialog();
  const today = useToday(OPTIONAL);
  // Una fecha futura tampoco cuenta como hoy mientras carga el día de la cuenta.
  const inToday = today.data?.actions.some((item) => item.id === action.id) ?? false;
  // Para mañana: el día local de la acción es el siguiente al de /today. Mientras /today o /me no llegan, no se marca.
  const timeZone = useMe(OPTIONAL).data?.timezone;
  const inTomorrow =
    today.data != null &&
    timeZone != null &&
    action.action_date != null &&
    wallClock(action.action_date, timeZone).date === addDays(today.data.date, 1);
  // Una delegada vive en En Espera y no entra a Para hoy (RN-34, RN-38): en Delegar no hay toggle.
  const inDelegate =
    columns.find((context) => context.id === action.context_id)?.code === DELEGATE_CONTEXT_CODE;

  useEffect(() => {
    if (!focused) return;
    cardRef.current?.focus();
    finishFocus();
  }, [focused]);

  const options = columns.filter((context) => context.id !== action.context_id);

  // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la tarjeta ya no esté en pantalla.
  function setDay(day: { today: boolean } | { tomorrow: boolean }) {
    const run = () => setToday.mutateAsync({ id: action.id, ...day });
    run().catch((error: unknown) => {
      showError(error, { title: strings.today.errors.setTitle, retry: run });
    });
  }

  return (
    <li
      ref={cardRef}
      tabIndex={-1}
      className={`kanban-card${selection?.checked ? " is-selected" : ""}${dragging ? " is-dragging" : ""}`}
    >
      {/* Asa solo visual: el arrastre sale de acá, no de cualquier parte de la tarjeta. */}
      <span ref={handleRef} aria-hidden="true" className="kanban-grip" />
      <div className="kanban-card-body">
        {selection ? (
          <label className="kanban-card-select">
            <input
              type="checkbox"
              className="kanban-check"
              checked={selection.checked}
              onChange={() => {
                selection.onToggle();
              }}
            />
            <span className="kanban-card-title">{action.title}</span>
          </label>
        ) : (
          <p className="kanban-card-title">{action.title}</p>
        )}
        {inDelegate && action.delegated_to && (
          <p className="kanban-follow">
            {action.delegated_to}
            {timeZone && action.follow_up_date && (
              <>
                {" "}
                · {strings.kanban.followUp}{" "}
                <time dateTime={action.follow_up_date}>
                  {formatInstantDay(action.follow_up_date, timeZone)}
                </time>
              </>
            )}
          </p>
        )}
        {projectTitle && (
          <p className="kanban-project">
            <Icon name="folder" />
            {projectTitle}
          </p>
        )}
        {!inDelegate && (inToday || inTomorrow) && (
          <span className="kanban-day">
            {inToday ? strings.today.label : strings.today.tomorrow.label}
          </span>
        )}
        <button
          type="button"
          className="kanban-more"
          disabled={moving}
          aria-busy={moving}
          ref={menuButton}
          popoverTarget={menuId}
          aria-label={strings.kanban.actionsFor(action.title)}
        >
          {moving && <Spinner />}
          <Icon name="more" />
        </button>
        <div
          id={menuId}
          popover="auto"
          className="kanban-card-menu"
          onClick={(event) => {
            if ((event.target as HTMLElement).closest("button")) {
              event.currentTarget.hidePopover();
              menuButton.current?.focus();
            }
          }}
        >
          {/* Sin zona de la cuenta no se sabe qué día mostrar: no se edita. */}
          <button
            type="button"
            className="kanban-move"
            disabled={moving || !timeZone}
            aria-label={strings.actions.edit.openFor(action.title)}
            onClick={() => {
              onEdit(editTargetOf(action, inDelegate), menuButton);
            }}
          >
            {strings.actions.edit.open}
          </button>
          <button
            type="button"
            className="kanban-move"
            disabled={moving}
            aria-label={strings.kanban.moveFor(action.title)}
            onClick={() => {
              setChoosing(true);
            }}
          >
            {strings.kanban.move}
          </button>
          {!inDelegate && (
            <button
              type="button"
              className="kanban-today"
              aria-pressed={inToday}
              aria-label={strings.today.toggleFor(action.title)}
              disabled={moving || !today.data || setToday.isPending}
              onClick={() => {
                setDay({ today: !inToday });
              }}
            >
              {inToday ? strings.today.marked : strings.today.label}
            </button>
          )}
          {!inDelegate && (
            <button
              type="button"
              className="kanban-today"
              aria-pressed={inTomorrow}
              aria-label={strings.today.tomorrow.toggleFor(action.title)}
              disabled={moving || !today.data || !timeZone || setToday.isPending}
              onClick={() => {
                setDay({ tomorrow: !inTomorrow });
              }}
            >
              {inTomorrow ? strings.today.tomorrow.marked : strings.today.tomorrow.label}
            </button>
          )}
          <button
            type="button"
            className="kanban-move"
            disabled={moving}
            aria-label={strings.kanban.someday.sendFor(action.title)}
            onClick={() => {
              onSomeday(action.id, true);
            }}
          >
            {strings.kanban.someday.send}
          </button>
        </div>
        {choosing && (
          <MoveDialog
            options={options}
            returnFocusTo={menuButton}
            onChoose={(toContextId) => {
              setChoosing(false);
              onMove({ actionId: action.id, fromContextId: action.context_id, toContextId });
            }}
            onCancel={() => {
              setChoosing(false);
            }}
          />
        )}
        <ActionError error={setToday.error} text={todayFailure} className="kanban-error" />
        <div className="kanban-card-feedback">
          <SlowNotice pending={moving} />
        </div>
      </div>
    </li>
  );
}

/** Lo que el panel de edición toma de la tarjeta. Una delegada se edita con persona y seguimiento, no con fecha. */
function editTargetOf(action: Action, delegated: boolean): EditTarget {
  const base = {
    id: action.id,
    title: action.title,
    description: action.description,
    updatedAt: action.updated_at,
  };
  return delegated
    ? {
        ...base,
        kind: "delegated",
        delegatedTo: action.delegated_to,
        followUpDate: action.follow_up_date,
      }
    : { ...base, kind: "action", actionDate: action.action_date };
}

interface MoveDialogProps {
  options: Context[];
  returnFocusTo: RefObject<HTMLButtonElement | null>;
  onChoose: (contextId: string) => void;
  onCancel: () => void;
}

/** Hoja modal con las columnas destino. Al cerrarse devuelve el foco al botón que la abrió. */
function MoveDialog({ options, returnFocusTo, onChoose, onCancel }: MoveDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleId = useId();

  useEffect(() => {
    const dialog = dialogRef.current;
    const opener = returnFocusTo.current;
    dialog?.showModal();
    return () => {
      dialog?.close();
      opener?.focus();
    };
  }, [returnFocusTo]);

  return (
    <dialog
      ref={dialogRef}
      className="kanban-move-dialog"
      aria-labelledby={titleId}
      onKeyDown={keepTabInside}
      onCancel={(event) => {
        // Esc llega como cancel: el padre desmonta la hoja, que cierra y devuelve el foco.
        event.preventDefault();
        onCancel();
      }}
    >
      <h2 id={titleId} className="kanban-move-title">
        {strings.kanban.moveDialogTitle}
      </h2>
      <ul className="kanban-move-options">
        {options.map((context) => (
          <li key={context.id}>
            <button
              type="button"
              className="kanban-move-option"
              onClick={() => {
                onChoose(context.id);
              }}
            >
              <ContextBadge name={context.name} color={context.color} />
            </button>
          </li>
        ))}
      </ul>
      <button
        type="button"
        className="kanban-secondary"
        onClick={() => {
          onCancel();
        }}
      >
        {strings.kanban.cancel}
      </button>
    </dialog>
  );
}
