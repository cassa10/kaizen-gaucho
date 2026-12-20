import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { read, refreshAfterWrite } from "../../state/read";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { HttpError } from "../inbox/queries";
import { problemError } from "../kanban/queries";
import type { OptionalQuery } from "../../state/optionalQuery";

export type WeekReview = components["schemas"]["WeekReview"];
export type WeekReviewInput = components["schemas"]["WeekReviewInput"];
export type WeekReviewList = components["schemas"]["WeekReviewList"];

// Las revisiones tienen su clave: nada se mezcla con ["today"] ni ["projects"].
export const WEEKLY_REVIEWS_KEY = ["weekly-reviews"];
const VALIDATION_CODE = "validation-error";
const WEEK_NOT_EDITABLE_CODE = "week-not-editable";

/** Revisiones guardadas, más reciente primero, y las dos semanas editables (RN-48, RN-49). */
export function useWeeklyReviews(scope?: "current", options: OptionalQuery = {}) {
  return useQuery({
    ...options,
    queryKey: scope ? [...WEEKLY_REVIEWS_KEY, scope] : WEEKLY_REVIEWS_KEY,
    queryFn: read(async (signal) => {
      const { data, response } = scope
        ? await api.GET("/weekly-reviews", { signal, params: { query: { scope } } })
        : await api.GET("/weekly-reviews", { signal });
      if (!data) throw new HttpError(response.status);
      return data;
    }),
  });
}

/** Guarda la revisión completa de esa semana: el cuerpo lleva siempre los cinco pasos y las metas. */
export function usePutWeeklyReview(weekStart: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: WeekReviewInput) => {
      const { data, error, response } = await api.PUT("/weekly-reviews/{week_start}", {
        params: { path: { week_start: weekStart } },
        body,
      });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // La revisión guardada vuelve en la respuesta: entra en la lista sin esperar al GET.
    onSuccess: (saved) => {
      queryClient.setQueryData<WeekReviewList>(
        WEEKLY_REVIEWS_KEY,
        (list) =>
          list && {
            ...list,
            reviews: [saved, ...list.reviews.filter((r) => r.week_start !== saved.week_start)].sort(
              (a, b) => b.week_start.localeCompare(a.week_start),
            ),
          },
      );
    },
    // También tras un error: la lista se vuelve a pedir para ver lo que quedó guardado (y las semanas editables).
    onSettled: (_, error) =>
      refreshAfterWrite(error, queryClient.invalidateQueries({ queryKey: WEEKLY_REVIEWS_KEY })),
  });
}

/** Aviso de una revisión que no se pudo guardar. Decide por body.code: la semana vencida y el 422 tienen texto propio. */
export function reviewFailure(error: unknown): string {
  if (error instanceof HttpError) {
    if (error.code === WEEK_NOT_EDITABLE_CODE) return strings.review.errors.notEditable;
    if (error.code === VALIDATION_CODE && error.reason !== undefined) {
      return strings.review.errors.invalid(error.reason);
    }
  }
  return strings.review.errors.save;
}
