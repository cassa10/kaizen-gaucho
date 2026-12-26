import { useId, useRef, useState, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { Skeleton } from "../../shared/ui/Skeleton";
import { OPTIONAL } from "../../state/optionalQuery";
import { useKanban, useProjects } from "../kanban/queries";
import type { GoalAction } from "./ReviewDrafts";

const copy = strings.review.goals;

/** Sin mayúsculas ni tildes. */
const plain = (text: string) => text.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();

interface GoalTasksDialogProps {
  goalTitle: string;
  chosen: GoalAction[];
  /** Las guardadas de la meta: destildadas se pueden volver a elegir aunque el tablero no las ofrezca. */
  saved: GoalAction[];
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
  onDone: (actions: GoalAction[]) => void;
}

export function GoalTasksDialog(props: GoalTasksDialogProps) {
  const id = useId();
  const { onClose } = props;
  const dialog = useModalDialog({ returnFocusTo: props.returnFocusTo, onClose, pending: false });
  // Las elegidas al abrir van primero: tildar no mueve las filas.
  const [atOpen] = useState(props.chosen);
  const [picked, setPicked] = useState(() => new Map(props.chosen.map((a) => [a.id, a])));
  const [search, setSearch] = useState("");
  const searchRef = useRef<HTMLInputElement>(null);
  const board = useKanban({ segment_id: null, project_id: null, show_paused: false }, OPTIONAL);
  const projects = useProjects(OPTIONAL);
  const loaded = board.data !== undefined && projects.data !== undefined;
  const failed = !loaded && (board.isError || projects.isError);

  const unchosen = props.saved.filter((s) => !atOpen.some((chosen) => chosen.id === s.id));
  const known = new Set([...atOpen, ...unchosen].map((a) => a.id));
  const open: GoalAction[] = loaded
    ? board.data
        .flatMap((group) => group.actions)
        .filter((a) => !a.done && !a.is_reminder && !known.has(a.id))
        .map((a) => ({
          id: a.id,
          title: a.title,
          project_title: projects.data.find((p) => p.id === a.project_id)?.title ?? null,
          done: false,
        }))
    : [];
  const others = [...unchosen, ...open];

  const needle = plain(search.trim());
  const matches = (action: GoalAction) =>
    plain(action.title).includes(needle) || plain(action.project_title ?? "").includes(needle);
  const groups = [
    { name: copy.chosen, actions: atOpen.filter(matches) },
    { name: copy.others, actions: others.filter(matches) },
  ].filter((group) => group.actions.length > 0);

  function toggle(action: GoalAction, checked: boolean) {
    const next = new Map(picked);
    if (checked) next.set(action.id, action);
    else next.delete(action.id);
    setPicked(next);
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
          props.onDone([...picked.values()]);
        }}
      >
        <div className="project-link-head">
          <h2 id={`${id}-title`} className="project-dialog-title">
            {copy.tasksTitle}
          </h2>
          {props.goalTitle.trim() && <p className="project-hint">{props.goalTitle}</p>}
          <div className="project-field review-pick-search">
            <input
              ref={searchRef}
              type="text"
              aria-label={copy.search}
              placeholder={copy.search}
              value={search}
              onChange={(event) => {
                setSearch(event.target.value);
              }}
              onKeyDown={(event) => {
                // Enter en la búsqueda no confirma el diálogo.
                if (event.key === "Enter") event.preventDefault();
              }}
            />
          </div>
        </div>
        <div className="project-link-body">
          {groups.map((group) => (
            <div key={group.name} role="group" aria-label={group.name}>
              <h3 className="review-pick-title">{group.name}</h3>
              <div className="project-field project-link-options">
                {group.actions.map((action) => (
                  <label key={action.id} className="project-choice">
                    <input
                      type="checkbox"
                      checked={picked.has(action.id)}
                      onChange={(event) => {
                        toggle(action, event.target.checked);
                      }}
                    />
                    <span>
                      {action.title}{" "}
                      <span className="project-link-term">
                        {action.project_title ?? copy.noProject}
                        {action.done && ` · ${copy.done}`}
                      </span>
                    </span>
                  </label>
                ))}
              </div>
            </div>
          ))}
          {!loaded && !failed && <Skeleton label={copy.loading} />}
          {failed && (
            <>
              <p role="alert">{copy.loadError}</p>
              <button
                type="button"
                className="project-cancel"
                onClick={() => {
                  // El botón se va mientras carga: el foco pasa a la búsqueda.
                  searchRef.current?.focus();
                  void board.refetch();
                  void projects.refetch();
                }}
              >
                {strings.errors.retry}
              </button>
            </>
          )}
          {/* Siempre montada: una región que aparece ya llena no se anuncia. */}
          <div role="status">
            {needle !== "" && loaded && groups.length === 0 && <p>{copy.noMatches}</p>}
            {needle === "" && loaded && others.length === 0 && <p>{copy.noOthers}</p>}
          </div>
        </div>
        <div className="project-link-foot">
          <p className="project-hint">{copy.draftHint}</p>
          <div className="review-pick-foot">
            <p role="status">{copy.selected(picked.size)}</p>
            <div className="project-link-confirm">
              <button type="button" className="project-cancel" onClick={onClose}>
                {strings.projects.cancel}
              </button>
              <button type="submit" className="project-save">
                {copy.ready}
              </button>
            </div>
          </div>
        </div>
      </form>
    </dialog>
  );
}
