import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { refreshAfterWrite } from "../../state/read";
import { HttpError } from "../inbox/queries";
import {
  KANBAN_KEY,
  PROJECTS_KEY,
  problemError,
  TODAY_KEY,
  WEEKLY_REVIEWS_KEY,
} from "../kanban/queries";
import { REMINDERS_KEY } from "../reminders/queries";
import { DAILY_PLANS_KEY } from "../today/dailyPlanQueries";

export type EditNextActionRequest = components["schemas"]["EditNextActionRequest"];

const PLAN_FULL_CODE = "plan-full";
const NOT_PLANNABLE_CODE = "action-not-plannable";

export function isEditConflict(error: unknown): boolean {
  return error instanceof HttpError && error.status === 409 && error.code === "action-changed";
}

/** Reemplaza título, descripción y fechas de una acción o un recordatorio. Refresca lo que muestra esas fechas. */
export function useEditNextAction() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, body }: { id: string; body: EditNextActionRequest }) => {
      // 204 no trae cuerpo: el éxito se ve por el status, no por data.
      const { error, response } = await api.PUT("/next-actions/{id}", {
        params: { path: { id } },
        body,
      });
      if (!response.ok) throw problemError(response.status, error);
    },
    // También tras un error: un 404 o un 409 significan que la pantalla que se ve está vieja.
    onSettled: (_, error) =>
      refreshAfterWrite(
        error,
        Promise.all([
          queryClient.invalidateQueries({ queryKey: KANBAN_KEY }),
          queryClient.invalidateQueries({ queryKey: TODAY_KEY }),
          queryClient.invalidateQueries({ queryKey: DAILY_PLANS_KEY }),
          queryClient.invalidateQueries({ queryKey: PROJECTS_KEY }),
          queryClient.invalidateQueries({ queryKey: REMINDERS_KEY }),
          queryClient.invalidateQueries({ queryKey: WEEKLY_REVIEWS_KEY }),
        ]),
      ),
  });
}

/** Aviso de una edición fallida. Decide por status y body.code: plan lleno, no planeable, ya hecha, no existe y datos inválidos tienen texto propio. */
export function editFailure(error: unknown): string {
  const messages = strings.actions.edit.errors;
  if (isEditConflict(error)) return messages.changed;
  if (error instanceof HttpError) {
    if (error.code === PLAN_FULL_CODE) return strings.today.errors.planFull;
    if (error.code === NOT_PLANNABLE_CODE) return messages.notPlannable;
    if (error.status === 409) return messages.done;
    if (error.status === 404) return messages.notFound;
    if (error.status === 422) {
      return error.reason === undefined
        ? strings.errors.validation
        : messages.unprocessable(error.reason);
    }
  }
  return messages.generic;
}
