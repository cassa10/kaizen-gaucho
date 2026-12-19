import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { classifyError } from "../../shared/lib/classifyError";
import { strings } from "../../shared/lib/i18n";
import { throwUnlessNotFound } from "../../state/queryClient";
import { HttpError } from "../inbox/queries";
import { KANBAN_KEY, problemError, TODAY_KEY } from "../kanban/queries";

type DailyPlanInput = components["schemas"]["DailyPlanInput"];

// El plan de cada fecha tiene su clave: nada del plan se mezcla con ["today"] ni ["kanban"].
export const DAILY_PLANS_KEY = ["daily-plan"];
export const DAILY_PLAN_KEY = (date: string) => [...DAILY_PLANS_KEY, date];
const VALIDATION_CODE = "validation-error";
const DATE_NOT_EDITABLE_CODE = "plan-date-not-editable";
const NOT_PLANNABLE_CODE = "action-not-plannable";

/** Plan de esa fecha. Un plan sin guardar llega vacío (200); un 404 es un usuario sin fila. */
export function useDailyPlan(date: string) {
  return useQuery({
    queryKey: DAILY_PLAN_KEY(date),
    queryFn: async () => {
      const { data, response } = await api.GET("/daily-plans/{date}", {
        params: { path: { date } },
      });
      if (!data) throw new HttpError(response.status);
      return data;
    },
    // Un 404 es un usuario sin plan guardado: no sube a ErrorView, la pantalla lo muestra como un plan vacío.
    throwOnError: throwUnlessNotFound,
    // Hasta tres reintentos de lo que puede salir distinto (5xx, red); un 404 no: el estado vacío tiene que llegar sin esperar (como en useToday).
    retry: (failureCount, error) => failureCount < 3 && classifyError(error).retryable,
  });
}

/** Guarda el plan completo de esa fecha: el cuerpo lleva siempre la Roca, las secundarias y el ritual. */
export function usePutDailyPlan(date: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: DailyPlanInput) => {
      const { data, error, response } = await api.PUT("/daily-plans/{date}", {
        params: { path: { date } },
        body,
      });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // El plan guardado vuelve en la respuesta: la próxima edición parte de él sin esperar al GET.
    onSuccess: (saved) => {
      queryClient.setQueryData(DAILY_PLAN_KEY(date), saved);
      // El backend pasa la Roca principal al contexto Roca y fija la fecha de las acciones nuevas en el mismo PUT (RN-52, RN-53): el tablero y Hoy quedan viejos.
      void queryClient.invalidateQueries({ queryKey: KANBAN_KEY });
      void queryClient.invalidateQueries({ queryKey: TODAY_KEY });
    },
    // También tras un error: el plan se vuelve a pedir para ver lo que quedó guardado.
    onSettled: () => queryClient.invalidateQueries({ queryKey: DAILY_PLAN_KEY(date) }),
  });
}

/** Aviso de un plan que no se pudo guardar. Decide por body.code: los 422 y el 404 tienen texto propio. */
export function planFailure(error: unknown): string {
  if (error instanceof HttpError) {
    if (error.code === DATE_NOT_EDITABLE_CODE) return strings.today.plan.errors.notEditable;
    if (error.code === NOT_PLANNABLE_CODE) return strings.today.plan.errors.notPlannable;
    if (error.code === VALIDATION_CODE && error.reason !== undefined) {
      return strings.today.plan.errors.invalid(error.reason);
    }
    if (error.status === 404) return strings.today.plan.errors.notFound;
  }
  return strings.today.plan.errors.save;
}
