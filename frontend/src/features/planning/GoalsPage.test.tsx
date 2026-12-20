import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi, type Mock } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { endSession, startSession } from "../../state/session";
import type { Area } from "./areaQueries";
import type { Goal } from "./goalQueries";
import { PROJECTS_KEY } from "../kanban/queries";
import { GoalsPage } from "./GoalsPage";
import { queryStatusWith, statusWith } from "../../test/status";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa en tests.
vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));

// openapi-fetch tipa GET genérico: la forma de la llamada se tipa a mano.
const get = vi.mocked(api.GET) as unknown as Mock<
  (path: string, ...rest: unknown[]) => Promise<unknown>
>;
const post = vi.mocked(api.POST);
const put = vi.mocked(api.PUT);
const del = vi.mocked(api.DELETE);
const deleted = () => ({ data: undefined, response: new Response(null, { status: 204 }) }) as never;
const t = strings.goals;

const ZONE = "America/Argentina/Buenos_Aires";
const SALUD: Area = {
  id: "a0000000-0000-4000-8000-000000000001",
  name: "Salud",
  color: "green",
  emoji: "🌱",
  priority: true,
};
const PAREJA: Area = {
  ...SALUD,
  id: "a0000000-0000-4000-8000-000000000002",
  name: "Pareja",
  color: "red",
  emoji: "❤️",
  priority: false,
};
const TRABAJO: Area = {
  ...SALUD,
  id: "a0000000-0000-4000-8000-000000000003",
  name: "Trabajo",
  color: "celeste",
  emoji: "💼",
  priority: false,
};

let n = 0;
function goal(title: string, area: Area, rest: Partial<Goal> = {}): Goal {
  n += 1;
  return {
    id: `b0000000-0000-4000-8000-${String(n).padStart(12, "0")}`,
    title,
    area_id: area.id,
    horizon: "quarter",
    quarter: 4,
    year: 2026,
    ...rest,
  };
}

const RUN = goal("Correr mis primeros 10 km", SALUD);
const TRIP = goal("Hacer una escapada juntos", PAREJA, { quarter: 1, year: 2027 });
const PORTFOLIO = goal("Publicar mi portfolio", TRABAJO);
const MARATHON = goal("Correr una media maratón", SALUD, {
  horizon: "medium_term",
  quarter: null,
  year: null,
});
const HOUSE = goal("Construir nuestra casa", PAREJA, {
  horizon: "long_term",
  quarter: null,
  year: null,
});

function ok(data: unknown) {
  // El mock no tipa el cuerpo de cada ruta: el tipo real lo fija el cliente generado.
  return { data: data as never, response: new Response() };
}

function failure(status: number, errors?: { field: string; message: string }[]) {
  return {
    error: {
      type: "https://kaicho.jocasforge.com.ar/problems/validation-error",
      title: "Problem",
      status,
      ...(errors ? { errors } : {}),
    },
    response: new Response(null, { status }),
  } as never;
}

/** El servidor es un arreglo mutable: lo que cada test cambia ahí lo ve el siguiente GET. */
function mockApi(areas: Area[], goals: Goal[]) {
  const server = { goals: [...goals] };
  get.mockImplementation((path) => {
    if (path === "/me") return Promise.resolve(ok({ timezone: ZONE }));
    if (path === "/areas")
      return Promise.resolve(ok({ areas: areas.map((a) => ({ ...a, recent: [] })), emojis: [] }));
    if (path === "/goals") return Promise.resolve(ok({ goals: server.goals }));
    throw new Error(`GET inesperado: ${path}`);
  });
  return server;
}

function renderPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <ErrorDialogProvider>
        <MemoryRouter>
          <GoalsPage />
        </MemoryRouter>
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  return client;
}

const button = (name: string) => screen.getByRole("button", { name });
const tab = (name: string) => screen.getByRole("tab", { name });
const filter = () => screen.getByLabelText(t.filter);
const titles = () => screen.queryAllByRole("heading", { level: 2 }).map((h) => h.textContent);
const dialog = () => within(screen.getByRole("dialog"));

function yearOptions() {
  const select = dialog().getByLabelText(t.year);
  return [...select.querySelectorAll("option")].map((option) => option.value);
}

function card(title: string): HTMLElement {
  const item = screen.getByRole("heading", { name: title }).closest("li");
  if (!item) throw new Error(`sin tarjeta para "${title}"`);
  return item;
}

describe("GoalsPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    // 18 de diciembre de 2026 en Buenos Aires: T4 de 2026.
    vi.setSystemTime(new Date("2026-12-18T15:00:00Z"));
    startSession("test-token", 900);
  });

  afterEach(() => {
    vi.useRealTimers();
    endSession();
  });

  it("sin áreas pide crear una primero y no ofrece crear objetivos", async () => {
    mockApi([], []);
    renderPage();
    await screen.findByRole("heading", { name: t.noAreas });
    expect(screen.getByText(t.noAreasDetail)).toBeTruthy();
    expect(screen.getByRole("link", { name: t.createArea }).getAttribute("href")).toBe(
      "/planificacion/areas",
    );
    expect(screen.queryByRole("button", { name: t.add })).toBeNull();
    expect(screen.queryByRole("tablist")).toBeNull();
  });

  it("muestra los objetivos del trimestre actual con área, emoji y prioridad", async () => {
    mockApi([SALUD, PAREJA, TRABAJO], [RUN, TRIP, PORTFOLIO, MARATHON, HOUSE]);
    renderPage();
    await screen.findByText(RUN.title);
    expect(screen.getByText(t.quarterLabel(4, 2026))).toBeTruthy();
    expect(titles()).toEqual([RUN.title, PORTFOLIO.title]);
    const run = card(RUN.title);
    expect(run.textContent).toContain("🌱");
    expect(run.textContent).toContain("Salud");
    expect(within(run).getByRole("img", { name: t.priority })).toBeTruthy();
    const portfolio = card(PORTFOLIO.title);
    expect(portfolio.textContent).toContain("Trabajo");
    expect(within(portfolio).queryByRole("img")).toBeNull();
    expect(button(t.editFor(RUN.title))).toBeTruthy();
  });

  it("navega entre trimestres, cambia de horizonte y filtra por área en las tres pestañas", async () => {
    mockApi([SALUD, PAREJA, TRABAJO], [RUN, TRIP, PORTFOLIO, MARATHON, HOUSE]);
    renderPage();
    await screen.findByText(RUN.title);

    fireEvent.click(button(t.next));
    expect(screen.getByText(t.quarterLabel(1, 2027))).toBeTruthy();
    expect(titles()).toEqual([TRIP.title]);
    fireEvent.click(button(t.previous));
    fireEvent.click(button(t.previous));
    expect(screen.getByText(t.quarterLabel(3, 2026))).toBeTruthy();
    expect(screen.getByRole("heading", { name: t.empty.quarter })).toBeTruthy();
    fireEvent.click(button(t.next));

    fireEvent.change(filter(), { target: { value: TRABAJO.id } });
    expect(titles()).toEqual([PORTFOLIO.title]);

    fireEvent.click(tab(t.horizons.medium_term));
    expect(screen.queryByRole("group", { name: t.quarter })).toBeNull();
    expect(screen.getByRole("heading", { name: t.empty.medium_term })).toBeTruthy();
    fireEvent.change(filter(), { target: { value: "" } });
    expect(titles()).toEqual([MARATHON.title]);

    fireEvent.click(tab(t.horizons.long_term));
    expect(titles()).toEqual([HOUSE.title]);
    fireEvent.change(filter(), { target: { value: SALUD.id } });
    expect(screen.getByRole("heading", { name: t.empty.long_term })).toBeTruthy();

    fireEvent.click(tab(t.horizons.quarter));
    expect(titles()).toEqual([RUN.title]);
  });

  it("las pestañas se mueven con las flechas del teclado", async () => {
    mockApi([SALUD], [MARATHON]);
    renderPage();
    await screen.findByRole("tablist");
    fireEvent.keyDown(tab(t.horizons.quarter), { key: "ArrowRight" });
    expect(tab(t.horizons.medium_term).getAttribute("aria-selected")).toBe("true");
    expect(document.activeElement).toBe(tab(t.horizons.medium_term));
    expect(titles()).toEqual([MARATHON.title]);
    fireEvent.keyDown(tab(t.horizons.medium_term), { key: "ArrowLeft" });
    fireEvent.keyDown(tab(t.horizons.quarter), { key: "ArrowLeft" });
    expect(tab(t.horizons.long_term).getAttribute("aria-selected")).toBe("true");
    fireEvent.keyDown(tab(t.horizons.long_term), { key: "Enter" });
    expect(tab(t.horizons.long_term).getAttribute("aria-selected")).toBe("true");
  });

  it("sin objetivos muestra el estado vacío y crea el primero con trimestre y año", async () => {
    const server = mockApi([SALUD, PAREJA], []);
    renderPage();
    await screen.findByRole("heading", { name: t.empty.quarter });
    expect(screen.getByText(t.emptyDetail)).toBeTruthy();
    expect(screen.queryByRole("button", { name: t.add })).toBeNull();

    fireEvent.click(button(t.first));
    expect(screen.getByRole("heading", { name: t.add })).toBeTruthy();
    const form = dialog();
    expect(form.getByLabelText(t.area)).toHaveProperty("value", SALUD.id);
    expect(form.getByLabelText(t.horizon)).toHaveProperty("value", "quarter");
    expect(form.getByLabelText(t.quarter)).toHaveProperty("value", "4");
    expect(form.getByLabelText(t.year)).toHaveProperty("value", "2026");
    expect(form.getByRole("button", { name: t.create })).toHaveProperty("disabled", true);

    fireEvent.change(form.getByLabelText(t.goal), { target: { value: "  Aprender a nadar  " } });
    fireEvent.change(form.getByLabelText(t.area), { target: { value: PAREJA.id } });
    fireEvent.change(form.getByLabelText(t.quarter), { target: { value: "1" } });
    fireEvent.change(form.getByLabelText(t.year), { target: { value: "2027" } });
    const saved = goal("Aprender a nadar", PAREJA, { quarter: 1, year: 2027 });
    server.goals.push(saved);
    post.mockResolvedValueOnce(ok(saved));
    fireEvent.click(form.getByRole("button", { name: t.create }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(post).toHaveBeenCalledWith("/goals", {
      headers: { "Idempotency-Key": expect.any(String) as unknown },
      body: {
        title: "Aprender a nadar",
        area_id: PAREJA.id,
        horizon: "quarter",
        quarter: 1,
        year: 2027,
      },
    });
    // La vista sigue al objetivo: pasa al trimestre en que se guardó.
    await screen.findByText("Aprender a nadar");
    expect(screen.getByText(t.quarterLabel(1, 2027))).toBeTruthy();
  });

  it("la vista sigue al objetivo guardado: pestaña, trimestre y filtro de área", async () => {
    const server = mockApi([SALUD, PAREJA], [RUN]);
    renderPage();
    await screen.findByText(RUN.title);
    fireEvent.change(filter(), { target: { value: SALUD.id } });
    fireEvent.click(button(t.editFor(RUN.title)));
    let form = dialog();
    fireEvent.change(form.getByLabelText(t.area), { target: { value: PAREJA.id } });
    fireEvent.change(form.getByLabelText(t.horizon), { target: { value: "medium_term" } });
    let saved: Goal = {
      ...RUN,
      area_id: PAREJA.id,
      horizon: "medium_term",
      quarter: null,
      year: null,
    };
    server.goals[0] = saved;
    put.mockResolvedValueOnce(ok(saved));
    fireEvent.click(form.getByRole("button", { name: strings.planning.update }));
    await screen.findByRole("heading", { name: RUN.title });
    expect(tab(t.horizons.medium_term).getAttribute("aria-selected")).toBe("true");
    expect(filter()).toHaveProperty("value", "");

    // Con el mismo área, el filtro se conserva; pasa a trimestral y el navegador se mueve.
    fireEvent.change(filter(), { target: { value: PAREJA.id } });
    fireEvent.click(button(t.editFor(RUN.title)));
    form = dialog();
    fireEvent.change(form.getByLabelText(t.horizon), { target: { value: "quarter" } });
    fireEvent.change(form.getByLabelText(t.quarter), { target: { value: "2" } });
    fireEvent.change(form.getByLabelText(t.year), { target: { value: "2028" } });
    saved = { ...saved, horizon: "quarter", quarter: 2, year: 2028 };
    server.goals[0] = saved;
    put.mockResolvedValueOnce(ok(saved));
    fireEvent.click(form.getByRole("button", { name: strings.planning.update }));
    await screen.findByText(t.quarterLabel(2, 2028));
    expect(tab(t.horizons.quarter).getAttribute("aria-selected")).toBe("true");
    expect(filter()).toHaveProperty("value", PAREJA.id);
    expect(titles()).toEqual([RUN.title]);
  });

  it("crea un objetivo de largo plazo sin trimestre ni año, con la pestaña y el área activas por defecto", async () => {
    const server = mockApi([SALUD, PAREJA], [HOUSE]);
    renderPage();
    await screen.findByText(t.quarterLabel(4, 2026));
    fireEvent.click(tab(t.horizons.long_term));
    fireEvent.change(filter(), { target: { value: PAREJA.id } });
    fireEvent.click(button(t.add));
    const form = dialog();
    expect(form.getByLabelText(t.area)).toHaveProperty("value", PAREJA.id);
    expect(form.getByLabelText(t.horizon)).toHaveProperty("value", "long_term");
    expect(form.queryByLabelText(t.quarter)).toBeNull();
    expect(form.queryByLabelText(t.year)).toBeNull();
    fireEvent.change(form.getByLabelText(t.horizon), { target: { value: "quarter" } });
    expect(form.getByLabelText(t.quarter)).toBeTruthy();
    fireEvent.change(form.getByLabelText(t.horizon), { target: { value: "medium_term" } });
    expect(form.queryByLabelText(t.year)).toBeNull();
    fireEvent.change(form.getByLabelText(t.horizon), { target: { value: "long_term" } });
    fireEvent.change(form.getByLabelText(t.goal), { target: { value: "Vivir en el campo" } });
    const saved = goal("Vivir en el campo", PAREJA, {
      horizon: "long_term",
      quarter: null,
      year: null,
    });
    server.goals.push(saved);
    post.mockResolvedValueOnce(ok(saved));
    fireEvent.click(form.getByRole("button", { name: t.create }));
    await screen.findByText("Vivir en el campo");
    expect(post).toHaveBeenCalledWith("/goals", {
      headers: { "Idempotency-Key": expect.any(String) as unknown },
      body: {
        title: "Vivir en el campo",
        area_id: PAREJA.id,
        horizon: "long_term",
        quarter: null,
        year: null,
      },
    });
    expect(titles()).toEqual([HOUSE.title, "Vivir en el campo"]);
  });

  it("edita un objetivo con los datos cargados y lo manda con PUT", async () => {
    const server = mockApi([SALUD, PAREJA], [RUN]);
    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: t.editFor(RUN.title) }));
    const form = dialog();
    expect(screen.getByRole("heading", { name: t.edit })).toBeTruthy();
    expect(form.getByLabelText(t.goal)).toHaveProperty("value", RUN.title);
    expect(form.getByLabelText(t.area)).toHaveProperty("value", SALUD.id);
    expect(form.getByLabelText(t.quarter)).toHaveProperty("value", "4");
    expect(form.getByLabelText(t.year)).toHaveProperty("value", "2026");
    fireEvent.change(form.getByLabelText(t.goal), { target: { value: "Correr 21 km" } });
    const saved = { ...RUN, title: "Correr 21 km" };
    server.goals[0] = saved;
    put.mockResolvedValueOnce(ok(saved));
    fireEvent.click(form.getByRole("button", { name: strings.planning.update }));
    await screen.findByText("Correr 21 km");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(put).toHaveBeenCalledWith("/goals/{id}", {
      params: { path: { id: RUN.id } },
      body: {
        title: "Correr 21 km",
        area_id: SALUD.id,
        horizon: "quarter",
        quarter: 4,
        year: 2026,
      },
    });
  });

  it("al pasar un objetivo trimestral a mediano plazo manda trimestre y año en null", async () => {
    const server = mockApi([SALUD], [RUN]);
    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: t.editFor(RUN.title) }));
    const form = dialog();
    fireEvent.change(form.getByLabelText(t.horizon), { target: { value: "medium_term" } });
    const saved = { ...RUN, horizon: "medium_term" as const, quarter: null, year: null };
    server.goals[0] = saved;
    put.mockResolvedValueOnce(ok(saved));
    fireEvent.click(form.getByRole("button", { name: strings.planning.update }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(put).toHaveBeenCalledWith("/goals/{id}", {
      params: { path: { id: RUN.id } },
      body: {
        title: RUN.title,
        area_id: SALUD.id,
        horizon: "medium_term",
        quarter: null,
        year: null,
      },
    });
    // La vista sigue al objetivo: ya está en la pestaña de mediano plazo.
    expect(tab(t.horizons.medium_term).getAttribute("aria-selected")).toBe("true");
    expect(titles()).toEqual([RUN.title]);
  });

  it("al editar un objetivo de mediano plazo y pasarlo a trimestral propone el trimestre que se está viendo", async () => {
    mockApi([SALUD], [MARATHON]);
    renderPage();
    fireEvent.click(await screen.findByRole("tab", { name: t.horizons.medium_term }));
    fireEvent.click(button(t.editFor(MARATHON.title)));
    const form = dialog();
    fireEvent.change(form.getByLabelText(t.horizon), { target: { value: "quarter" } });
    expect(form.getByLabelText(t.quarter)).toHaveProperty("value", "4");
    expect(form.getByLabelText(t.year)).toHaveProperty("value", "2026");
  });

  it("muestra el error de cada campo que rechaza el servidor y deja reintentar", async () => {
    mockApi([SALUD], []);
    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: t.first }));
    const form = dialog();
    fireEvent.change(form.getByLabelText(t.goal), { target: { value: "Algo" } });
    post.mockResolvedValueOnce(
      failure(422, [
        { field: "title", message: "El título no puede estar vacío." },
        { field: "area_id", message: "El área ya no existe." },
        { field: "year", message: "El año debe estar entre 2000 y 2100." },
      ]),
    );
    fireEvent.click(form.getByRole("button", { name: t.create }));
    await screen.findByText("El título no puede estar vacío.");
    expect(screen.getByText("El área ya no existe.")).toBeTruthy();
    expect(screen.getByText("El año debe estar entre 2000 y 2100.")).toBeTruthy();
    expect(screen.queryByText(t.error)).toBeNull();
    expect(form.getByLabelText(t.goal).getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByRole("dialog")).toBeTruthy();

    post.mockRejectedValueOnce(new Error("red"));
    fireEvent.click(form.getByRole("button", { name: t.create }));
    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(t.errorTitle)).toBeTruthy();
    expect(screen.queryByText("El área ya no existe.")).toBeNull();
  });

  it("muestra el motivo de un 422 sin campo y avisa que el objetivo ya no existe ante un 404", async () => {
    mockApi([SALUD], [RUN]);
    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: t.editFor(RUN.title) }));
    const form = dialog();
    put.mockResolvedValueOnce(failure(422, [{ field: "other", message: "Motivo." }]));
    fireEvent.click(form.getByRole("button", { name: strings.planning.update }));
    await screen.findByText("Motivo.");
    put.mockResolvedValueOnce(failure(404));
    fireEvent.click(form.getByRole("button", { name: strings.planning.update }));
    await screen.findByText(t.missing);
    expect(form.getByRole("button", { name: strings.planning.update })).toHaveProperty(
      "disabled",
      true,
    );
    fireEvent.click(form.getByRole("button", { name: strings.planning.cancel }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("no deja guardar un título de más de 200 caracteres", async () => {
    mockApi([SALUD], []);
    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: t.first }));
    const form = dialog();
    fireEvent.change(form.getByLabelText(t.goal), { target: { value: "á".repeat(201) } });
    expect(screen.getByRole("alert").textContent).toBe(t.titleError);
    expect(screen.getByRole("alert").closest("[aria-busy]")).toBeNull();
    expect(form.getByRole("button", { name: t.create })).toHaveProperty("disabled", true);
    fireEvent.change(form.getByLabelText(t.goal), { target: { value: "á".repeat(200) } });
    expect(screen.queryByRole("alert")).toBeNull();
    expect(form.getByRole("button", { name: t.create })).toHaveProperty("disabled", false);
  });

  it.each([
    ["2000-01-10T15:00:00Z", 1, 2000, t.previous],
    ["2100-12-10T15:00:00Z", 4, 2100, t.next],
  ])("no deja pasar de los años que acepta el servidor (%s)", async (now, quarter, year, name) => {
    mockApi([SALUD], []);
    vi.setSystemTime(new Date(now));
    renderPage();
    await screen.findByText(t.quarterLabel(quarter, year));
    expect(button(name)).toHaveProperty("disabled", true);
  });

  it.each([
    ["2026-04-01T01:00:00Z", 1, 2026],
    ["2027-01-01T01:00:00Z", 4, 2026],
  ])(
    "el trimestre actual es el de la zona de la cuenta, no el de UTC (%s)",
    async (now, quarter, year) => {
      mockApi([SALUD], []);
      vi.setSystemTime(new Date(now));
      renderPage();
      await screen.findByText(t.quarterLabel(quarter, year));
    },
  );

  it.each([
    ["2100-12-10T15:00:00Z", ["2099", "2100"]],
    ["2000-01-10T15:00:00Z", ["2000", "2001", "2002", "2003", "2004", "2005"]],
  ])("los años del diálogo quedan entre 2000 y 2100 (%s)", async (now, expected) => {
    mockApi([SALUD], []);
    vi.setSystemTime(new Date(now));
    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: t.first }));
    expect(yearOptions()).toEqual(expected);
  });

  it("conserva en el diálogo el año del objetivo aunque quede fuera de la ventana", async () => {
    const old = goal("Viejo", SALUD, { quarter: 2, year: 2010 });
    mockApi([SALUD], [old]);
    renderPage();
    await screen.findByText(t.quarterLabel(4, 2026));
    // De T4 2026 a T2 2010 hay 66 trimestres.
    for (let step = 0; step < 66; step += 1) fireEvent.click(button(t.previous));
    fireEvent.click(await screen.findByRole("button", { name: t.editFor(old.title) }));
    expect(yearOptions()).toEqual(["2010", "2025", "2026", "2027", "2028", "2029", "2030", "2031"]);
    expect(dialog().getByLabelText(t.year)).toHaveProperty("value", "2010");
  });

  it("pide confirmación con el título, con foco en Cancelar, y cancelar no elimina", async () => {
    mockApi([SALUD], [RUN]);
    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: t.removeFor(RUN.title) }));
    const form = dialog();
    expect(form.getByRole("heading", { name: t.remove })).toBeTruthy();
    expect(form.getByText(t.confirm(RUN.title))).toBeTruthy();
    const cancel = form.getByRole("button", { name: strings.planning.cancel });
    expect(document.activeElement).toBe(cancel);
    fireEvent.click(cancel);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(del).not.toHaveBeenCalled();
    expect(titles()).toEqual([RUN.title]);
  });

  it("elimina con DELETE, quita la tarjeta sin volver a pedir la lista, avisa y lleva el foco al título", async () => {
    mockApi([SALUD, TRABAJO], [RUN, PORTFOLIO]);
    // La tarjeta sale en el mismo render en que se cierra el diálogo: el foco no puede esperar a requestAnimationFrame.
    const frames = vi.spyOn(globalThis, "requestAnimationFrame").mockReturnValue(0);
    try {
      renderPage();
      fireEvent.click(await screen.findByRole("button", { name: t.removeFor(RUN.title) }));
      const form = dialog();
      let finish: (value: unknown) => void = () => undefined;
      del.mockReturnValueOnce(
        new Promise((resolve) => {
          finish = resolve;
        }) as never,
      );
      fireEvent.click(form.getByRole("button", { name: t.remove }));
      await waitFor(() => {
        expect(form.getByRole("button", { name: t.remove })).toHaveProperty("disabled", true);
      });
      expect(form.getByRole("button", { name: strings.planning.cancel })).toHaveProperty(
        "disabled",
        true,
      );
      finish(deleted());
      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      expect(del).toHaveBeenCalledWith("/goals/{id}", { params: { path: { id: RUN.id } } });
      expect(titles()).toEqual([PORTFOLIO.title]);
      expect(statusWith(t.removed).textContent).toBe(t.removed);
      await waitFor(() => {
        expect(document.activeElement).toBe(screen.getByRole("heading", { level: 1 }));
      });
      // El aviso se va al abrir otro diálogo.
      fireEvent.click(button(t.editFor(PORTFOLIO.title)));
      expect(queryStatusWith(t.removed)).toBeNull();
    } finally {
      frames.mockRestore();
    }
  });

  it("al crear el primer objetivo, el foco queda en el título sin esperar al próximo cuadro", async () => {
    const server = mockApi([SALUD, TRABAJO], []);
    // El botón del estado vacío sale en el mismo render en que se cierra el diálogo: el foco no puede esperar a requestAnimationFrame.
    const frames = vi.spyOn(globalThis, "requestAnimationFrame").mockReturnValue(0);
    try {
      renderPage();
      fireEvent.click(await screen.findByRole("button", { name: t.first }));
      const input = dialog().getByLabelText(t.goal);
      // fireEvent.click no mueve el foco: se lo pone en el campo, como hace el navegador al abrir el diálogo.
      input.focus();
      fireEvent.change(input, { target: { value: "Aprender a nadar" } });
      const created = goal("Aprender a nadar", SALUD);
      // Se reasigna: agregar al mismo arreglo cambiaría también lo que ya tiene la caché.
      server.goals = [created];
      post.mockResolvedValueOnce(ok(created));
      fireEvent.click(dialog().getByRole("button", { name: t.create }));
      await waitFor(() => {
        expect(titles()).toEqual([created.title]);
      });
      // El foco se pone en un efecto: puede llegar después de que la lista ya se vea.
      await waitFor(() => {
        expect(document.activeElement).toBe(screen.getByRole("heading", { level: 1 }));
      });
    } finally {
      frames.mockRestore();
    }
  });

  it("al editar un objetivo que sigue en la lista, el foco vuelve al botón que abrió el diálogo", async () => {
    mockApi([SALUD, TRABAJO], [RUN, PORTFOLIO]);
    renderPage();
    const edit = await screen.findByRole("button", { name: t.editFor(RUN.title) });
    fireEvent.click(edit);
    dialog().getByLabelText(t.goal).focus();
    put.mockResolvedValueOnce(ok(RUN));
    fireEvent.click(dialog().getByRole("button", { name: strings.planning.update }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    await waitFor(() => {
      expect(document.activeElement).toBe(edit);
    });
  });

  it("guardar un objetivo y eliminarlo vuelven a pedir los proyectos (RN-57)", async () => {
    mockApi([SALUD, TRABAJO], [RUN, PORTFOLIO]);
    const client = renderPage();
    client.setQueryData(PROJECTS_KEY, { projects: [] });
    fireEvent.click(await screen.findByRole("button", { name: t.editFor(RUN.title) }));
    put.mockResolvedValueOnce(ok(RUN));
    fireEvent.click(dialog().getByRole("button", { name: strings.planning.update }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    await waitFor(() => {
      expect(client.getQueryState(PROJECTS_KEY)?.isInvalidated).toBe(true);
    });

    client.setQueryData(PROJECTS_KEY, { projects: [] });
    expect(client.getQueryState(PROJECTS_KEY)?.isInvalidated).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: t.removeFor(PORTFOLIO.title) }));
    del.mockResolvedValueOnce(deleted());
    fireEvent.click(dialog().getByRole("button", { name: t.remove }));
    await waitFor(() => {
      expect(client.getQueryState(PROJECTS_KEY)?.isInvalidated).toBe(true);
    });
  });

  it("si el objetivo ya no existe (404) lo quita de la lista y lo avisa en el diálogo", async () => {
    const server = mockApi([SALUD], [RUN]);
    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: t.removeFor(RUN.title) }));
    const form = dialog();
    // Se reasigna: vaciar el mismo arreglo cambiaría también lo que ya tiene la caché.
    server.goals = [];
    del.mockResolvedValueOnce(failure(404));
    fireEvent.click(form.getByRole("button", { name: t.remove }));
    await form.findByText(t.missing);
    await waitFor(() => {
      expect(screen.queryByRole("heading", { name: RUN.title })).toBeNull();
    });
    expect(form.getByRole("button", { name: t.remove })).toHaveProperty("disabled", true);
    expect(queryStatusWith(t.removed)).toBeNull();
    fireEvent.click(form.getByRole("button", { name: strings.planning.cancel }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("heading", { name: t.empty.quarter })).toBeTruthy();
  });

  it("ante otro error abre el diálogo de error, deja el de confirmación abierto y Reintentar elimina", async () => {
    mockApi([SALUD], [RUN]);
    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: t.removeFor(RUN.title) }));
    const form = dialog();
    del.mockRejectedValueOnce(new Error("red"));
    fireEvent.click(form.getByRole("button", { name: t.remove }));
    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(t.removeErrorTitle)).toBeTruthy();
    expect(screen.getByRole("heading", { name: RUN.title })).toBeTruthy();
    expect(form.getByRole("button", { name: t.remove })).toHaveProperty("disabled", false);
    del.mockResolvedValueOnce(deleted());
    fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(screen.queryByRole("heading", { name: RUN.title })).toBeNull();
  });

  it("si no se pudo cargar cae en ErrorView, y Reintentar vuelve a pedir los objetivos", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    get.mockImplementation((path) => {
      if (path === "/goals")
        return Promise.resolve({ data: undefined, response: new Response(null, { status: 500 }) });
      return Promise.resolve(ok(path === "/me" ? { timezone: ZONE } : { areas: [], emojis: [] }));
    });
    renderLoadFailure(<GoalsPage />);
    await screen.findByRole("heading", { name: strings.errors.view.title });
    expect(screen.queryByRole("button", { name: t.add })).toBeNull();
    mockApi([SALUD], []);
    fireEvent.click(button(strings.errors.retry));
    await screen.findByRole("heading", { name: t.empty.quarter });
  });
});
