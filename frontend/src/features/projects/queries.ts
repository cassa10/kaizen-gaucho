import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import type { Creation } from "../../api/creation";
import { api } from "../../api/client";
import { read, refreshAfterWrite } from "../../state/read";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { HttpError } from "../inbox/queries";
import {
  FILTERS_KEY,
  KANBAN_KEY,
  NOTES_KEY,
  PROJECTS_KEY,
  SEGMENTS_KEY,
  SOMEDAY_KEY,
  TODAY_KEY,
  WEEKLY_REVIEWS_KEY,
  problemError,
  type KanbanFilters,
} from "../kanban/queries";
import { RESOURCES_KEY } from "../learning/resourceQueries";
import { AREAS_KEY } from "../planning/areaQueries";
import { GOALS_KEY } from "../planning/goalQueries";
import { REMINDERS_KEY } from "../reminders/queries";
import type { OptionalQuery } from "../../state/optionalQuery";
import { retryLoad, throwUnlessNotFound } from "../../state/queryClient";

export type Project = components["schemas"]["Project"];
export type ProjectStatus = components["schemas"]["ProjectStatus"];
export type CreateProjectBody = components["schemas"]["CreateProjectRequest"];
export type CreateNextActionBody = components["schemas"]["CreateNextActionRequest"];
export type PostponeProjectBody = components["schemas"]["PostponeProjectRequest"];
export type LinkProjectBody = components["schemas"]["ProjectLinkRequest"];
type UpdateProjectBody = components["schemas"]["UpdateProjectRequest"];
type EditProjectBody = components["schemas"]["EditProjectRequest"];
type OpenActionsProblem = components["schemas"]["OpenActionsProblem"];

const SEGMENT_NOT_FOUND_CODE = "segment-not-found";
const NO_TARGET_DATE_CODE = "no-target-date";
const PROJECT_NOT_FOUND_CODE = "project-not-found";

/** Proyectos de un estado. La clave cuelga de ["projects"]: crear uno refresca todas las vistas. */
export function useProjectsByStatus(status: ProjectStatus, options: OptionalQuery = {}) {
  return useQuery({
    ...options,
    queryKey: [...PROJECTS_KEY, status],
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/projects", {
        signal,
        params: { query: { status } },
      });
      if (!data) throw new HttpError(response.status);
      return data.projects;
    }),
  });
}

// RN-43: hay próxima acción si quedan pendientes; las delegadas no hechas cuentan y las de Algún día no.
export function hasNextAction({ actions_done, actions_total, actions_someday }: Project): boolean {
  return actions_done + actions_someday < actions_total;
}

export function isSegmentGone(error: unknown): boolean {
  return error instanceof HttpError && error.code === SEGMENT_NOT_FOUND_CODE;
}

/** onCreated vive en el onSuccess del hook y no en mutate(): corre aunque el diálogo ya se haya cerrado. */
export function useCreateProject(onCreated: (body: CreateProjectBody) => void) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (request: Creation<CreateProjectBody>) => {
      const { data, error, response } = await api.POST("/projects", request);
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // "all": la pestaña de destino ya no tiene observador, y se refresca antes de pasar a ella.
    onSuccess: async (_project, { body }) => {
      await queryClient.invalidateQueries({ queryKey: PROJECTS_KEY, refetchType: "all" });
      onCreated(body);
    },
    // Un 404 significa que la lista de segmentos que se ve está vieja.
    onError: (error) => {
      if (isSegmentGone(error)) return queryClient.invalidateQueries({ queryKey: SEGMENTS_KEY });
    },
  });
}

const FUTURE_KEY = [...PROJECTS_KEY, "future"];

/** Ordena la Bolsa. La lista cambia antes de que responda el servidor; si falla, vuelve al orden anterior. */
export function useReorderFutureProjects() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (ids: string[]) => {
      // 204 no trae cuerpo: el éxito se ve por el status, no por data.
      const { error, response } = await api.PUT("/projects/future-order", { body: { ids } });
      if (!response.ok) throw problemError(response.status, error);
    },
    onMutate: async (ids) => {
      // Un refresco en vuelo pisaría el orden nuevo con el viejo.
      await queryClient.cancelQueries({ queryKey: FUTURE_KEY });
      const previous = queryClient.getQueryData<Project[]>(FUTURE_KEY);
      queryClient.setQueryData<Project[]>(
        FUTURE_KEY,
        (list) => list && ids.flatMap((id) => list.find((project) => project.id === id) ?? []),
      );
      return { previous };
    },
    onError: (_error, _ids, context) => {
      queryClient.setQueryData(FUTURE_KEY, context?.previous);
    },
    // También tras un error: un 422 significa que la Bolsa que se ve está vieja.
    // Sin esperar el refresco: devolver la promesa demoraría el error (y sus reintentos) hasta que termine.
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: FUTURE_KEY });
    },
  });
}

/** Aviso de un orden que no se pudo guardar. Un 422 dice que la Bolsa cambió: otra pestaña la tocó. */
export function reorderFailure(error: unknown): string {
  return error instanceof HttpError && error.status === 422
    ? strings.projects.errors.reorderStale
    : strings.projects.errors.reorder;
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

/** Aviso de una edición que no se pudo guardar. Un 422 trae el motivo del servidor (por ejemplo, un NUL). */
export function projectEditFailure(error: unknown): string {
  if (error instanceof HttpError && error.status === 422) {
    return error.reason === undefined
      ? strings.projects.errors.invalid
      : strings.projectDetail.editUnprocessable(error.reason);
  }
  return strings.projectDetail.editError;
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
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/projects/{id}", {
        signal,
        params: { path: { id } },
      });
      if (!data) throw new HttpError(response.status);
      return data;
    }),
    // Un 404 lo maneja la pantalla (el proyecto ya no existe): no sube a ErrorView ni se reintenta, el aviso tiene que llegar sin esperar.
    throwOnError: throwUnlessNotFound,
    retry: retryLoad,
  });
}

/** Cambia acciones (marcar, agregar, cerrar o pasar a Algún día): el progreso del proyecto (detalle y listado), el tablero, Para hoy, los recordatorios (completarlos usa este mismo hook), Algún día y las metas semanales. */
function invalidateActions(queryClient: QueryClient) {
  return Promise.all([
    queryClient.invalidateQueries({ queryKey: PROJECTS_KEY }),
    queryClient.invalidateQueries({ queryKey: KANBAN_KEY }),
    queryClient.invalidateQueries({ queryKey: TODAY_KEY }),
    queryClient.invalidateQueries({ queryKey: REMINDERS_KEY }),
    queryClient.invalidateQueries({ queryKey: SOMEDAY_KEY }),
    queryClient.invalidateQueries({ queryKey: WEEKLY_REVIEWS_KEY }),
  ]);
}

/** Manda una acción a Algún día/Tal vez o la reactiva (RN-45): solo cambia la marca. */
export function useSetSomeday() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, someday }: { id: string; someday: boolean }) => {
      // 204 no trae cuerpo: el éxito se ve por el status, no por data.
      const { error, response } = await api.PATCH("/next-actions/{id}", {
        params: { path: { id } },
        body: { someday },
      });
      if (!response.ok) throw new HttpError(response.status, error?.type, error?.code);
    },
    // También tras un error: se vuelve a pedir todo para ver el estado real.
    onSettled: (_, error) => refreshAfterWrite(error, invalidateActions(queryClient)),
  });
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
    // Tras cualquier resultado. Un cierre con acciones abiertas las pasa a hechas (cambia el tablero), y cerrar o reactivar cambia `pending` en las notas.
    onSettled: (_, error) =>
      refreshAfterWrite(
        error,
        Promise.all([
          invalidateActions(queryClient),
          queryClient.invalidateQueries({ queryKey: NOTES_KEY }),
          // Un 422 en notes puede ser un área o un recurso que ya no existe: las listas que se ven están viejas.
          ...(error instanceof HttpError && error.fields.notes !== undefined
            ? [AREAS_KEY, RESOURCES_KEY].map((queryKey) =>
                queryClient.invalidateQueries({ queryKey }),
              )
            : []),
        ]),
      ),
  });
}

/** Cambia el título y la descripción (RN-67), en cualquier estado. La respuesta no trae las acciones: se vuelve a pedir lo que muestra el proyecto. */
export function useEditProject(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: EditProjectBody) => {
      const { data, error, response } = await api.PUT("/projects/{id}", {
        params: { path: { id } },
        body,
      });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // También tras un error: un 404 significa que el proyecto que se ve está viejo. Las notas muestran su título.
    onSettled: (_, error) =>
      refreshAfterWrite(
        error,
        Promise.all([
          invalidateActions(queryClient),
          queryClient.invalidateQueries({ queryKey: NOTES_KEY }),
        ]),
      ),
  });
}

/** Borra el proyecto (RN-67): sus acciones quedan sin proyecto y se pierde su historial de postergaciones. Un 404 es que otra pestaña ya lo borró: cuenta como borrado. */
export function useDeleteProject(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      // 204 no trae cuerpo: el éxito se ve por el status, no por data.
      const { error, response } = await api.DELETE("/projects/{id}", {
        params: { path: { id } },
      });
      const gone = response.status === 404 && error?.code === PROJECT_NOT_FOUND_CODE;
      if (!response.ok && !gone) throw problemError(response.status, error);
    },
    onSuccess: () => {
      // El detalle sale antes de refrescar: si siguiera en caché, el refresco lo volvería a pedir y mostraría un 404.
      queryClient.removeQueries({ queryKey: [...PROJECTS_KEY, "detail", id], exact: true });
      // El servidor saca el proyecto del filtro guardado: la caché se corrige antes de que el tablero lo lea, así no filtra por él ni se escribe el id de vuelta.
      queryClient.setQueryData<KanbanFilters>(FILTERS_KEY, (saved) =>
        saved?.project_id === id ? { ...saved, project_id: null } : saved,
      );
    },
    // También tras un error. "all" en los proyectos: el listado de destino no tiene observador y se pide antes de mostrarlo (como en useCreateProject).
    onSettled: (_, error) =>
      refreshAfterWrite(
        error,
        Promise.all([
          queryClient.invalidateQueries({ queryKey: PROJECTS_KEY, refetchType: "all" }),
          invalidateActions(queryClient),
          queryClient.invalidateQueries({ queryKey: NOTES_KEY }),
        ]),
      ),
  });
}

/** Pospone la fecha objetivo (RN-47). La fecha y el historial salen del detalle: se vuelve a pedir, y el listado lleva target_date. */
export function usePostponeProject(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: PostponeProjectBody) => {
      const { data, error, response } = await api.POST("/projects/{id}/postponements", {
        params: { path: { id } },
        body,
      });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // También tras un error: un 409 o un 404 significan que el proyecto que se ve está viejo.
    onSettled: (_, error) =>
      refreshAfterWrite(error, queryClient.invalidateQueries({ queryKey: PROJECTS_KEY })),
  });
}

/** Aviso de una postergación que no se pudo guardar. Los motivos de un 422 van junto a su campo (error.fields). */
export function postponeFailure(error: unknown): string {
  return error instanceof HttpError && error.code === NO_TARGET_DATE_CODE
    ? strings.projectDetail.postpone.noTargetDate
    : strings.projectDetail.postpone.error;
}

/** Vincula el proyecto a varias áreas y objetivos, o quita el vínculo con listas vacías (RN-57). */
export function useLinkProject(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: LinkProjectBody) => {
      const { data, error, response } = await api.PUT("/projects/{id}/link", {
        params: { path: { id } },
        body,
      });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // También tras un error: un 404 significa que el proyecto que se ve está viejo.
    onSettled: (_, error) => {
      // Un 422 de estos campos es un área u objetivo borrado en otro lado: se recargan las listas para que su casilla desaparezca.
      if (error instanceof HttpError && (error.fields.area_ids || error.fields.goal_ids)) {
        for (const queryKey of [AREAS_KEY, GOALS_KEY]) {
          void queryClient.invalidateQueries({ queryKey });
        }
      }
      return refreshAfterWrite(error, queryClient.invalidateQueries({ queryKey: PROJECTS_KEY }));
    },
  });
}

export function useCreateNextAction() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (request: Creation<CreateNextActionBody>) => {
      const { data, error, response } = await api.POST("/next-actions", request);
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSettled: (_, error) => refreshAfterWrite(error, invalidateActions(queryClient)),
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
    onSettled: (_, error) => refreshAfterWrite(error, invalidateActions(queryClient)),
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
