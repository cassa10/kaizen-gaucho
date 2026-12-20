import { useId, useRef, useState, type RefObject } from "react";
import { Link } from "react-router";
import { classifyError } from "../../shared/lib/classifyError";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { HttpError } from "../inbox/queries";
import { useAreas, type Area } from "../planning/areaQueries";
import { useGoals, type Goal } from "../planning/goalQueries";
import { AreaMark } from "./AreaMark";
import { isProjectGone, useLinkProject, type Project } from "./queries";
import { OPTIONAL } from "../../state/optionalQuery";

const t = strings.projectLink;

const goalLabel = (goal: Goal) =>
  t.goalLabel(
    goal.title,
    goal.horizon === "quarter" && goal.quarter !== null && goal.year !== null
      ? t.quarter(goal.quarter, goal.year)
      : strings.goals.horizons[goal.horizon],
  );

interface EditorProps {
  project: Pick<Project, "id" | "area_id" | "goal_id">;
  areas: Area[];
  goals: Goal[];
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

function LinkEditor({ project, areas, goals, returnFocusTo, onClose }: EditorProps) {
  const id = useId();
  const link = useLinkProject(project.id);
  const showError = useErrorDialog();
  const pending = link.isPending;
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  // Un vínculo a un área que ya no está en la lista queda sin elegir: no se muestra una opción que no existe.
  const initialArea = areas.some((area) => area.id === project.area_id)
    ? (project.area_id ?? "")
    : "";
  const [areaId, setAreaId] = useState(initialArea);
  // Un objetivo que no está en la lista o es de otra área queda sin elegir: no se manda un id viejo.
  const [goalId, setGoalId] = useState(
    goals.some((goal) => goal.id === project.goal_id && goal.area_id === initialArea)
      ? (project.goal_id ?? "")
      : "",
  );
  const [reset, setReset] = useState(false);
  const areaGoals = goals.filter((goal) => goal.area_id === areaId);
  const error = link.error;
  const fields: Partial<Record<string, string>> = error instanceof HttpError ? error.fields : {};
  const info = error ? classifyError(error) : undefined;
  const gone = isProjectGone(error);
  const blocked = pending || gone || areaId === "";

  // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
  function save(body: { area_id: string | null; goal_id: string | null }) {
    const run = () => link.mutateAsync(body).then(onClose);
    run().catch((failure: unknown) => {
      showError(failure, { title: t.errorTitle, retry: run });
    });
  }

  return (
    <dialog
      {...dialog}
      aria-labelledby={`${id}-title`}
      className="project-dialog project-link-dialog"
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (!blocked) save({ area_id: areaId, goal_id: goalId || null });
        }}
      >
        <h2 id={`${id}-title`} className="project-dialog-title">
          {t.dialogTitle}
        </h2>
        {areas.length === 0 ? (
          <p>
            {t.noAreas} <Link to="/planificacion/areas">{strings.goals.createArea}</Link>
          </p>
        ) : (
          <PendingFieldset pending={pending} hasLiveRegions>
            <div className="project-field">
              <label htmlFor={`${id}-area`}>{t.area}</label>
              <select
                id={`${id}-area`}
                value={areaId}
                disabled={pending}
                aria-invalid={fields.area_id !== undefined}
                aria-describedby={fields.area_id ? `${id}-area-error` : undefined}
                onChange={(event) => {
                  setAreaId(event.target.value);
                  setGoalId("");
                  setReset(goalId !== "");
                }}
              >
                <option value="" disabled>
                  {t.areaPlaceholder}
                </option>
                {areas.map((area) => (
                  <option key={area.id} value={area.id}>
                    {`${area.emoji} ${area.name}`.trim()}
                    {area.priority ? " ★" : ""}
                  </option>
                ))}
              </select>
              {fields.area_id && (
                <p id={`${id}-area-error`} role="alert">
                  {fields.area_id}
                </p>
              )}
            </div>
            <div className="project-field">
              <label htmlFor={`${id}-goal`}>{t.goal}</label>
              <select
                id={`${id}-goal`}
                value={goalId}
                disabled={pending || areaGoals.length === 0}
                aria-invalid={fields.goal_id !== undefined}
                aria-describedby={fields.goal_id ? `${id}-goal-error` : undefined}
                onChange={(event) => {
                  setGoalId(event.target.value);
                  setReset(false);
                }}
              >
                <option value="">{t.noGoal}</option>
                {areaGoals.map((goal) => (
                  <option key={goal.id} value={goal.id}>
                    {goalLabel(goal)}
                  </option>
                ))}
              </select>
              {areaId !== "" && areaGoals.length === 0 ? (
                <p className="project-hint">
                  {t.noGoals} <Link to="/planificacion/objetivos">{strings.goals.create}</Link>
                </p>
              ) : (
                <p className="project-hint">{t.goalHint}</p>
              )}
              {fields.goal_id && (
                <p id={`${id}-goal-error`} role="alert">
                  {fields.goal_id}
                </p>
              )}
              {/* La región vive siempre: una que aparece ya llena no se anuncia. */}
              <p role="status" className="project-hint">
                {reset ? t.goalReset : ""}
              </p>
            </div>
          </PendingFieldset>
        )}
        {info?.display === "form" && !fields.area_id && !fields.goal_id && (
          <p role="alert">{gone ? strings.projectDetail.notFound : t.error}</p>
        )}
        {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
        <div className="project-dialog-actions project-link-actions" aria-busy={pending}>
          {project.area_id !== null && (
            <button
              type="button"
              className="project-link-remove"
              disabled={pending || gone}
              onClick={() => {
                save({ area_id: null, goal_id: null });
              }}
            >
              {t.unlink}
            </button>
          )}
          <button type="button" className="project-cancel" disabled={pending} onClick={onClose}>
            {strings.projects.cancel}
          </button>
          <button type="submit" className="project-save" disabled={blocked}>
            {pending && <Spinner />}
            {t.save}
          </button>
        </div>
        <SlowNotice pending={pending} />
      </form>
    </dialog>
  );
}

/** Sección "Contribuye a" del detalle: el área y el objetivo del proyecto, y el diálogo para cambiarlos (RN-57). */
export function ProjectLinkSection({ project }: { project: Project }) {
  const areas = useAreas(OPTIONAL);
  const goals = useGoals(OPTIONAL);
  const [editing, setEditing] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const area = areas.data?.areas.find((item) => item.id === project.area_id);
  const goal = goals.data?.goals.find((item) => item.id === project.goal_id);
  const loaded = areas.data !== undefined && goals.data !== undefined;
  // Con las listas cargadas, un área que no está (ya no existe) se trata como sin vínculo.
  const linked = project.area_id !== null && (!loaded || area !== undefined);

  function close() {
    const button = opener.current;
    setEditing(false);
    // Al guardar, el botón que abrió el diálogo cambia (Vincular por el lápiz): el foco va al nuevo.
    requestAnimationFrame(() => {
      if (!button?.isConnected) opener.current?.focus();
    });
  }

  return (
    <section className="project-section project-link">
      <h2 className="project-section-title">{t.title}</h2>
      <div className="project-link-card">
        {!linked ? (
          <>
            <p className="project-hint">{t.empty}</p>
            <button
              ref={opener}
              type="button"
              className="projects-new"
              aria-haspopup="dialog"
              disabled={!loaded}
              onClick={() => {
                setEditing(true);
              }}
            >
              {t.link}
            </button>
          </>
        ) : (
          <>
            {area && <AreaMark area={area} />}
            {goal && (
              <p className="project-link-goal">
                <span aria-hidden="true">🎯</span>{" "}
                <span className="visually-hidden">{t.goalPrefix}</span>
                {goalLabel(goal)}
              </p>
            )}
            <button
              ref={opener}
              type="button"
              className="project-link-edit"
              aria-label={t.edit}
              aria-haspopup="dialog"
              disabled={!loaded}
              onClick={() => {
                setEditing(true);
              }}
            >
              <Icon name="pencil" />
            </button>
          </>
        )}
      </div>
      {editing && areas.data && goals.data && (
        <LinkEditor
          project={project}
          areas={areas.data.areas}
          goals={goals.data.goals}
          returnFocusTo={opener}
          onClose={close}
        />
      )}
    </section>
  );
}
