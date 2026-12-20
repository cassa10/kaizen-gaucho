import { screen } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { PlanningPage } from "./PlanningPage";

vi.mock("../../api/client", () => ({ api: { GET: vi.fn() } }));

beforeEach(() => vi.resetAllMocks());

it("muestra el adelanto de la visión anual", async () => {
  vi.mocked(api.GET).mockImplementation((path) =>
    Promise.resolve({
      data:
        path === "/monthly-reviews"
          ? {
              configured: true,
              current_month: "2026-12-01",
              reviews: [{ month_start: "2026-12-01", steps_completed: 2 }],
            }
          : { year: 2026, text: "Vivir con calma", updated_on: "2026-01-01", renewal_due: false },
      response: new Response(),
    }),
  );
  renderLoadFailure(<PlanningPage />);

  expect(await screen.findByText("Vivir con calma")).toBeTruthy();
  await screen.findByText("1 revisión pendiente");
  const monthly = screen.getByRole("link", { name: /Revisión mensual/ });
  expect(monthly.getAttribute("href")).toBe("/planificacion/revision-mensual");
  expect(monthly.textContent).toContain("1 revisión pendiente");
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
