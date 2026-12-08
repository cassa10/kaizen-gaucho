import type { components } from "../../api/generated/schema";
import { formatAge } from "./time";

export type InboxItem = components["schemas"]["InboxItem"];

// Título de la lista: destino del foco cuando procesar un ítem saca su fila de la lista.
export const LIST_TITLE_ID = "inbox-title";

interface InboxListProps {
  items: InboxItem[];
  selectedId: string | undefined;
  onSelect: (item: InboxItem) => void;
}

export function InboxList({ items, selectedId, onSelect }: InboxListProps) {
  if (items.length === 0) return null;
  return (
    <ul className="inbox-items">
      {items.map((item) => (
        <li key={item.id}>
          <button
            type="button"
            className="inbox-row"
            aria-pressed={item.id === selectedId}
            onClick={(event) => {
              // Safari no enfoca un botón al tocarlo: la fila queda enfocada para que la hoja le devuelva el foco.
              event.currentTarget.focus();
              onSelect(item);
            }}
          >
            <span className="inbox-row-title">{item.title}</span>
            <span className="inbox-row-meta">{formatAge(item.created_at)}</span>
          </button>
        </li>
      ))}
    </ul>
  );
}
