import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { ContextBadge } from "../../shared/ui/ContextBadge";
import { DELEGATE_CONTEXT_CODE } from "../delegation/DelegationFields";
import { useSetSomeday } from "../projects/queries";
import { DelegateDialog } from "./DelegateDialog";
import type { MoveRequest } from "./dnd";
import { KanbanCard } from "./KanbanCard";
import { KanbanFilterBar } from "./KanbanFilterBar";
import { NewContextForm } from "./NewContextForm";
import { SomedayList } from "./SomedayList";
import {
  batchFailure,
  isInColumn,
  moveFailure,
  useBatchDone,
  useKanban,
  useKanbanFilters,
  useMoveNextAction,
} from "./queries";
import { useDropColumn } from "./useCardDnd";
import "./KanbanPage.css";

type Context = components["schemas"]["Context"];

// Las acciones de este contexto son las que se marcan como hechas de a varias.
const BATCH_CODE = "under_10_min";
const BATCH_MIN = 2;
const BATCH_MAX = 10;

interface FocusTarget {
  actionId: string;
  contextId: string;
}

export function KanbanPage() {
  const queryClient = useQueryClient();
  // El tablero se pide con los filtros guardados: hasta leerlos, no se pide.
  const filters = useKanbanFilters();
  const board = useKanban(filters.data);
  const batch = useBatchDone();
  const move = useMoveNextAction();
  const setSomeday = useSetSomeday();
  const [creating, setCreating] = useState(false);
  // Movimiento a Delegar en espera: el diálogo pide persona y fecha antes de mandarlo.
  const [delegating, setDelegating] = useState<MoveRequest | null>(null);
  const [selected, setSelected] = useState<ReadonlySet<string>>(() => new Set());
  // Tras un movimiento, el foco va a la tarjeta en su columna; la que ya no está en el tablero cede al encabezado.
  const [focusTarget, setFocusTarget] = useState<FocusTarget | null>(null);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const newContextRef = useRef<HTMLButtonElement>(null);
  // Al cerrar el formulario, "Nuevo contexto" vuelve a montarse: ahí va el foco, no al body.
  const returnFocusToNewContext = useRef(false);

  useEffect(() => {
    if (creating || !returnFocusToNewContext.current) return;
    returnFocusToNewContext.current = false;
    newContextRef.current?.focus();
  }, [creating]);

  const pendingSomedayId = setSomeday.isPending ? setSomeday.variables.id : null;
  const groups = board.data;
  const contexts = groups?.map((group) => group.context) ?? [];
  // Solo cuentan las tarjetas que siguen en el lote: un refresco puede haber sacado alguna.
  const batchActions = groups?.find((group) => group.context.code === BATCH_CODE)?.actions ?? [];
  const selectedIds = batchActions
    .filter((action) => selected.has(action.id))
    .map((action) => action.id);
  // Lo que ya no está en el lote sale también de la selección: si vuelve, no queda marcado.
  if (selectedIds.length !== selected.size) setSelected(new Set(selectedIds));
  const inRange = selectedIds.length >= BATCH_MIN && selectedIds.length <= BATCH_MAX;

  function toggle(id: string) {
    // El aviso de un lote fallido se limpia al cambiar la selección; un lote en vuelo no se toca.
    if (batch.isError) batch.reset();
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  function markDone() {
    batch.mutate(selectedIds, {
      onSuccess: () => {
        // Salen solo las enviadas: lo marcado mientras el lote iba en vuelo sigue marcado.
        setSelected((prev) => {
          const next = new Set(prev);
          for (const id of selectedIds) next.delete(id);
          return next;
        });
        announce(strings.kanban.batch.done(selectedIds.length));
        // El botón "Marcar como hechas" se desmonta: el foco va al encabezado.
        headingRef.current?.focus();
      },
    });
  }

  function closeNewContext() {
    returnFocusToNewContext.current = true;
    setCreating(false);
  }

  // La caché ya tiene el tablero refrescado: el foco se decide ahí, sin esperar al render.
  function landFocus(actionId: string, contextId: string) {
    if (isInColumn(queryClient, actionId, contextId)) setFocusTarget({ actionId, contextId });
    else headingRef.current?.focus();
  }

  // Tras moverse con éxito, el anuncio dice la columna nueva y el foco va a la tarjeta ahí.
  function landMoved(request: MoveRequest) {
    const columnName =
      groups?.find((group) => group.context.id === request.toContextId)?.context.name ?? "";
    announce(strings.kanban.moved(columnName));
    landFocus(request.actionId, request.toContextId);
  }

  function moveAction(request: MoveRequest) {
    // Menú y arrastre pasan por acá: Delegar (RN-37) pide persona y fecha antes de mover.
    const target = contexts.find((context) => context.id === request.toContextId);
    if (target?.code === DELEGATE_CONTEXT_CODE) {
      setDelegating(request);
      return;
    }
    move.mutate(
      { id: request.actionId, contextId: request.toContextId },
      {
        onSuccess: () => {
          landMoved(request);
        },
        // Si la acción sigue en su columna de origen, el foco vuelve a su tarjeta.
        onError: () => {
          landFocus(request.actionId, request.fromContextId);
        },
      },
    );
  }

  // La tarjeta o el ítem sale de su lista al pasar de un lado al otro: el foco va al encabezado.
  function changeSomeday(id: string, someday: boolean) {
    setSomeday.mutate(
      { id, someday },
      {
        onSuccess: () => {
          announce(someday ? strings.kanban.someday.sent : strings.kanban.someday.reactivated);
          headingRef.current?.focus();
        },
      },
    );
  }

  return (
    <div className="kanban">
      <div className="kanban-head">
        <h1 ref={headingRef} tabIndex={-1} className="kanban-title">
          {strings.kanban.title}
        </h1>
        {!creating && (
          <button
            ref={newContextRef}
            type="button"
            className="kanban-secondary"
            onClick={() => {
              setCreating(true);
            }}
          >
            {strings.kanban.newContext}
          </button>
        )}
      </div>
      <KanbanFilterBar />
      {creating && <NewContextForm onClose={closeNewContext} />}
      {board.isPending && !filters.isError && <p role="status">{strings.kanban.loading}</p>}
      {(board.isError || filters.isError) && (
        <>
          <p role="alert" className="kanban-error">
            {strings.kanban.loadError}
          </p>
          <button
            type="button"
            className="kanban-secondary"
            onClick={() => {
              void (filters.isError ? filters.refetch() : board.refetch());
            }}
          >
            {strings.kanban.retry}
          </button>
        </>
      )}
      {move.isError && (
        <p role="alert" className="kanban-error">
          {moveFailure(move.error)}
        </p>
      )}
      {batch.isError && (
        <p role="alert" className="kanban-error">
          {batchFailure(batch.error)}
        </p>
      )}
      {setSomeday.isError && (
        <p role="alert" className="kanban-error">
          {strings.kanban.someday.error}
        </p>
      )}
      {groups && (
        <div className="kanban-board">
          {groups.map(({ context, actions }) => (
            <KanbanColumn
              key={context.id}
              context={context}
              count={actions.length}
              onMove={moveAction}
            >
              {actions.length === 0 ? (
                <p className="kanban-empty">{strings.kanban.emptyColumn}</p>
              ) : (
                <ul className="kanban-cards">
                  {actions.map((action) => (
                    <KanbanCard
                      key={action.id}
                      action={action}
                      columns={contexts}
                      moving={
                        (move.isPending && move.variables.id === action.id) ||
                        pendingSomedayId === action.id
                      }
                      selection={
                        context.code === BATCH_CODE
                          ? {
                              checked: selected.has(action.id),
                              onToggle: () => {
                                toggle(action.id);
                              },
                            }
                          : undefined
                      }
                      focused={
                        focusTarget?.actionId === action.id && focusTarget.contextId === context.id
                      }
                      onFocused={() => {
                        setFocusTarget(null);
                      }}
                      onMove={moveAction}
                      onSomeday={() => {
                        changeSomeday(action.id, true);
                      }}
                    />
                  ))}
                </ul>
              )}
            </KanbanColumn>
          ))}
        </div>
      )}
      <SomedayList
        pendingId={pendingSomedayId}
        onReactivate={(id) => {
          changeSomeday(id, false);
        }}
      />
      {delegating && (
        <DelegateDialog
          request={delegating}
          onMoved={() => {
            setDelegating(null);
            landMoved(delegating);
          }}
          onCancel={() => {
            setDelegating(null);
            // Sin mover, la tarjeta sigue en su columna: el foco vuelve a ella.
            landFocus(delegating.actionId, delegating.fromContextId);
          }}
        />
      )}
      {selectedIds.length > 0 && (
        <div className="kanban-batch">
          <p className="kanban-batch-count">{strings.kanban.batch.selected(selectedIds.length)}</p>
          <p className="kanban-batch-range">{strings.kanban.batch.range}</p>
          <button
            type="button"
            className="kanban-primary"
            disabled={!inRange || batch.isPending}
            onClick={markDone}
          >
            {strings.kanban.batch.submit}
          </button>
        </div>
      )}
    </div>
  );
}

interface KanbanColumnProps {
  context: Context;
  count: number;
  onMove: (request: MoveRequest) => void;
  children: ReactNode;
}

/** Columna del tablero. Es destino de las tarjetas soltadas en ella y se marca mientras una entra. */
function KanbanColumn({ context, count, onMove, children }: KanbanColumnProps) {
  const ref = useRef<HTMLElement>(null);
  const [over, setOver] = useState(false);
  useDropColumn(ref, context.id, setOver, onMove);
  const headingId = `kanban-column-${context.id}`;
  return (
    <section
      ref={ref}
      className="kanban-column"
      style={{ "--ctx": `var(--ctx-${context.color})` } as CSSProperties}
      aria-labelledby={headingId}
      data-drop-target={over ? "" : undefined}
    >
      <header className="kanban-column-head">
        <h2 id={headingId} className="kanban-column-title">
          <ContextBadge name={context.name} color={context.color} />
        </h2>
        <span className="kanban-count">{count}</span>
      </header>
      {children}
    </section>
  );
}
