import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { AreasPage } from "./AreasPage";

vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));
const t = strings.areas;
const saved = { id: "1", name: "Pareja", emoji: "❤️", color: "red" } as const;
const palette = ["❤️", "👨‍👩‍👧‍👦"];

beforeEach(() => vi.resetAllMocks());

function show(empty = false) {
  vi.mocked(api.GET).mockResolvedValueOnce({
    data: { areas: empty ? [] : [saved], emojis: palette },
    response: new Response(),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <AreasPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function button(name: string) {
  return screen.getByRole("button", { name });
}

it("valida el nombre y conserva nombre, color y emoji compuesto al reintentar", async () => {
  show(true);
  fireEvent.click(await screen.findByText(t.first));
  const name = screen.getByRole("textbox");
  fireEvent.change(name, { target: { value: " ".repeat(4) } });
  expect(button(t.create)).toHaveProperty("disabled", true);
  fireEvent.change(name, { target: { value: "á".repeat(61) } });
  expect(screen.getByRole("alert").textContent).toBe(t.nameError);
  fireEvent.change(name, { target: { value: " Familia " } });
  fireEvent.click(screen.getByRole("radio", { name: palette[1] }));
  fireEvent.click(screen.getByRole("radio", { name: strings.contextColors.red }));
  const family = { ...saved, name: "Familia", emoji: palette[1] };
  vi.mocked(api.POST)
    .mockRejectedValueOnce(new Error("red"))
    .mockResolvedValueOnce({ data: family, response: new Response() });
  fireEvent.click(button(t.create));
  expect((await screen.findByRole("alert")).textContent).toBe(t.error);
  fireEvent.click(button(t.create));
  await screen.findByText("Familia");
  expect(api.POST).toHaveBeenLastCalledWith("/areas", {
    body: { name: "Familia", emoji: palette[1], color: "red" },
  });
  expect(button(t.options("Familia")).textContent).toContain(palette[1]);
});

it("quita el emoji y pide confirmación antes de eliminar", async () => {
  show();
  fireEvent.click(await screen.findByText(saved.name));
  fireEvent.click(screen.getByRole("radio", { name: t.none }));
  vi.mocked(api.PUT).mockResolvedValueOnce({
    data: { ...saved, emoji: "" },
    response: new Response(),
  });
  fireEvent.click(button(strings.planning.update));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  expect(api.PUT).toHaveBeenCalledWith("/areas/{id}", {
    params: { path: { id: "1" } },
    body: { name: "Pareja", emoji: "", color: "red" },
  });
  expect(button(t.options("Pareja")).textContent).toBe("Pareja");
  fireEvent.click(button(t.options("Pareja")));
  fireEvent.click(button(t.remove));
  fireEvent.click(button(strings.planning.cancel));
  expect(api.DELETE).not.toHaveBeenCalled();
  fireEvent.click(button(t.remove));
  expect(screen.getByText(t.confirm("Pareja"))).toBeTruthy();
  vi.mocked(api.DELETE).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 204 }),
  });
  fireEvent.click(button(t.remove));
  await screen.findByText(t.first);
  expect(api.DELETE).toHaveBeenCalledWith("/areas/{id}", { params: { path: { id: "1" } } });
});

it("elige por categoría, cancela y pega un emoji fuera de los accesos rápidos", async () => {
  show();
  fireEvent.click(await screen.findByText(saved.name));
  expect(api.GET).toHaveBeenCalledTimes(1);
  vi.mocked(api.GET).mockResolvedValueOnce({
    data: { "Smileys & Emotion": ["❤️"], Flags: ["🇦🇷"], "People & Body": ["👩🏽‍💻"] },
    response: new Response(),
  });
  fireEvent.click(button(t.more));
  fireEvent.change(await screen.findByRole("combobox"), { target: { value: "Flags" } });
  fireEvent.click(screen.getByRole("radio", { name: "🇦🇷" }));
  fireEvent.click(button(t.choose));
  expect(screen.getByRole("radio", { name: "🇦🇷" })).toHaveProperty("checked", true);
  fireEvent.click(button(t.more));
  const paste = screen.getByLabelText(t.paste);
  fireEvent.change(paste, { target: { value: "❤️❤️" } });
  expect(button(t.choose)).toHaveProperty("disabled", true);
  expect(screen.getByRole("alert").textContent).toBe(t.invalidEmoji);
  fireEvent.change(paste, { target: { value: " 👩🏽‍💻 " } });
  fireEvent.click(button(t.choose));
  expect(screen.getByRole("radio", { name: "👩🏽‍💻" })).toHaveProperty("checked", true);
  fireEvent.click(button(t.more));
  fireEvent(
    screen.getByRole("dialog", { name: t.picker }),
    new Event("cancel", { cancelable: true }),
  );
  expect(screen.getByRole("radio", { name: "👩🏽‍💻" })).toHaveProperty("checked", true);
  expect(api.GET).toHaveBeenCalledTimes(2);
});

it("permite volver a cargar las áreas", async () => {
  vi.mocked(api.GET).mockRejectedValueOnce(new Error("red"));
  show();
  fireEvent.click(await screen.findByText(strings.planning.retry));
  await screen.findByText(saved.name);
});
