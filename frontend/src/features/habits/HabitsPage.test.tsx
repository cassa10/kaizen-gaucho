import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { HabitsPage } from "./HabitsPage";

vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), POST: vi.fn() } }));

const t = strings.habits;
const saved = { id: "id", name: "Leer", frequency: "monthly", goal_days: 10 } as const;

beforeEach(() => {
  vi.resetAllMocks();
});

function show() {
  vi.mocked(api.GET).mockResolvedValueOnce({ data: { habits: [] }, response: new Response() });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <ErrorDialogProvider>
        <MemoryRouter initialEntries={["/habitos"]}>
          <HabitsPage />
        </MemoryRouter>
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
}

it("valida el rango semanal y refleja el alta con objetivo mensual", async () => {
  show();
  expect(await screen.findByRole("heading", { name: t.empty })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: t.create }));
  const editor = within(await screen.findByRole("dialog", { name: t.add }));
  fireEvent.change(editor.getByRole("textbox", { name: t.name }), { target: { value: "Leer" } });
  fireEvent.change(editor.getByRole("spinbutton", { name: t.goal }), { target: { value: "10" } });
  fireEvent.click(editor.getByRole("button", { name: t.create }));
  expect(editor.getByRole("alert").textContent).toBe(t.goalError(7));
  expect(api.POST).not.toHaveBeenCalled();

  fireEvent.click(editor.getByRole("radio", { name: t.frequencies.monthly }));
  vi.mocked(api.POST).mockResolvedValueOnce({ data: saved, response: new Response() });
  vi.mocked(api.GET).mockResolvedValueOnce({ data: { habits: [saved] }, response: new Response() });
  fireEvent.click(editor.getByRole("button", { name: t.create }));
  expect(await screen.findByRole("heading", { name: "Leer" })).toBeTruthy();
  expect(screen.getByText("10 días por mes")).toBeTruthy();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(api.POST).toHaveBeenCalledWith("/habits", {
    body: { name: "Leer", frequency: "monthly", goal_days: 10 },
    headers: { "Idempotency-Key": expect.any(String) as unknown },
  });
});

it("asocia la validación del servidor con los campos del formulario", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: t.create }));
  const editor = within(await screen.findByRole("dialog", { name: t.add }));
  const name = editor.getByRole("textbox", { name: t.name });
  fireEvent.change(name, { target: { value: "Leer" } });
  fireEvent.change(editor.getByRole("spinbutton", { name: t.goal }), { target: { value: "2" } });
  vi.mocked(api.POST).mockResolvedValueOnce({
    response: new Response(null, { status: 422 }),
    error: {
      status: 422,
      title: "Datos inválidos",
      type: "https://example.test/validation-error",
      code: "validation-error",
      errors: [
        { field: "name", message: t.nameError },
        { field: "frequency", message: "Elegí una frecuencia semanal o mensual." },
      ],
    },
  });
  fireEvent.click(editor.getByRole("button", { name: t.create }));
  expect(await editor.findByText(t.nameError)).toBeTruthy();
  expect(name.getAttribute("aria-describedby")).toBe("habit-name-error");
  expect(await editor.findByText("Elegí una frecuencia semanal o mensual.")).toBeTruthy();
});
