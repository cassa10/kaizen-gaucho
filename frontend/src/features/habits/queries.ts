import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { Creation } from "../../api/creation";
import type { components } from "../../api/generated/schema";
import { read } from "../../state/read";
import { getSessionId } from "../../state/session";
import { problemError } from "../kanban/queries";

export type HabitInput = components["schemas"]["HabitInput"];
type Habit = components["schemas"]["Habit"];
const key = ["habits"];

export function useHabits() {
  return useQuery({
    queryKey: key,
    queryFn: read(async (signal) => {
      const { data, response, error } = await api.GET("/habits", { signal });
      if (!data) throw problemError(response.status, error);
      return data;
    }),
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
      client.setQueryData<{ habits: Habit[] }>(key, (old) => {
        if (!old) return old;
        return { habits: [...old.habits.filter((habit) => habit.id !== saved.id), saved] };
      });
      void client.invalidateQueries({ queryKey: key });
    },
  });
}
