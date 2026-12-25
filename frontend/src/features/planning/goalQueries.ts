import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import type { CreationHeaders } from "../../api/creation";
import { api } from "../../api/client";
import { read } from "../../state/read";
import type { components } from "../../api/generated/schema";
import { getGeneration } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { PROJECTS_KEY, problemError } from "../kanban/queries";
import type { OptionalQuery } from "../../state/optionalQuery";

export type Goal = components["schemas"]["Goal"];
export type GoalInput = components["schemas"]["GoalInput"];
export type GoalHorizon = components["schemas"]["GoalHorizon"];
export const GOALS_KEY = ["goals"];

async function listGoals(signal: AbortSignal) {
  const { data, response } = await api.GET("/goals", { signal });
  if (!data) throw new HttpError(response.status);
  return data;
}

type GoalList = Awaited<ReturnType<typeof listGoals>>;

export function useGoals(options: OptionalQuery = {}) {
  return useQuery({ ...options, queryKey: GOALS_KEY, queryFn: read(listGoals) });
}

/** Crea el objetivo, o lo reemplaza si trae id. */
export function useSaveGoal() {
  const client = useQueryClient();
  const generation = getGeneration();
  return useMutation({
    mutationFn: async ({
      id,
      body,
      headers,
    }: {
      id?: string;
      body: GoalInput;
      headers?: CreationHeaders;
    }) => {
      const { data, error, response } = id
        ? await api.PUT("/goals/{id}", { params: { path: { id } }, body })
        : await api.POST("/goals", { body, headers });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSuccess: async (saved, { id }) => {
      if (generation !== getGeneration()) return;
      await client.cancelQueries({ queryKey: GOALS_KEY });
      if (generation !== getGeneration()) return;
      client.setQueryData<GoalList>(
        GOALS_KEY,
        (old) =>
          old && {
            goals: id
              ? old.goals.map((goal) => (goal.id === id ? saved : goal))
              : [...old.goals.filter((goal) => goal.id !== saved.id), saved],
          },
      );
      // El servidor ordena por prioridad y nombre del área: se pide de nuevo para respetarlo.
      void client.invalidateQueries({ queryKey: GOALS_KEY });
      // Al cambiar de área, un objetivo lo conservan solo los proyectos que también tienen la nueva (RN-57).
      void client.invalidateQueries({ queryKey: PROJECTS_KEY });
    },
    onError: (err) => {
      if (generation === getGeneration() && err instanceof HttpError && err.status === 404)
        void client.invalidateQueries({ queryKey: GOALS_KEY });
    },
  });
}

export function useDeleteGoal() {
  const client = useQueryClient();
  const generation = getGeneration();
  async function forget(id: string) {
    if (generation !== getGeneration()) return;
    await client.cancelQueries({ queryKey: GOALS_KEY });
    if (generation !== getGeneration()) return;
    client.setQueryData<GoalList>(
      GOALS_KEY,
      (old) => old && { goals: old.goals.filter((goal) => goal.id !== id) },
    );
  }
  return useMutation({
    mutationFn: async (id: string) => {
      const { response, error } = await api.DELETE("/goals/{id}", { params: { path: { id } } });
      if (!response.ok) throw problemError(response.status, error);
    },
    onSuccess: async (_, id) => {
      await forget(id);
      // Sus proyectos conservan las áreas y los demás objetivos (RN-57).
      void client.invalidateQueries({ queryKey: PROJECTS_KEY });
    },
    // Un 404 es que el objetivo ya no existe: sale de la lista igual.
    onError: async (err, id) => {
      if (err instanceof HttpError && err.status === 404) {
        await forget(id);
        void client.invalidateQueries({ queryKey: GOALS_KEY });
      }
    },
  });
}
