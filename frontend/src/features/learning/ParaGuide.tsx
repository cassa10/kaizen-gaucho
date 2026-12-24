import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { Icon } from "../../shared/ui/Icon";
import "./ResourcesPage.css";
import "./PlaceDialog.css";
import "./ParaGuide.css";

const t = strings.learning.guide;
const levels = ["project", "area", "resource", "archive"] as const;

// Vive acá y no en PlaceDialog, que importa este archivo: al revés habría un ciclo.
export const placeIcons = {
  unfiled: "question",
  project: "projects",
  area: "planning",
  resource: "bookmark",
  archive: "archive",
} as const;

/** La guía P.A.R.A. con su botón: el de la sección o, con `link`, el enlace del diálogo de lugar. */
export function ParaGuide({ link = false }: { link?: boolean }) {
  const opener = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        ref={opener}
        type="button"
        className={link ? "guide-link" : "resource-button is-outline guide-open"}
        aria-haspopup="dialog"
        onClick={() => {
          setOpen(true);
        }}
      >
        <Icon name="question" />
        {link ? t.link : <span>{t.open}</span>}
      </button>
      {open && (
        <GuideDialog
          returnFocusTo={opener}
          onClose={() => {
            setOpen(false);
          }}
        />
      )}
    </>
  );
}

function GuideDialog({
  returnFocusTo,
  onClose,
}: {
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}) {
  const titleId = useId();
  const title = useRef<HTMLHeadingElement>(null);
  const dialog = useModalDialog({ returnFocusTo, onClose, pending: false });
  // Después de showModal: si el foco cae en el botón de abajo, en el celular la guía abre scrolleada al final.
  useEffect(() => {
    title.current?.focus();
  }, []);

  return (
    <dialog {...dialog} aria-labelledby={titleId} className="resource-dialog para-guide">
      <h2 id={titleId} ref={title} tabIndex={-1}>
        {t.title}
      </h2>
      <ParaContent />
      <div className="resource-editor-actions">
        <button type="button" className="resource-button" onClick={onClose}>
          {t.close}
        </button>
      </div>
    </dialog>
  );
}

/** Los cuatro lugares y la ayuda: lo comparten el diálogo y la página Guía Kaizen. */
export function ParaContent() {
  return (
    <>
      <p className="guide-intro">{t.intro}</p>
      <ul className="guide-levels">
        {levels.map((level) => (
          <li key={level}>
            <span className="place-option-icon">
              <Icon name={placeIcons[level]} />
            </span>
            <div>
              <h3>{strings.notes.place.names[level]}</h3>
              <p>{t.levels[level].detail}</p>
              <p className="guide-example">
                <strong>{t.example}</strong> {t.levels[level].example}
              </p>
            </div>
          </li>
        ))}
      </ul>
      <div className="guide-help">
        <p>
          <strong>{t.helpLead}</strong> {t.help}
        </p>
      </div>
    </>
  );
}
