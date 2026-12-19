import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import type { Area } from "./areaQueries";
import { AreasPage } from "./AreasPage";

vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));
const t = strings.areas;
const saved = { id: "1", name: "Pareja", emoji: "❤️", color: "red", priority: false } as const;
const palette = ["❤️", "👨‍👩‍👧‍👦"];

beforeEach(() => vi.resetAllMocks());

function show(empty = false, areas: Area[] = [saved]) {
  vi.mocked(api.GET).mockResolvedValueOnce({
    data: { areas: empty ? [] : areas.map((area) => ({ ...area, recent: [] })), emojis: palette },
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
  return client;
}

function button(name: string) {
  return screen.getByRole("button", { name });
}

it("recomienda dos sin impedir una tercera y retira el consejo al desmarcar", async () => {
  show(false, [
    saved,
    ...["Trabajo", "Salud"].map((name) => ({
      ...saved,
      id: name,
      name,
      priority: true,
    })),
  ]);
  const label = t.priorityFor(saved.name);
  await screen.findByRole("button", { name: label });
  expect(screen.queryByText(t.less)).toBeNull();
  vi.mocked(api.PUT)
    .mockRejectedValueOnce(new Error("red"))
    .mockResolvedValueOnce({ data: { ...saved, priority: true }, response: new Response() })
    .mockResolvedValueOnce({ data: saved, response: new Response() });
  fireEvent.click(button(label));
  await screen.findByRole("alert");
  expect(button(label).getAttribute("aria-pressed")).toBe("false");
  fireEvent.click(button(label));
  await screen.findByText(t.less);
  expect(button(label).getAttribute("aria-pressed")).toBe("true");
  expect(api.PUT).toHaveBeenLastCalledWith("/areas/{id}", {
    params: { path: { id: "1" } },
    body: { name: "Pareja", color: "red", emoji: "❤️", priority: true },
  });
  fireEvent.click(button(label));
  await waitFor(() => {
    expect(screen.queryByText(t.less)).toBeNull();
  });
  expect(button(label).getAttribute("aria-pressed")).toBe("false");
});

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
  fireEvent.click(screen.getByRole("switch"));
  const family = { ...saved, priority: true, name: "Familia", emoji: palette[1] };
  vi.mocked(api.POST)
    .mockRejectedValueOnce(new Error("red"))
    .mockResolvedValueOnce({ data: family, response: new Response() });
  fireEvent.click(button(t.create));
  expect((await screen.findByRole("alert")).textContent).toBe(t.error);
  fireEvent.click(button(t.create));
  await screen.findByText("Familia");
  expect(api.POST).toHaveBeenLastCalledWith("/areas", {
    body: { name: "Familia", emoji: palette[1], color: "red", priority: true },
  });
  expect(screen.getByText("Familia").parentElement?.textContent).toContain(palette[1]);
});

it("quita el emoji y pide confirmación antes de eliminar", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: t.options(saved.name) }));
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
    body: { name: "Pareja", emoji: "", color: "red", priority: false },
  });
  expect(screen.getByText("Pareja").parentElement?.textContent).toBe("Pareja");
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

it("avisa que se eliminan los objetivos del área y los vuelve a pedir, junto con los proyectos, al eliminarla", async () => {
  const client = show();
  client.setQueryData(["goals"], { goals: [] });
  client.setQueryData(["projects"], { projects: [] });
  fireEvent.click(await screen.findByRole("button", { name: t.options(saved.name) }));
  fireEvent.click(button(t.remove));
  expect(screen.getByText(/sus proyectos quedan sin vínculo/)).toBeTruthy();
  vi.mocked(api.DELETE).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 204 }),
  });
  fireEvent.click(button(t.remove));
  await screen.findByText(t.first);
  expect(client.getQueryState(["goals"])?.isInvalidated).toBe(true);
  expect(client.getQueryState(["projects"])?.isInvalidated).toBe(true);
});

it("elige por categoría, cancela y pega un emoji fuera de los accesos rápidos", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: t.options(saved.name) }));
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

it("guarda una primera evaluación recién al confirmar y permite reintentar", async () => {
  show();
  const card = await screen.findByRole("button", { name: /Pareja.*Sin evaluar/ });
  vi.mocked(api.GET).mockResolvedValueOnce({ data: [], response: new Response() });
  fireEvent.click(card);
  await screen.findByText(t.firstScore);
  expect(button(t.saveScore)).toHaveProperty("disabled", true);
  fireEvent.click(button("1"));
  expect(api.POST).not.toHaveBeenCalled();
  const score = { id: "one", score: 1, scored_at: new Date().toISOString() };
  vi.mocked(api.POST)
    .mockRejectedValueOnce(new Error("red"))
    .mockResolvedValueOnce({ data: score, response: new Response() });
  fireEvent.click(button(t.saveScore + " · 1/10"));
  await screen.findByText(t.error);
  expect(button("1").getAttribute("aria-pressed")).toBe("true");
  vi.mocked(api.GET)
    .mockResolvedValueOnce({ data: [score], response: new Response() })
    .mockResolvedValueOnce({
      data: { areas: [{ ...saved, recent: [score] }], emojis: palette },
      response: new Response(),
    });
  fireEvent.click(button(t.saveScore + " · 1/10"));
  await screen.findByText(t.savedScore);
  expect(api.POST).toHaveBeenCalledWith("/areas/{id}/scores", {
    params: { path: { id: saved.id } },
    body: { score: 1 },
  });
  expect(screen.getAllByRole("row")).toHaveLength(1);
  fireEvent.click(button(t.closeScores));
  expect(card.textContent).toContain("1/10");
});

it("filtra por fecha y descarta el borrador sin alterar el puntaje vigente", async () => {
  show();
  const card = await screen.findByRole("button", { name: /Pareja.*Sin evaluar/ });
  const data = [500, 150, 60, 1].map((days, i) => ({
    id: String(i),
    score: i + 3,
    scored_at: new Date(Date.now() - days * 86400000).toISOString(),
  }));
  vi.mocked(api.GET).mockResolvedValueOnce({ data, response: new Response() });
  fireEvent.click(card);
  await screen.findByText(t.history);
  expect(api.GET).toHaveBeenCalledWith("/areas/{id}/scores", {
    params: { path: { id: saved.id } },
  });
  for (const [i, period] of t.periods.entries()) {
    fireEvent.click(button(period));
    expect(screen.getAllByRole("row")).toHaveLength(i + 1);
    expect(screen.getAllByRole("row")[0].textContent).toContain("6/10");
  }
  fireEvent.click(button("10"));
  expect(button(t.saveScore + " · 10/10")).toBeTruthy();
  fireEvent.click(button(t.closeScores));
  expect(api.POST).not.toHaveBeenCalled();
});

it("confirma la eliminación, recalcula la variación y vuelve a Sin evaluar", async () => {
  show();
  const card = await screen.findByRole("button", { name: /Pareja.*Sin evaluar/ });
  const scores = [4, 9, 7].map((score, i) => ({
    id: String(i),
    score,
    scored_at: new Date().toISOString(),
  }));
  vi.mocked(api.GET).mockResolvedValueOnce({ data: scores, response: new Response() });
  fireEvent.click(card);
  await screen.findByText(t.history);
  const trash = (value: number) =>
    screen.getByRole("button", {
      name: new RegExp("^Eliminar puntuación .* " + String(value) + "/10$"),
    });
  fireEvent.click(trash(9));
  expect(screen.getByRole("dialog", { name: t.removeScore }).textContent).toContain("9/10");
  fireEvent.click(button(strings.planning.cancel));
  expect(api.DELETE).not.toHaveBeenCalled();
  fireEvent.click(trash(9));
  vi.mocked(api.DELETE).mockRejectedValueOnce(new Error("red"));
  fireEvent.click(button(t.removeScore));
  await screen.findByText(t.error);
  expect(screen.getAllByRole("row")).toHaveLength(3);
  const remove = async (id: string, remaining: typeof scores) => {
    vi.mocked(api.DELETE).mockResolvedValueOnce({
      data: undefined,
      response: new Response(null, { status: 204 }),
    });
    vi.mocked(api.GET)
      .mockResolvedValueOnce({ data: remaining, response: new Response() })
      .mockResolvedValueOnce({
        data: { areas: [{ ...saved, recent: remaining }], emojis: palette },
        response: new Response(),
      });
    fireEvent.click(button(t.removeScore));
    await screen.findByText(t.removedScore);
    expect(api.DELETE).toHaveBeenLastCalledWith("/areas/{id}/scores/{scoreID}", {
      params: { path: { id: saved.id, scoreID: id } },
    });
  };
  await remove("1", [scores[0], scores[2]]);
  expect(card.textContent).toContain("↑ 3");
  fireEvent.click(trash(7));
  await remove("2", [scores[0]]);
  expect(card.textContent).toContain("4/10");
  fireEvent.click(trash(4));
  await remove("0", []);
  expect(card.textContent).toContain(t.unscored);
  expect(screen.getByText(t.firstScore)).toBeTruthy();
});

it("permite volver a cargar las áreas", async () => {
  vi.mocked(api.GET).mockRejectedValueOnce(new Error("red"));
  show();
  fireEvent.click(await screen.findByText(strings.planning.retry));
  await screen.findByText(saved.name);
});
