import {
  useEffect,
  useRef,
  useState,
  type CSSProperties,
  type ReactNode,
  type RefObject,
} from "react";
import { useQueryClient } from "@tanstack/react-query";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { useIsDesktop } from "../../shared/lib/useIsDesktop";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { SlowNotice, Spinner } from "../../shared/ui/Pending";
import { Skeleton } from "../../shared/ui/Skeleton";
import { EditActionDialog, type EditTarget } from "../actions/EditActionDialog";
import { useMe } from "../auth/queries";
import { DELEGATE_CONTEXT_CODE } from "../delegation/DelegationFields";
import { useSetSomeday } from "../projects/queries";
import { useToday } from "../today/queries";
import { Icon } from "../../shared/ui/Icon";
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
import { OPTIONAL } from "../../state/optionalQuery";

type Context = components["schemas"]["Context"];

const SOMEDAY_CODE = "someday_maybe";
// Las acciones de este contexto son las que se marcan como hechas de a varias.
const BATCH_CODE = "under_10_min";
const BATCH_MIN = 2;
const BATCH_MAX = 10;

interface FocusTarget {
  actionId: string;
  contextId: string;
}

export function KanbanPage() {
  const desktop = useIsDesktop();
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  const queryClient = useQueryClient();
  // El tablero se pide con los filtros guardados: hasta leerlos, no se pide.
  const filters = useKanbanFilters();
  const today = useToday(OPTIONAL);
  const projectTitles = new Map(filters.projects?.map(({ id, title }) => [id, title]));
  const board = useKanban(filters.data);
  const batch = useBatchDone();
  const move = useMoveNextAction();
  const setSomeday = useSetSomeday();
  const showError = useErrorDialog();
  const [pendingCards, setPendingCards] = useState<ReadonlySet<string>>(() => new Set());
  const [creating, setCreating] = useState(false);
  // Movimiento a Delegar en espera: el diálogo pide persona y fecha antes de mandarlo.
  const [delegating, setDelegating] = useState<MoveRequest | null>(null);
  // Edición: el panel vive acá y no en la tarjeta, porque un 409 saca la tarjeta del tablero y el panel tiene que seguir.
  const [editing, setEditing] = useState<{
    target: EditTarget;
    returnFocusTo: RefObject<HTMLElement | null>;
  } | null>(null);
  const editCardGone = useRef(false);
  const timeZone = useMe(OPTIONAL).data?.timezone;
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

  const groups = board.data;
  const regular = groups?.filter((g) => g.context.code !== SOMEDAY_CODE);
  const boardRef = useRef<HTMLDivElement>(null);
  const count = regular?.length ?? 0;
  const [visible, setVisible] = useState(0);
  const [start, setStart] = useState(0);

  useEffect(() => {
    const element = boardRef.current;
    if (!desktop || !element || !count || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(([entry]) => {
      // Distribuir el ancho en columnas enteras de al menos 13 rem.
      const rem = parseFloat(getComputedStyle(document.documentElement).fontSize);
      setVisible(Math.max(1, Math.floor(entry.contentRect.width / (13 * rem))));
    });
    observer.observe(element);
    return () => {
      observer.disconnect();
    };
  }, [desktop, count]);

  const overflow = desktop && visible > 0 && count > visible;
  const firstVisible = Math.min(start, Math.max(0, count - visible));

  function scrollColumns(direction: number) {
    const element = boardRef.current;
    if (!element || !overflow) return;
    element.scrollBy({ left: (direction * element.clientWidth) / visible });
  }

  const somedayGroup = groups?.find((g) => g.context.code === SOMEDAY_CODE);
  const first = regular?.find((g) => g.actions.length)?.context.id ?? regular?.[0]?.context.id;
  const contexts = groups?.map((group) => group.context) ?? [];
  // Solo cuentan las tarjetas que siguen en el lote: un refresco puede haber sacado alguna.
  const batchActions = groups?.find((group) => group.context.code === BATCH_CODE)?.actions ?? [];
  const selectedIds = batchActions
    .filter((action) => selected.has(action.id))
    .map((action) => action.id);
  // Lo que ya no está en el lote sale también de la selección: si vuelve, no queda marcado.
  if (selectedIds.length !== selected.size) setSelected(new Set(selectedIds));
  const inRange = selectedIds.length >= BATCH_MIN && selectedIds.length <= BATCH_MAX;
  const batchCount = batch.isPending ? batch.variables.length : selectedIds.length;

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

  // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
  function markDone() {
    const run = () =>
      batch.mutateAsync(selectedIds).then(() => {
        // Salen solo las enviadas: lo marcado mientras el lote iba en vuelo sigue marcado.
        setSelected((prev) => {
          const next = new Set(prev);
          for (const id of selectedIds) next.delete(id);
          return next;
        });
        announce(strings.kanban.batch.done(selectedIds.length));
        // El botón "Marcar como hechas" se desmonta: el foco va al encabezado.
        headingRef.current?.focus();
      });
    run().catch((error: unknown) => {
      showError(error, { title: strings.kanban.errors.batchTitle, retry: run });
    });
  }

  function closeNewContext() {
    returnFocusToNewContext.current = true;
    setCreating(false);
  }

  function startEditing(target: EditTarget, returnFocusTo: RefObject<HTMLElement | null>) {
    setEditing({ target, returnFocusTo });
  }

  function closeEditing() {
    // React pone la referencia en null al desmontar la tarjeta: sin ella el foco no tiene a dónde volver.
    editCardGone.current = editing?.returnFocusTo.current === null;
    setEditing(null);
  }

  useEffect(() => {
    if (editing !== null || !editCardGone.current) return;
    editCardGone.current = false;
    headingRef.current?.focus();
  }, [editing]);

  // La caché ya tiene el tablero refrescado: el foco se decide ahí, sin esperar al render.
  function landFocus(actionId: string, contextId: string) {
    if (isInColumn(queryClient, actionId, contextId)) {
      setExpanded((prev) => ({ ...prev, [contextId]: true }));
      setFocusTarget({ actionId, contextId });
    } else headingRef.current?.focus();
  }

  // Tras moverse con éxito, el anuncio dice la columna nueva y el foco va a la tarjeta ahí.
  function landMoved(request: MoveRequest) {
    const columnName =
      groups?.find((group) => group.context.id === request.toContextId)?.context.name ?? "";
    announce(strings.kanban.moved(columnName));
    landFocus(request.actionId, request.toContextId);
  }

  // Puede haber pedidos en vuelo para distintas tarjetas. Cada una conserva su propia espera.
  async function saveCard(id: string, save: () => Promise<void>) {
    setPendingCards((prev) => new Set(prev).add(id));
    try {
      await save();
    } finally {
      setPendingCards((prev) => {
        const next = new Set(prev);
        next.delete(id);
        return next;
      });
    }
  }

  function moveAction(request: MoveRequest) {
    // Menú y arrastre pasan por acá: Delegar (RN-37) pide persona y fecha antes de mover.
    const target = contexts.find((context) => context.id === request.toContextId);
    if (target?.code === DELEGATE_CONTEXT_CODE) {
      setDelegating(request);
      return;
    }
    const run = () =>
      saveCard(request.actionId, async () => {
        try {
          await move.mutateAsync({ id: request.actionId, contextId: request.toContextId });
          landMoved(request);
        } catch (error) {
          // Si la acción sigue en su columna de origen, el foco vuelve a su tarjeta.
          landFocus(request.actionId, request.fromContextId);
          throw error;
        }
      });
    run().catch((error: unknown) => {
      showError(error, { title: strings.kanban.errors.moveTitle, retry: run });
    });
  }

  // La tarjeta o el ítem sale de su lista al pasar de un lado al otro: el foco va al encabezado.
  function changeSomeday(id: string, someday: boolean) {
    const run = () =>
      saveCard(id, async () => {
        await setSomeday.mutateAsync({ id, someday });
        announce(someday ? strings.kanban.someday.sent : strings.kanban.someday.reactivated);
        headingRef.current?.focus();
      });
    run().catch((error: unknown) => {
      showError(error, { title: strings.kanban.someday.errorTitle, retry: run });
    });
  }

  function cards({ context, actions }: NonNullable<typeof groups>[number]) {
    return actions.length === 0 ? (
      <p className="kanban-empty">{strings.kanban.emptyColumn}</p>
    ) : (
      <ul className="kanban-cards">
        {actions.map((action) => (
          <KanbanCard
            key={action.id}
            action={action}
            projectTitle={action.project_id ? projectTitles.get(action.project_id) : undefined}
            columns={contexts}
            moving={pendingCards.has(action.id)}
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
            focused={focusTarget?.actionId === action.id && focusTarget.contextId === context.id}
            onFocused={() => {
              setFocusTarget(null);
            }}
            onMove={moveAction}
            onSomeday={changeSomeday}
            onEdit={startEditing}
          />
        ))}
      </ul>
    );
  }

  return (
    <div className="kanban">
      <header className="kanban-head">
        <h1 ref={headingRef} tabIndex={-1} className="kanban-title">
          {strings.kanban.title}
        </h1>
        {today.data && (
          <time dateTime={today.data.date}>
            {new Intl.DateTimeFormat("es-AR", { dateStyle: "full", timeZone: "UTC" }).format(
              Date.parse(today.data.date),
            )}
          </time>
        )}
      </header>
      <KanbanFilterBar />
      <div className="kanban-tools">
        {!creating && (
          <button
            ref={newContextRef}
            type="button"
            className="kanban-primary"
            onClick={() => {
              setCreating(true);
            }}
          >
            <Icon name="plus" /> {strings.kanban.newContext}
          </button>
        )}
        {creating && <NewContextForm onClose={closeNewContext} />}
        {overflow && (
          <div className="kanban-scroll">
            <button
              type="button"
              aria-label={strings.kanban.previousContext}
              aria-controls="kanban-board"
              disabled={firstVisible === 0}
              onClick={() => {
                scrollColumns(-1);
              }}
            >
              <Icon name="next" />
            </button>
            <span aria-live="polite" aria-atomic="true">
              {strings.kanban.contextRange(firstVisible + 1, firstVisible + visible, count)}
            </span>
            <button
              type="button"
              aria-label={strings.kanban.nextContext}
              aria-controls="kanban-board"
              disabled={firstVisible + visible >= count}
              onClick={() => {
                scrollColumns(1);
              }}
            >
              <Icon name="next" />
            </button>
          </div>
        )}
      </div>
      {board.isPending && !filters.isError && <Skeleton label={strings.kanban.loading} rows={4} />}
      <ActionError error={move.error} text={moveFailure} className="kanban-error" />
      <ActionError error={batch.error} text={batchFailure} className="kanban-error" />
      <ActionError
        error={setSomeday.error}
        text={() => strings.kanban.someday.error}
        className="kanban-error"
      />
      {regular && (
        <div
          className="kanban-board"
          ref={boardRef}
          id="kanban-board"
          style={{ "--visible": visible || 1 } as CSSProperties}
          onScroll={({ currentTarget }) => {
            if (currentTarget.clientWidth)
              setStart(
                Math.round((currentTarget.scrollLeft * visible) / currentTarget.clientWidth),
              );
          }}
        >
          {regular.map((group) => {
            const { context, actions } = group;
            const open = desktop || (expanded[context.id] ?? context.id === first);
            return (
              <KanbanColumn
                key={context.id}
                context={context}
                count={actions.length}
                onMove={moveAction}
                open={open}
                onToggle={
                  desktop
                    ? undefined
                    : () => {
                        setExpanded((prev) => ({ ...prev, [context.id]: !open }));
                      }
                }
              >
                {cards(group)}
              </KanbanColumn>
            );
          })}
        </div>
      )}
      <SomedayList
        group={somedayGroup}
        open={expanded[somedayGroup?.context.id ?? SOMEDAY_CODE] ?? false}
        onToggle={() => {
          const key = somedayGroup?.context.id ?? SOMEDAY_CODE;
          setExpanded((prev) => ({ ...prev, [key]: !prev[key] }));
        }}
        onMove={moveAction}
        activeCards={somedayGroup && cards(somedayGroup)}
        pendingCards={pendingCards}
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
      {editing && timeZone && (
        <EditActionDialog
          target={editing.target}
          timeZone={timeZone}
          returnFocusTo={editing.returnFocusTo}
          onClose={closeEditing}
        />
      )}
      {batchCount > 0 && (
        <div className="kanban-batch">
          <div className="kanban-batch-actions">
            <p className="kanban-batch-count">{strings.kanban.batch.selected(batchCount)}</p>
            <p className="kanban-batch-range">{strings.kanban.batch.range}</p>
            <button
              type="button"
              className="kanban-primary"
              disabled={!inRange || batch.isPending}
              aria-busy={batch.isPending}
              onClick={markDone}
            >
              {batch.isPending && <Spinner />}
              {strings.kanban.batch.submit}
            </button>
          </div>
          <SlowNotice pending={batch.isPending} />
        </div>
      )}
    </div>
  );
}

interface KanbanColumnProps {
  context: Context;
  count: number;
  open: boolean;
  onToggle?: () => void;
  onMove: (request: MoveRequest) => void;
  children: ReactNode;
}

/** Columna del tablero. Es destino de las tarjetas soltadas en ella y se marca mientras una entra. */
function KanbanColumn({ context, count, onMove, open, onToggle, children }: KanbanColumnProps) {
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
          {onToggle ? (
            <button type="button" aria-expanded={open} onClick={onToggle}>
              {context.name}
              <Icon name="next" />
            </button>
          ) : (
            context.name
          )}
        </h2>
        <span className="kanban-count">{count}</span>
      </header>
      <div hidden={!open}>{children}</div>
    </section>
  );
}
