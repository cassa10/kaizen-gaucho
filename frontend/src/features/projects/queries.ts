import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { HttpError } from "../inbox/queries";
import { KANBAN_KEY, PROJECTS_KEY, SEGMENTS_KEY, TODAY_KEY, problemError } from "../kanban/queries";
import { REMINDERS_KEY } from "../reminders/queries";

export type Project = components["schemas"]["Project"];
export type ProjectStatus = components["schemas"]["ProjectStatus"];
export type CreateProjectBody = components["schemas"]["CreateProjectRequest"];
export type CreateNextActionBody = components["schemas"]["CreateNextActionRequest"];
type UpdateProjectBody = components["schemas"]["UpdateProjectRequest"];
type OpenActionsProblem = components["schemas"]["OpenActionsProblem"];

const SEGMENT_NOT_FOUND_CODE = "segment-not-found";

/** Proyectos de un estado. La clave cuelga de ["projects"]: crear uno refresca todas las vistas. */
export function useProjectsByStatus(status: ProjectStatus) {
  return useQuery({
    queryKey: [...PROJECTS_KEY, status],
    queryFn: async () => {
      const { data, response } = await api.GET("/projects", { params: { query: { status } } });
      if (!data) throw new HttpError(response.status);
      return data.projects;
    },
  });
}

export function isSegmentGone(error: unknown): boolean {
  return error instanceof HttpError && error.code === SEGMENT_NOT_FOUND_CODE;
}

/** onCreated vive en el onSuccess del hook y no en mutate(): corre aunque el diálogo ya se haya cerrado. */
export function useCreateProject(onCreated: (body: CreateProjectBody) => void) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: CreateProjectBody) => {
      const { data, error, response } = await api.POST("/projects", { body });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // "all": la pestaña de destino ya no tiene observador, y se refresca antes de pasar a ella.
    onSuccess: async (_project, body) => {
      await queryClient.invalidateQueries({ queryKey: PROJECTS_KEY, refetchType: "all" });
      onCreated(body);
    },
    // Un 404 significa que la lista de segmentos que se ve está vieja.
    onError: (error) => {
      if (isSegmentGone(error)) return queryClient.invalidateQueries({ queryKey: SEGMENTS_KEY });
    },
  });
}

/** Aviso de un proyecto que no se pudo crear: segmento borrado y 422 con motivo tienen su propio texto. */
export function projectFailure(error: unknown): string {
  if (error instanceof HttpError) {
    if (error.code === SEGMENT_NOT_FOUND_CODE) return strings.projects.errors.segmentGone;
    if (error.status === 422) {
      return error.reason === undefined
        ? strings.projects.errors.invalid
        : strings.projects.errors.unprocessable(error.reason);
    }
  }
  return strings.projects.errors.save;
}

/** El cierre con acciones abiertas pide confirmación: el 409 trae el conteo que manda el servidor (RN-31). */
export class OpenActionsError extends HttpError {
  readonly openActions: number;

  constructor(problem: OpenActionsProblem) {
    super(409, problem.type, problem.code);
    this.openActions = problem.open_actions;
  }
}

/** El proyecto no existe o es de otro usuario (RN-19). */
export function isProjectGone(error: unknown): boolean {
  return error instanceof HttpError && error.status === 404;
}

/** Proyecto con sus acciones. Su clave cuelga de PROJECTS_KEY: invalidar la lista también lo refresca. */
export function useProject(id: string) {
  return useQuery({
    queryKey: [...PROJECTS_KEY, "detail", id],
    queryFn: async () => {
      const { data, response } = await api.GET("/projects/{id}", { params: { path: { id } } });
      if (!data) throw new HttpError(response.status);
      return data;
    },
    // Un 404 no se reintenta: el proyecto no existe y el aviso tiene que llegar sin esperar.
    retry: (failureCount, error) => !isProjectGone(error) && failureCount < 3,
  });
}

/** Cambia acciones (marcar, agregar o cerrar): el progreso del proyecto (detalle y listado), el tablero, Para hoy y los recordatorios (completarlos usa este mismo hook). */
function invalidateActions(queryClient: QueryClient) {
  return Promise.all([
    queryClient.invalidateQueries({ queryKey: PROJECTS_KEY }),
    queryClient.invalidateQueries({ queryKey: KANBAN_KEY }),
    queryClient.invalidateQueries({ queryKey: TODAY_KEY }),
    queryClient.invalidateQueries({ queryKey: REMINDERS_KEY }),
  ]);
}

export function useUpdateProjectStatus(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: UpdateProjectBody) => {
      const { data, error, response } = await api.PATCH("/projects/{id}", {
        params: { path: { id } },
        body,
      });
      if (data) return data;
      // Un 409 no es un fallo: es la pregunta de confirmación del cierre.
      if (response.status === 409 && "open_actions" in error) {
        throw new OpenActionsError(error);
      }
      throw problemError(response.status, error);
    },
    // Tras cualquier resultado. Un cierre con acciones abiertas las pasa a hechas: cambia el tablero.
    onSettled: () => invalidateActions(queryClient),
  });
}

export function useCreateNextAction() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: CreateNextActionBody) => {
      const { data, error, response } = await api.POST("/next-actions", { body });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSettled: () => invalidateActions(queryClient),
  });
}

export function useCompleteNextAction() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => {
      const { data, error, response } = await api.POST("/next-actions/{id}/done", {
        params: { path: { id } },
      });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSettled: () => invalidateActions(queryClient),
  });
}

/** Aviso de una acción que no se pudo agregar. Un 422 trae el motivo del servidor. */
export function actionFailure(error: unknown): string {
  if (error instanceof HttpError && error.status === 422) {
    return error.reason === undefined
      ? strings.projectDetail.errors.invalidAction
      : strings.projectDetail.errors.unprocessable(error.reason);
  }
  return strings.projectDetail.errors.createAction;
}
