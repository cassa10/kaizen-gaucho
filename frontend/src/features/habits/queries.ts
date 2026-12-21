import { useIsMutating, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { Creation } from "../../api/creation";
import type { components } from "../../api/generated/schema";
import { OPTIONAL } from "../../state/optionalQuery";
import { read, refreshAfterWrite } from "../../state/read";
import { getSessionId } from "../../state/session";
import { problemError } from "../kanban/queries";

export type HabitInput = components["schemas"]["HabitInput"];
type HabitList = components["schemas"]["HabitList"];
export type TrackedHabit = HabitList["habits"][number];
export type HabitPeriod = components["schemas"]["HabitPeriod"];
const key = ["habits"];
const archivedKey = [...key, "archived"];
const progressKey = (id: string) => [...key, "progress", id];
const todayKey = (id: string) => [...key, "today", id];

export function useHabits(archived: boolean) {
  return useQuery({
    queryKey: archived ? archivedKey : key,
    refetchInterval: 60_000,
    queryFn: read(async (signal) => {
      const { data, response, error } = await api.GET(archived ? "/habits/archived" : "/habits", {
        signal,
      });
      if (!data) throw problemError(response.status, error);
      return data;
    }),
  });
}

export function useHabitProgress(id: string) {
  return useQuery({
    ...OPTIONAL,
    queryKey: progressKey(id),
    refetchInterval: 60_000,
    queryFn: read(async (signal) => {
      const { data, response, error } = await api.GET("/habits/{id}/progress", {
        params: { path: { id } },
        signal,
      });
      if (!data) throw problemError(response.status, error);
      return data;
    }),
  });
}

export function useIsSettingHabitToday(id: string) {
  return useIsMutating({ mutationKey: todayKey(id) }) > 0;
}

export function useSetHabitToday(id: string) {
  const client = useQueryClient();
  return useMutation({
    mutationKey: todayKey(id),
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
        return refreshAfterWrite(
          error,
          Promise.all([
            client.invalidateQueries({ queryKey: key, exact: true }),
            client.invalidateQueries({ queryKey: progressKey(id) }),
          ]),
        );
      }
    },
  });
}

export function useUpdateHabit(id: string | undefined) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async ({ body, sessionId }: { body: HabitInput; sessionId: number }) => {
      if (!id || sessionId !== getSessionId()) throw new DOMException("", "AbortError");
      const { response, error } = await api.PUT("/habits/{id}", {
        params: { path: { id } },
        body,
      });
      if (!response.ok) throw problemError(response.status, error);
    },
    onSettled: (_, error, { sessionId }) => {
      if (id && sessionId === getSessionId()) {
        return refreshAfterWrite(
          error,
          Promise.all([
            client.invalidateQueries({ queryKey: key, exact: true }),
            client.invalidateQueries({ queryKey: progressKey(id) }),
          ]),
        );
      }
    },
  });
}

export function useChangeHabitLifecycle(id: string, action: "archive" | "unarchive" | "delete") {
  const client = useQueryClient();
  const listKey = action === "archive" ? key : archivedKey;
  return useMutation({
    mutationFn: async (sessionId: number) => {
      if (sessionId !== getSessionId()) throw new DOMException("", "AbortError");
      const options = { params: { path: { id } } };
      const { response, error } =
        action === "archive"
          ? await api.PUT("/habits/{id}/archive", options)
          : await api.DELETE(
              action === "unarchive" ? "/habits/{id}/archive" : "/habits/{id}",
              options,
            );
      // Si otra pestaña ya lo eliminó, el hábito debe salir del listado igual.
      if (
        !(action === "delete" && response.status === 404 && error?.code === "habit-not-found") &&
        !response.ok
      ) {
        throw problemError(response.status, error);
      }
    },
    onSuccess: async (_, sessionId) => {
      if (sessionId !== getSessionId()) return;
      await client.cancelQueries({ queryKey: listKey, exact: true });
      if (sessionId !== getSessionId()) return;
      client.setQueryData<HabitList>(
        listKey,
        (old) => old && { ...old, habits: old.habits.filter((habit) => habit.id !== id) },
      );
      client.removeQueries({ queryKey: progressKey(id), exact: true });
      void client.invalidateQueries({ queryKey: listKey, exact: true });
      if (action !== "delete") {
        const targetKey = action === "archive" ? archivedKey : key;
        void client.invalidateQueries({ queryKey: targetKey, exact: true });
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
      await client.cancelQueries({ queryKey: key, exact: true });
      if (sessionId !== getSessionId()) return;
      client.setQueryData<HabitList>(key, (old) => {
        if (!old || old.habits.some((habit) => habit.id === saved.id)) return old;
        return {
          ...old,
          habits: [...old.habits, { ...saved, completed_today: false, completed_days: 0 }],
        };
      });
      void client.invalidateQueries({ queryKey: key, exact: true });
    },
  });
}
