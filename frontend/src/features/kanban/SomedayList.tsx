import { strings } from "../../shared/lib/i18n";
import { useSomeday } from "./queries";

interface SomedayListProps {
  // Id de la acción cuyo cambio va en vuelo: su botón queda deshabilitado.
  pendingId: string | null;
  onReactivate: (id: string) => void;
}

/** Algún día/Tal vez (RN-45): las acciones que esperan un mejor momento, fuera del tablero. Reactivar las devuelve. */
export function SomedayList({ pendingId, onReactivate }: SomedayListProps) {
  const someday = useSomeday();
  const items = someday.data ?? [];
  const headingId = "kanban-someday";
  return (
    <section className="kanban-column" aria-labelledby={headingId}>
      <header className="kanban-column-head">
        <h2 id={headingId} className="kanban-column-title">
          {strings.kanban.someday.title}
        </h2>
        {someday.data && <span className="kanban-count">{items.length}</span>}
      </header>
      {someday.isError && (
        <p role="alert" className="kanban-error">
          {strings.kanban.someday.loadError}
        </p>
      )}
      {someday.data && items.length === 0 && (
        <p className="kanban-empty">{strings.kanban.someday.empty}</p>
      )}
      {items.length > 0 && (
        <ul className="kanban-cards">
          {items.map((item) => (
            <li key={item.id} className="kanban-card">
              <div className="kanban-card-body">
                <p className="kanban-card-title">{item.title}</p>
                <div className="kanban-card-controls">
                  <button
                    type="button"
                    className="kanban-move"
                    disabled={pendingId === item.id}
                    aria-label={strings.kanban.someday.reactivateFor(item.title)}
                    onClick={() => {
                      onReactivate(item.id);
                    }}
                  >
                    {strings.kanban.someday.reactivate}
                  </button>
                </div>
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
