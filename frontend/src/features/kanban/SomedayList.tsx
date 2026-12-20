import { useRef, useState, type ReactNode, type CSSProperties } from "react";
import type { components } from "../../api/generated/schema";
import { Icon } from "../../shared/ui/Icon";
import { SlowNotice, Spinner } from "../../shared/ui/Pending";
import type { MoveRequest } from "./dnd";
import { useDropColumn } from "./useCardDnd";
import { strings } from "../../shared/lib/i18n";
import { useSomeday } from "./queries";
import { OPTIONAL } from "../../state/optionalQuery";

interface SomedayListProps {
  group: components["schemas"]["KanbanBoard"]["groups"][number] | undefined;
  activeCards: ReactNode;
  open: boolean;
  onToggle: () => void;
  onMove: (request: MoveRequest) => void;
  pendingCards: ReadonlySet<string>;
  onReactivate: (id: string) => void;
}

/** Algún día/Tal vez (RN-45): las acciones que esperan un mejor momento, fuera del tablero. Reactivar las devuelve. */
export function SomedayList({
  group,
  activeCards,
  open,
  onToggle,
  onMove,
  pendingCards,
  onReactivate,
}: SomedayListProps) {
  const ref = useRef<HTMLElement>(null);
  const [over, setOver] = useState(false);
  useDropColumn(ref, group?.context.id ?? "", setOver, onMove);
  const someday = useSomeday(OPTIONAL);
  const items = someday.data ?? [];
  const headingId = "kanban-someday";
  return (
    <section
      ref={group ? ref : undefined}
      className="kanban-column kanban-someday"
      aria-labelledby={headingId}
      data-drop-target={over ? "" : undefined}
      style={
        group ? ({ "--ctx": `var(--ctx-${group.context.color})` } as CSSProperties) : undefined
      }
    >
      <header className="kanban-column-head">
        <h2 id={headingId} className="kanban-column-title">
          <button type="button" aria-expanded={open} onClick={onToggle}>
            <Icon name="next" />
            {strings.kanban.someday.title}
          </button>
        </h2>
        {someday.data && (
          <span className="kanban-count">{items.length + (group?.actions.length ?? 0)}</span>
        )}
      </header>
      {someday.isError && (
        <p role="alert" className="kanban-error">
          {strings.kanban.someday.loadError}
        </p>
      )}
      <div hidden={!open}>
        {group && (
          <>
            <h3>
              {strings.kanban.activeContext} ({group.actions.length})
            </h3>
            {activeCards}
            <h3>
              {strings.kanban.waitingGroup} ({items.length})
            </h3>
          </>
        )}
        {someday.data && items.length === 0 && (
          <p className="kanban-empty">{strings.kanban.someday.empty}</p>
        )}
        {items.length > 0 && (
          <ul className="kanban-cards">
            {items.map((item) => {
              const pending = pendingCards.has(item.id);
              return (
                <li key={item.id} className="kanban-card">
                  <div className="kanban-card-body">
                    <p className="kanban-card-title">{item.title}</p>
                    <div className="kanban-card-controls">
                      <button
                        type="button"
                        className="kanban-move"
                        disabled={pending}
                        aria-busy={pending}
                        aria-label={strings.kanban.someday.reactivateFor(item.title)}
                        onClick={() => {
                          onReactivate(item.id);
                        }}
                      >
                        {pending && <Spinner />}
                        {strings.kanban.someday.reactivate}
                      </button>
                    </div>
                    <div className="kanban-card-feedback">
                      <SlowNotice pending={pending} />
                    </div>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </div>
    </section>
  );
}
