import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { creation } from "../../api/creation";
import { api } from "../../api/client";
import { FILTERS_KEY, PROJECTS_KEY, TODAY_KEY, WEEKLY_REVIEWS_KEY } from "../kanban/queries";
import { REMINDERS_KEY } from "../reminders/queries";
import {
  useCompleteNextAction,
  useCreateNextAction,
  useCreateProject,
  useDeleteProject,
  useEditProject,
  useUpdateProjectStatus,
  type CreateNextActionBody,
  type CreateProjectBody,
} from "./queries";

vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PATCH: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));

const post = vi.mocked(api.POST);
const patch = vi.mocked(api.PATCH);
const put = vi.mocked(api.PUT);
const del = vi.mocked(api.DELETE);

const BODY: CreateProjectBody = {
  title: "Armar el huerto",
  segment_id: "50000000-0000-4000-8000-000000000001",
  status: "future",
};

function setup(onCreated: (body: CreateProjectBody) => void) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const invalidate = vi.spyOn(queryClient, "invalidateQueries");
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  return { invalidate, ...renderHook(() => useCreateProject(onCreated), { wrapper }) };
}

describe("useCreateProject", () => {
  beforeEach(() => {
    post.mockReset();
  });

  it("refresca todas las vistas de proyectos, también las inactivas, antes de avisar", async () => {
    post.mockResolvedValueOnce({
      data: {} as never,
      response: new Response(null, { status: 201 }),
    });
    const onCreated = vi.fn();
    const { result, invalidate } = setup(onCreated);

    act(() => {
      result.current.mutate(creation(BODY));
    });

    await waitFor(() => {
      expect(onCreated).toHaveBeenCalledWith(BODY);
    });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: PROJECTS_KEY, refetchType: "all" });
    expect(invalidate.mock.invocationCallOrder[0]).toBeLessThan(
      onCreated.mock.invocationCallOrder[0],
    );
  });

  it("avisa aunque el diálogo ya se haya desmontado", async () => {
    let finish!: (value: unknown) => void;
    post.mockReturnValueOnce(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    const onCreated = vi.fn();
    const { result, unmount } = setup(onCreated);
    act(() => {
      result.current.mutate(creation(BODY));
    });

    unmount();
    finish({ data: {}, response: new Response(null, { status: 201 }) });

    await waitFor(() => {
      expect(onCreated).toHaveBeenCalledWith(BODY);
    });
  });
});

describe("Para hoy se refresca al cambiar acciones y proyectos", () => {
  const ACTION_ID = "50000000-0000-4000-8000-000000000002";
  const PROJECT_ID = "50000000-0000-4000-8000-000000000003";

  function setup<T>(useHook: () => T) {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    return { invalidate, ...renderHook(useHook, { wrapper }) };
  }

  it("al marcar una acción hecha", async () => {
    post.mockResolvedValueOnce({
      data: {} as never,
      response: new Response(null, { status: 200 }),
    });
    const { result, invalidate } = setup(() => useCompleteNextAction());

    act(() => {
      result.current.mutate(ACTION_ID);
    });

    await waitFor(() => {
      expect(invalidate).toHaveBeenCalledWith({ queryKey: TODAY_KEY });
      // Las metas semanales muestran esas acciones (RN-50).
      expect(invalidate).toHaveBeenCalledWith({ queryKey: WEEKLY_REVIEWS_KEY });
    });
  });

  it("al marcar una acción hecha también se refrescan los recordatorios", async () => {
    post.mockResolvedValueOnce({
      data: {} as never,
      response: new Response(null, { status: 200 }),
    });
    const { result, invalidate } = setup(() => useCompleteNextAction());

    act(() => {
      result.current.mutate(ACTION_ID);
    });

    await waitFor(() => {
      expect(invalidate).toHaveBeenCalledWith({ queryKey: REMINDERS_KEY });
    });
  });

  it("al cambiar el estado de un proyecto", async () => {
    patch.mockResolvedValueOnce({
      data: {} as never,
      response: new Response(null, { status: 200 }),
    });
    const { result, invalidate } = setup(() => useUpdateProjectStatus(PROJECT_ID));

    act(() => {
      result.current.mutate({ status: "future", close_open_actions: false });
    });

    await waitFor(() => {
      expect(invalidate).toHaveBeenCalledWith({ queryKey: TODAY_KEY });
    });
  });
});

describe("useCreateNextAction", () => {
  it("manda delegated_to y follow_up_date en el body del POST cuando se pasan", async () => {
    post.mockResolvedValueOnce({
      data: {} as never,
      response: new Response(null, { status: 201 }),
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    const { result } = renderHook(() => useCreateNextAction(), { wrapper });
    const body: CreateNextActionBody = {
      title: "Pedir el presupuesto",
      context_id: "50000000-0000-4000-8000-000000000004",
      project_id: "50000000-0000-4000-8000-000000000003",
      delegated_to: "Ana",
      follow_up_date: "2026-12-20",
    };

    act(() => {
      result.current.mutate(creation(body));
    });

    await waitFor(() => {
      expect(post).toHaveBeenCalledWith("/next-actions", {
        headers: { "Idempotency-Key": expect.any(String) as unknown },
        body,
      });
    });
  });
});

describe("useEditProject", () => {
  const PROJECT_ID = "50000000-0000-4000-8000-000000000003";

  beforeEach(() => {
    put.mockReset();
  });

  it("manda título y descripción (null si la descripción queda vacía) y refresca el detalle y los listados", async () => {
    put.mockResolvedValueOnce({
      data: {} as never,
      response: new Response(null, { status: 200 }),
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    const { result } = renderHook(() => useEditProject(PROJECT_ID), { wrapper });

    act(() => {
      result.current.mutate({ title: "Armar el huerto", description: null });
    });

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/projects/{id}", {
        params: { path: { id: PROJECT_ID } },
        body: { title: "Armar el huerto", description: null },
      });
    });
    await waitFor(() => {
      expect(invalidate).toHaveBeenCalledWith({ queryKey: PROJECTS_KEY });
    });
  });
});

describe("useDeleteProject", () => {
  const PROJECT_ID = "50000000-0000-4000-8000-000000000003";
  const SEGMENT_ID = "50000000-0000-4000-8000-000000000001";
  const OTHER_PROJECT_ID = "50000000-0000-4000-8000-000000000005";
  const DETAIL_KEY = [...PROJECTS_KEY, "detail", PROJECT_ID];

  beforeEach(() => {
    del.mockReset();
  });

  function setup() {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    return {
      queryClient,
      invalidate,
      ...renderHook(() => useDeleteProject(PROJECT_ID), { wrapper }),
    };
  }

  it("al borrar, saca el detalle de la caché antes de refrescar los listados", async () => {
    del.mockResolvedValueOnce({
      error: undefined,
      response: new Response(null, { status: 204 }),
    } as never);
    const { result, queryClient, invalidate } = setup();
    queryClient.setQueryData(DETAIL_KEY, { id: PROJECT_ID });
    const remove = vi.spyOn(queryClient, "removeQueries");

    await act(async () => {
      await result.current.mutateAsync();
    });

    expect(queryClient.getQueryState(DETAIL_KEY)).toBeUndefined();
    expect(remove.mock.invocationCallOrder[0]).toBeLessThan(invalidate.mock.invocationCallOrder[0]);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: PROJECTS_KEY, refetchType: "all" });
  });

  it("el filtro guardado del tablero deja de apuntar al proyecto borrado y el resto no cambia", async () => {
    del.mockResolvedValueOnce({
      error: undefined,
      response: new Response(null, { status: 204 }),
    } as never);
    const { result, queryClient } = setup();
    queryClient.setQueryData(FILTERS_KEY, {
      segment_id: SEGMENT_ID,
      project_id: PROJECT_ID,
      show_paused: true,
    });

    await act(async () => {
      await result.current.mutateAsync();
    });

    expect(queryClient.getQueryData(FILTERS_KEY)).toEqual({
      segment_id: SEGMENT_ID,
      project_id: null,
      show_paused: true,
    });
  });

  it("un filtro guardado de otro proyecto no se toca", async () => {
    del.mockResolvedValueOnce({
      error: undefined,
      response: new Response(null, { status: 204 }),
    } as never);
    const { result, queryClient } = setup();
    const saved = { segment_id: null, project_id: OTHER_PROJECT_ID, show_paused: false };
    queryClient.setQueryData(FILTERS_KEY, saved);

    await act(async () => {
      await result.current.mutateAsync();
    });

    expect(queryClient.getQueryData(FILTERS_KEY)).toEqual(saved);
  });

  it("un 404 project-not-found cuenta como borrado", async () => {
    del.mockResolvedValueOnce({
      error: {
        type: "about:blank",
        title: "No encontrado",
        status: 404,
        code: "project-not-found",
      },
      response: new Response(null, { status: 404 }),
    });
    const { result } = setup();

    await act(async () => {
      await result.current.mutateAsync();
    });

    await waitFor(() => {
      expect(result.current.isSuccess).toBe(true);
    });
  });

  it("un 5xx falla y no saca el detalle de la caché", async () => {
    del.mockResolvedValueOnce({
      error: { type: "about:blank", title: "Error", status: 500, code: "internal-error" },
      response: new Response(null, { status: 500 }),
    });
    const { result, queryClient } = setup();
    queryClient.setQueryData(DETAIL_KEY, { id: PROJECT_ID });

    await act(async () => {
      await expect(result.current.mutateAsync()).rejects.toMatchObject({ status: 500 });
    });

    expect(queryClient.getQueryState(DETAIL_KEY)).toBeDefined();
  });
});
