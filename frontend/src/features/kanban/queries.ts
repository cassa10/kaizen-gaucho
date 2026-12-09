import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { CONTEXTS_KEY, HttpError } from "../inbox/queries";

const KANBAN_KEY = ["kanban"];
type KanbanGroups = components["schemas"]["KanbanBoard"]["groups"];
type Problem = components["schemas"]["Problem"];
// El backend usa el mismo code para todo 422: el campo inválido va en errors[].
const VALIDATION_CODE = "validation-error";
const NOT_FOUND_CODE = "not-found";
const ALREADY_DONE_CODE = "already-done";

// openapi-fetch deja error en undefined si un 5xx llega sin cuerpo: por eso el tipo lo admite.
function problemError(status: number, error: Problem | undefined): HttpError {
  return new HttpError(status, error?.type, error?.code);
}

export function useKanban() {
  return useQuery({
    queryKey: KANBAN_KEY,
    queryFn: async () => {
      const { data, response } = await api.GET("/kanban");
      if (!data) throw new HttpError(response.status);
      return data.groups;
    },
  });
}

export function useCreateContext() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (name: string) => {
      const { data, error, response } = await api.POST("/contexts", { body: { name } });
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
    // También tras un error: el tablero se vuelve a pedir para no ofrecer acciones ya hechas.
    onSettled: () => queryClient.invalidateQueries({ queryKey: KANBAN_KEY }),
  });
}

export function useMoveNextAction() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, contextId }: { id: string; contextId: string }) => {
      // 204 no trae cuerpo: el éxito se ve por el status, no por data.
      const { error, response } = await api.PATCH("/next-actions/{id}", {
        params: { path: { id } },
        body: { context_id: contextId },
      });
      if (!response.ok) throw new HttpError(response.status, error?.type, error?.code);
    },
    // También tras un error: el tablero se vuelve a pedir para ver dónde quedó la acción.
    onSettled: () => queryClient.invalidateQueries({ queryKey: KANBAN_KEY }),
  });
}

/** Si la acción está en esa columna del tablero en caché. Tras un movimiento el hook ya refrescó el tablero. */
export function isInColumn(queryClient: QueryClient, actionId: string, contextId: string): boolean {
  const groups = queryClient.getQueryData<KanbanGroups>(KANBAN_KEY) ?? [];
  return groups.some(
    (group) =>
      group.context.id === contextId && group.actions.some((action) => action.id === actionId),
  );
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

/** Aviso de un contexto que no se pudo crear. Un 422 es nombre inválido. */
export function contextFailure(error: unknown): string {
  if (error instanceof HttpError && error.code === VALIDATION_CODE) {
    return strings.kanban.errors.contextName;
  }
  return strings.kanban.errors.createContext;
}
