import { useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Skeleton } from "../../shared/ui/Skeleton";
import { ProjectProgress } from "./ProjectProgress";
import { ProjectsHeading } from "./ProjectsHeading";
import { useSegments } from "../kanban/queries";
import { useAreas, type Area } from "../planning/areaQueries";
import { useGoals, type Goal } from "../planning/goalQueries";
import { areaLinks } from "./areaLinks";
import { AreaMark } from "./AreaMark";
import { NewProjectDialog } from "./NewProjectDialog";
import {
  hasNextAction,
  reorderFailure,
  useProjectsByStatus,
  useReorderFutureProjects,
  type Project,
} from "./queries";
import { reorderIds, useSortableRow } from "./useRowDnd";
import books from "./books.webp";
import "./ProjectsPage.css";
import { OPTIONAL } from "../../state/optionalQuery";

type Tab = "active" | "future" | "paused";
const TABS: Tab[] = ["active", "future", "paused"];
// Más de 5 proyectos activos dispara el aviso de foco (RN-33). Solo avisa: nunca bloquea.
const FOCUS_LIMIT = 5;
// Con la fila cerrada se ven hasta 2 áreas y 1 objetivo; el resto se abre con un botón.
const ROW_AREAS = 2;

// Orden de la Bolsa: botones y arrastre pasan por las mismas callbacks. null: no hay hacia dónde mover.
interface RowSort {
  busy: boolean;
  onUp: (() => void) | null;
  onDown: (() => void) | null;
  onDropOn: (sourceId: string, targetId: string, after: boolean) => void;
}

interface ProjectRowProps {
  project: Project;
  segmentName: string;
  links: { area: Area; goals: Goal[] }[];
  flagged: boolean;
  sort?: RowSort;
}

/** Objetivo en la línea de meta: se recorta si no entra y, solo entonces, un botón "…" lo expande en el mismo lugar. */
function RowGoal({
  title,
  open,
  onToggle,
}: {
  title: string;
  open: boolean;
  onToggle: () => void;
}) {
  const textRef = useRef<HTMLSpanElement>(null);
  // Montado ya abierto (la fila se replegó y desplegó) no se midió: abrirlo solo es posible si estaba recortado.
  const [clipped, setClipped] = useState(open);
  // Con foco el botón se queda aunque el título ya entre: desmontarlo tiraría el foco al body.
  const [focused, setFocused] = useState(false);
  useEffect(() => {
    const element = textRef.current;
    if (!element) return;
    // Abierto, el texto ya no se recorta: medirlo daría "no recortado" y desmontaría el botón con foco.
    const check = () => {
      if (open) return;
      setClipped(element.scrollWidth > element.clientWidth);
    };
    check();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(check);
    observer.observe(element);
    return () => {
      observer.disconnect();
    };
  }, [title, open]);

  return (
    <span className={`projects-row-goal${open ? " is-open" : ""}`}>
      {/* El 🎯 queda fuera del texto recortado para que se vea siempre. */}
      <span aria-hidden="true" className="projects-row-goal-mark">
        🎯
      </span>
      <span className="visually-hidden">{strings.projectLink.goalPrefix}</span>
      {/* Con recorte, el degradé reemplaza a los puntos suspensivos: así no se duplican con el botón. */}
      <span
        ref={textRef}
        className={`projects-row-goal-text${clipped && !open ? " is-clipped" : ""}`}
        title={clipped && !open ? title : undefined}
      >
        {title}
      </span>
      {(clipped || open || focused) && (
        <button
          type="button"
          className="projects-row-goal-more"
          aria-label={strings.projects.showGoal}
          aria-expanded={open}
          onClick={onToggle}
          onFocus={() => {
            setFocused(true);
          }}
          onBlur={(event) => {
            // Alt-tab también dispara blur con el foco todavía en el botón: solo suelta si el foco salió de él.
            if (document.activeElement !== event.currentTarget) {
              setFocused(false);
            }
          }}
        >
          <Icon name="more" />
        </button>
      )}
    </span>
  );
}

/** Fila de un proyecto. Con sort (solo en la Bolsa) se arrastra desde su asa y tiene Subir y Bajar como vía de teclado. */
function ProjectRow({ project, segmentName, links, flagged, sort }: ProjectRowProps) {
  const rowRef = useRef<HTMLLIElement>(null);
  const handleRef = useRef<HTMLSpanElement>(null);
  const [dragging, setDragging] = useState(false);
  const [goalOpen, setGoalOpen] = useState(false);
  const [linksOpen, setLinksOpen] = useState(false);
  const goalCount = links.reduce((total, link) => total + link.goals.length, 0);
  const hiddenAreas = Math.max(0, links.length - ROW_AREAS);
  const hiddenGoals = Math.max(0, goalCount - 1);
  const hasHidden = hiddenAreas > 0 || hiddenGoals > 0;
  const open = hasHidden && linksOpen;
  const shown = links.find((link) => link.goals.length > 0);
  useSortableRow(
    rowRef,
    handleRef,
    project.id,
    setDragging,
    (sourceId, targetId, after) => {
      sort?.onDropOn(sourceId, targetId, after);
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
      <div className="projects-row-info">
        <Link to={`/proyectos/${project.id}`} className="projects-row-title">
          {project.title}
        </Link>
        <span
          className={`projects-row-meta${links.length > 1 || goalCount > 1 ? " is-multi" : ""}`}
        >
          {segmentName}
          {!open &&
            links.slice(0, ROW_AREAS).map(({ area }) => <AreaMark key={area.id} area={area} />)}
          {!open && shown && (
            <RowGoal
              // El objetivo de otra área que la primera dice de cuál es.
              title={
                shown === links[0]
                  ? shown.goals[0].title
                  : strings.projects.goalOfArea(shown.area.name, shown.goals[0].title)
              }
              open={goalOpen}
              onToggle={() => {
                setGoalOpen(!goalOpen);
              }}
            />
          )}
        </span>
        {open && (
          <ul className="projects-row-areas">
            {links.map(({ area, goals }) => (
              <li key={area.id}>
                <AreaMark area={area} />
                {goals.length > 0 && (
                  <ul>
                    {goals.map((goal) => (
                      <li key={goal.id}>
                        <span aria-hidden="true" className="projects-row-goal-mark">
                          🎯
                        </span>
                        <span className="visually-hidden">{strings.projectLink.goalPrefix}</span>
                        {goal.title}
                      </li>
                    ))}
                  </ul>
                )}
              </li>
            ))}
          </ul>
        )}
        {hasHidden && (
          <button
            type="button"
            className="projects-row-more"
            aria-expanded={open}
            onClick={() => {
              setLinksOpen(!open);
            }}
          >
            {open ? strings.projects.showLess : strings.projects.showMore(hiddenAreas, hiddenGoals)}
            {/* El espacio va afuera: dentro del span oculto se pierde en el nombre accesible. */}{" "}
            <span className="visually-hidden">
              {strings.projects.showMoreSuffix(project.title)}
            </span>
          </button>
        )}
        {flagged && <span className="projects-row-flag">{strings.projects.noNextAction}</span>}
      </div>
      <ProjectProgress project={project} />
      <Icon name="next" />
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
  const [params] = useSearchParams();
  // La URL solo elige la pestaña y el filtro iniciales (la usan los enlaces de la Revisión semanal): después manda el estado local.
  const [tab, setTab] = useState<Tab>(
    () => TABS.find((value) => value === params.get("vista")) ?? "active",
  );
  const [onlyNoNextAction, setOnlyNoNextAction] = useState(
    () => params.get("filtro") === "no_next_action",
  );
  const [creating, setCreating] = useState(false);
  const projects = useProjectsByStatus(tab);
  const visible =
    tab === "active" && onlyNoNextAction
      ? projects.data?.filter((p) => !hasNextAction(p))
      : projects.data;
  const segments = useSegments(OPTIONAL);
  const areas = useAreas(OPTIONAL);
  const goals = useGoals(OPTIONAL);
  const newRef = useRef<HTMLButtonElement>(null);
  const reorder = useReorderFutureProjects();
  const showError = useErrorDialog();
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
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
    const run = () =>
      reorder.mutateAsync(next).then(() => {
        announce(strings.projects.reordered(title, next.indexOf(sourceId) + 1, next.length));
      });
    run().catch((error: unknown) => {
      showError(error, { title: strings.projects.errors.reorderTitle, retry: run });
    });
  }

  return (
    <div className="projects">
      <div className="projects-head">
        <ProjectsHeading />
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
      <div className="projects-toolbar">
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
            className="projects-filter"
            aria-pressed={onlyNoNextAction}
            onClick={() => {
              setOnlyNoNextAction(!onlyNoNextAction);
            }}
          >
            {strings.projects.onlyNoNextAction}
          </button>
        )}
      </div>
      {projects.isPending && <Skeleton label={strings.projects.loading} rows={4} />}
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
      {tab === "future" && (
        <ActionError error={reorder.error} text={reorderFailure} className="projects-error" />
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
              // Lo que no llegó no se muestra ni se cuenta.
              links={areaLinks(project, areas.data?.areas, goals.data?.goals)}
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
                      onDropOn: reorderFuture,
                    }
                  : undefined
              }
            />
          ))}
        </ul>
      )}
      {projects.data && <img alt="" className="projects-books" src={books} />}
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
