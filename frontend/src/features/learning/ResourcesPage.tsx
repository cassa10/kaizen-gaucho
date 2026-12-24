import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Skeleton } from "../../shared/ui/Skeleton";
import { LearningTabs } from "./LearningTabs";
import { ResourceEditor } from "./ResourceEditor";
import { useArchiveResource, useResources } from "./resourceQueries";
import "./ResourcesPage.css";

const t = strings.learning;

const detailPath = (id: string) => `/aprendizaje/recursos/${id}`;

export function ResourcesPage() {
  const heading = useRef<HTMLHeadingElement>(null);
  const opener = useRef<HTMLButtonElement | null>(null);
  const { data, isPending } = useResources();
  const [creating, setCreating] = useState(false);
  const [archivedOpen, setArchivedOpen] = useState(true);
  const reactivate = useArchiveResource();
  const showError = useErrorDialog();
  useEffect(() => {
    heading.current?.focus();
  }, []);
  // Crear el primero saca de la vista el botón del estado vacío, que abrió el diálogo: el foco va al título, como en Áreas.
  useEffect(() => {
    if (!creating && opener.current?.isConnected === false) heading.current?.focus();
  }, [creating]);

  const resources = data?.resources ?? [];
  const active = resources.filter((r) => !r.archived);
  const archived = resources.filter((r) => r.archived);
  const empty = data?.resources.length === 0;

  function reactivateResource(id: string) {
    const run = () =>
      reactivate.mutateAsync({ id, archived: false }).then(() => {
        heading.current?.focus();
      });
    run().catch((failure: unknown) => {
      showError(failure, { title: t.reactivateError, retry: run });
    });
  }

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
          {t.title}
        </h1>
        {data && !empty && add}
      </div>
      <LearningTabs />
      {isPending ? (
        <Skeleton label={t.loading} rows={3} />
      ) : !data ? null : (
        <>
          <ActionError error={reactivate.error} text={() => t.reactivateError} />
          {empty ? (
            <div className="resources-empty">
              <span className="resources-empty-icon" aria-hidden="true">
                <svg
                  viewBox="0 0 24 24"
                  width="26"
                  height="26"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.7"
                  strokeLinejoin="round"
                >
                  <path d="M6 3h12v18l-6-4-6 4Z" />
                </svg>
              </span>
              <h2>{t.empty}</h2>
              <p>{t.emptyDetail}</p>
              {add}
            </div>
          ) : (
            <>
              {active.length > 0 && (
                <ul className="resources-list">
                  {active.map((resource) => (
                    <li key={resource.id}>
                      <Link to={detailPath(resource.id)} className="resource-card">
                        <span className="resource-card-name">{resource.name}</span>
                        {resource.description && (
                          <span className="resource-card-description">{resource.description}</span>
                        )}
                      </Link>
                    </li>
                  ))}
                </ul>
              )}
              {archived.length > 0 && (
                <section className="resources-archived">
                  <h2>
                    <button
                      type="button"
                      aria-expanded={archivedOpen}
                      aria-controls="resources-archived-list"
                      onClick={() => {
                        setArchivedOpen(!archivedOpen);
                      }}
                    >
                      {t.archived(archived.length)}
                      <Icon name="next" />
                    </button>
                  </h2>
                  <ul
                    id="resources-archived-list"
                    className="resources-archived-list"
                    hidden={!archivedOpen}
                  >
                    {archived.map((resource) => (
                      <li key={resource.id}>
                        <Link to={detailPath(resource.id)}>{resource.name}</Link>
                        <button
                          type="button"
                          className="resource-button is-outline"
                          disabled={reactivate.isPending}
                          onClick={() => {
                            reactivateResource(resource.id);
                          }}
                        >
                          <Icon name="unarchive" />
                          {t.reactivate}
                        </button>
                      </li>
                    ))}
                  </ul>
                </section>
              )}
            </>
          )}
        </>
      )}
      {creating && (
        <ResourceEditor
          returnFocusTo={opener}
          onClose={() => {
            setCreating(false);
          }}
        />
      )}
    </div>
  );
}
