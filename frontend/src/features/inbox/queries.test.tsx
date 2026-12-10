import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { TODAY_KEY } from "../kanban/queries";
import { useProcessInboxItem, type InboxBody } from "./queries";

vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), POST: vi.fn() } }));

const post = vi.mocked(api.POST);

const ID = "d0000000-0000-4000-8000-000000000001";
const IDS = {
  segment_id: "50000000-0000-4000-8000-000000000001",
  context_id: "60000000-0000-4000-8000-000000000002",
};

function setup() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const invalidate = vi.spyOn(queryClient, "invalidateQueries");
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  return { invalidate, ...renderHook(() => useProcessInboxItem(), { wrapper }) };
}

async function process(body: InboxBody) {
  post.mockResolvedValueOnce({ data: {} as never, response: new Response(null, { status: 200 }) });
  const { result, invalidate } = setup();
  act(() => {
    result.current.mutate({ id: ID, body });
  });
  await waitFor(() => {
    expect(result.current.isSuccess).toBe(true);
  });
  return invalidate;
}

describe("useProcessInboxItem", () => {
  beforeEach(() => {
    post.mockReset();
  });

  it("al delegar también refresca Hoy, para que la espera aparezca sin recargar", async () => {
    const invalidate = await process({
      outcome: "next_action",
      ...IDS,
      delegated_to: "Ana",
      follow_up_date: "2026-12-20",
    });

    expect(invalidate).toHaveBeenCalledWith({ queryKey: TODAY_KEY });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["inbox-items"] });
  });

  it("sin delegar no toca Hoy", async () => {
    const invalidate = await process({ outcome: "next_action", ...IDS });

    expect(invalidate).not.toHaveBeenCalledWith({ queryKey: TODAY_KEY });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["inbox-items"] });
  });
});
