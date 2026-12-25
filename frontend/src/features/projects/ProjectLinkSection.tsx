import { useId, useRef, useState, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { useAreas, type Area } from "../planning/areaQueries";
import { useGoals, type Goal } from "../planning/goalQueries";
import { areaLinks } from "./areaLinks";
import { AreaMark } from "./AreaMark";
import { goalTerm, LinkDialog } from "./LinkDialog";
import { isProjectGone, useLinkProject, type LinkProjectBody, type Project } from "./queries";
import { OPTIONAL } from "../../state/optionalQuery";

const t = strings.projectLink;

const goalLabel = (goal: Goal) => t.goalLabel(goal.title, goalTerm(goal));

interface EditorProps {
  project: Pick<Project, "id" | "area_ids" | "goal_ids">;
  areas: Area[];
  goals: Goal[];
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

function LinkEditor({ project, ...props }: EditorProps) {
  const link = useLinkProject(project.id);
  const showError = useErrorDialog();

  // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
  function save(body: LinkProjectBody) {
    const run = () => link.mutateAsync(body).then(props.onClose);
    run().catch((failure: unknown) => {
      showError(failure, { title: t.errorTitle, retry: run });
    });
  }

  return (
    <LinkDialog
      {...props}
      current={project}
      title={t.dialogTitle}
      saveLabel={t.save}
      pending={link.isPending}
      error={link.error}
      gone={isProjectGone(link.error)}
      onSave={save}
    />
  );
}

/** Sección "Contribuye a" del detalle: las áreas y los objetivos del proyecto, y el diálogo para cambiarlos (RN-57). */
export function ProjectLinkSection({ project }: { project: Project }) {
  const areas = useAreas(OPTIONAL);
  const goals = useGoals(OPTIONAL);
  const [editing, setEditing] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const [collapsed, setCollapsed] = useState(false);
  const cardId = useId();
  const links = areaLinks(project, areas.data?.areas, goals.data?.goals);
  const loaded = areas.data !== undefined && goals.data !== undefined;
  // Con las listas cargadas, un área que no está (ya no existe) se trata como sin vínculo.
  const linked = project.area_ids.length > 0 && (!loaded || links.length > 0);

  return (
    <section className="project-section project-link">
      <h2 className="project-section-title">
        {linked ? (
          <button
            type="button"
            className="project-link-toggle"
            aria-expanded={!collapsed}
            aria-controls={cardId}
            onClick={() => {
              setCollapsed(!collapsed);
            }}
          >
            {t.title}
          </button>
        ) : (
          t.title
        )}
      </h2>
      {/* Sin vínculo no hay botón para desplegar: la tarjeta se ve siempre. */}
      <div id={cardId} className="project-link-card" hidden={linked && collapsed}>
        {!linked ? (
          <p className="project-hint">{t.empty}</p>
        ) : (
          links.map((item) => (
            <div key={item.area.id} className="project-link-area">
              <AreaMark area={item.area} />
              {item.goals.map((goal) => (
                <p key={goal.id} className="project-link-goal">
                  <span aria-hidden="true">🎯</span>{" "}
                  <span className="visually-hidden">{t.goalPrefix}</span>
                  {goalLabel(goal)}
                </p>
              ))}
            </div>
          ))
        )}
        {/* Un solo botón para Vincular y el lápiz: al guardar el padre recibe el proyecto después del cierre, y si el botón se reemplazara el foco quedaría en el body. */}
        <button
          ref={opener}
          type="button"
          className={linked ? "project-link-edit" : "projects-new"}
          aria-label={linked ? t.edit : undefined}
          aria-haspopup="dialog"
          disabled={!loaded}
          onClick={() => {
            // Si el vínculo se quitó con la tarjeta plegada, al vincular de nuevo tiene que verse el lápiz que recibe el foco.
            setCollapsed(false);
            setEditing(true);
          }}
        >
          {linked ? <Icon name="pencil" /> : t.link}
        </button>
      </div>
      {editing && areas.data && goals.data && (
        <LinkEditor
          project={project}
          areas={areas.data.areas}
          goals={goals.data.goals}
          returnFocusTo={opener}
          onClose={() => {
            setEditing(false);
          }}
        />
      )}
    </section>
  );
}
