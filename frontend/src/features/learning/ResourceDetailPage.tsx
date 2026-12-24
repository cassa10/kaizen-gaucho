import { useEffect, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Skeleton } from "../../shared/ui/Skeleton";
import { PlacedNotes } from "./PlacedNotes";
import { ResourceDeleteDialog } from "./ResourceDeleteDialog";
import { ResourceEditor } from "./ResourceEditor";
import { useArchiveResource, useResources, type Resource } from "./resourceQueries";
import "./ResourcesPage.css";

const t = strings.learning;
const listPath = "/aprendizaje/recursos";

export function ResourceDetailPage() {
  const { id = "" } = useParams();
  const navigate = useNavigate();
  const { data } = useResources();
  const resource = data?.resources.find((r) => r.id === id);
  const heading = useRef<HTMLHeadingElement>(null);
  const loaded = data !== undefined;
  // El título recibe el foco al llegar a la pantalla, con el recurso o con el aviso de que no existe.
  useEffect(() => {
    if (loaded) heading.current?.focus();
  }, [loaded]);
  // Los diálogos guardan el recurso con el que se abrieron: si la lista lo saca mientras están abiertos, siguen mostrando su aviso.
  const [editing, setEditing] = useState<Resource | null>(null);
  const [deleting, setDeleting] = useState<Resource | null>(null);
  const [menuOpen, setMenuOpen] = useState(false);
  const editOpener = useRef<HTMLButtonElement | null>(null);
  const menuButton = useRef<HTMLButtonElement>(null);
  const archive = useArchiveResource();
  const showError = useErrorDialog();

  // Elegir una acción o pulsar Esc devuelve el foco al botón "...": el ítem elegido ya no existe al cerrarse el menú.
  function closeMenu() {
    setMenuOpen(false);
    menuButton.current?.focus();
  }

  function toggleArchive(current: Resource) {
    const run = () => archive.mutateAsync({ id: current.id, archived: !current.archived });
    run().catch((failure: unknown) => {
      showError(failure, {
        title: current.archived ? t.reactivateError : t.archiveError,
        retry: run,
      });
    });
  }

  return (
    <div className="resources-page resource-detail">
      <Link className="resources-back" to={listPath}>
        <Icon name="next" />
        {t.back}
      </Link>
      {!data ? (
        <Skeleton label={t.loading} rows={2} />
      ) : !resource ? (
        // Al eliminar, la lista saca el recurso antes de navegar: sin esto se vería un instante el aviso.
        !deleting && (
          <h1 tabIndex={-1} ref={heading}>
            {t.notFound}
          </h1>
        )
      ) : (
        <>
          <div className="resource-header">
            <h1 tabIndex={-1} ref={heading}>
              {resource.name}
            </h1>
            <div className="resource-actions">
              <button
                type="button"
                className="resource-button is-outline"
                onClick={(event) => {
                  editOpener.current = event.currentTarget;
                  setEditing(resource);
                }}
              >
                <Icon name="pencil" />
                {t.edit}
              </button>
              <div
                className="resource-menu"
                onBlur={(event) => {
                  // Tab o un clic fuera del menú lo cierran; el foco no vuelve solo al botón.
                  const next = event.relatedTarget;
                  if (!(next instanceof Node && event.currentTarget.contains(next)))
                    setMenuOpen(false);
                }}
                onKeyDown={(event) => {
                  if (menuOpen && event.key === "Escape") closeMenu();
                }}
              >
                <button
                  type="button"
                  ref={menuButton}
                  className="resource-button is-outline resource-more"
                  aria-label={t.options}
                  aria-expanded={menuOpen}
                  aria-controls={menuOpen ? "resource-menu" : undefined}
                  onClick={() => {
                    setMenuOpen(!menuOpen);
                  }}
                >
                  <Icon name="more" />
                </button>
                {menuOpen && (
                  <div id="resource-menu" className="resource-menu-list">
                    <button
                      type="button"
                      className="resource-menu-item"
                      disabled={archive.isPending}
                      onClick={() => {
                        closeMenu();
                        toggleArchive(resource);
                      }}
                    >
                      <Icon name={resource.archived ? "unarchive" : "archive"} />
                      {resource.archived ? t.reactivate : t.archive}
                    </button>
                    <button
                      type="button"
                      className="resource-menu-item is-danger"
                      onClick={() => {
                        closeMenu();
                        setDeleting(resource);
                      }}
                    >
                      <Icon name="trash" />
                      {t.remove}
                    </button>
                  </div>
                )}
              </div>
            </div>
          </div>
          <ActionError
            error={archive.error}
            text={() => (resource.archived ? t.reactivateError : t.archiveError)}
          />
          {resource.description && <p className="resource-description">{resource.description}</p>}
          <PlacedNotes type="resource" id={resource.id} heading={heading} />
        </>
      )}
      {editing && (
        <ResourceEditor
          resource={editing}
          returnFocusTo={editOpener}
          onClose={() => {
            setEditing(null);
          }}
        />
      )}
      {deleting && (
        <ResourceDeleteDialog
          resource={deleting}
          returnFocusTo={menuButton}
          onClose={() => {
            setDeleting(null);
          }}
          onDeleted={() => {
            void navigate(listPath, { replace: true });
          }}
        />
      )}
    </div>
  );
}
