import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { Creation } from "../../api/creation";
import { api } from "../../api/client";
import { read, refreshAfterWrite } from "../../state/read";
import type { components } from "../../api/generated/schema";
import { HttpError } from "../inbox/queries";
import { problemError, SEGMENTS_KEY } from "../kanban/queries";
import { WEEKLY_REVIEWS_KEY } from "../review/queries";
import type { OptionalQuery } from "../../state/optionalQuery";

export type UserSettings = components["schemas"]["UserSettings"];
export type UserSettingsInput = components["schemas"]["UserSettingsInput"];

const SETTINGS_KEY = ["settings"];
// Máximo de secundarias que el servidor manda sin preferencias guardadas: el plan lo usa mientras no llega.
export const DEFAULT_MAX_SECONDARY = 5;

/** El marco la pide con OPTIONAL (el enlace a la guía); la pantalla de Configuración tiene su propio observador. */
export function useSettings(options: OptionalQuery = {}) {
  return useQuery({
    ...options,
    queryKey: SETTINGS_KEY,
    // El PUT de Configuración actualiza esta caché con la respuesta.
    staleTime: 30_000,
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/settings", { signal });
      if (!data) throw new HttpError(response.status);
      return data;
    }),
  });
}

export function useUpdateSettings() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (settings: UserSettingsInput) => {
      const { data, error, response } = await api.PUT("/settings", { body: settings });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // El Inbox y los proyectos leen el segmento por defecto de esta misma clave.
    onSuccess: (saved) => {
      queryClient.setQueryData(SETTINGS_KEY, saved);
      // El día de la Revisión semanal mueve las semanas. Se quita la lista y no solo se invalida: la pantalla fija la semana al montarse con lo que haya en caché.
      queryClient.removeQueries({ queryKey: WEEKLY_REVIEWS_KEY });
    },
  });
}

export function useCreateSegment() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (request: Creation<{ name: string }>) => {
      const { data, error, response } = await api.POST("/segments", request);
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: SEGMENTS_KEY }),
  });
}

export function useRenameSegment() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, name }: { id: string; name: string }) => {
      const { data, error, response } = await api.PATCH("/segments/{id}", {
        params: { path: { id } },
        body: { name },
      });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // El nombre sale en el Kanban, los proyectos y Para hoy: se vuelve a pedir todo, también tras un 404 (lista vieja).
    onSettled: (_, error) => refreshAfterWrite(error, queryClient.invalidateQueries()),
  });
}

export function useDeleteSegment() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => {
      const { error, response } = await api.DELETE("/segments/{id}", { params: { path: { id } } });
      if (!response.ok) throw problemError(response.status, error);
    },
    // Borrarlo deja sin segmento la preferencia y el filtro del Kanban que lo usaban: se vuelve a pedir todo, también tras un 404.
    onSettled: (_, error) => refreshAfterWrite(error, queryClient.invalidateQueries()),
  });
}

export function useUpdateContext() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      ...body
    }: { id: string } & components["schemas"]["ContextUpdateRequest"]) => {
      const { data, error, response } = await api.PATCH("/contexts/{id}", {
        params: { path: { id } },
        body,
      });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // El nombre y el color salen en el Kanban, Para hoy y las columnas: se vuelve a pedir todo, también tras un 404 (lista vieja).
    onSettled: (_, error) => refreshAfterWrite(error, queryClient.invalidateQueries()),
  });
}

export function useDeleteContext() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => {
      const { error, response } = await api.DELETE("/contexts/{id}", { params: { path: { id } } });
      if (!response.ok) throw problemError(response.status, error);
    },
    // Borrarlo saca su columna del Kanban: se vuelve a pedir todo, también tras un 404 (lista vieja).
    onSettled: (_, error) => refreshAfterWrite(error, queryClient.invalidateQueries()),
  });
}

export function useUpdateTimezone() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (timezone: string) => {
      const { data, error, response } = await api.PATCH("/me", { body: { timezone } });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // La zona cambia fechas y "hoy" en toda la app: se vuelve a pedir todo.
    onSuccess: () => queryClient.invalidateQueries(),
  });
}
