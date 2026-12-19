import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { classifyError } from "../../shared/lib/classifyError";
import { HttpError } from "../inbox/queries";
import { KANBAN_KEY, TODAY_KEY } from "../kanban/queries";
import { DAILY_PLANS_KEY } from "./dailyPlanQueries";
import type { OptionalQuery } from "../../state/optionalQuery";

type WaitingItem = components["schemas"]["WaitingItem"];

/** Delegada de En Espera con los campos que siempre trae (RN-37): el contrato los deja nulos. */
export type WaitingDelegation = WaitingItem & {
  delegated_to: string;
  follow_up_date: string;
};

/** Recordatorio de En Espera con los campos que siempre trae (RN-36). */
export type WaitingReminder = WaitingItem & { reminder_at: string; warn_before_hours: number };

/** Acción de la semana en curso (RN-38): trae action_date. */
export type WaitingWeek = WaitingItem & { action_date: string };

/** Acción estancada (RN-38): trae los días de atraso. */
export type WaitingStale = WaitingItem & { days_pending: number };

/** Un ítem sin los campos de su kind no se muestra: el servidor no lo manda. */
export function isWaitingDelegation(item: WaitingItem): item is WaitingDelegation {
  return item.kind === "delegated" && item.delegated_to !== null && item.follow_up_date !== null;
}

export function isWaitingReminder(item: WaitingItem): item is WaitingReminder {
  return item.kind === "reminder" && item.reminder_at !== null && item.warn_before_hours !== null;
}

export function isWaitingWeek(item: WaitingItem): item is WaitingWeek {
  return item.kind === "week" && item.action_date !== null;
}

export function isWaitingStale(item: WaitingItem): item is WaitingStale {
  return item.kind === "stale" && item.days_pending !== null;
}

/** Para hoy del usuario, con el vencimiento que calcula el servidor (ADR-0011). */
export function useToday(options: OptionalQuery = {}) {
  return useQuery({
    ...options,
    queryKey: TODAY_KEY,
    queryFn: async () => {
      const { data, response } = await api.GET("/today");
      if (!data) throw new HttpError(response.status);
      return data;
    },
    // Hasta tres reintentos de lo que puede salir distinto (5xx, red); un 404 no: el aviso tiene que llegar sin esperar (como en useProject).
    retry: (failureCount, error) => failureCount < 3 && classifyError(error).retryable,
  });
}

/** Reprograma la fecha de seguimiento de una delegada: mismo PATCH que mover, con la persona y la fecha (RN-37). */
export function useRescheduleDelegation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      contextId,
      delegatedTo,
      followUpDate,
    }: {
      id: string;
      contextId: string;
      delegatedTo: string;
      followUpDate: string;
    }) => {
      // 204 no trae cuerpo: el éxito se ve por el status, no por data.
      const { error, response } = await api.PATCH("/next-actions/{id}", {
        params: { path: { id } },
        body: { context_id: contextId, delegated_to: delegatedTo, follow_up_date: followUpDate },
      });
      if (!response.ok) throw new HttpError(response.status, error?.type, error?.code);
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: TODAY_KEY }),
  });
}

/** Marca o quita una acción de Para hoy o de Para mañana: `{ today }` o `{ tomorrow }`. La usan el tablero y la pantalla Hoy. */
export function useSetToday() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      ...day
    }: { id: string } & ({ today: boolean } | { tomorrow: boolean })) => {
      // 204 no trae cuerpo: el éxito se ve por el status, no por data.
      const { error, response } = await api.PATCH("/next-actions/{id}", {
        params: { path: { id } },
        body: day,
      });
      if (!response.ok) throw new HttpError(response.status, error?.type, error?.code);
    },
    // También tras un error: el tablero y Para hoy se vuelven a pedir para ver el estado real.
    // El servidor sincroniza el plan de hoy y el de mañana: sus consultas también se vuelven a pedir.
    onSettled: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: KANBAN_KEY }),
        queryClient.invalidateQueries({ queryKey: TODAY_KEY }),
        queryClient.invalidateQueries({ queryKey: DAILY_PLANS_KEY }),
      ]),
  });
}
