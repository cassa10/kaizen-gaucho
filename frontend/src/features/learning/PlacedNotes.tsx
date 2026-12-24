import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { createPortal } from "react-dom";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import { OPTIONAL } from "../../state/optionalQuery";
import { TitleRow } from "./fields";
import { useNotes, type Note } from "./noteQueries";
import { PlaceButton, PlaceDialog, placedMessage } from "./PlaceDialog";
import "./ReadingsPage.css";

/** El título y el enlace siempre a la vista; el comentario, al tocar el título. Sin comentario no hay nada que abrir. */
function NoteText({ note }: { note: Note }) {
  const [open, setOpen] = useState(false);
  const id = useId();
  return (
    <div className="reading-main">
      <TitleRow url={note.url}>
        {note.comment ? (
          <button
            type="button"
            className="placed-toggle reading-title"
            aria-expanded={open}
            aria-controls={id}
            onClick={() => {
              setOpen(!open);
            }}
          >
            <Icon name="next" />
            <span>{note.title}</span>
          </button>
        ) : (
          <p className="reading-title">{note.title}</p>
        )}
      </TitleRow>
      {note.author && <p className="reading-source">{note.author}</p>}
      {note.comment && (
        <p id={id} className="note-comment" hidden={!open}>
          {note.comment}
        </p>
      )}
    </div>
  );
}

/** Las notas de un proyecto, un área o un recurso, en su detalle. Sin notas (o si no se pudieron cargar) no hay sección. */
export function PlacedNotes({
  type,
  id,
  heading,
}: {
  type: "project" | "area" | "resource";
  id: string;
  heading: RefObject<HTMLElement | null>;
}) {
  const opener = useRef<HTMLButtonElement | null>(null);
  const { data } = useNotes(OPTIONAL);
  const [placing, setPlacing] = useState<Note | null>(null);
  const [open, setOpen] = useState(true);
  const listId = useId();
  const [placed, setPlaced] = useState("");
  // El detalle de un área es un diálogo cuyo título ya es h2.
  const Heading = type === "area" ? "h3" : "h2";
  const notes = data?.notes.filter((n) => n.place.type === type && n.place.id === id) ?? [];
  // La nota que cambia de lugar sale de la lista con su botón: el foco va al título de la pantalla (en un área, al botón de cerrar).
  useEffect(() => {
    if (placing) return;
    if (opener.current?.isConnected === false && document.activeElement === document.body)
      heading.current?.focus();
  }, [placing, data, heading]);

  return (
    <>
      {/* La región vive siempre (la sección puede irse con su última nota). Vacía no ocupa lugar. */}
      <div role="status" className={placed ? "reading-converted" : "visually-hidden"}>
        {placed}
      </div>
      {notes.length > 0 && (
        <section className="placed-notes">
          <Heading>
            <button
              type="button"
              className="placed-toggle"
              aria-expanded={open}
              aria-controls={listId}
              onClick={() => {
                setOpen(!open);
              }}
            >
              <Icon name="next" />
              {strings.notes.heading(notes.length)}
            </button>
          </Heading>
          <ul id={listId} className="reading-list" hidden={!open}>
            {notes.map((note) => (
              <li key={note.id}>
                <NoteText note={note} />
                <div className="reading-actions">
                  <PlaceButton
                    note={note}
                    onClick={(button) => {
                      opener.current = button;
                      setPlaced("");
                      setPlacing(note);
                    }}
                  />
                </div>
              </li>
            ))}
          </ul>
        </section>
      )}
      {/* Fuera del detalle: los estilos del diálogo de un área alcanzarían a este. */}
      {placing &&
        createPortal(
          <PlaceDialog
            note={placing}
            returnFocusTo={opener}
            onClose={() => {
              setPlacing(null);
            }}
            onPlaced={(saved) => {
              setPlaced(placedMessage(saved));
              setPlacing(null);
            }}
          />,
          document.body,
        )}
    </>
  );
}
