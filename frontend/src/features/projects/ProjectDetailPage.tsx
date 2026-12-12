import { useEffect, useId, useRef, useState } from "react";
import { Link, useParams } from "react-router";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { useSegments } from "../kanban/queries";
import { CloseProjectDialog } from "./CloseProjectDialog";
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
import "./ProjectDetailPage.css";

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
  const segments = useSegments();
  const changeStatus = useUpdateProjectStatus(id);
  const completeAction = useCompleteNextAction();
  const statusId = useId();
  const statusRef = useRef<HTMLSelectElement>(null);
  const addRef = useRef<HTMLButtonElement>(null);
  const [adding, setAdding] = useState(false);
  // Cierre que espera confirmación: lo abre el 409 del PATCH, con el conteo que manda el servidor.
  const [closing, setClosing] = useState<PendingClose | null>(null);
  const detail = project.data;
  const segmentName = segments.data?.find((segment) => segment.id === detail?.segment_id)?.name;
  const pendingActions = detail?.actions.filter((action) => !action.done && !action.someday) ?? [];
  const doneActions = detail?.actions.filter((action) => action.done) ?? [];
  // El 409 no cuenta como fallo: lo resuelve el diálogo.
  const statusFailed =
    changeStatus.error !== null && !(changeStatus.error instanceof OpenActionsError);

  // Sin close_open_actions, el servidor responde 409 solo al cerrar con acciones abiertas.
  function changeTo(status: ProjectStatus) {
    changeStatus.mutate(
      { status, close_open_actions: false },
      {
        onError: (failure) => {
          if (failure instanceof OpenActionsError) {
            setClosing({ status, openActions: failure.openActions });
          }
        },
      },
    );
  }

  function confirmClose(status: ProjectStatus) {
    changeStatus.mutate(
      { status, close_open_actions: true },
      {
        onSettled: () => {
          setClosing(null);
        },
      },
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
    completeAction.mutate(id);
  }

  // El aviso de TanStack llega en un turno posterior: la casilla se guarda también en el handler.
  function isCompleting(id: string) {
    return completeAction.isPending && completeAction.variables === id;
  }

  function renderActionRow(action: NextAction) {
    return (
      <li key={action.id} className="projects-row">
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
      </li>
    );
  }

  return (
    <div className="projects project-detail">
      <Link to="/proyectos" className="project-back">
        {strings.projectDetail.back}
      </Link>
      {project.isPending && <p role="status">{strings.projectDetail.loading}</p>}
      {!detail && project.isError && (
        <p role="alert" className="projects-error">
          {isProjectGone(project.error)
            ? strings.projectDetail.notFound
            : strings.projectDetail.loadError}
        </p>
      )}
      {detail && (
        <>
          <h1 className="projects-title">{detail.title}</h1>
          <div className="project-meta">
            {segmentName && <p>{strings.projectDetail.segment(segmentName)}</p>}
            <p>{strings.projectDetail.progress(detail.actions_done, detail.actions_total)}</p>
          </div>
          <div className="project-field project-status">
            <label htmlFor={statusId}>{strings.projects.statusLabel}</label>
            <select
              id={statusId}
              ref={statusRef}
              value={detail.status}
              disabled={changeStatus.isPending}
              onChange={(event) => {
                changeTo(event.target.value as ProjectStatus);
              }}
            >
              {/* RN-46: un proyecto En Pausa no vuelve a Activo a mano; se reactiva al crearle una acción. */}
              {STATUSES.filter((status) => status !== "active" || detail.status !== "paused").map(
                (status) => (
                  <option key={status} value={status}>
                    {strings.projects.status[status]}
                  </option>
                ),
              )}
            </select>
            {statusFailed && (
              <p role="alert" className="projects-error">
                {strings.projectDetail.statusError}
              </p>
            )}
          </div>
          <PostponeSection detail={detail} />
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
            <h2 className="project-section-title">{strings.projectDetail.done}</h2>
            {doneActions.length === 0 ? (
              <p className="projects-empty">{strings.projectDetail.noDone}</p>
            ) : (
              <ul className="projects-list">{doneActions.map(renderActionRow)}</ul>
            )}
          </section>
          {completeAction.isError && (
            <p role="alert" className="projects-error">
              {strings.projectDetail.completeError}
            </p>
          )}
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
          {closing && (
            <CloseProjectDialog
              openActions={closing.openActions}
              pending={changeStatus.isPending}
              returnFocusTo={statusRef}
              onConfirm={() => {
                confirmClose(closing.status);
              }}
              onClose={() => {
                setClosing(null);
              }}
            />
          )}
        </>
      )}
    </div>
  );
}
