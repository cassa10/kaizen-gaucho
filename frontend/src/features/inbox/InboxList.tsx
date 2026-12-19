import { OPTIONAL } from "../../state/optionalQuery";
import type { components } from "../../api/generated/schema";
import { Icon } from "../../shared/ui/Icon";
import { useMe } from "../auth/queries";
import { formatCaptureTime } from "./time";

export type InboxItem = components["schemas"]["InboxItem"];

// Título de la lista: destino del foco cuando procesar un ítem saca su fila de la lista.
export const LIST_TITLE_ID = "inbox-title";

interface InboxListProps {
  items: InboxItem[];
  selectedId: string | undefined;
  onSelect: (item: InboxItem) => void;
}

export function InboxList({ items, selectedId, onSelect }: InboxListProps) {
  const timeZone = useMe(OPTIONAL).data?.timezone;
  if (items.length === 0) return null;
  return (
    <ul className="inbox-items">
      {items.map((item) => (
        <li key={item.id}>
          <button
            type="button"
            id={`inbox-row-${item.id}`}
            className="inbox-row"
            aria-pressed={item.id === selectedId}
            onClick={() => {
              onSelect(item);
            }}
          >
            <span className="inbox-row-title">{item.title}</span>
            <time dateTime={item.created_at} className="inbox-row-meta">
              {formatCaptureTime(item.created_at, timeZone)}
            </time>
            <Icon name="next" />
          </button>
        </li>
      ))}
    </ul>
  );
}
