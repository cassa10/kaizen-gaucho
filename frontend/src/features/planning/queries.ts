import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { read } from "../../state/read";
import { OPTIONAL, type OptionalQuery } from "../../state/optionalQuery";
import { getGeneration } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { problemError } from "../kanban/queries";

const key = ["annual-vision"];

export function useAnnualVision(options: OptionalQuery = {}) {
  return useQuery({
    ...options,
    queryKey: key,
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/annual-vision", { signal });
      if (!data) throw new HttpError(response.status);
      return data;
    }),
  });
}

export function useVisionHistory() {
  return useQuery({
    ...OPTIONAL,
    queryKey: ["annual-vision-history"],
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/annual-vision/history", { signal });
      if (!data) throw new HttpError(response.status);
      return data;
    }),
  });
}

export function useSaveVision() {
  const client = useQueryClient();
  const generation = getGeneration();
  return useMutation({
    mutationFn: async (body: { year: number; text: string }) => {
      const { data, error, response } = await api.PUT("/annual-vision", { body });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSuccess: async (saved) => {
      if (generation !== getGeneration()) return;
      await client.cancelQueries({ queryKey: key });
      if (generation === getGeneration()) client.setQueryData(key, saved);
    },
  });
}
