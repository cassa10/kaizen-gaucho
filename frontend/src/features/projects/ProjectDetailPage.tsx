import { useEffect, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { ProjectsHeading } from "./ProjectsHeading";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Skeleton } from "../../shared/ui/Skeleton";
import { useMe } from "../auth/queries";
import { formatInstantDay } from "../inbox/time";
import { ContextBadge } from "../../shared/ui/ContextBadge";
import { useContexts } from "../inbox/queries";
import { ProjectLinkSection } from "./ProjectLinkSection";
import { ProjectProgress } from "./ProjectProgress";
import { useSegments } from "../kanban/queries";
import { useNotes } from "../learning/noteQueries";
import { PlacedNotes } from "../learning/PlacedNotes";
import { CloseProjectDialog } from "./CloseProjectDialog";
import { DeleteProjectDialog } from "./DeleteProjectDialog";
import { EditProjectDialog } from "./EditProjectDialog";
import { NewActionForm } from "./NewActionForm";
import { PostponeSection } from "./PostponeSection";
import {
  OpenActionsError,
  isProjectGone,
  useCompleteNextAction,
  useProject,
  useUpdateProjectStatus,
  type ProjectStatus,
} from "./queries";
import "./ProjectsPage.css";
import workshop from "./workshop.webp";
import "./ProjectDetailPage.css";
import { OPTIONAL } from "../../state/optionalQuery";

type NextAction = components["schemas"]["NextAction"];

// Activo, En Pausa y Bolsa son organizativos; completed y archived cierran el proyecto (RN-31).
const STATUSES: ProjectStatus[] = ["active", "paused", "future", "completed", "archived"];

interface PendingClose {
  status: ProjectStatus;
  openActions: number;
}

/** Detalle de un proyecto: estado, acciones y alta de acciones. */
export function ProjectDetailPage() {
  const { id = "" } = useParams();
  const project = useProject(id);
  const segments = useSegments(OPTIONAL);
  const contexts = useContexts(OPTIONAL);
  const zone = useMe(OPTIONAL).data?.timezone;
  const [choosingClose, setChoosingClose] = useState(false);
  const navigate = useNavigate();
  const [editing, setEditing] = useState(false);
  const [removing, setRemoving] = useState(false);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const editRef = useRef<HTMLButtonElement>(null);
  const removeRef = useRef<HTMLButtonElement>(null);
  const changeStatus = useUpdateProjectStatus(id);
  const completeAction = useCompleteNextAction();
  const showError = useErrorDialog();
  const statusRef = useRef<HTMLSelectElement>(null);
  const addRef = useRef<HTMLButtonElement>(null);
  const [adding, setAdding] = useState(false);
  const allNotes = useNotes(OPTIONAL).data?.notes ?? [];
  const notes = allNotes.filter((note) => note.place.type === "project" && note.place.id === id);
  // Cierre que espera confirmación: lo abren las notas del proyecto o el 409 del PATCH, con el conteo del servidor.
  const [closing, setClosing] = useState<PendingClose | null>(null);
  // Un 404 al refrescar deja los datos viejos en caché: el proyecto ya no existe, así que no se muestran.
  const detail = isProjectGone(project.error) ? undefined : project.data;
  const segmentName = segments.data?.find((segment) => segment.id === detail?.segment_id)?.name;
  const pendingActions = detail?.actions.filter((action) => !action.done && !action.someday) ?? [];
  const doneActions = detail?.actions.filter((action) => action.done) ?? [];
  // El 409 no cuenta como fallo: lo resuelve el diálogo.
  const statusError = changeStatus.error instanceof OpenActionsError ? null : changeStatus.error;

  // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
  function failedStatus(run: () => Promise<unknown>) {
    run().catch((error: unknown) => {
      showError(error, { title: strings.projectDetail.statusErrorTitle, retry: run });
    });
  }

  // Sin close_open_actions, el servidor responde 409 solo al cerrar con acciones abiertas.
  function changeTo(status: ProjectStatus) {
    setChoosingClose(false);
    // Con notas se pregunta antes de mandar nada (RN-72). El servidor cuenta todas las no hechas, también Algún día.
    if ((status === "completed" || status === "archived") && notes.length > 0) {
      const openActions = detail?.actions.filter((action) => !action.done).length ?? 0;
      setClosing({ status, openActions });
      return;
    }
    failedStatus(() =>
      changeStatus.mutateAsync({ status, close_open_actions: false }).catch((failure: unknown) => {
        if (!(failure instanceof OpenActionsError)) throw failure;
        setClosing({ status, openActions: failure.openActions });
      }),
    );
  }

  // La fila se desmonta al pasar a Hechas: el foco va a la siguiente pendiente, o al título de la sección.
  const focusRef = useRef<{ from: string; next: string | undefined } | null>(null);
  const pendingTitleRef = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    const target = focusRef.current;
    if (!target || pendingActions.some((action) => action.id === target.from)) return;
    focusRef.current = null;
    const next = target.next && document.getElementById(`action-${target.next}`);
    (next || pendingTitleRef.current)?.focus();
  });

  function complete(id: string) {
    const at = pendingActions.findIndex((action) => action.id === id);
    focusRef.current = { from: id, next: pendingActions.at(at + 1)?.id };
    const run = () => completeAction.mutateAsync(id);
    run().catch((error: unknown) => {
      showError(error, { title: strings.projectDetail.completeErrorTitle, retry: run });
    });
  }

  // El aviso de TanStack llega en un turno posterior: la casilla se guarda también en el handler.
  function isCompleting(id: string) {
    return completeAction.isPending && completeAction.variables === id;
  }

  function renderActionRow(action: NextAction) {
    const context = contexts.data?.find((item) => item.id === action.context_id);
    const segment = segments.data?.find((item) => item.id === action.segment_id)?.name;
    return (
      <li key={action.id} className="projects-row project-action-row">
        {action.done ? (
          <label className="project-action">
            <input type="checkbox" checked disabled />
            {action.title}
          </label>
        ) : (
          <label className="project-action">
            <input
              id={`action-${action.id}`}
              type="checkbox"
              checked={false}
              disabled={isCompleting(action.id)}
              onChange={() => {
                if (!isCompleting(action.id)) complete(action.id);
              }}
            />
            {action.title}
          </label>
        )}
        {context && <ContextBadge name={context.name} color={context.color} />}
        {!action.done && (
          <details className="project-action-info">
            <summary aria-label={strings.projectDetail.info(action.title)}>
              <Icon name="next" />
            </summary>
            <div>
              {segment && <p>{strings.projectDetail.segment(segment)}</p>}
              <p>
                {action.is_reminder ? strings.projectDetail.reminder : strings.projectDetail.action}
              </p>
              {action.action_date && zone && (
                <p>{strings.projectDetail.planned(formatInstantDay(action.action_date, zone))}</p>
              )}
            </div>
          </details>
        )}
      </li>
    );
  }

  return (
    <div className="projects project-detail">
      <ProjectsHeading />
      <Link to="/proyectos" className="project-back">
        {strings.projectDetail.back}
      </Link>
      {project.isPending && <Skeleton label={strings.projectDetail.loading} rows={4} />}
      {!detail && isProjectGone(project.error) && (
        <p role="alert" className="projects-error">
          {strings.projectDetail.notFound}
        </p>
      )}
      {detail && (
        <>
          <div className="project-layout">
            <div className="project-content">
              <header className="project-header">
                <div className="project-title-row">
                  <h1 ref={headingRef} tabIndex={-1} className="projects-title">
                    {detail.title}
                  </h1>
                  <div className="project-title-actions">
                    <button
                      ref={editRef}
                      type="button"
                      className="project-icon-button"
                      aria-label={strings.projectDetail.edit}
                      onClick={() => {
                        setEditing(true);
                      }}
                    >
                      <Icon name="pencil" />
                    </button>
                    <button
                      ref={removeRef}
                      type="button"
                      className="project-icon-button destructive"
                      aria-label={strings.projectDetail.remove}
                      onClick={() => {
                        setRemoving(true);
                      }}
                    >
                      <Icon name="trash" />
                    </button>
                  </div>
                </div>
                {detail.description && <p className="project-description">{detail.description}</p>}
                <div className="project-status">
                  {segmentName && <span>{segmentName}</span>}
                  <select
                    aria-label={strings.projects.statusLabel}
                    ref={statusRef}
                    value={detail.status}
                    disabled={changeStatus.isPending}
                    onChange={(event) => {
                      changeTo(event.target.value as ProjectStatus);
                    }}
                  >
                    {/* RN-46: un proyecto En Pausa no vuelve a Activo a mano; se reactiva al crearle una acción. */}
                    {STATUSES.filter(
                      (status) => status !== "active" || detail.status !== "paused",
                    ).map((status) => (
                      <option key={status} value={status}>
                        {strings.projects.status[status]}
                      </option>
                    ))}
                  </select>
                  <ActionError
                    error={statusError}
                    text={() => strings.projectDetail.statusError}
                    className="projects-error"
                  />
                </div>
              </header>
              <ProjectLinkSection project={detail} />
              <ProjectProgress project={detail} detail />
              <img className="project-workshop" alt="" src={workshop} />
              {/* El botón queda montado: al cerrar el formulario el foco vuelve acá. */}
              <button
                ref={addRef}
                type="button"
                className="projects-new project-add"
                onClick={() => {
                  setAdding(true);
                }}
              >
                {strings.projectDetail.addAction}
              </button>
              {adding && (
                <NewActionForm
                  projectId={id}
                  returnFocusTo={addRef}
                  onClose={() => {
                    setAdding(false);
                  }}
                />
              )}

              <section className="project-section">
                <h2 ref={pendingTitleRef} tabIndex={-1} className="project-section-title">
                  {strings.projectDetail.pending}
                </h2>
                {pendingActions.length === 0 ? (
                  <p className="projects-empty">{strings.projectDetail.noPending}</p>
                ) : (
                  <ul className="projects-list">{pendingActions.map(renderActionRow)}</ul>
                )}
              </section>
              <section className="project-section">
                <details>
                  <summary className="project-section-title">
                    {strings.projectDetail.done} ({doneActions.length})
                  </summary>
                  {doneActions.length === 0 ? (
                    <p className="projects-empty">{strings.projectDetail.noDone}</p>
                  ) : (
                    <ul className="projects-list">{doneActions.map(renderActionRow)}</ul>
                  )}
                </details>
              </section>
              <PlacedNotes type="project" id={detail.id} heading={headingRef} />
              <ActionError
                error={completeAction.error}
                text={() => strings.projectDetail.completeError}
                className="projects-error"
              />
            </div>
            <aside className="project-side">
              <PostponeSection detail={detail} />
              {detail.status !== "completed" && detail.status !== "archived" && (
                <>
                  <button
                    type="button"
                    className="projects-new project-close"
                    disabled={changeStatus.isPending}
                    aria-expanded={choosingClose}
                    onClick={() => {
                      setChoosingClose(!choosingClose);
                    }}
                  >
                    <Icon name="check" />
                    {strings.projectDetail.closeDialog.title}
                  </button>
                  {choosingClose && (
                    <div className="project-dialog-actions">
                      <button
                        type="button"
                        className="project-save"
                        disabled={changeStatus.isPending}
                        onClick={() => {
                          changeTo("completed");
                        }}
                      >
                        {strings.projectDetail.complete}
                      </button>
                      <button
                        type="button"
                        className="project-cancel"
                        disabled={changeStatus.isPending}
                        onClick={() => {
                          changeTo("archived");
                        }}
                      >
                        {strings.projectDetail.archive}
                      </button>
                    </div>
                  )}
                </>
              )}
            </aside>
          </div>
          {closing && (
            <CloseProjectDialog
              projectId={id}
              status={closing.status}
              openActions={closing.openActions}
              notes={notes}
              returnFocusTo={statusRef}
              onClose={() => {
                setClosing(null);
              }}
            />
          )}
          {editing && (
            <EditProjectDialog
              project={detail}
              returnFocusTo={editRef}
              onClose={() => {
                setEditing(false);
              }}
            />
          )}
          {removing && (
            <DeleteProjectDialog
              project={detail}
              returnFocusTo={removeRef}
              onDeleted={() => {
                void navigate("/proyectos", { replace: true, state: { focusHeading: true } });
              }}
              onClose={() => {
                setRemoving(false);
              }}
            />
          )}
        </>
      )}
    </div>
  );
}
