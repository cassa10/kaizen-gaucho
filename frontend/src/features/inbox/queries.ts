import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";

export type InboxBody = components["schemas"]["ProcessInboxItemRequest"];

const INBOX_KEY = ["inbox-items"];
export const CONTEXTS_KEY = ["contexts"];
// Type exacto del problem+json del backend (problemBase + code). El 404 de ítem inexistente es "not-found".
const CONTEXT_NOT_FOUND_TYPE = "https://kaicho.jocasforge.com.ar/problems/context-not-found";

/** Respuesta no exitosa del servidor. Red caída o excepción: no es HttpError. */
export class HttpError extends Error {
  readonly status: number;
  readonly type: string | undefined;
  readonly code: string | undefined;

  constructor(status: number, type?: string, code?: string) {
    super(`HTTP ${String(status)}`);
    this.status = status;
    this.type = type;
    this.code = code;
  }
}

/** Aviso para una captura o un proceso fallido. 401 no entra acá: lo resuelve el flujo de login. */
export function saveFailure(error: unknown): string {
  if (error instanceof HttpError) {
    if (error.status === 409) return strings.inbox.errors.processed;
    if (error.status === 422) return strings.inbox.errors.invalid;
  }
  return strings.inbox.errors.save;
}

/** Con context_id, un 404 de type context-not-found significa que el contexto no existe o es de otro usuario (RN-19). */
export function isContextGone(error: unknown, body?: InboxBody): boolean {
  return (
    error instanceof HttpError &&
    error.status === 404 &&
    error.type === CONTEXT_NOT_FOUND_TYPE &&
    body?.context_id !== undefined
  );
}

/** Aviso de un proceso fallido: si el contexto se borró, tiene su propio texto. */
export function processFailure(error: unknown, body?: InboxBody): string {
  return isContextGone(error, body) ? strings.inbox.errors.contextGone : saveFailure(error);
}

export function useInboxItems() {
  return useQuery({
    queryKey: INBOX_KEY,
    queryFn: async () => {
      const { data, response } = await api.GET("/inbox-items");
      if (!data) throw new HttpError(response.status);
      return data;
    },
  });
}

export function useContexts() {
  return useQuery({
    queryKey: CONTEXTS_KEY,
    queryFn: async () => {
      const { data, response } = await api.GET("/contexts");
      if (!data) throw new HttpError(response.status);
      return data.items;
    },
  });
}

export function useCaptureInboxItem() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (title: string) => {
      const { data, response } = await api.POST("/inbox-items", { body: { title } });
      if (!data) throw new HttpError(response.status);
      return data;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: INBOX_KEY }),
  });
}

export function useProcessInboxItem() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, body }: { id: string; body: InboxBody }) => {
      const { data, error, response } = await api.POST("/inbox-items/{id}/process", {
        params: { path: { id } },
        body,
      });
      if (!data) throw new HttpError(response.status, error.type);
      return data;
    },
    // También tras un error: un 409 significa que la lista que se ve está vieja.
    onSettled: () => queryClient.invalidateQueries({ queryKey: INBOX_KEY }),
    onError: (error, { body }) => {
      // Un 404 con contexto significa que la lista de contextos que se ve está vieja.
      if (isContextGone(error, body))
        return queryClient.invalidateQueries({ queryKey: CONTEXTS_KEY });
    },
  });
}
