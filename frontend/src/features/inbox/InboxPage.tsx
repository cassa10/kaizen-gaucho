import { useState } from "react";
import { strings } from "../../shared/lib/i18n";
import { CaptureForm } from "./CaptureForm";
import { DecisionPanel } from "./DecisionPanel";
import { InboxList, LIST_TITLE_ID, type InboxItem } from "./InboxList";
import { useInboxItems } from "./queries";
import "./InboxPage.css";

export function InboxPage() {
  const inbox = useInboxItems();
  // Snapshot del ítem elegido: si procesarlo lo saca de la lista, el panel conserva su aviso de 409.
  const [selected, setSelected] = useState<InboxItem | null>(null);

  return (
    <div className="inbox">
      <header>
        {/* tabIndex -1: recibe el foco por script (tras procesar en móvil), no por Tab. */}
        <h1 id={LIST_TITLE_ID} tabIndex={-1}>
          {strings.inbox.title}
        </h1>
        {inbox.isPending && <p role="status">{strings.inbox.loading}</p>}
        {inbox.isError && (
          <p role="alert" className="inbox-error">
            {strings.inbox.loadError}
          </p>
        )}
        {inbox.data && <p className="inbox-subtitle">{strings.inbox.count(inbox.data.count)}</p>}
      </header>
      <section className="inbox-list" aria-labelledby={LIST_TITLE_ID}>
        <CaptureForm />
        {inbox.data && (
          <InboxList items={inbox.data.items} selectedId={selected?.id} onSelect={setSelected} />
        )}
      </section>
      <DecisionPanel
        key={selected?.id ?? "none"}
        item={selected}
        onClose={() => {
          setSelected(null);
        }}
      />
    </div>
  );
}
