import { screen } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { PlanningPage } from "./PlanningPage";

vi.mock("../../api/client", () => ({ api: { GET: vi.fn() } }));

beforeEach(() => vi.resetAllMocks());

it("muestra el adelanto de la visión anual", async () => {
  vi.mocked(api.GET).mockResolvedValue({
    data: { year: 2026, text: "Vivir con calma", updated_at: "2026-01-01T00:00:00Z" },
    response: new Response(),
  } as never);
  renderLoadFailure(<PlanningPage />);

  expect(await screen.findByText("Vivir con calma")).toBeTruthy();
});

it("si la visión no carga (es un adelanto), la pantalla sigue y la tarjeta pide escribirla", async () => {
  vi.spyOn(console, "error").mockImplementation(() => undefined);
  vi.mocked(api.GET).mockResolvedValue({
    error: undefined,
    response: new Response(null, { status: 500 }),
  } as never);
  renderLoadFailure(<PlanningPage />);

  expect(await screen.findByText(strings.planning.visionPrompt)).toBeTruthy();
  expect(screen.getByRole("heading", { level: 1, name: strings.shell.planning })).toBeTruthy();
  expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
});
