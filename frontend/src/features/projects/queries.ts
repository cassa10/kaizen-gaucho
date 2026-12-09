import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { HttpError } from "../inbox/queries";
import { PROJECTS_KEY, SEGMENTS_KEY, problemError } from "../kanban/queries";

export type Project = components["schemas"]["Project"];
export type ProjectStatus = components["schemas"]["ProjectStatus"];
export type CreateProjectBody = components["schemas"]["CreateProjectRequest"];

const SEGMENT_NOT_FOUND_CODE = "segment-not-found";

/** Proyectos de un estado. La clave cuelga de ["projects"]: crear uno refresca todas las vistas. */
export function useProjectsByStatus(status: ProjectStatus) {
  return useQuery({
    queryKey: [...PROJECTS_KEY, status],
    queryFn: async () => {
      const { data, response } = await api.GET("/projects", { params: { query: { status } } });
      if (!data) throw new HttpError(response.status);
      return data.projects;
    },
  });
}

export function isSegmentGone(error: unknown): boolean {
  return error instanceof HttpError && error.code === SEGMENT_NOT_FOUND_CODE;
}

/** onCreated vive en el onSuccess del hook y no en mutate(): corre aunque el diálogo ya se haya cerrado. */
export function useCreateProject(onCreated: (body: CreateProjectBody) => void) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: CreateProjectBody) => {
      const { data, error, response } = await api.POST("/projects", { body });
      if (!data) throw problemError(response.status, error);
      return data;
    },
    // "all": la pestaña de destino ya no tiene observador, y se refresca antes de pasar a ella.
    onSuccess: async (_project, body) => {
      await queryClient.invalidateQueries({ queryKey: PROJECTS_KEY, refetchType: "all" });
      onCreated(body);
    },
    // Un 404 significa que la lista de segmentos que se ve está vieja.
    onError: (error) => {
      if (isSegmentGone(error)) return queryClient.invalidateQueries({ queryKey: SEGMENTS_KEY });
    },
  });
}

/** Aviso de un proyecto que no se pudo crear: segmento borrado y 422 con motivo tienen su propio texto. */
export function projectFailure(error: unknown): string {
  if (error instanceof HttpError) {
    if (error.code === SEGMENT_NOT_FOUND_CODE) return strings.projects.errors.segmentGone;
    if (error.status === 422) {
      return error.reason === undefined
        ? strings.projects.errors.invalid
        : strings.projects.errors.unprocessable(error.reason);
    }
  }
  return strings.projects.errors.save;
}
