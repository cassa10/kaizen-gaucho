import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import type { GoalAction } from "./ReviewDrafts";
// La usan la Revisión semanal y Hoy: el CSS es por ruta, así que va con el componente.
import "./GoalTasks.css";

const copy = strings.review.goals;

interface GoalTasksProps {
  id: string;
  actions: GoalAction[];
  hidden: boolean;
}

/** Tareas de una meta semanal, solo lectura. */
export function GoalTasks({ id, actions, hidden }: GoalTasksProps) {
  return (
    <ul id={id} className="review-tasks" hidden={hidden}>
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
  );
}
