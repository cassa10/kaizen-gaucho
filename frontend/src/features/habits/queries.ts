import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { Creation } from "../../api/creation";
import type { components } from "../../api/generated/schema";
import { read, refreshAfterWrite } from "../../state/read";
import { getSessionId } from "../../state/session";
import { problemError } from "../kanban/queries";

export type HabitInput = components["schemas"]["HabitInput"];
type HabitList = components["schemas"]["HabitList"];
export type TrackedHabit = HabitList["habits"][number];
const key = ["habits"];

export function useHabits() {
  return useQuery({
    queryKey: key,
    refetchInterval: 60_000,
    queryFn: read(async (signal) => {
      const { data, response, error } = await api.GET("/habits", { signal });
      if (!data) throw problemError(response.status, error);
      return data;
    }),
  });
}

export function useSetHabitToday(id: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async (request: {
      date: string;
      completed: boolean;
      sessionId: number;
      signal?: AbortSignal;
    }) => {
      if (request.sessionId !== getSessionId()) throw new DOMException("", "AbortError");
      const { date, completed, signal } = request;
      const { response, error } = await api.PUT("/habits/{id}/today", {
        params: { path: { id } },
        body: { date, completed },
        signal,
      });
      if (!response.ok) throw problemError(response.status, error);
    },
    onSettled: (_, error, { sessionId }) => {
      if (sessionId === getSessionId()) {
        return refreshAfterWrite(error, client.invalidateQueries({ queryKey: key }));
      }
    },
  });
}

export function useCreateHabit() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async (request: Creation<HabitInput> & { sessionId: number }) => {
      if (request.sessionId !== getSessionId()) throw new DOMException("", "AbortError");
      const { body, headers } = request;
      const { data, response, error } = await api.POST("/habits", { body, headers });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSuccess: async (saved, { sessionId }) => {
      if (sessionId !== getSessionId()) return;
      await client.cancelQueries({ queryKey: key });
      if (sessionId !== getSessionId()) return;
      client.setQueryData<HabitList>(key, (old) => {
        if (!old || old.habits.some((habit) => habit.id === saved.id)) return old;
        return {
          ...old,
          habits: [...old.habits, { ...saved, completed_today: false, completed_days: 0 }],
        };
      });
      void client.invalidateQueries({ queryKey: key });
    },
  });
}
