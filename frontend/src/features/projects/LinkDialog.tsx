import { useId, useState, type RefObject } from "react";
import { Link } from "react-router";
import { classifyError } from "../../shared/lib/classifyError";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { HttpError } from "../inbox/queries";
import type { Area } from "../planning/areaQueries";
import type { Goal } from "../planning/goalQueries";
import { areaLinks } from "./areaLinks";
import { AreaMark } from "./AreaMark";
import type { LinkProjectBody } from "./queries";

const t = strings.projectLink;

export const goalTerm = (goal: Goal) =>
  goal.horizon === "quarter" && goal.quarter !== null && goal.year !== null
    ? t.quarter(goal.quarter, goal.year)
    : strings.goals.horizons[goal.horizon];

interface LinkDialogProps {
  /** El vínculo actual: de un proyecto o de una meta semanal. */
  current: LinkProjectBody;
  title: string;
  saveLabel: string;
  hint?: string;
  pending?: boolean;
  error?: Error | null;
  gone?: boolean;
  onSave: (body: LinkProjectBody) => void;
  areas: Area[];
  goals: Goal[];
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

export function LinkDialog({
  current,
  title,
  saveLabel,
  hint,
  pending = false,
  error = null,
  gone = false,
  onSave,
  areas,
  goals,
  returnFocusTo,
  onClose,
}: LinkDialogProps) {
  const id = useId();
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  // Un vínculo a un área que ya no está en la lista queda sin elegir: no se muestra una opción que no existe.
  const [areaIds, setAreaIds] = useState(() =>
    current.area_ids.filter((areaId) => areas.some((area) => area.id === areaId)),
  );
  // Un objetivo que no está en la lista o es de un área sin elegir queda sin elegir: no se manda un id viejo.
  const [goalIds, setGoalIds] = useState(() =>
    areaLinks(current, areas, goals).flatMap((item) => item.goals.map((goal) => goal.id)),
  );
  // Las ya vinculadas van primero. El orden se fija al abrir: tildar no debe mover las filas.
  const [linkedAtOpen] = useState(current.area_ids);
  const ordered = [...areas].sort(
    (a, b) => Number(linkedAtOpen.includes(b.id)) - Number(linkedAtOpen.includes(a.id)),
  );
  const [notice, setNotice] = useState("");
  const fields: Partial<Record<string, string>> = error instanceof HttpError ? error.fields : {};
  const info = error ? classifyError(error) : undefined;
  const blocked = pending || gone || areas.length === 0;
  const isChecked = (goal: Goal) => goalIds.includes(goal.id) && areaIds.includes(goal.area_id);

  // Al marcar un área se olvidan sus ids guardados: una recarga pudo mover acá un objetivo marcado en otra y no se marca solo.
  const goalIdsOutside = (area: Area) =>
    goalIds.filter((goalId) => !goals.some((g) => g.id === goalId && g.area_id === area.id));

  function toggleArea(area: Area, checked: boolean) {
    if (checked) {
      setAreaIds([...areaIds, area.id]);
      setGoalIds(goalIdsOutside(area));
      setNotice("");
      return;
    }
    const dropped = goals.filter((goal) => goal.area_id === area.id && isChecked(goal));
    setAreaIds(areaIds.filter((areaId) => areaId !== area.id));
    setGoalIds(goalIds.filter((goalId) => !dropped.some((goal) => goal.id === goalId)));
    setNotice(dropped.length > 0 ? t.goalsUnchecked(dropped.length, area.name) : "");
  }

  // Un objetivo nunca va sin su área: marcarlo marca también el área.
  function toggleGoal(area: Area, goal: Goal, checked: boolean) {
    const addArea = checked && !areaIds.includes(area.id);
    if (addArea) setAreaIds([...areaIds, area.id]);
    const kept = addArea ? goalIdsOutside(area) : goalIds;
    setGoalIds(checked ? [...kept, goal.id] : kept.filter((goalId) => goalId !== goal.id));
    setNotice(addArea ? t.areaChecked(area.name) : "");
  }

  // Solo viaja lo que sigue en las listas, y objetivos solo de áreas elegidas.
  function selection(): LinkProjectBody {
    const selected = areas.filter((area) => areaIds.includes(area.id));
    return {
      area_ids: selected.map((area) => area.id),
      goal_ids: goals
        .filter(isChecked)
        .flatMap((goal) => (selected.some((area) => area.id === goal.area_id) ? [goal.id] : [])),
    };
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
          if (!blocked) onSave(selection());
        }}
      >
        <div className="project-link-head">
          <h2 id={`${id}-title`} className="project-dialog-title">
            {title}
          </h2>
          {areas.length > 0 && (
            <p id={`${id}-intro`} className="project-hint">
              {t.intro}
            </p>
          )}
        </div>
        <div className="project-link-body">
          {areas.length === 0 ? (
            <p>
              {t.noAreas} <Link to="/planificacion/areas">{strings.goals.createArea}</Link>
            </p>
          ) : (
            <PendingFieldset pending={pending}>
              <div
                role="group"
                aria-labelledby={`${id}-intro`}
                aria-describedby={
                  [fields.area_ids && `${id}-area-error`, fields.goal_ids && `${id}-goal-error`]
                    .filter(Boolean)
                    .join(" ") || undefined
                }
                className="project-field project-link-options"
              >
                {ordered.map((area) => {
                  const areaGoals = goals.filter((goal) => goal.area_id === area.id);
                  return (
                    <div key={area.id} role="group" aria-label={area.name}>
                      <label className="project-choice">
                        <input
                          type="checkbox"
                          checked={areaIds.includes(area.id)}
                          disabled={pending}
                          onChange={(event) => {
                            toggleArea(area, event.target.checked);
                          }}
                        />
                        <AreaMark area={area} />
                      </label>
                      <div className="project-link-goals">
                        {areaGoals.map((goal) => (
                          <label key={goal.id} className="project-choice">
                            <input
                              type="checkbox"
                              checked={isChecked(goal)}
                              disabled={pending}
                              onChange={(event) => {
                                toggleGoal(area, goal, event.target.checked);
                              }}
                            />
                            <span>
                              {goal.title}{" "}
                              <span className="project-link-term">{goalTerm(goal)}</span>
                            </span>
                          </label>
                        ))}
                      </div>
                    </div>
                  );
                })}
              </div>
            </PendingFieldset>
          )}
        </div>
        <div className="project-link-foot">
          {hint && <p className="project-hint project-link-hint">{hint}</p>}
          {fields.area_ids && (
            <p id={`${id}-area-error`} role="alert">
              {fields.area_ids}
            </p>
          )}
          {fields.goal_ids && (
            <p id={`${id}-goal-error`} role="alert">
              {fields.goal_ids}
            </p>
          )}
          {info?.display === "form" && !fields.area_ids && !fields.goal_ids && (
            <p role="alert">{gone ? strings.projectDetail.notFound : t.error}</p>
          )}
          {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
          {/* La región vive siempre: una que aparece ya llena no se anuncia. Vacía no ocupa lugar en el pie. */}
          <p role="status">{notice}</p>
          <div className="project-dialog-actions project-link-actions" aria-busy={pending}>
            {current.area_ids.length > 0 && (
              <button
                type="button"
                className="project-link-remove"
                disabled={pending || gone}
                onClick={() => {
                  onSave({ area_ids: [], goal_ids: [] });
                }}
              >
                {t.unlink}
              </button>
            )}
            {/* Cancelar y Guardar bajan juntos cuando no entran: no queda uno solo en su renglón. */}
            <div className="project-link-confirm">
              <button type="button" className="project-cancel" disabled={pending} onClick={onClose}>
                {strings.projects.cancel}
              </button>
              <button type="submit" className="project-save" disabled={blocked}>
                {pending && <Spinner />}
                {saveLabel}
              </button>
            </div>
          </div>
          <SlowNotice pending={pending} />
        </div>
      </form>
    </dialog>
  );
}
