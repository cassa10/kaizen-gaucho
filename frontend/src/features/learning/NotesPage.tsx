import { useEffect, useRef, useState } from "react";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import { Skeleton } from "../../shared/ui/Skeleton";
import { Rated, Source } from "./fields";
import { LearningTabs } from "./LearningTabs";
import { NoteDeleteDialog, NoteEditor } from "./NoteEditor";
import { useNotes, type Note } from "./noteQueries";
import "./ResourcesPage.css";
import "./ReadingsPage.css";

const t = strings.notes;

export function NotesPage() {
  const heading = useRef<HTMLHeadingElement>(null);
  const opener = useRef<HTMLButtonElement | null>(null);
  const { data, isPending } = useNotes();
  const [creating, setCreating] = useState(false);
  // Los diálogos guardan la nota con la que se abrieron: si la lista la saca mientras están abiertos, siguen mostrando su aviso.
  const [editing, setEditing] = useState<Note | null>(null);
  const [deleting, setDeleting] = useState<Note | null>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  // Guardar o eliminar puede sacar de la vista el botón que abrió el diálogo: el foco va al título.
  useEffect(() => {
    if (creating || editing || deleting) return;
    if (opener.current?.isConnected === false && document.activeElement === document.body)
      heading.current?.focus();
  }, [creating, editing, deleting, data]);

  const empty = data?.notes.length === 0;

  const add = (
    <button
      type="button"
      className="resource-button"
      onClick={(event) => {
        opener.current = event.currentTarget;
        setCreating(true);
      }}
    >
      <Icon name="plus" />
      {t.add}
    </button>
  );

  return (
    <div className="resources-page">
      <div className="resources-title">
        <h1 tabIndex={-1} ref={heading}>
          {strings.learning.title}
        </h1>
        {data && !empty && add}
      </div>
      <LearningTabs />
      {isPending ? (
        <Skeleton label={t.loading} rows={3} />
      ) : !data ? null : empty ? (
        <div className="resources-empty">
          <span className="resources-empty-icon">
            <Icon name="note" />
          </span>
          <h2>{t.empty}</h2>
          <p>{t.emptyDetail}</p>
          {add}
        </div>
      ) : (
        <ul className="reading-list">
          {data.notes.map((note) => (
            <li key={note.id}>
              <div className="reading-main">
                <button
                  type="button"
                  className="reading-title"
                  aria-label={strings.readings.editFor(note.title)}
                  aria-haspopup="dialog"
                  onClick={(event) => {
                    opener.current = event.currentTarget;
                    setEditing(note);
                  }}
                >
                  {note.title}
                </button>
                <Source url={note.url} author={note.author} />
                {note.comment && <p className="note-comment">{note.comment}</p>}
                {note.rating !== null && (
                  <div className="reading-meta">
                    <Rated rating={note.rating} />
                  </div>
                )}
              </div>
              <span className="note-unfiled">
                <Icon name="question" />
                {t.unfiled}
              </span>
            </li>
          ))}
        </ul>
      )}
      {creating && (
        <NoteEditor
          returnFocusTo={opener}
          onClose={() => {
            setCreating(false);
          }}
        />
      )}
      {editing && (
        <NoteEditor
          note={editing}
          returnFocusTo={opener}
          onClose={() => {
            setEditing(null);
          }}
          // Un diálogo reemplaza al otro: no se apilan dos modales.
          onDelete={() => {
            setEditing(null);
            setDeleting(editing);
          }}
        />
      )}
      {deleting && (
        <NoteDeleteDialog
          note={deleting}
          returnFocusTo={opener}
          onClose={() => {
            setDeleting(null);
          }}
        />
      )}
    </div>
  );
}
