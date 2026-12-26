import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import {
  KANBAN_KEY,
  TODAY_KEY,
  useBatchDone,
  useMoveNextAction,
  WEEKLY_REVIEWS_KEY,
} from "./queries";

vi.mock("../../api/client", () => ({ api: { POST: vi.fn(), PATCH: vi.fn() } }));

const post = vi.mocked(api.POST);
const patch = vi.mocked(api.PATCH);

describe("useBatchDone", () => {
  beforeEach(() => {
    post.mockReset();
  });

  it("refresca Para hoy y las metas semanales además del tablero", async () => {
    post.mockResolvedValueOnce({
      data: {} as never,
      response: new Response(null, { status: 200 }),
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    const { result } = renderHook(() => useBatchDone(), { wrapper });

    act(() => {
      result.current.mutate([
        "50000000-0000-4000-8000-000000000002",
        "50000000-0000-4000-8000-000000000003",
      ]);
    });

    await waitFor(() => {
      expect(invalidate).toHaveBeenCalledWith({ queryKey: TODAY_KEY });
      expect(invalidate).toHaveBeenCalledWith({ queryKey: WEEKLY_REVIEWS_KEY });
    });
  });
});

describe("useMoveNextAction", () => {
  beforeEach(() => {
    patch.mockReset();
  });

  it("refresca el tablero y Para hoy al mover una acción", async () => {
    patch.mockResolvedValueOnce({
      data: {} as never,
      response: new Response(null, { status: 204 }),
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    const { result } = renderHook(() => useMoveNextAction(), { wrapper });

    act(() => {
      result.current.mutate({
        id: "50000000-0000-4000-8000-000000000002",
        contextId: "50000000-0000-4000-8000-000000000004",
        delegatedTo: "Ana",
        followUpDate: "2026-12-20",
      });
    });

    await waitFor(() => {
      expect(invalidate).toHaveBeenCalledWith({ queryKey: KANBAN_KEY });
      expect(invalidate).toHaveBeenCalledWith({ queryKey: TODAY_KEY });
    });
  });

  it("manda delegated_to y follow_up_date en el body del PATCH cuando se pasan", async () => {
    patch.mockResolvedValueOnce({
      data: {} as never,
      response: new Response(null, { status: 204 }),
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    const { result } = renderHook(() => useMoveNextAction(), { wrapper });

    act(() => {
      result.current.mutate({
        id: "50000000-0000-4000-8000-000000000002",
        contextId: "50000000-0000-4000-8000-000000000004",
        delegatedTo: "Ana",
        followUpDate: "2026-12-20",
      });
    });

    await waitFor(() => {
      expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
        params: { path: { id: "50000000-0000-4000-8000-000000000002" } },
        body: {
          context_id: "50000000-0000-4000-8000-000000000004",
          delegated_to: "Ana",
          follow_up_date: "2026-12-20",
        },
      });
    });
  });
});
