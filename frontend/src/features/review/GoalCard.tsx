import { useId, useRef, useState } from "react";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import { OPTIONAL } from "../../state/optionalQuery";
import { useAreas } from "../planning/areaQueries";
import { useGoals } from "../planning/goalQueries";
import { areaLinks } from "../projects/areaLinks";
import { AreaMark } from "../projects/AreaMark";
import type { GoalAction, GoalDraft } from "./ReviewDrafts";

const copy = strings.review.goals;

type OpenDialog = (kind: "tasks" | "links", button: HTMLButtonElement) => void;

interface GoalCardProps {
  number: number;
  goal: GoalDraft;
  actions: GoalAction[];
  editable: boolean;
  titleInvalid: boolean;
  errorId: string;
  onTitle: (title: string) => void;
  onRemove: () => void;
  onOpen: OpenDialog;
}

/** Meta semanal: el avance sale de las acciones vinculadas, no se escribe. */
export function GoalCard(props: GoalCardProps) {
  const { number, goal, actions, editable } = props;
  const listId = useId();
  const [open, setOpen] = useState(false);
  const total = actions.length;
  const done = actions.filter((action) => action.done).length;

  return (
    <div className="review-goal">
      <div className="review-goal-row">
        <input
          type="text"
          className="review-goal-title"
          aria-label={copy.titleFor(number)}
          placeholder={copy.titleFor(number)}
          value={goal.title}
          required
          disabled={!editable}
          aria-invalid={props.titleInvalid}
          aria-describedby={props.errorId}
          onChange={(event) => {
            props.onTitle(event.target.value);
          }}
        />
        {editable && (
          <button
            type="button"
            className="review-remove"
            title={copy.removeFor(number)}
            aria-label={copy.removeFor(number)}
            onClick={props.onRemove}
          >
            <Icon name="plus" />
          </button>
        )}
      </div>
      {total > 0 ? (
        <>
          <div className="review-goal-row">
            <progress max={total} value={done} aria-hidden="true" />
            <span className="review-goal-count">
              <span aria-hidden="true">
                {done} / {total}
              </span>
              <span className="visually-hidden">{copy.progress(done, total)}</span>
            </span>
            <button
              type="button"
              className="review-toggle"
              aria-label={copy.toggleFor(number)}
              aria-expanded={open}
              aria-controls={listId}
              onClick={() => {
                setOpen(!open);
              }}
            >
              <Icon name="next" />
            </button>
          </div>
          <ul id={listId} className="review-tasks" hidden={!open}>
            {actions.map((action) => (
              <li key={action.id} className={action.done ? "is-done" : undefined}>
                {action.done ? (
                  <Icon name="check" />
                ) : (
                  <span className="review-task-open" aria-hidden="true" />
                )}
                <span>
                  <span className="review-task-title">{action.title}</span>
                  {action.project_title && (
                    <span className="review-task-project">{action.project_title}</span>
                  )}
                  <span className="visually-hidden">{action.done ? copy.done : copy.pending}</span>
                </span>
              </li>
            ))}
          </ul>
        </>
      ) : // En una semana de solo lectura se conserva el porcentaje cargado a mano.
      !editable && goal.progress > 0 ? (
        <div className="review-goal-row">
          <progress max={100} value={goal.progress} aria-hidden="true" />
          <span className="review-goal-count">{goal.progress} %</span>
        </div>
      ) : (
        <p className="review-goal-empty">
          <Icon name="upcoming" />
          {copy.noActions}
        </p>
      )}
      {/* Solo una tarjeta editable o con vínculo se suscribe a áreas y objetivos. */}
      {(editable || goal.area_ids.length > 0) && <GoalFooter {...props} />}
    </div>
  );
}

function GoalFooter({ number, goal, editable, onOpen }: GoalCardProps) {
  const areas = useAreas(OPTIONAL);
  const goals = useGoals(OPTIONAL);
  const links = areaLinks(goal, areas.data?.areas, goals.data?.goals);
  const failed = (areas.isError && !areas.data) || (goals.isError && !goals.data);
  const tasksRef = useRef<HTMLButtonElement>(null);

  return (
    <>
      {links.length > 0 && (
        <div className="review-goal-links">
          {links.map((item) => (
            <div key={item.area.id} className="review-goal-links">
              <AreaMark area={item.area} />
              {item.goals.map((linked) => (
                <span key={linked.id}>
                  <span aria-hidden="true">🎯</span>{" "}
                  <span className="visually-hidden">{strings.projectLink.goalPrefix}</span>
                  {linked.title}
                </span>
              ))}
            </div>
          ))}
        </div>
      )}
      {failed && (
        <div className="review-goal-actions">
          <p role="alert">{copy.linksError}</p>
          <button
            type="button"
            className="review-button"
            onClick={() => {
              // El botón se va mientras carga: el foco pasa a Elegir tareas.
              tasksRef.current?.focus();
              void areas.refetch();
              void goals.refetch();
            }}
          >
            {strings.errors.retry}
          </button>
        </div>
      )}
      {editable && (
        <div className="review-goal-actions">
          <button
            ref={tasksRef}
            type="button"
            className="review-button"
            aria-label={copy.chooseTasksFor(number)}
            aria-haspopup="dialog"
            onClick={(event) => {
              onOpen("tasks", event.currentTarget);
            }}
          >
            <Icon name="list" />
            {copy.chooseTasks}
          </button>
          <button
            type="button"
            className="review-button"
            aria-label={copy.linksFor(number)}
            aria-haspopup="dialog"
            disabled={!areas.data || !goals.data}
            onClick={(event) => {
              onOpen("links", event.currentTarget);
            }}
          >
            <Icon name="link" />
            {copy.links}
          </button>
        </div>
      )}
    </>
  );
}
