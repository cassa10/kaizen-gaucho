import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import { strings } from "../../shared/lib/i18n";
import { useSegments } from "../kanban/queries";
import { NewProjectDialog } from "./NewProjectDialog";
import {
  reorderFailure,
  useProjectsByStatus,
  useReorderFutureProjects,
  type Project,
} from "./queries";
import { reorderIds, useSortableRow } from "./useRowDnd";
import "./ProjectsPage.css";

type Tab = "active" | "future" | "paused";
const TABS: Tab[] = ["active", "future", "paused"];
// Más de 5 proyectos activos dispara el aviso de foco (RN-33). Solo avisa: nunca bloquea.
const FOCUS_LIMIT = 5;

// RN-32: sin acciones el progreso es 0 %.
function progress({ actions_done, actions_total }: Project): string {
  const pct = actions_total === 0 ? 0 : Math.round((actions_done / actions_total) * 100);
  // Redondear no puede mostrar 100 % con acciones pendientes.
  return strings.projects.progress(
    actions_done < actions_total ? Math.min(pct, 99) : pct,
    actions_total,
  );
}

// RN-43: hay próxima acción si quedan pendientes; las delegadas no hechas cuentan y las de Algún día no.
function hasNextAction({ actions_done, actions_total, actions_someday }: Project): boolean {
  return actions_done + actions_someday < actions_total;
}

// Orden de la Bolsa: botones y arrastre pasan por las mismas callbacks. null: no hay hacia dónde mover.
interface RowSort {
  busy: boolean;
  onUp: (() => void) | null;
  onDown: (() => void) | null;
  onDropOn: (sourceId: string, after: boolean) => void;
}

interface ProjectRowProps {
  project: Project;
  segmentName: string;
  flagged: boolean;
  sort?: RowSort;
}

/** Fila de un proyecto. Con sort (solo en la Bolsa) se arrastra desde su asa y tiene Subir y Bajar como vía de teclado. */
function ProjectRow({ project, segmentName, flagged, sort }: ProjectRowProps) {
  const rowRef = useRef<HTMLLIElement>(null);
  const handleRef = useRef<HTMLSpanElement>(null);
  const [dragging, setDragging] = useState(false);
  useSortableRow(
    rowRef,
    handleRef,
    project.id,
    setDragging,
    (sourceId, after) => {
      sort?.onDropOn(sourceId, after);
    },
    !sort || sort.busy,
  );

  return (
    <li
      ref={rowRef}
      // Tras mover, el foco vuelve a la fila: su botón pudo quedar deshabilitado.
      tabIndex={sort ? -1 : undefined}
      data-project-id={sort ? project.id : undefined}
      className={`projects-row${sort ? " is-sortable" : ""}${dragging ? " is-dragging" : ""}`}
    >
      {/* Asa solo visual: el arrastre sale de acá. Subir y Bajar son la vía de teclado. */}
      {sort && <span ref={handleRef} aria-hidden="true" className="projects-grip" />}
      <Link to={`/proyectos/${project.id}`} className="projects-row-title">
        {project.title}
      </Link>
      <span className="projects-row-meta">{segmentName}</span>
      <span className="projects-row-meta">{progress(project)}</span>
      {flagged && <span className="projects-row-flag">{strings.projects.noNextAction}</span>}
      {sort && (
        <div className="projects-row-controls">
          <button
            type="button"
            className="projects-move"
            aria-label={strings.projects.moveUpFor(project.title)}
            disabled={sort.busy || !sort.onUp}
            onClick={() => {
              sort.onUp?.();
            }}
          >
            {strings.projects.moveUp}
          </button>
          <button
            type="button"
            className="projects-move"
            aria-label={strings.projects.moveDownFor(project.title)}
            disabled={sort.busy || !sort.onDown}
            onClick={() => {
              sort.onDown?.();
            }}
          >
            {strings.projects.moveDown}
          </button>
        </div>
      )}
    </li>
  );
}

export function ProjectsPage() {
  const [tab, setTab] = useState<Tab>("active");
  const [onlyNoNextAction, setOnlyNoNextAction] = useState(false);
  const [creating, setCreating] = useState(false);
  const projects = useProjectsByStatus(tab);
  const visible =
    tab === "active" && onlyNoNextAction
      ? projects.data?.filter((p) => !hasNextAction(p))
      : projects.data;
  const segments = useSegments();
  const newRef = useRef<HTMLButtonElement>(null);
  const reorder = useReorderFutureProjects();
  const listRef = useRef<HTMLUListElement>(null);
  const focusAfterMove = useRef<string | null>(null);

  // La lista ya se reordenó (optimista): el foco va a la fila movida.
  useEffect(() => {
    const id = focusAfterMove.current;
    if (id === null) return;
    focusAfterMove.current = null;
    listRef.current?.querySelector<HTMLElement>(`[data-project-id="${id}"]`)?.focus();
  }, [projects.data]);

  /** Pone sourceId junto a targetId (antes, o después si after) y guarda el orden de la Bolsa. */
  function reorderFuture(sourceId: string, targetId: string, after: boolean) {
    const current = projects.data ?? [];
    const ids = current.map((project) => project.id);
    const next = reorderIds(ids, sourceId, targetId, after);
    if (next.every((id, i) => id === ids[i])) return;
    const title = current.find((project) => project.id === sourceId)?.title ?? "";
    focusAfterMove.current = sourceId;
    reorder.mutate(next, {
      onSuccess: () => {
        announce(strings.projects.reordered(title, next.indexOf(sourceId) + 1, next.length));
      },
    });
  }

  return (
    <div className="projects">
      <div className="projects-head">
        <h1 className="projects-title">{strings.shell.projects}</h1>
        <button
          ref={newRef}
          type="button"
          className="projects-new"
          onClick={() => {
            setCreating(true);
          }}
        >
          {strings.projects.newProject}
        </button>
      </div>
      <div role="group" aria-label={strings.projects.views} className="projects-tabs">
        {TABS.map((value) => (
          <button
            key={value}
            type="button"
            className="projects-tab"
            aria-pressed={tab === value}
            onClick={() => {
              setTab(value);
              // El aviso de un orden fallido no vuelve al regresar a la Bolsa. Una mutación en vuelo no se toca.
              if (reorder.isError) reorder.reset();
            }}
          >
            {strings.projects.tabs[value]}
          </button>
        ))}
      </div>
      {tab === "active" && (
        <button
          type="button"
          className="projects-tab"
          aria-pressed={onlyNoNextAction}
          onClick={() => {
            setOnlyNoNextAction(!onlyNoNextAction);
          }}
        >
          {strings.projects.onlyNoNextAction}
        </button>
      )}
      {projects.isPending && <p role="status">{strings.projects.loading}</p>}
      {projects.isError && (
        <>
          <p role="alert" className="projects-error">
            {strings.projects.loadError}
          </p>
          <button
            type="button"
            className="projects-retry"
            onClick={() => {
              void projects.refetch();
            }}
          >
            {strings.projects.retry}
          </button>
        </>
      )}
      {tab === "active" && projects.data && projects.data.length > FOCUS_LIMIT && (
        <p role="status" className="projects-note">
          {strings.projects.focusNote(projects.data.length)}
        </p>
      )}
      {projects.data?.length === 0 && (
        <p className="projects-empty">{strings.projects.empty[tab]}</p>
      )}
      {projects.data && projects.data.length > 0 && visible?.length === 0 && (
        <p className="projects-empty">{strings.projects.emptyNoNextAction}</p>
      )}
      {tab === "future" && reorder.isError && (
        <p role="alert" className="projects-error">
          {reorderFailure(reorder.error)}
        </p>
      )}
      {visible && visible.length > 0 && (
        <ul ref={listRef} className="projects-list">
          {visible.map((project, index) => (
            <ProjectRow
              key={project.id}
              project={project}
              segmentName={
                segments.data?.find((segment) => segment.id === project.segment_id)?.name ??
                strings.projects.segmentUnknown
              }
              flagged={tab === "active" && !hasNextAction(project)}
              sort={
                tab === "future"
                  ? {
                      busy: reorder.isPending,
                      onUp:
                        index > 0
                          ? () => {
                              reorderFuture(project.id, visible[index - 1].id, false);
                            }
                          : null,
                      onDown:
                        index < visible.length - 1
                          ? () => {
                              reorderFuture(project.id, visible[index + 1].id, true);
                            }
                          : null,
                      onDropOn: (sourceId, after) => {
                        reorderFuture(sourceId, project.id, after);
                      },
                    }
                  : undefined
              }
            />
          ))}
        </ul>
      )}
      {creating && (
        <NewProjectDialog
          returnFocusTo={newRef}
          onCreated={setTab}
          onClose={() => {
            setCreating(false);
          }}
        />
      )}
    </div>
  );
}
