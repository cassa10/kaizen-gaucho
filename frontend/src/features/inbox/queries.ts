import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { Creation } from "../../api/creation";
import { api } from "../../api/client";
import { read, refreshAfterWrite } from "../../state/read";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { TODAY_KEY } from "../kanban/queries";
import type { OptionalQuery } from "../../state/optionalQuery";

export type InboxBody = components["schemas"]["ProcessInboxItemRequest"];

const INBOX_KEY = ["inbox-items"];
// Cuelga de INBOX_KEY: invalidar la lista invalida también el contador.
const INBOX_COUNT_KEY = [...INBOX_KEY, "count"];
export const CONTEXTS_KEY = ["contexts"];
// Type exacto del problem+json del backend (problemBase + code). El 404 de ítem inexistente es "not-found".
const CONTEXT_NOT_FOUND_TYPE = "https://kaicho.jocasforge.com.ar/problems/context-not-found";
const SEGMENT_NOT_FOUND_TYPE = "https://kaicho.jocasforge.com.ar/problems/segment-not-found";

/** Respuesta no exitosa del servidor. Red caída o excepción: no es HttpError. */
export class HttpError extends Error {
  readonly status: number;
  readonly type: string | undefined;
  readonly code: string | undefined;
  /** Motivo en castellano que manda el servidor en un 422 (el primer campo inválido). */
  readonly reason: string | undefined;
  /** Motivo de cada campo inválido de un 422, por nombre del campo (errors[].field). */
  readonly fields: Partial<Record<string, string>>;

  constructor(
    status: number,
    type?: string,
    code?: string,
    reason?: string,
    fields: Partial<Record<string, string>> = {},
  ) {
    super(`HTTP ${String(status)}`);
    this.status = status;
    this.type = type;
    this.code = code;
    this.reason = reason;
    this.fields = fields;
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

/** Con segment_id, un 404 de type segment-not-found significa que el segmento no existe o es de otro usuario (RN-19). */
export function isSegmentGone(error: unknown, body?: InboxBody): boolean {
  return (
    error instanceof HttpError &&
    error.status === 404 &&
    error.type === SEGMENT_NOT_FOUND_TYPE &&
    body?.segment_id !== undefined
  );
}

/** Aviso de un proceso fallido: contexto o segmento borrados y 422 con motivo tienen su propio texto. */
export function processFailure(error: unknown, body?: InboxBody): string {
  if (isContextGone(error, body)) return strings.inbox.errors.contextGone;
  if (isSegmentGone(error, body)) return strings.inbox.errors.segmentGone;
  if (error instanceof HttpError && error.status === 422 && error.reason !== undefined)
    return strings.inbox.errors.unprocessable(error.reason);
  return saveFailure(error);
}

/** La pantalla del Inbox lo pide sin opciones y sube a ErrorView; el marco lo observa con OPTIONAL solo en el Inbox. */
export function useInboxItems(options: OptionalQuery & { enabled?: boolean } = {}) {
  const queryClient = useQueryClient();
  return useQuery({
    ...options,
    queryKey: INBOX_KEY,
    // Las capturas y el procesamiento invalidan la lista y su contador.
    staleTime: 30_000,
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/inbox-items", { signal });
      if (!data) throw new HttpError(response.status);
      // La lista ya trae la cantidad: al salir del Inbox el menú no la vuelve a pedir.
      queryClient.setQueryData(INBOX_COUNT_KEY, { count: data.count });
      return data;
    }),
  });
}

/** Cuántos pendientes hay, sin la lista: para el menú y las pistas de la revisión semanal. */
export function useInboxCount(options: OptionalQuery & { enabled?: boolean } = {}) {
  return useQuery({
    ...options,
    queryKey: INBOX_COUNT_KEY,
    staleTime: 30_000,
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/inbox-items/count", { signal });
      if (!data) throw new HttpError(response.status);
      return data;
    }),
  });
}

export function useContexts(options: OptionalQuery & { enabled?: boolean } = {}) {
  return useQuery({
    ...options,
    queryKey: CONTEXTS_KEY,
    staleTime: 30_000,
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/contexts", { signal });
      if (!data) throw new HttpError(response.status);
      return data.items;
    }),
  });
}

export function useCaptureInboxItem() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (request: Creation<{ title: string }>) => {
      const { data, response } = await api.POST("/inbox-items", request);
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
      if (!data)
        throw new HttpError(response.status, error.type, error.code, error.errors?.[0]?.message);
      return data;
    },
    // También tras un error: un 409 significa que la lista que se ve está vieja.
    onSettled: (_data, error, { body }) => {
      // Delegar crea una espera: Hoy la muestra en En Espera sin recargar.
      if (body.delegated_to !== undefined) {
        void queryClient.invalidateQueries({ queryKey: TODAY_KEY });
      }
      return refreshAfterWrite(error, queryClient.invalidateQueries({ queryKey: INBOX_KEY }));
    },
    onError: (error, { body }) => {
      // Un 404 con contexto significa que la lista de contextos que se ve está vieja.
      if (isContextGone(error, body))
        return queryClient.invalidateQueries({ queryKey: CONTEXTS_KEY });
    },
  });
}
