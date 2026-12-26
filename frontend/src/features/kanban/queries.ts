import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";
import type { Creation } from "../../api/creation";
import { api } from "../../api/client";
import { read, refreshAfterWrite } from "../../state/read";
import type { components } from "../../api/generated/schema";
import type { ContextColor } from "../../shared/lib/contextColors";
import { strings } from "../../shared/lib/i18n";
import { CONTEXTS_KEY, HttpError } from "../inbox/queries";
import { OPTIONAL, type OptionalQuery } from "../../state/optionalQuery";

export const KANBAN_KEY = ["kanban"];

/** Código del contexto de sistema Roca: el plan del día solo ofrece sus acciones. */
export const ROCK_CONTEXT_CODE = "rock";
export const FILTERS_KEY = ["kanban-filters"];
export const SEGMENTS_KEY = ["segments"];
export const PROJECTS_KEY = ["projects"];
// Junto a las otras claves: tablero y proyectos la invalidan sin importar features/today (sin ciclo de imports).
export const TODAY_KEY = ["today"];
export const SOMEDAY_KEY = ["someday"];
// Las metas semanales muestran sus tareas (RN-50): la invalida quien cambia una acción o un proyecto.
export const WEEKLY_REVIEWS_KEY = ["weekly-reviews"];
/** Acá y no en learning: la invalidan proyectos, áreas y recursos, y así no hay imports en círculo. */
export const NOTES_KEY = ["notes"];
type KanbanGroups = components["schemas"]["KanbanBoard"]["groups"];
export type KanbanFilters = components["schemas"]["KanbanFilters"];
type Problem = components["schemas"]["Problem"];
// Los 422 de validación llevan validation-error y el campo inválido va en errors[]. Otros 422 traen su propio code.
const VALIDATION_CODE = "validation-error";
const REMINDER_NOT_TODAYABLE_CODE = "reminder-not-todayable";
const PLAN_FULL_CODE = "plan-full";
const ACTION_NOT_PLANNABLE_CODE = "action-not-plannable";
const NOT_FOUND_CODE = "not-found";
const ALREADY_DONE_CODE = "already-done";

// openapi-fetch deja error en undefined si un 5xx llega sin cuerpo: por eso el tipo lo admite.
export function problemError(status: number, error: Problem | undefined): HttpError {
  const fields = Object.fromEntries(
    (error?.errors ?? []).map(({ field, message }) => [field, message]),
  );
  return new HttpError(status, error?.type, error?.code, error?.errors?.[0]?.message, fields);
}

/** Tablero con esos filtros. Sin filtros leídos todavía no se pide: no se sabe qué mostrar. */
export function useKanban(filters: KanbanFilters | undefined, options: OptionalQuery = {}) {
  return useQuery({
    ...options,
    queryKey: [
      ...KANBAN_KEY,
      filters?.segment_id ?? null,
      filters?.project_id ?? null,
      filters?.show_paused ?? false,
    ],
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/kanban", {
        signal,
        params: {
          query: {
            segment_id: filters?.segment_id ?? undefined,
            project_id: filters?.project_id ?? undefined,
            show_paused: filters?.show_paused,
          },
        },
      });
      if (!data) throw new HttpError(response.status);
      return data.groups;
    }),
    enabled: filters !== undefined,
    // Al cambiar un filtro, el tablero anterior queda hasta que llega el nuevo: no parpadea.
    placeholderData: keepPreviousData,
  });
}

/** Acciones abiertas en Algún día/Tal vez (RN-45), en el orden del servidor. */
export function useSomeday(options: OptionalQuery = {}) {
  return useQuery({
    ...options,
    queryKey: SOMEDAY_KEY,
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/someday", { signal });
      if (!data) throw new HttpError(response.status);
      return data.items;
    }),
  });
}

export function useKanbanFilters() {
  const projects = useProjects(OPTIONAL);
  const filters = useQuery({
    queryKey: FILTERS_KEY,
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/kanban/filters", { signal });
      if (!data) throw new HttpError(response.status);
      return data;
    }),
  });
  // RN-46: el tablero y los controles descartan el proyecto pausado aunque falle el PUT.
  const saved = filters.data;
  const selected = projects.data?.find((project) => project.id === saved?.project_id);
  const pausedId = selected?.status === "paused" ? selected.id : null;
  const clearId = saved?.show_paused ? null : pausedId;
  return {
    data: saved && clearId ? { ...saved, project_id: null } : saved,
    isError: filters.isError,
    projects: projects.data,
    pausedId,
    clearId,
  };
}

export function useSaveKanbanFilters() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (filters: KanbanFilters) => {
      const { data, error, response } = await api.PUT("/kanban/filters", { body: filters });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // La clave del tablero lleva los filtros: al guardarlos, el tablero se vuelve a pedir solo.
    onSuccess: (saved) => {
      queryClient.setQueryData(FILTERS_KEY, saved);
    },
  });
}

export function useSegments(options: OptionalQuery & { enabled?: boolean } = {}) {
  return useQuery({
    ...options,
    queryKey: SEGMENTS_KEY,
    staleTime: 30_000,
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/segments", { signal });
      if (!data) throw new HttpError(response.status);
      return data.segments;
    }),
  });
}

export function useProjects(options: OptionalQuery = {}) {
  return useQuery({
    ...options,
    queryKey: PROJECTS_KEY,
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/projects", { signal });
      if (!data) throw new HttpError(response.status);
      return data.projects;
    }),
  });
}

export function useCreateContext() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (request: Creation<{ name: string; color: ContextColor }>) => {
      const { data, error, response } = await api.POST("/contexts", request);
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: CONTEXTS_KEY }),
        queryClient.invalidateQueries({ queryKey: KANBAN_KEY }),
      ]);
    },
  });
}

export function useBatchDone() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (ids: string[]) => {
      const { data, error, response } = await api.POST("/next-actions/batch-done", {
        body: { ids },
      });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // También tras un error: el tablero y Para hoy se vuelven a pedir para no ofrecer acciones ya hechas.
    onSettled: (_, error) =>
      refreshAfterWrite(
        error,
        Promise.all([
          queryClient.invalidateQueries({ queryKey: KANBAN_KEY }),
          queryClient.invalidateQueries({ queryKey: TODAY_KEY }),
          queryClient.invalidateQueries({ queryKey: WEEKLY_REVIEWS_KEY }),
        ]),
      ),
  });
}

export function useMoveNextAction() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      contextId,
      delegatedTo,
      followUpDate,
    }: {
      id: string;
      contextId: string;
      delegatedTo?: string;
      followUpDate?: string;
    }) => {
      // 204 no trae cuerpo: el éxito se ve por el status, no por data.
      const { error, response } = await api.PATCH("/next-actions/{id}", {
        params: { path: { id } },
        body: { context_id: contextId, delegated_to: delegatedTo, follow_up_date: followUpDate },
      });
      if (!response.ok) throw new HttpError(response.status, error?.type, error?.code);
    },
    // También tras un error: el tablero y Para hoy se vuelven a pedir para ver dónde quedó la acción.
    onSettled: (_, error) =>
      refreshAfterWrite(
        error,
        Promise.all([
          queryClient.invalidateQueries({ queryKey: KANBAN_KEY }),
          queryClient.invalidateQueries({ queryKey: TODAY_KEY }),
        ]),
      ),
  });
}

/** Si la acción está en esa columna de un tablero activo. Tras un movimiento el hook ya refrescó el tablero. */
export function isInColumn(queryClient: QueryClient, actionId: string, contextId: string): boolean {
  // Hay un tablero por combinación de filtros: los inactivos pueden estar viejos, no se miran.
  return queryClient
    .getQueryCache()
    .findAll({ queryKey: KANBAN_KEY, type: "active" })
    .some(({ queryKey }) => {
      const groups = queryClient.getQueryData<KanbanGroups>(queryKey) ?? [];
      return groups.some(
        (group) =>
          group.context.id === contextId && group.actions.some((action) => action.id === actionId),
      );
    });
}

/** Aviso de un movimiento fallido. Decide por body.code: 409 y 404 tienen texto propio. */
export function moveFailure(error: unknown): string {
  if (error instanceof HttpError) {
    if (error.code === ALREADY_DONE_CODE) return strings.kanban.errors.moveDone;
    if (error.code === NOT_FOUND_CODE) return strings.kanban.errors.moveNotFound;
  }
  return strings.kanban.errors.move;
}

/** Aviso de un lote fallido. Decide por body.code: 422 y 404 tienen texto propio. */
export function batchFailure(error: unknown): string {
  if (error instanceof HttpError) {
    if (error.code === VALIDATION_CODE) return strings.kanban.errors.batchInvalid;
    if (error.code === NOT_FOUND_CODE) return strings.kanban.errors.batchNotFound;
  }
  return strings.kanban.errors.batch;
}

/** Aviso de un Para hoy o de un Para mañana que no se pudo fijar. El recordatorio, la acción no planeable y el plan lleno tienen su propio texto (422); el resto cae en el texto neutral. */
export function todayFailure(error: unknown): string {
  if (error instanceof HttpError) {
    if (error.code === REMINDER_NOT_TODAYABLE_CODE)
      return strings.today.errors.reminderNotTodayable;
    if (error.code === PLAN_FULL_CODE) return strings.today.errors.planFull;
    if (error.code === ACTION_NOT_PLANNABLE_CODE) return strings.today.errors.notPlannable;
  }
  return strings.today.errors.set;
}

/** Aviso de un contexto que no se pudo crear. Un 422 es nombre inválido. */
export function contextFailure(error: unknown): string {
  if (error instanceof HttpError && error.code === VALIDATION_CODE) {
    return strings.kanban.errors.contextName;
  }
  return strings.kanban.errors.createContext;
}
