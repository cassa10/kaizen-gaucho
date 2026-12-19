import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { classifyError } from "../../shared/lib/classifyError";
import { endSession, startSession } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { useMe } from "./queries";

vi.mock("../../api/client", () => ({ api: { GET: vi.fn() } }));

beforeEach(() => {
  vi.resetAllMocks();
  startSession("token", 900);
});
afterEach(endSession);

it("un fallo de /me lleva el estado HTTP: el clasificador lo distingue de un error desconocido", async () => {
  vi.mocked(api.GET).mockResolvedValue({
    error: undefined,
    response: new Response(null, { status: 503 }),
  } as never);
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );

  const { result } = renderHook(() => useMe(), { wrapper });

  await waitFor(() => {
    expect(result.current.isError).toBe(true);
  });
  expect(result.current.error).toBeInstanceOf(HttpError);
  expect(classifyError(result.current.error).kind).toBe("server");
});
