import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { read, refreshAfterWrite } from "../../state/read";
import type { OptionalQuery } from "../../state/optionalQuery";
import { getSessionId } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { problemError } from "../kanban/queries";

export type MonthlyReviewProgress = components["schemas"]["MonthlyReviewProgress"];
type MonthlyReviewList = components["schemas"]["MonthlyReviewList"];

const key = ["monthly-reviews"];
export const MONTHLY_REVIEW_STEPS = 5;

export function useMonthlyReviews(options: OptionalQuery = {}) {
  return useQuery({
    ...options,
    queryKey: key,
    refetchInterval: 60_000,
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/monthly-reviews", { signal });
      if (!data) throw new HttpError(response.status);
      return data;
    }),
  });
}

export function useAdvanceMonthlyReview(month: string) {
  const client = useQueryClient();
  const session = getSessionId();
  return useMutation({
    mutationFn: async ({ steps, signal }: { steps: number; signal?: AbortSignal }) => {
      const { data, error, response } = await api.PUT("/monthly-reviews/{month_start}", {
        params: { path: { month_start: month } },
        body: { steps_completed: steps },
        signal,
      });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSuccess: (saved) => {
      if (session !== getSessionId()) return;
      client.setQueryData<MonthlyReviewList>(
        key,
        (list) =>
          list && {
            ...list,
            reviews: list.reviews.map((review) =>
              review.month_start === month && review.steps_completed < saved.steps_completed
                ? saved
                : review,
            ),
          },
      );
    },
    onSettled: (_, error) => {
      if (session === getSessionId()) {
        return refreshAfterWrite(error, client.invalidateQueries({ queryKey: key }));
      }
    },
  });
}
