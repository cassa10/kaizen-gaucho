import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import { Skeleton } from "../../shared/ui/Skeleton";
import { ConvertDialog } from "./ConvertDialog";
import { Rated, TitleRow } from "./fields";
import { LearningTabs } from "./LearningTabs";
import { ParaGuide } from "./ParaGuide";
import { ReadingDeleteDialog } from "./ReadingDeleteDialog";
import { ReadingEditor } from "./ReadingEditor";
import { RowActions } from "./RowActions";
import { useReadings, type Reading, type ReadingStatus } from "./readingQueries";
import "./ResourcesPage.css";
import "./ReadingsPage.css";

const t = strings.readings;
const filters: (ReadingStatus | "all")[] = ["all", "unread", "reading", "read"];
const statusIcons = { unread: "clock", reading: "guide", read: "check" } as const;

export function ReadingsPage() {
  const heading = useRef<HTMLHeadingElement>(null);
  const opener = useRef<HTMLButtonElement | null>(null);
  const { data, isPending } = useReadings();
  const [filter, setFilter] = useState<ReadingStatus | "all">("all");
  const [creating, setCreating] = useState(false);
  // Los diálogos guardan la lectura con la que se abrieron: si la lista la saca mientras están abiertos, siguen mostrando su aviso.
  const [editing, setEditing] = useState<Reading | null>(null);
  const [deleting, setDeleting] = useState<Reading | null>(null);
  const [converting, setConverting] = useState<Reading | null>(null);
  const [converted, setConverted] = useState<string | null>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  // Guardar o eliminar puede sacar de la vista el botón que abrió el diálogo, a veces un render después de cerrarlo: el foco va al título. El filtro no está en las dependencias: cambiarlo no mueve el foco.
  useEffect(() => {
    if (creating || editing || deleting || converting) return;
    if (opener.current?.isConnected === false && document.activeElement === document.body)
      heading.current?.focus();
  }, [creating, editing, deleting, converting, data]);

  const readings = data?.readings ?? [];
  const byFilter = (value: ReadingStatus | "all") =>
    value === "all" ? readings : readings.filter((r) => r.status === value);
  const shown = byFilter(filter);
  const empty = data?.readings.length === 0;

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
        <ParaGuide />
        {data && !empty && add}
      </div>
      <LearningTabs />
      {/* La región vive desde el primer render y el texto entra después: así se anuncia. */}
      <div role="status">
        {converted !== null && (
          <p className="reading-converted">
            {strings.notes.converted(converted)}{" "}
            <Link to="/aprendizaje/notas">{strings.notes.goToNotes}</Link>
          </p>
        )}
      </div>
      {isPending ? (
        <Skeleton label={t.loading} rows={3} />
      ) : !data ? null : empty ? (
        <div className="resources-empty">
          <span className="resources-empty-icon">
            <Icon name="learning" />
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
                {value === "all" ? t.all : t.filters[value]}{" "}
                <span className="reading-count">{byFilter(value).length}</span>
              </button>
            ))}
          </div>
          {filter !== "all" && shown.length === 0 ? (
            <p className="reading-none">{t.noResults[filter]}</p>
          ) : (
            <ul className="reading-list">
              {shown.map((reading) => (
                <li key={reading.id}>
                  <div className="reading-main">
                    <TitleRow url={reading.url}>
                      <p className="reading-title">{reading.title}</p>
                    </TitleRow>
                    {reading.author && <p className="reading-source">{reading.author}</p>}
                  </div>
                  <div className="reading-meta">
                    <span>
                      <Icon name={statusIcons[reading.status]} />
                      {t.statuses[reading.status]}
                    </span>
                    {reading.rating === null ? (
                      <span className="reading-unrated">{t.noRating}</span>
                    ) : (
                      <Rated rating={reading.rating} />
                    )}
                  </div>
                  <div className="reading-actions">
                    {reading.status === "read" && (
                      <button
                        type="button"
                        className="reading-icon-button"
                        data-tooltip={strings.notes.convert}
                        aria-label={strings.notes.convertFor(reading.title)}
                        aria-haspopup="dialog"
                        onClick={(event) => {
                          opener.current = event.currentTarget;
                          // Sin esto, convertir otra con el mismo título no cambia el aviso y no se anuncia.
                          setConverted(null);
                          setConverting(reading);
                        }}
                      >
                        <Icon name="note" />
                      </button>
                    )}
                    <RowActions
                      title={reading.title}
                      onEdit={(button) => {
                        opener.current = button;
                        setEditing(reading);
                      }}
                      onDelete={(button) => {
                        opener.current = button;
                        setDeleting(reading);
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
        <ReadingEditor
          returnFocusTo={opener}
          onClose={() => {
            setCreating(false);
          }}
        />
      )}
      {editing && (
        <ReadingEditor
          reading={editing}
          returnFocusTo={opener}
          onClose={() => {
            setEditing(null);
          }}
        />
      )}
      {converting && (
        <ConvertDialog
          reading={converting}
          returnFocusTo={opener}
          onClose={() => {
            setConverting(null);
          }}
          onConverted={(title) => {
            setConverted(title);
            setConverting(null);
          }}
        />
      )}
      {deleting && (
        <ReadingDeleteDialog
          reading={deleting}
          returnFocusTo={opener}
          onClose={() => {
            setDeleting(null);
          }}
        />
      )}
    </div>
  );
}
