import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { CreationHeaders } from "../../api/creation";
import type { components } from "../../api/generated/schema";
import { read } from "../../state/read";
import { getGeneration } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { NOTES_KEY, problemError } from "../kanban/queries";
import type { OptionalQuery } from "../../state/optionalQuery";

export type Resource = components["schemas"]["Resource"];
type ResourceInput = components["schemas"]["ResourceInput"];
export const RESOURCES_KEY = ["resources"];

async function listResources(signal: AbortSignal) {
  const { data, response } = await api.GET("/resources", { signal });
  if (!data) throw new HttpError(response.status);
  return data;
}

export function useResources(options: OptionalQuery = {}) {
  return useQuery({ ...options, queryKey: RESOURCES_KEY, queryFn: read(listResources) });
}

type ResourceList = Awaited<ReturnType<typeof listResources>>;

/** Un recurso que ya no está en el servidor: se vuelve a pedir la lista para que la pantalla lo saque. */
function refetchIfMissing(client: QueryClient, generation: number, error: unknown) {
  if (generation === getGeneration() && error instanceof HttpError && error.status === 404)
    void client.invalidateQueries({ queryKey: RESOURCES_KEY });
}

/** Alta sin id, edición con id. Cada envío arma su Idempotency-Key (ADR-0021). */
export function useSaveResource() {
  const client = useQueryClient();
  const generation = getGeneration();
  return useMutation({
    mutationFn: async ({
      id,
      body,
      headers,
    }: {
      id?: string;
      body: ResourceInput;
      headers?: CreationHeaders;
    }) => {
      const { data, error, response } = id
        ? await api.PUT("/resources/{id}", { params: { path: { id } }, body })
        : await api.POST("/resources", { body, headers });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSuccess: async (saved) => {
      if (generation !== getGeneration()) return;
      await client.cancelQueries({ queryKey: RESOURCES_KEY });
      if (generation !== getGeneration()) return;
      client.setQueryData<ResourceList>(
        RESOURCES_KEY,
        (old) =>
          old && {
            resources: old.resources.some((r) => r.id === saved.id)
              ? old.resources.map((r) => (r.id === saved.id ? saved : r))
              : [...old.resources, saved],
          },
      );
      // Las notas muestran el nombre del recurso.
      void client.invalidateQueries({ queryKey: NOTES_KEY });
    },
    onError: (error) => {
      refetchIfMissing(client, generation, error);
    },
  });
}

/** Archivar (PUT) y volver a activar (DELETE) el mismo recurso. */
export function useArchiveResource() {
  const client = useQueryClient();
  const generation = getGeneration();
  return useMutation({
    mutationFn: async ({ id, archived }: { id: string; archived: boolean }) => {
      const params = { path: { id } };
      const { response, error } = archived
        ? await api.PUT("/resources/{id}/archive", { params })
        : await api.DELETE("/resources/{id}/archive", { params });
      if (!response.ok) throw problemError(response.status, error);
    },
    onSuccess: async (_, { id, archived }) => {
      if (generation !== getGeneration()) return;
      await client.cancelQueries({ queryKey: RESOURCES_KEY });
      if (generation !== getGeneration()) return;
      client.setQueryData<ResourceList>(
        RESOURCES_KEY,
        (old) =>
          old && {
            resources: old.resources.map((r) => (r.id === id ? { ...r, archived } : r)),
          },
      );
    },
    onError: (error) => {
      refetchIfMissing(client, generation, error);
    },
  });
}

export function useRemoveResource() {
  const client = useQueryClient();
  const generation = getGeneration();
  return useMutation({
    mutationFn: async (id: string) => {
      const { response, error } = await api.DELETE("/resources/{id}", {
        params: { path: { id } },
      });
      // Un 404 quiere decir que ya no existe: para la baja es lo mismo que borrarlo.
      if (!response.ok && response.status !== 404) throw problemError(response.status, error);
    },
    onSuccess: async (_, id) => {
      if (generation !== getGeneration()) return;
      await client.cancelQueries({ queryKey: RESOURCES_KEY });
      if (generation !== getGeneration()) return;
      client.setQueryData<ResourceList>(
        RESOURCES_KEY,
        (old) => old && { resources: old.resources.filter((r) => r.id !== id) },
      );
      void client.invalidateQueries({ queryKey: NOTES_KEY });
    },
    onError: (error) => {
      refetchIfMissing(client, generation, error);
    },
  });
}
