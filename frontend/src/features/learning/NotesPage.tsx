import { useEffect, useRef, useState } from "react";
import { useSearchParams } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import { Skeleton } from "../../shared/ui/Skeleton";
import { Rated, TitleRow } from "./fields";
import { LearningTabs } from "./LearningTabs";
import { NoteDeleteDialog, NoteEditor } from "./NoteEditor";
import { isUnfiled, useNotes, type Note } from "./noteQueries";
import { ParaGuide } from "./ParaGuide";
import { PlaceBadge, PlaceButton, PlaceDialog, placedMessage } from "./PlaceDialog";
import { RowActions } from "./RowActions";
import "./ResourcesPage.css";
import "./ReadingsPage.css";

const t = strings.notes;
type Filter = Note["place"]["type"] | "all";
const filters: Filter[] = ["all", "unfiled", "project", "area", "resource", "archive"];

export function NotesPage() {
  const heading = useRef<HTMLHeadingElement>(null);
  const opener = useRef<HTMLButtonElement | null>(null);
  const { data, isPending } = useNotes();
  const [creating, setCreating] = useState(false);
  // Los diálogos guardan la nota con la que se abrieron: si la lista la saca mientras están abiertos, siguen mostrando su aviso.
  const [editing, setEditing] = useState<Note | null>(null);
  const [deleting, setDeleting] = useState<Note | null>(null);
  const [placing, setPlacing] = useState<Note | null>(null);
  const [placed, setPlaced] = useState("");
  const [params] = useSearchParams();
  // La URL solo elige el filtro inicial (la usa el enlace de la Revisión semanal): después manda el estado local.
  const [filter, setFilter] = useState<Filter>(
    () => filters.find((value) => value === params.get("filtro")) ?? "all",
  );
  useEffect(() => {
    heading.current?.focus();
  }, []);
  // Guardar, eliminar o cambiar de lugar puede sacar de la vista el botón que abrió el diálogo: el foco va al título. El filtro no está en las dependencias: cambiarlo no mueve el foco.
  useEffect(() => {
    if (creating || editing || deleting || placing) return;
    if (opener.current?.isConnected === false && document.activeElement === document.body)
      heading.current?.focus();
  }, [creating, editing, deleting, placing, data]);

  const notes = data?.notes ?? [];
  const byFilter = (value: Filter) =>
    value === "all"
      ? notes
      : notes.filter((n) => (value === "unfiled" ? isUnfiled(n) : n.place.type === value));
  const shown = byFilter(filter);
  const empty = data?.notes.length === 0;

  const add = (
    <button
      type="button"
      className="resource-button"
      onClick={(event) => {
        opener.current = event.currentTarget;
        // Una nota nueva nace sin clasificar: con otro filtro no se vería al guardarla.
        setFilter("all");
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
        <ParaGuide />
        {data && !empty && add}
      </div>
      <LearningTabs />
      {/* La región vive desde el primer render y el texto entra después: así se anuncia. */}
      <div role="status">{placed !== "" && <p className="reading-converted">{placed}</p>}</div>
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
        <>
          <div className="reading-segmented reading-filter" role="group" aria-label={t.filterLabel}>
            {filters.map((value) => (
              <button
                key={value}
                type="button"
                aria-pressed={filter === value}
                onClick={() => {
                  setFilter(value);
                }}
              >
                {t.filters[value]} <span className="reading-count">{byFilter(value).length}</span>
              </button>
            ))}
          </div>
          {filter !== "all" && shown.length === 0 ? (
            <p className="reading-none">{t.noResults[filter]}</p>
          ) : (
            <ul className="reading-list">
              {shown.map((note) => (
                <li key={note.id}>
                  <div className="reading-main">
                    <TitleRow url={note.url}>
                      <p className="reading-title">{note.title}</p>
                    </TitleRow>
                    {note.author && <p className="reading-source">{note.author}</p>}
                    {note.comment && <p className="note-comment">{note.comment}</p>}
                    {note.rating !== null && (
                      <div className="reading-meta">
                        <Rated rating={note.rating} />
                      </div>
                    )}
                  </div>
                  <div className="reading-actions">
                    <div className="note-badge">
                      <PlaceBadge note={note} />
                    </div>
                    <PlaceButton
                      note={note}
                      onClick={(button) => {
                        opener.current = button;
                        // Sin esto, repetir el mismo cambio no cambia el aviso y no se anuncia.
                        setPlaced("");
                        setPlacing(note);
                      }}
                    />
                    <RowActions
                      title={note.title}
                      onEdit={(button) => {
                        opener.current = button;
                        setEditing(note);
                      }}
                      onDelete={(button) => {
                        opener.current = button;
                        setDeleting(note);
                      }}
                    />
                  </div>
                </li>
              ))}
            </ul>
          )}
        </>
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
        />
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
