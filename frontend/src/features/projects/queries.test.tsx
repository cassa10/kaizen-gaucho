import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { creation } from "../../api/creation";
import { api } from "../../api/client";
import { PROJECTS_KEY, TODAY_KEY } from "../kanban/queries";
import { REMINDERS_KEY } from "../reminders/queries";
import {
  useCompleteNextAction,
  useCreateNextAction,
  useCreateProject,
  useUpdateProjectStatus,
  type CreateNextActionBody,
  type CreateProjectBody,
} from "./queries";

vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), POST: vi.fn(), PATCH: vi.fn() } }));

const post = vi.mocked(api.POST);
const patch = vi.mocked(api.PATCH);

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
