import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { delayNotifications } from "../../test/notifyDelay";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { NOTES_KEY } from "../kanban/queries";
import type { Note } from "../learning/noteQueries";
import type { Area } from "./areaQueries";
import { AreasPage } from "./AreasPage";
import { throwOnLoadFailure } from "../../state/queryClient";

vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));
const t = strings.areas;
const saved = { id: "1", name: "Pareja", emoji: "❤️", color: "red", priority: false } as const;
const palette = ["❤️", "👨‍👩‍👧‍👦"];

beforeEach(() => vi.resetAllMocks());

function show(empty = false, areas: Area[] = [saved], notes: Note[] = []) {
  vi.mocked(api.GET).mockResolvedValueOnce({
    data: { areas: empty ? [] : areas.map((area) => ({ ...area, recent: [] })), emojis: palette },
    response: new Response(),
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, throwOnError: throwOnLoadFailure } },
  });
  // Ya cargadas y sin vencer: no consumen las respuestas que cada prueba encola en api.GET.
  client.setQueryDefaults(NOTES_KEY, { staleTime: Infinity });
  client.setQueryData(NOTES_KEY, { notes });
  render(
    <QueryClientProvider client={client}>
      <ErrorDialogProvider>
        <MemoryRouter>
          <AreasPage />
        </MemoryRouter>
      </ErrorDialogProvider>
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
  const failed = await screen.findByRole("alertdialog");
  expect(within(failed).getByText(t.errorTitle)).toBeTruthy();
  expect(button(label).getAttribute("aria-pressed")).toBe("false");
  fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));
  await screen.findByText(t.less);
  expect(screen.queryByRole("alertdialog")).toBeNull();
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
  const failed = await screen.findByRole("alertdialog");
  expect(within(failed).getByText(t.errorTitle)).toBeTruthy();
  fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));
  await screen.findByText("Familia");
  expect(api.POST).toHaveBeenLastCalledWith("/areas", {
    headers: { "Idempotency-Key": expect.any(String) as unknown },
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
  expect(screen.getByText(/sus proyectos pierden solo el vínculo con esta área/)).toBeTruthy();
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
  const failed = await screen.findByRole("alertdialog");
  expect(within(failed).getByText(t.errorTitle)).toBeTruthy();
  expect(button("1").getAttribute("aria-pressed")).toBe("true");
  vi.mocked(api.GET)
    .mockResolvedValueOnce({ data: [score], response: new Response() })
    .mockResolvedValueOnce({
      data: { areas: [{ ...saved, recent: [score] }], emojis: palette },
      response: new Response(),
    });
  fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));
  await screen.findByText(t.savedScore);
  expect(api.POST).toHaveBeenCalledWith("/areas/{id}/scores", {
    headers: { "Idempotency-Key": expect.any(String) as unknown },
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
    signal: expect.any(AbortSignal) as unknown,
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
  const failed = await screen.findByRole("alertdialog");
  expect(within(failed).getByText(t.errorTitle)).toBeTruthy();
  expect(screen.getAllByRole("row")).toHaveLength(3);
  fireEvent.click(within(failed).getByRole("button", { name: strings.errors.close }));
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

it("si no cargan las áreas cae en ErrorView, y Reintentar las vuelve a pedir", async () => {
  vi.spyOn(console, "error").mockImplementation(() => undefined);
  let failed = false;
  vi.mocked(api.GET).mockImplementation((path: string) => {
    if (path !== "/areas") return Promise.reject(new Error("red"));
    if (!failed) {
      failed = true;
      return Promise.reject(new Error("red"));
    }
    return Promise.resolve({
      data: { areas: [{ ...saved, recent: [] }], emojis: palette },
      response: new Response(),
    });
  });
  renderLoadFailure(<AreasPage />);
  await screen.findByRole("heading", { name: strings.errors.view.title });
  fireEvent.click(button(strings.errors.retry));
  await screen.findByText(saved.name);
});

it("si no carga el catálogo de emojis, el selector lo avisa en línea y Reintentar lo vuelve a pedir", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: t.options(saved.name) }));
  vi.mocked(api.GET)
    .mockRejectedValueOnce(new Error("red"))
    .mockResolvedValueOnce({
      data: { "Smileys & Emotion": ["❤️"], Flags: ["🇦🇷"] },
      response: new Response(),
    });

  fireEvent.click(button(t.more));

  const picker = await screen.findByRole("dialog", { name: t.picker });
  expect((await within(picker).findByText(t.emojiError)).getAttribute("role")).toBe("alert");
  expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
  fireEvent.click(within(picker).getByRole("button", { name: strings.planning.retry }));
  expect(await within(picker).findByRole("combobox")).toBeTruthy();
  expect(within(picker).queryByText(t.emojiError)).toBeNull();
});

it("si no cargan las evaluaciones, el detalle lo avisa en línea y Reintentar las vuelve a pedir", async () => {
  show();
  const card = await screen.findByRole("button", { name: /Pareja.*Sin evaluar/ });
  vi.mocked(api.GET)
    .mockRejectedValueOnce(new Error("red"))
    .mockResolvedValueOnce({ data: [], response: new Response() });

  fireEvent.click(card);

  const detail = await screen.findByRole("dialog", { name: /Pareja/ });
  expect((await within(detail).findByText(t.loadScoresError)).getAttribute("role")).toBe("alert");
  expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
  fireEvent.click(within(detail).getByRole("button", { name: strings.planning.retry }));
  expect(await within(detail).findByText(t.firstScore)).toBeTruthy();
});

const heading = () => screen.getByRole("heading", { level: 1 });

// El foco se pone en efectos: puede llegar después de que la lista ya se vea.
it("al eliminar un área, el foco queda en el título: el botón que abrió el diálogo ya no está", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: t.options(saved.name) }));
  fireEvent.click(button(t.remove));
  vi.mocked(api.DELETE).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 204 }),
  });
  fireEvent.click(button(t.remove));
  await screen.findByText(t.first);
  await waitFor(() => {
    expect(document.activeElement).toBe(heading());
  });
});

it("al crear la primera área, el foco queda en el título: el botón del estado vacío ya no está", async () => {
  show(true);
  fireEvent.click(await screen.findByText(t.first));
  const name = screen.getByRole("textbox");
  // fireEvent.click no mueve el foco: se lo pone en el campo, como hace el navegador al abrir el diálogo.
  name.focus();
  fireEvent.change(name, { target: { value: saved.name } });
  vi.mocked(api.POST).mockResolvedValueOnce({ data: saved, response: new Response() });
  fireEvent.click(button(t.create));
  await screen.findByRole("button", { name: t.options(saved.name) });
  await waitFor(() => {
    expect(document.activeElement).toBe(heading());
  });
});

it("al editar un área que sigue en la lista, el foco vuelve al botón que abrió el diálogo", async () => {
  show();
  const options = await screen.findByRole("button", { name: t.options(saved.name) });
  fireEvent.click(options);
  screen.getByRole("textbox").focus();
  vi.mocked(api.PUT).mockResolvedValueOnce({ data: saved, response: new Response() });
  fireEvent.click(button(strings.planning.update));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  await waitFor(() => {
    expect(document.activeElement).toBe(options);
  });
});

it("al marcar la prioridad con el teclado, el foco queda en la estrella aunque la lista tarde en cambiarla de grupo", async () => {
  show();
  // Query avisa a React con un setTimeout: se demora para que la estrella nueva salga después del próximo cuadro.
  const restore = delayNotifications(100);
  try {
    const star = await screen.findByRole("button", { name: t.priorityFor(saved.name) });
    star.focus();
    vi.mocked(api.PUT).mockResolvedValueOnce({
      data: { ...saved, priority: true },
      response: new Response(),
    });
    fireEvent.click(star, { detail: 0 });
    await waitFor(() => {
      expect(button(t.priorityFor(saved.name)).getAttribute("aria-pressed")).toBe("true");
    });
    await waitFor(() => {
      expect(document.activeElement).toBe(button(t.priorityFor(saved.name)));
    });
  } finally {
    restore();
  }
});

it("al marcar la prioridad con el mouse, el foco no se mueve a la estrella nueva", async () => {
  show();
  const restore = delayNotifications(100);
  try {
    const star = await screen.findByRole("button", { name: t.priorityFor(saved.name) });
    star.focus();
    vi.mocked(api.PUT).mockResolvedValueOnce({
      data: { ...saved, priority: true },
      response: new Response(),
    });
    fireEvent.click(star, { detail: 1 });
    await waitFor(() => {
      expect(button(t.priorityFor(saved.name)).getAttribute("aria-pressed")).toBe("true");
    });
    // Deja correr los efectos del render en que cambió de grupo.
    await act(() => Promise.resolve());
    expect(document.activeElement).toBe(document.body);
  } finally {
    restore();
  }
});

it("si el cambio de prioridad con el teclado falla, el foco no se restaura después", async () => {
  const client = show();
  const restore = delayNotifications(100);
  try {
    const star = await screen.findByRole("button", { name: t.priorityFor(saved.name) });
    star.focus();
    vi.mocked(api.PUT).mockRejectedValueOnce(new Error("red"));
    fireEvent.click(star, { detail: 0 });
    const failed = await screen.findByRole("alertdialog");
    fireEvent.click(within(failed).getByRole("button", { name: strings.errors.close }));
    // El diálogo de error devuelve el foco a la estrella; se lo saca para ver si algo se lo vuelve a dar.
    await waitFor(() => {
      expect(document.activeElement).toBe(star);
    });
    star.blur();
    act(() => {
      client.setQueryData(["areas"], {
        areas: [{ ...saved, name: "Otra", recent: [] }],
        emojis: palette,
      });
    });
    await act(() => Promise.resolve());
    expect(document.activeElement).toBe(document.body);
  } finally {
    restore();
  }
});

const note = (id: string, title: string, place: Note["place"]): Note => ({
  id,
  title,
  url: "https://www.example.com/a",
  author: "Ana",
  comment: `Comentario de ${title}`,
  rating: null,
  place,
  pending: false,
});
const inArea: Note["place"] = { type: "area", id: "1", name: "Pareja" };

it("muestra en la tarjeta y en el detalle solo las notas del área, y al mover una el foco queda en el detalle", async () => {
  show(
    false,
    [saved, { ...saved, id: "2", name: "Salud" }],
    [
      note("n1", "Cartas", inArea),
      note("n2", "Vieja", { type: "archive", id: "1", name: "Pareja" }),
      note("n3", "Dormir", { type: "project", id: "1", name: "Pareja" }),
    ],
  );
  const card = await screen.findByRole("button", { name: /Pareja.*1 nota$/ });
  expect(screen.getByRole("button", { name: /^Salud/ }).textContent).not.toContain("nota");
  vi.mocked(api.GET).mockResolvedValueOnce({ data: [], response: new Response() });
  fireEvent.click(card);

  const detail = await screen.findByRole("dialog", { name: /Pareja/ });
  await within(detail).findByText(t.firstScore);
  expect(
    within(detail).getByRole("heading", { level: 3, name: strings.notes.heading(1) }),
  ).toBeTruthy();
  // El título y el enlace a la vista; el comentario, al tocar el título.
  const comment = within(detail).getByText("Comentario de Cartas");
  expect(comment.hidden).toBe(true);
  fireEvent.click(button("Cartas"));
  expect(button("Cartas").getAttribute("aria-expanded")).toBe("true");
  expect(comment.hidden).toBe(false);
  fireEvent.click(button("Cartas"));
  expect(comment.hidden).toBe(true);
  // La sección entera se pliega y se vuelve a abrir.
  const section = button(strings.notes.heading(1));
  fireEvent.click(section);
  expect(section.getAttribute("aria-expanded")).toBe("false");
  expect(within(detail).queryByRole("listitem")).toBeNull();
  // Plegada, el último control del diálogo es el título de la sección: Tab da la vuelta ahí.
  section.focus();
  fireEvent.keyDown(section, { key: "Tab" });
  expect(document.activeElement).toBe(button(t.closeScores));
  fireEvent.keyDown(button(t.closeScores), { key: "Tab", shiftKey: true });
  expect(document.activeElement).toBe(section);
  fireEvent.click(section);
  expect(within(detail).getByRole("listitem")).toBeTruthy();
  expect(within(detail).getByRole("link").getAttribute("href")).toBe("https://www.example.com/a");
  expect(within(detail).queryByText("Vieja")).toBeNull();
  expect(within(detail).queryByText("Dormir")).toBeNull();

  // Esc en el diálogo de lugar cierra solo ese.
  fireEvent.click(button(strings.notes.place.changeFor("Cartas")));
  fireEvent(
    screen.getByRole("dialog", { name: strings.notes.place.title }),
    new Event("cancel", { cancelable: true }),
  );
  expect(screen.queryByRole("dialog", { name: strings.notes.place.title })).toBeNull();
  expect(detail.isConnected).toBe(true);

  const moved = note("n1", "Cartas", { type: "archive", id: "1", name: "Pareja" });
  vi.mocked(api.PUT).mockResolvedValueOnce({ data: moved, response: new Response() });
  fireEvent.click(button(strings.notes.place.changeFor("Cartas")));
  fireEvent.click(screen.getByRole("radio", { name: strings.notes.place.names.archive }));
  fireEvent.click(button(strings.notes.place.save));

  await within(detail).findByText(strings.notes.place.moved("Cartas", "Archivo"));
  expect(within(detail).queryByText("Comentario de Cartas")).toBeNull();
  expect(within(detail).queryByRole("heading", { name: strings.notes.heading(1) })).toBeNull();
  await waitFor(() => {
    expect(document.activeElement).toBe(button(t.closeScores));
  });
  expect(card.textContent).not.toContain("nota");
});

it("si no cargan las evaluaciones, las notas del área se ven igual", async () => {
  show(false, [saved], [note("n1", "Cartas", inArea)]);
  const card = await screen.findByRole("button", { name: /Pareja.*Sin evaluar/ });
  vi.mocked(api.GET).mockRejectedValueOnce(new Error("red"));
  fireEvent.click(card);
  const detail = await screen.findByRole("dialog", { name: /Pareja/ });
  await within(detail).findByText(t.loadScoresError);
  expect(within(detail).getByText("Cartas")).toBeTruthy();
});

it("si no cargan las notas, las áreas y su detalle siguen funcionando", async () => {
  const client = show();
  const card = await screen.findByRole("button", { name: /Pareja.*Sin evaluar/ });
  vi.mocked(api.GET).mockRejectedValue(new Error("red"));
  await act(() => client.resetQueries({ queryKey: NOTES_KEY }));
  expect(client.getQueryState(NOTES_KEY)?.status).toBe("error");
  vi.mocked(api.GET).mockImplementation((path: string) =>
    path === "/notes"
      ? Promise.reject(new Error("red"))
      : Promise.resolve({ data: [], response: new Response() }),
  );
  fireEvent.click(card);
  const detail = await screen.findByRole("dialog", { name: /Pareja/ });
  expect(await within(detail).findByText(t.firstScore)).toBeTruthy();
  expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
});
