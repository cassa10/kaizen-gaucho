import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { CreationHeaders } from "../../api/creation";
import type { components } from "../../api/generated/schema";
import { read } from "../../state/read";
import { getGeneration } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { NOTES_KEY, PROJECTS_KEY, problemError } from "../kanban/queries";
import { AREAS_KEY } from "../planning/areaQueries";
import type { OptionalQuery } from "../../state/optionalQuery";
import { READINGS_KEY, type ReadingList } from "./readingQueries";
import { RESOURCES_KEY } from "./resourceQueries";

export type Note = components["schemas"]["Note"];
type NoteInput = components["schemas"]["NoteInput"];
type NotePlaceInput = components["schemas"]["NotePlaceInput"];

/** Lo que cuenta como sin clasificar: las pendientes (RN-72) también, aunque sigan en Proyectos. */
export const isUnfiled = (note: Note) => note.place.type === "unfiled" || note.pending;

async function listNotes(signal: AbortSignal) {
  const { data, response } = await api.GET("/notes", { signal });
  if (!data) throw new HttpError(response.status);
  return data;
}

export function useNotes(options: OptionalQuery = {}) {
  return useQuery({ ...options, queryKey: NOTES_KEY, queryFn: read(listNotes) });
}

type NoteList = Awaited<ReturnType<typeof listNotes>>;

/** Una nota que ya no está en el servidor: se vuelve a pedir la lista para que la pantalla la saque. */
function refetchIfMissing(client: QueryClient, generation: number, error: unknown) {
  if (generation === getGeneration() && error instanceof HttpError && error.status === 404)
    void client.invalidateQueries({ queryKey: NOTES_KEY });
}

/** Alta (POST) o edición (PUT) según venga el id. Cada envío arma su Idempotency-Key (ADR-0021). */
export function useSaveNote() {
  const client = useQueryClient();
  const generation = getGeneration();
  return useMutation({
    mutationFn: async (
      input:
        | { id?: undefined; body: NoteInput; headers: CreationHeaders }
        | { id: string; body: NoteInput },
    ) => {
      const { data, error, response } =
        input.id === undefined
          ? await api.POST("/notes", { body: input.body, headers: input.headers })
          : await api.PUT("/notes/{id}", { params: { path: { id: input.id } }, body: input.body });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSuccess: async (saved) => {
      if (generation !== getGeneration()) return;
      await client.cancelQueries({ queryKey: NOTES_KEY });
      if (generation !== getGeneration()) return;
      client.setQueryData<NoteList>(
        NOTES_KEY,
        (old) =>
          old && {
            notes: old.notes.some((n) => n.id === saved.id)
              ? old.notes.map((n) => (n.id === saved.id ? saved : n))
              : [saved, ...old.notes],
          },
      );
    },
    onError: (error) => {
      refetchIfMissing(client, generation, error);
    },
  });
}

export function useRemoveNote() {
  const client = useQueryClient();
  const generation = getGeneration();
  return useMutation({
    mutationFn: async (id: string) => {
      const { response, error } = await api.DELETE("/notes/{id}", { params: { path: { id } } });
      // Un 404 quiere decir que ya no existe: para la baja es lo mismo que borrarla.
      if (!response.ok && response.status !== 404) throw problemError(response.status, error);
    },
    onSuccess: async (_, id) => {
      if (generation !== getGeneration()) return;
      await client.cancelQueries({ queryKey: NOTES_KEY });
      if (generation !== getGeneration()) return;
      client.setQueryData<NoteList>(
        NOTES_KEY,
        (old) => old && { notes: old.notes.filter((n) => n.id !== id) },
      );
    },
  });
}

/** La lectura pasa a ser una nota: sale de Para leer y entra primera en Notas. */
export function useConvertReading() {
  const client = useQueryClient();
  const generation = getGeneration();
  return useMutation({
    mutationFn: async ({ id, comment }: { id: string; comment: string }) => {
      const { data, error, response } = await api.POST("/readings/{id}/note", {
        params: { path: { id } },
        body: { comment },
      });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSuccess: async (note) => {
      if (generation !== getGeneration()) return;
      await client.cancelQueries({ queryKey: READINGS_KEY });
      await client.cancelQueries({ queryKey: NOTES_KEY });
      if (generation !== getGeneration()) return;
      client.setQueryData<ReadingList>(
        READINGS_KEY,
        (old) => old && { readings: old.readings.filter((r) => r.id !== note.id) },
      );
      client.setQueryData<NoteList>(
        NOTES_KEY,
        (old) => old && { notes: [note, ...old.notes.filter((n) => n.id !== note.id)] },
      );
      // Sin lista previa (o con una vieja), Notas la vuelve a pedir al entrar.
      void client.invalidateQueries({ queryKey: NOTES_KEY });
    },
    onError: (error) => {
      if (generation === getGeneration() && error instanceof HttpError && error.status === 404) {
        void client.invalidateQueries({ queryKey: READINGS_KEY });
        refetchIfMissing(client, generation, error);
      }
    },
  });
}

const PLACE_KEYS = { project: PROJECTS_KEY, area: AREAS_KEY, resource: RESOURCES_KEY };

/** Cambia el único lugar de una nota (RN-71). */
export function usePlaceNote() {
  const client = useQueryClient();
  const generation = getGeneration();
  return useMutation({
    mutationFn: async ({ id, body }: { id: string; body: NotePlaceInput }) => {
      const { data, error, response } = await api.PUT("/notes/{id}/place", {
        params: { path: { id } },
        body,
      });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    onSuccess: async (saved) => {
      if (generation !== getGeneration()) return;
      await client.cancelQueries({ queryKey: NOTES_KEY });
      if (generation !== getGeneration()) return;
      client.setQueryData<NoteList>(
        NOTES_KEY,
        (old) => old && { notes: old.notes.map((n) => (n.id === saved.id ? saved : n)) },
      );
    },
    onError: (error, { body }) => {
      refetchIfMissing(client, generation, error);
      // Un 422 en id: el lugar elegido ya no existe y la lista que se ve está vieja.
      if (
        generation === getGeneration() &&
        error instanceof HttpError &&
        error.fields.id !== undefined &&
        body.type !== "archive" &&
        body.type !== "unfiled"
      ) {
        void client.invalidateQueries({ queryKey: PLACE_KEYS[body.type] });
        void client.invalidateQueries({ queryKey: NOTES_KEY });
      }
    },
  });
}
