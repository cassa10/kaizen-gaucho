import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { read, refreshAfterWrite } from "../../state/read";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { HttpError } from "../inbox/queries";
import { problemError, TODAY_KEY } from "../kanban/queries";
import type { OptionalQuery } from "../../state/optionalQuery";

export type Reminder = components["schemas"]["ReminderView"];
export type ReminderCounts = components["schemas"]["ReminderCounts"];
type ReminderSchedule = components["schemas"]["ReminderSchedule"];

export const REMINDERS_KEY = ["reminders"];

// El vencimiento depende del reloj: sin volver a pedir, un recordatorio no pasa a vencido ni a próximo con la app abierta.
const REMINDER_REFRESH_MS = 60_000;

/** Recordatorios abiertos, en el orden y con el vencimiento que calcula el servidor (ADR-0011). */
export function useReminders(options: OptionalQuery = {}) {
  return useQuery({
    ...options,
    queryKey: REMINDERS_KEY,
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/reminders", { signal });
      if (!data) throw new HttpError(response.status);
      return data.items;
    }),
    refetchInterval: REMINDER_REFRESH_MS,
  });
}

/** Cuántos recordatorios abiertos están vencidos y cuántos próximos (RN-62), para el ícono del marco. Va bajo REMINDERS_KEY: las mutaciones que cambian recordatorios ya lo invalidan. */
export function useReminderCounts(options: OptionalQuery = {}) {
  return useQuery({
    ...options,
    queryKey: [...REMINDERS_KEY, "counts"],
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/reminders/counts", { signal });
      if (!data) throw new HttpError(response.status);
      return data;
    }),
    refetchInterval: REMINDER_REFRESH_MS,
  });
}

export function useRescheduleReminder() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, reminder }: { id: string; reminder: ReminderSchedule }) => {
      // 204 no trae cuerpo: el éxito se ve por el status, no por data.
      const { error, response } = await api.PATCH("/next-actions/{id}", {
        params: { path: { id } },
        body: { reminder },
      });
      if (!response.ok) throw problemError(response.status, error);
    },
    // También tras un error: un 404 o un 409 significan que la lista que se ve está vieja. Para hoy muestra los recordatorios de En Espera.
    onSettled: (_, error) =>
      refreshAfterWrite(
        error,
        Promise.all([
          queryClient.invalidateQueries({ queryKey: REMINDERS_KEY }),
          queryClient.invalidateQueries({ queryKey: TODAY_KEY }),
        ]),
      ),
  });
}

/** Un 404 (ajeno o inexistente) o un 409 (ya hecho): el recordatorio ya no está pendiente. */
function isGone(error: unknown): boolean {
  return error instanceof HttpError && (error.status === 404 || error.status === 409);
}

/** Aviso de una reprogramación fallida. Un 422 trae el motivo del servidor. */
export function rescheduleFailure(error: unknown): string {
  if (isGone(error)) return strings.reminders.errors.gone;
  if (error instanceof HttpError && error.status === 422) {
    return error.reason === undefined
      ? strings.reminders.errors.invalid
      : strings.reminders.errors.unprocessable(error.reason);
  }
  return strings.reminders.errors.reschedule;
}

/** Aviso de un recordatorio que no se pudo completar. */
export function completeFailure(error: unknown): string {
  return isGone(error) ? strings.reminders.errors.gone : strings.reminders.errors.complete;
}
