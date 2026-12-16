import { useEffect, useEffectEvent, useId, useRef, useState, type RefObject } from "react";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { keepTabInside } from "../../shared/lib/modal";
import { useMe } from "../auth/queries";
import { DELEGATE_CONTEXT_CODE } from "../delegation/DelegationFields";
import { addDays, wallClock } from "../inbox/time";
import { useSetToday, useToday } from "../today/queries";
import type { MoveRequest } from "./dnd";
import { todayFailure } from "./queries";
import { useDraggableCard } from "./useCardDnd";

type Action = components["schemas"]["NextAction"];
type Context = components["schemas"]["Context"];

interface KanbanCardProps {
  action: Action;
  // Todas las columnas del tablero: el menú ofrece las demás.
  columns: Context[];
  selection?: { checked: boolean; onToggle: () => void };
  // Mientras su movimiento va en vuelo: sin menú ni arrastre.
  moving: boolean;
  focused: boolean;
  onFocused: () => void;
  onMove: (request: MoveRequest) => void;
  onSomeday: () => void;
}

/** Tarjeta de una acción. Se arrastra desde su asa; el menú "Mover a columna…" es la vía de teclado. */
export function KanbanCard({
  action,
  columns,
  selection,
  moving,
  focused,
  onFocused,
  onMove,
  onSomeday,
}: KanbanCardProps) {
  const cardRef = useRef<HTMLLIElement>(null);
  const handleRef = useRef<HTMLSpanElement>(null);
  const [dragging, setDragging] = useState(false);
  const finishFocus = useEffectEvent(onFocused);
  useDraggableCard(cardRef, handleRef, action.id, action.context_id, setDragging, moving);
  const setToday = useSetToday();
  const today = useToday();
  // Para hoy lo decide el servidor (/today, ADR-0011): una fecha futura, como la del plan de mañana (RN-53), no cuenta. Mientras /today no llega, vale tener fecha.
  const inToday = today.data
    ? today.data.actions.some((item) => item.id === action.id)
    : action.action_date != null;
  // Para mañana: el día local de la acción es el siguiente al de /today. Mientras /today o /me no llegan, no se marca.
  const timeZone = useMe().data?.timezone;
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
        <div className="kanban-card-controls">
          <MoveMenu
            title={action.title}
            options={options}
            disabled={moving}
            onChoose={(toContextId) => {
              onMove({ actionId: action.id, fromContextId: action.context_id, toContextId });
            }}
          />
          {!inDelegate && (
            <button
              type="button"
              className="kanban-today"
              aria-pressed={inToday}
              aria-label={strings.today.toggleFor(action.title)}
              disabled={moving || setToday.isPending}
              onClick={() => {
                setToday.mutate({ id: action.id, today: !inToday });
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
              disabled={moving || setToday.isPending}
              onClick={() => {
                setToday.mutate({ id: action.id, tomorrow: !inTomorrow });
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
            onClick={onSomeday}
          >
            {strings.kanban.someday.send}
          </button>
        </div>
        {setToday.isError && (
          <p role="alert" className="kanban-error">
            {todayFailure(setToday.error)}
          </p>
        )}
      </div>
    </li>
  );
}

interface MoveMenuProps {
  title: string;
  options: Context[];
  disabled: boolean;
  onChoose: (contextId: string) => void;
}

function MoveMenu({ title, options, disabled, onChoose }: MoveMenuProps) {
  const [open, setOpen] = useState(false);
  const buttonRef = useRef<HTMLButtonElement>(null);
  return (
    <>
      <button
        ref={buttonRef}
        type="button"
        className="kanban-move"
        disabled={disabled}
        aria-label={strings.kanban.moveFor(title)}
        onClick={() => {
          setOpen(true);
        }}
      >
        {strings.kanban.move}
      </button>
      {open && (
        <MoveDialog
          options={options}
          returnFocusTo={buttonRef}
          onChoose={(contextId) => {
            setOpen(false);
            onChoose(contextId);
          }}
          onCancel={() => {
            setOpen(false);
          }}
        />
      )}
    </>
  );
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
              {context.name}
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
