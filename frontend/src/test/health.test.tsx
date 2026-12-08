import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../api/client";
import { HealthStatus } from "../features/health/HealthStatus";
import { strings } from "../shared/lib/i18n";

// Se mockea el cliente y no fetch: openapi-fetch arma new Request("/api/v1/health") con URL relativa, y Node la rechaza.
vi.mock("../api/client", () => ({ api: { GET: vi.fn() } }));

const getHealth = vi.mocked(api.GET);

function renderHealthStatus() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <HealthStatus />
    </QueryClientProvider>,
  );
}

describe("HealthStatus", () => {
  beforeEach(() => {
    getHealth.mockReset();
  });

  it("muestra la versión de la API cuando /health responde ok", async () => {
    getHealth.mockResolvedValueOnce({
      data: { status: "ok", version: "1.2.3" },
      response: new Response(),
    });

    renderHealthStatus();

    expect(await screen.findByText(strings.health.version("1.2.3"))).toHaveProperty(
      "textContent",
      strings.health.version("1.2.3"),
    );
    expect(getHealth).toHaveBeenCalledWith("/health");
  });

  it("muestra un aviso calmo cuando /health responde con error", async () => {
    getHealth.mockResolvedValueOnce({
      error: {
        type: "https://kaizenc.jocasforge.com.ar/problems/internal-error",
        title: "Internal Server Error",
        status: 500,
        code: "internal-error",
      },
      response: new Response(null, { status: 500 }),
    });

    renderHealthStatus();

    expect(await screen.findByText(strings.health.error)).toHaveProperty(
      "textContent",
      strings.health.error,
    );
  });
});
