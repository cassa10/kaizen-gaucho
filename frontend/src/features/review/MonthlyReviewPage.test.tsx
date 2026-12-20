import { fireEvent, screen, within } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { findStatusWith } from "../../test/status";
import { MonthlyReviewPage } from "./MonthlyReviewPage";

vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), PUT: vi.fn() } }));
const get = vi.mocked(api.GET);
const put = vi.mocked(api.PUT);
const t = strings.monthlyReview;
const march = "2028-03-01";
const april = "2028-04-01";

function mockList(steps: number, renewalDue = false) {
  get.mockImplementation((path) => {
    if (path === "/annual-vision") {
      return Promise.resolve({
        data: { year: 2028, text: "", renewal_due: renewalDue },
        response: new Response(),
      });
    }
    return Promise.resolve({
      data: {
        configured: true,
        current_month: april,
        reviews: [
          { month_start: march, steps_completed: steps },
          { month_start: april, steps_completed: 0 },
        ],
      },
      response: new Response(),
    });
  });
}

beforeEach(() => vi.resetAllMocks());

it("reanuda el mes pendiente más antiguo y permite elegir el nuevo", async () => {
  mockList(1);
  renderLoadFailure(<MonthlyReviewPage />);
  await findStatusWith(t.progress(1));
  const month = screen.getByRole("combobox", { name: t.period });
  expect(month).toHaveProperty("value", march);
  expect(screen.getByRole("link", { name: strings.planning.areas }).getAttribute("href")).toBe(
    "/planificacion/areas",
  );
  const steps = within(screen.getByRole("list")).getAllByRole("listitem");
  expect(steps.map((step) => within(step).getByRole("heading").textContent)).toEqual(
    t.steps.map((step) => step.title),
  );
  expect(steps[1].getAttribute("aria-current")).toBe("step");
  fireEvent.change(month, { target: { value: april } });
  expect(screen.getByRole("link", { name: strings.shell.projects })).toBeTruthy();
  expect(screen.getByRole("link", { name: strings.planning.goals })).toBeTruthy();
  expect(put).not.toHaveBeenCalled();
});

it("reutiliza renewal_due y completa el mes al confirmar el último paso", async () => {
  mockList(4, true);
  put.mockImplementation(() => {
    mockList(5, true);
    return Promise.resolve({
      data: { month_start: march, steps_completed: 5 },
      response: new Response(),
    });
  });
  renderLoadFailure(<MonthlyReviewPage />);

  const notice = await findStatusWith(`${strings.planning.renewalDue} ${strings.planning.renew}`);
  expect(within(notice).getByRole("link").getAttribute("href")).toBe("/planificacion/vision-anual");
  fireEvent.click(screen.getByRole("button", { name: t.finish }));
  await findStatusWith(t.complete);
  expect(screen.queryByRole("button", { name: t.finish })).toBeNull();
  expect(put).toHaveBeenCalledWith("/monthly-reviews/{month_start}", {
    params: { path: { month_start: march } },
    body: { steps_completed: 5 },
    signal: undefined,
  });
  fireEvent.change(screen.getByRole("combobox", { name: t.period }), { target: { value: april } });
  await findStatusWith(t.progress(0));
});

it("si falla el guardado conserva el paso y reintenta el mismo avance", async () => {
  mockList(3);
  put.mockRejectedValueOnce(new Error("red")).mockImplementation(() => {
    mockList(4);
    return Promise.resolve({
      data: { month_start: march, steps_completed: 4 },
      response: new Response(),
    });
  });
  renderLoadFailure(<MonthlyReviewPage />);
  fireEvent.click(await screen.findByRole("button", { name: t.next }));
  const dialog = await screen.findByRole("alertdialog");
  await findStatusWith(t.progress(3));
  fireEvent.click(within(dialog).getByRole("button", { name: strings.errors.retry }));
  await findStatusWith(t.progress(4));
  expect(screen.queryByRole("link", { name: strings.planning.renew })).toBeNull();
  expect(screen.getByRole("link", { name: strings.planning.vision })).toBeTruthy();
});

it.each([false, true])("explica el estado sin pendientes, con agenda %s", async (configured) => {
  get.mockResolvedValue({
    data: { configured, current_month: april, reviews: [] },
    response: new Response(),
  });
  renderLoadFailure(<MonthlyReviewPage />);
  expect(
    await screen.findByText(configured ? t.notDue : t.notConfigured, { exact: false }),
  ).toBeTruthy();
  expect(screen.getByRole("link", { name: strings.shell.settings }).getAttribute("href")).toBe(
    "/configuracion",
  );
});
