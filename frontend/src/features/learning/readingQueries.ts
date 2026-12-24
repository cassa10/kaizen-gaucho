import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { CreationHeaders } from "../../api/creation";
import type { components } from "../../api/generated/schema";
import { read } from "../../state/read";
import { getGeneration } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { problemError } from "../kanban/queries";

export type Reading = components["schemas"]["Reading"];
export type ReadingStatus = components["schemas"]["ReadingStatus"];
type ReadingInput = components["schemas"]["ReadingInput"];
type ReadingUpdate = components["schemas"]["ReadingUpdate"];
export const READINGS_KEY = ["readings"];

async function listReadings(signal: AbortSignal) {
  const { data, response } = await api.GET("/readings", { signal });
  if (!data) throw new HttpError(response.status);
  return data;
}

export function useReadings() {
  return useQuery({ queryKey: READINGS_KEY, queryFn: read(listReadings) });
}

export type ReadingList = Awaited<ReturnType<typeof listReadings>>;

/** Una lectura que ya no está en el servidor: se vuelve a pedir la lista para que la pantalla la saque. */
function refetchIfMissing(client: QueryClient, generation: number, error: unknown) {
  if (generation === getGeneration() && error instanceof HttpError && error.status === 404)
    void client.invalidateQueries({ queryKey: READINGS_KEY });
}

/** Alta (POST) o edición (PUT) según venga el id. Cada envío arma su Idempotency-Key (ADR-0021). */
export function useSaveReading() {
  const client = useQueryClient();
  const generation = getGeneration();
  return useMutation({
    mutationFn: async (
      input:
        | { id?: undefined; body: ReadingInput; headers: CreationHeaders }
        | { id: string; body: ReadingUpdate },
    ) => {
      const { data, error, response } =
        input.id === undefined
          ? await api.POST("/readings", { body: input.body, headers: input.headers })
          : await api.PUT("/readings/{id}", {
              params: { path: { id: input.id } },
              body: input.body,
            });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSuccess: async (saved) => {
      if (generation !== getGeneration()) return;
      await client.cancelQueries({ queryKey: READINGS_KEY });
      if (generation !== getGeneration()) return;
      client.setQueryData<ReadingList>(
        READINGS_KEY,
        (old) =>
          old && {
            readings: old.readings.some((r) => r.id === saved.id)
              ? old.readings.map((r) => (r.id === saved.id ? saved : r))
              : [saved, ...old.readings],
          },
      );
    },
    onError: (error) => {
      refetchIfMissing(client, generation, error);
    },
  });
}

export function useRemoveReading() {
  const client = useQueryClient();
  const generation = getGeneration();
  return useMutation({
    mutationFn: async (id: string) => {
      const { response, error } = await api.DELETE("/readings/{id}", {
        params: { path: { id } },
      });
      // Un 404 quiere decir que ya no existe: para la baja es lo mismo que borrarla.
      if (!response.ok && response.status !== 404) throw problemError(response.status, error);
    },
    onSuccess: async (_, id) => {
      if (generation !== getGeneration()) return;
      await client.cancelQueries({ queryKey: READINGS_KEY });
      if (generation !== getGeneration()) return;
      client.setQueryData<ReadingList>(
        READINGS_KEY,
        (old) => old && { readings: old.readings.filter((r) => r.id !== id) },
      );
    },
  });
}
