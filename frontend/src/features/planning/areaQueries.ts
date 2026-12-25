import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import type { Creation, CreationHeaders } from "../../api/creation";
import { api } from "../../api/client";
import { read } from "../../state/read";
import type { components } from "../../api/generated/schema";
import { getGeneration } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { NOTES_KEY, PROJECTS_KEY, problemError } from "../kanban/queries";
import { GOALS_KEY } from "./goalQueries";
import type { OptionalQuery } from "../../state/optionalQuery";

export type Area = components["schemas"]["Area"];
export type Score = components["schemas"]["AreaScore"];
export const AREAS_KEY = ["areas"];
const key = AREAS_KEY;

async function listAreas(signal: AbortSignal) {
  const { data, response } = await api.GET("/areas", { signal });
  if (!data) throw new HttpError(response.status);
  return data;
}

export function useAreaEmojis(options: OptionalQuery = {}) {
  return useQuery({
    ...options,
    queryKey: ["area-emojis"],
    staleTime: Infinity,
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/areas/emojis", { signal });
      if (!data) throw new HttpError(response.status);
      return data;
    }),
  });
}

export function useAreas(options: OptionalQuery = {}) {
  return useQuery({ ...options, queryKey: key, queryFn: read(listAreas) });
}

const scoreKey = (id: string) => ["area-scores", id];

export function useScores(id: string, options: OptionalQuery = {}) {
  return useQuery({
    ...options,
    queryKey: scoreKey(id),
    queryFn: read(async (signal) => {
      const { data, response, error } = await api.GET("/areas/{id}/scores", {
        signal,
        params: { path: { id } },
      });
      if (!data) throw problemError(response.status, error);
      return data;
    }),
  });
}

export function useChangeScore(id: string) {
  const client = useQueryClient();
  const generation = getGeneration();
  const history = scoreKey(id);
  return useMutation({
    mutationFn: async (score: Creation<{ score: number }> | { remove: string }) => {
      if ("remove" in score) {
        const { response, error } = await api.DELETE("/areas/{id}/scores/{scoreID}", {
          params: { path: { id, scoreID: score.remove } },
        });
        if (!response.ok) throw problemError(response.status, error);
        return score;
      }
      const { data, response, error } = await api.POST("/areas/{id}/scores", {
        params: { path: { id } },
        ...score,
      });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSuccess: async (saved) => {
      if (generation !== getGeneration()) return;
      await Promise.all([
        client.cancelQueries({ queryKey: history }),
        client.cancelQueries({ queryKey: key }),
      ]);
      if (generation !== getGeneration()) return;
      const updated = client.setQueryData<Score[]>(
        history,
        (old) =>
          old &&
          ("remove" in saved
            ? old.filter((s) => s.id !== saved.remove)
            : [...old.filter((s) => s.id !== saved.id), saved]),
      );
      client.setQueryData<Awaited<ReturnType<typeof listAreas>>>(
        key,
        (old) =>
          old && {
            ...old,
            areas: old.areas.map((a) =>
              a.id === id && updated ? { ...a, recent: updated.slice(-6) } : a,
            ),
          },
      );
      void client.invalidateQueries({ queryKey: history });
      void client.invalidateQueries({ queryKey: key });
    },
    onError: (err) => {
      if (generation === getGeneration() && err instanceof HttpError && err.status === 404) {
        void client.invalidateQueries({ queryKey: key });
        void client.invalidateQueries({ queryKey: history });
      }
    },
  });
}

type Change =
  | { id: string; body: components["schemas"]["AreaInput"]; headers?: CreationHeaders }
  | { id: string; remove: true };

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
        : await api.POST("/areas", { body, headers: change.headers });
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
          ? old.areas.map((a) => (a.id === id ? { ...a, ...saved } : a))
          : [...old.areas.filter((a) => a.id !== saved.id), { ...saved, recent: [] }];
        return { ...old, areas };
      });
      // Las notas muestran el nombre del área, y al eliminarla quedan sin clasificar.
      void client.invalidateQueries({ queryKey: NOTES_KEY });
      // Eliminar un área elimina sus objetivos y los quita, junto con el área, de sus proyectos en el servidor (RN-57).
      if (!saved) {
        void client.invalidateQueries({ queryKey: GOALS_KEY });
        void client.invalidateQueries({ queryKey: PROJECTS_KEY });
      }
    },
    onError: (err) => {
      if (generation === getGeneration() && err instanceof HttpError && err.status === 404)
        void client.invalidateQueries({ queryKey: key });
    },
  });
}
