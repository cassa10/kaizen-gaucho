import { useEffect, useRef, useState, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { OPTIONAL } from "../../state/optionalQuery";
import { Source } from "./fields";
import { useNotes, type Note } from "./noteQueries";
import { PlaceButton, PlaceDialog, placedMessage } from "./PlaceDialog";
import "./ReadingsPage.css";

/** Las notas de un proyecto o de un recurso, en su detalle. Sin notas (o si no se pudieron cargar) no hay sección. */
export function PlacedNotes({
  type,
  id,
  heading,
}: {
  type: "project" | "resource";
  id: string;
  heading: RefObject<HTMLElement | null>;
}) {
  const opener = useRef<HTMLButtonElement | null>(null);
  const { data } = useNotes(OPTIONAL);
  const [placing, setPlacing] = useState<Note | null>(null);
  const [placed, setPlaced] = useState("");
  const notes = data?.notes.filter((n) => n.place.type === type && n.place.id === id) ?? [];
  // La nota que cambia de lugar sale de la lista con su botón: el foco va al título de la pantalla.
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
          <h2>{strings.notes.heading(notes.length)}</h2>
          <ul className="reading-list">
            {notes.map((note) => (
              <li key={note.id}>
                <div className="reading-main">
                  <p className="reading-title">{note.title}</p>
                  <Source url={note.url} author={note.author} />
                </div>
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
      {placing && (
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
        />
      )}
    </>
  );
}
