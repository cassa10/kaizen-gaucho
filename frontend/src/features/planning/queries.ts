import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { getGeneration } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { problemError } from "../kanban/queries";

const key = ["annual-vision"];

export function useAnnualVision() {
  return useQuery({
    queryKey: key,
    queryFn: async () => {
      const { data, response } = await api.GET("/annual-vision");
      if (!data) throw new HttpError(response.status);
      return data;
    },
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
