import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { HttpError } from "../inbox/queries";
import { problemError } from "../kanban/queries";

export type UserSettings = components["schemas"]["UserSettings"];

export const SETTINGS_KEY = ["settings"];

export function useSettings() {
  return useQuery({
    queryKey: SETTINGS_KEY,
    queryFn: async () => {
      const { data, response } = await api.GET("/settings");
      if (!data) throw new HttpError(response.status);
      return data;
    },
  });
}

export function useUpdateSettings() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (settings: UserSettings) => {
      const { data, error, response } = await api.PUT("/settings", { body: settings });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // El Inbox y los proyectos leen el segmento por defecto de esta misma clave.
    onSuccess: (saved) => {
      queryClient.setQueryData(SETTINGS_KEY, saved);
    },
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
