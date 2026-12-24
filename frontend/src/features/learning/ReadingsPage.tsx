import { useEffect, useRef, useState } from "react";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import { Skeleton } from "../../shared/ui/Skeleton";
import { LearningTabs } from "./LearningTabs";
import { ReadingDeleteDialog } from "./ReadingDeleteDialog";
import { ReadingEditor } from "./ReadingEditor";
import { useReadings, type Reading, type ReadingStatus } from "./readingQueries";
import "./ResourcesPage.css";
import "./ReadingsPage.css";

const t = strings.readings;
const filters: (ReadingStatus | "all")[] = ["all", "unread", "reading", "read"];
const statusIcons = { unread: "clock", reading: "guide", read: "check" } as const;

/** Nombre del sitio del enlace; undefined si no es http(s), para no ofrecer un href peligroso. */
function siteOf(url: string) {
  if (!URL.canParse(url)) return undefined;
  const { protocol, hostname } = new URL(url);
  if (protocol !== "http:" && protocol !== "https:") return undefined;
  return hostname.replace(/^www\./, "");
}

export function ReadingsPage() {
  const heading = useRef<HTMLHeadingElement>(null);
  const opener = useRef<HTMLButtonElement | null>(null);
  const { data, isPending } = useReadings();
  const [filter, setFilter] = useState<ReadingStatus | "all">("all");
  const [creating, setCreating] = useState(false);
  // Los diálogos guardan la lectura con la que se abrieron: si la lista la saca mientras están abiertos, siguen mostrando su aviso.
  const [editing, setEditing] = useState<Reading | null>(null);
  const [deleting, setDeleting] = useState<Reading | null>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  // Guardar o eliminar puede sacar de la vista el botón que abrió el diálogo, a veces un render después de cerrarlo: el foco va al título. El filtro no está en las dependencias: cambiarlo no mueve el foco.
  useEffect(() => {
    if (creating || editing || deleting) return;
    if (opener.current?.isConnected === false && document.activeElement === document.body)
      heading.current?.focus();
  }, [creating, editing, deleting, data]);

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
        {data && !empty && add}
      </div>
      <LearningTabs />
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
                {value === "all" ? t.all : t.filters[value]} {byFilter(value).length}
              </button>
            ))}
          </div>
          {filter !== "all" && shown.length === 0 ? (
            <p className="reading-none">{t.noResults[filter]}</p>
          ) : (
            <ul className="reading-list">
              {shown.map((reading) => {
                const site = siteOf(reading.url);
                return (
                  <li key={reading.id}>
                    <div className="reading-main">
                      <button
                        type="button"
                        className="reading-title"
                        aria-label={t.editFor(reading.title)}
                        aria-haspopup="dialog"
                        onClick={(event) => {
                          opener.current = event.currentTarget;
                          setEditing(reading);
                        }}
                      >
                        {reading.title}
                      </button>
                      {(reading.author || site) && (
                        <p className="reading-source">
                          {reading.author}
                          {reading.author && site && " · "}
                          {site && (
                            <a
                              href={reading.url}
                              target="_blank"
                              rel="noopener noreferrer"
                              aria-label={t.openSite(site)}
                            >
                              {site}
                              <Icon name="external" />
                            </a>
                          )}
                        </p>
                      )}
                    </div>
                    <div className="reading-meta">
                      <span>
                        <Icon name={statusIcons[reading.status]} />
                        {t.statuses[reading.status]}
                      </span>
                      {reading.rating === null ? (
                        <span className="reading-unrated">{t.noRating}</span>
                      ) : (
                        <span className="reading-rated">
                          <Icon name="star" />
                          {t.rating(reading.rating)}
                        </span>
                      )}
                    </div>
                  </li>
                );
              })}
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
          // Un diálogo reemplaza al otro: no se apilan dos modales.
          onDelete={() => {
            setEditing(null);
            setDeleting(editing);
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
