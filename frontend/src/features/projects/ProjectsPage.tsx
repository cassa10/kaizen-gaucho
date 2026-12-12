import { useRef, useState } from "react";
import { Link } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { useSegments } from "../kanban/queries";
import { NewProjectDialog } from "./NewProjectDialog";
import { useProjectsByStatus, type Project } from "./queries";
import "./ProjectsPage.css";

type Tab = "active" | "future";
const TABS: Tab[] = ["active", "future"];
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

// RN-43: hay próxima acción si quedan pendientes; las delegadas no hechas cuentan.
function hasNextAction({ actions_done, actions_total }: Project): boolean {
  return actions_done < actions_total;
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
      {visible && visible.length > 0 && (
        <ul className="projects-list">
          {visible.map((project) => (
            <li key={project.id} className="projects-row">
              <Link to={`/proyectos/${project.id}`} className="projects-row-title">
                {project.title}
              </Link>
              <span className="projects-row-meta">
                {segments.data?.find((segment) => segment.id === project.segment_id)?.name ??
                  strings.projects.segmentUnknown}
              </span>
              <span className="projects-row-meta">{progress(project)}</span>
              {tab === "active" && !hasNextAction(project) && (
                <span className="projects-row-flag">{strings.projects.noNextAction}</span>
              )}
            </li>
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
