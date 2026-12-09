import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { TODAY_KEY, useBatchDone } from "./queries";

vi.mock("../../api/client", () => ({ api: { POST: vi.fn() } }));

const post = vi.mocked(api.POST);

describe("useBatchDone", () => {
  beforeEach(() => {
    post.mockReset();
  });

  it("refresca Para hoy además del tablero", async () => {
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
    });
  });
});
