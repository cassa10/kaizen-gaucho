import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { getGeneration } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { problemError } from "../kanban/queries";

export type Area = components["schemas"]["Area"];
const key = ["areas"];

async function listAreas() {
  const { data, response } = await api.GET("/areas");
  if (!data) throw new HttpError(response.status);
  return data;
}

export function useAreaEmojis() {
  return useQuery({
    queryKey: ["area-emojis"],
    staleTime: Infinity,
    queryFn: async () => {
      const { data, response } = await api.GET("/areas/emojis");
      if (!data) throw new HttpError(response.status);
      return data;
    },
  });
}

export function useAreas() {
  return useQuery({ queryKey: key, queryFn: listAreas });
}

type Change =
  { id: string; body: components["schemas"]["AreaInput"] } | { id: string; remove: true };

export function useChangeArea() {
  const client = useQueryClient();
  const generation = getGeneration();
  return useMutation({
    mutationFn: async (change: Change) => {
      const params = { path: { id: change.id } };
      if ("remove" in change) {
        const { response, error } = await api.DELETE("/areas/{id}", { params });
        if (!response.ok) throw problemError(response.status, error);
        return null;
      }
      const { body } = change;
      const { data, error, response } = change.id
        ? await api.PUT("/areas/{id}", { params, body })
        : await api.POST("/areas", { body });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSuccess: async (saved, { id }) => {
      if (generation !== getGeneration()) return;
      await client.cancelQueries({ queryKey: key });
      if (generation !== getGeneration()) return;
      client.setQueryData<Awaited<ReturnType<typeof listAreas>>>(key, (old) => {
        if (!old) return old;
        if (!saved) return { ...old, areas: old.areas.filter((a) => a.id !== id) };
        const areas = id
          ? old.areas.map((a) => (a.id === id ? saved : a))
          : [...old.areas.filter((a) => a.id !== saved.id), saved];
        return { ...old, areas };
      });
    },
    onError: (err) => {
      if (generation === getGeneration() && err instanceof HttpError && err.status === 404)
        void client.invalidateQueries({ queryKey: key });
    },
  });
}
