import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import {
  draggable,
  dropTargetForElements,
} from "@atlaskit/pragmatic-drag-and-drop/adapter/element-adapter";
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { SLOW_DELAY_MS, SPINNER_DELAY_MS } from "../../shared/ui/Pending";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { endSession, startSession } from "../../state/session";
import { DAILY_PLANS_KEY } from "../today/dailyPlanQueries";
import { KanbanPage } from "./KanbanPage";
import { findStatusWith, queryStatusWith } from "../../test/status";
import { throwOnLoadFailure } from "../../state/queryClient";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PATCH: vi.fn(), PUT: vi.fn() },
}));
// El anuncio va a un nodo en body con retardo: se verifica el texto, no el nodo.
vi.mock("@atlaskit/pragmatic-drag-and-drop-live-region", () => ({
  announce: vi.fn(),
  cleanup: vi.fn(),
}));
// Los registros de pdnd se mockean: los tests capturan sus callbacks y los disparan a mano.
const pdnd = vi.hoisted(() => ({ unregisterDraggable: vi.fn(), unregisterDrop: vi.fn() }));
vi.mock("@atlaskit/pragmatic-drag-and-drop/adapter/element-adapter", () => ({
  draggable: vi.fn(() => pdnd.unregisterDraggable),
  dropTargetForElements: vi.fn(() => pdnd.unregisterDrop),
}));

type Context = components["schemas"]["Context"];
type Group = components["schemas"]["KanbanBoard"]["groups"][number];
type Action = Group["actions"][number];

// openapi-fetch tipa GET genérico: con /projects/{id} en el spec, mock.calls quedaba never. La forma de la llamada se tipa a mano.
const get = vi.mocked(api.GET) as unknown as Mock<
  (path: string, ...rest: unknown[]) => Promise<unknown>
>;
const post = vi.mocked(api.POST);
const patch = vi.mocked(api.PATCH);
const put = vi.mocked(api.PUT);

const SEGMENT_ID = "50000000-0000-4000-8000-000000000001";
const BATCH: Context = {
  id: "c0000000-0000-4000-8000-000000000001",
  code: "under_10_min",
  name: "Menos de 10 min",
  color: "green",
  is_system: true,
};
const CASA: Context = {
  id: "c0000000-0000-4000-8000-000000000002",
  code: "home",
  name: "Casa",
  color: "yellow",
  is_system: true,
};
const TRABAJO: Context = {
  id: "c0000000-0000-4000-8000-000000000003",
  code: "work",
  name: "Trabajo",
  color: "celeste",
  is_system: false,
};

function action(n: number, title: string, context: Context = BATCH): Action {
  return {
    id: `a0000000-0000-4000-8000-${String(n).padStart(12, "0")}`,
    title,
    updated_at: "2026-12-08T12:34:56.123456Z",
    context_id: context.id,
    segment_id: SEGMENT_ID,
    done: false,
    is_reminder: false,
    someday: false,
  };
}

const CALL = action(1, "Llamar al contador");
const BUY = action(2, "Comprar cargador");

function group(context: Context, actions: Action[] = []): Group {
  return { context, actions };
}

function ok(data: unknown) {
  // El mock no tipa el cuerpo de cada ruta: el tipo real lo fija el cliente generado.
  return { data: data as never, response: new Response() };
}

function fail(status: number, code = "internal-error") {
  return { error: problem(code, status), response: new Response(null, { status }) };
}

const NO_FILTERS = { segment_id: null, project_id: null, show_paused: false };
type Reply = ReturnType<typeof ok> | ReturnType<typeof fail>;

/**
 * Cada GET /kanban responde el siguiente turno de board; el último se repite.
 * Filtros y listas van por ruta: filters y las listas tienen respuesta fija.
 */
function mockGets({
  board,
  filters = [ok(NO_FILTERS)],
  someday = [[]],
  projects = [],
  today,
  timezone,
}: {
  board: (Group[] | Reply)[];
  filters?: Reply[];
  projects?: { id: string; title: string }[];
  // Cada GET /someday responde el siguiente turno; el último se repite.
  someday?: (Action[] | Reply)[];
  // Acciones de Para hoy según GET /today. Sin valor, /today falla y Para hoy se deshabilita.
  today?: Action[];
  // Zona de GET /me, que solo se pide con la sesión iniciada. Sin valor responde 404: la tarjeta no marca Para mañana.
  timezone?: string;
}) {
  let boardCall = 0;
  let filtersCall = 0;
  let somedayCall = 0;
  get.mockImplementation((path: string) => {
    if (path === "/someday") {
      const reply = someday[Math.min(somedayCall, someday.length - 1)];
      somedayCall += 1;
      return Promise.resolve(Array.isArray(reply) ? ok({ items: reply }) : reply);
    }
    if (path === "/kanban") {
      const reply = board[Math.min(boardCall, board.length - 1)];
      boardCall += 1;
      return Promise.resolve(Array.isArray(reply) ? ok({ groups: reply }) : reply);
    }
    if (path === "/kanban/filters") {
      const reply = filters[Math.min(filtersCall, filters.length - 1)];
      filtersCall += 1;
      return Promise.resolve(reply);
    }
    if (path === "/segments") {
      return Promise.resolve(ok({ segments: [{ id: SEGMENT_ID, name: "Laboral" }] }));
    }
    if (path === "/projects") return Promise.resolve(ok({ projects }));
    if (path === "/today") {
      if (!today)
        return Promise.resolve({ data: undefined, response: new Response(null, { status: 404 }) });
      const actions = today.map((item) => ({ ...item, due_status: "none" }));
      return Promise.resolve(
        ok({ date: "2026-12-09", actions, waiting: [], waiting_tomorrow: [] }),
      );
    }
    if (path === "/me") {
      if (!timezone)
        return Promise.resolve({ data: undefined, response: new Response(null, { status: 404 }) });
      return Promise.resolve(ok({ timezone }));
    }
    throw new Error(`GET sin mock: ${path}`);
  });
}

function mockBoard(groups: Group[]) {
  mockGets({
    board: [groups],
    today: groups.flatMap((g) => g.actions).filter((a) => a.action_date === "2026-12-09"),
  });
}

function problem(code: string, status: number) {
  return {
    type: `https://kaicho.jocasforge.com.ar/problems/${code}`,
    title: "Error",
    status,
    code,
  };
}

function renderKanban() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, throwOnError: throwOnLoadFailure } },
  });
  const view = render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <KanbanPage />
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  return { ...view, queryClient };
}

// Un refresco del tablero, como el de fondo de TanStack tras una mutación o al volver a la pestaña.
async function refetchBoard(queryClient: QueryClient) {
  await act(async () => {
    await queryClient.invalidateQueries({ queryKey: ["kanban"] });
  });
}

function submitButton() {
  return screen.getByRole("button", { name: strings.kanban.batch.submit });
}

function createButton() {
  return screen.getByRole("button", { name: strings.kanban.createContext });
}

function openNewContextForm() {
  fireEvent.click(screen.getByRole("button", { name: strings.kanban.newContext }));
  return screen.getByRole("textbox", { name: strings.kanban.contextNameLabel });
}

describe("KanbanPage: tablero", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
  });

  it("muestra la fecha de la cuenta y el proyecto solo en su tarjeta", async () => {
    mockGets({
      board: [[group(BATCH, [{ ...CALL, project_id: "p1" }, BUY])]],
      projects: [{ id: "p1", title: "Estudio Sur" }],
      today: [],
    });
    renderKanban();
    expect(await screen.findByText(/9 de diciembre de 2026/)).toHaveProperty(
      "dateTime",
      "2026-12-09",
    );
    expect((await screen.findByText(CALL.title)).closest("li")?.textContent).toContain(
      "Estudio Sur",
    );
    expect(screen.getByText(BUY.title).closest("li")?.textContent).not.toContain("Estudio Sur");
  });

  it("el encabezado de cada columna muestra el contexto en su color", async () => {
    mockBoard([group(CASA)]);
    renderKanban();

    const casa = await screen.findByRole("region", { name: "Casa" });
    expect(casa.style.getPropertyValue("--ctx")).toBe("var(--ctx-yellow)");
    expect(within(casa).getByRole("heading", { name: "Casa" })).toBeTruthy();
  });

  it("una columna por contexto, en el orden del servidor, incluida la vacía", async () => {
    mockBoard([group(BATCH, [CALL]), group(CASA)]);
    renderKanban();

    await screen.findByRole("region", { name: "Casa" });
    const headings = screen.getAllByRole("heading", { level: 2 });
    // Algún día/Tal vez va aparte, debajo del tablero.
    expect(headings.map((heading) => heading.textContent)).toEqual([
      "Menos de 10 min",
      "Casa",
      strings.kanban.someday.title,
    ]);
    const batchColumn = screen.getByRole("region", { name: "Menos de 10 min" });
    expect(within(batchColumn).getByText("Llamar al contador")).toBeTruthy();
    expect(within(batchColumn).getByText("1")).toBeTruthy();
    const casa = screen.getByRole("region", { name: "Casa" });
    expect(within(casa).getByText(strings.kanban.emptyColumn)).toBeTruthy();
  });

  it("mientras llega el tablero muestra que está cargando", async () => {
    get.mockImplementation(() => new Promise<never>(() => undefined));
    renderKanban();

    expect(await findStatusWith(strings.kanban.loading)).toBeTruthy();
  });

  it("si falla el tablero sin datos en caché, cae en ErrorView y Reintentar lo vuelve a pedir", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    mockGets({ board: [fail(500), [group(CASA)]] });
    renderLoadFailure(<KanbanPage />);

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByRole("region", { name: "Casa" })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
  });

  it("si el tablero ya estaba cargado y un refresco falla, sigue mostrándolo sin aviso", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    mockGets({ board: [[group(CASA)], fail(500)] });
    const queryClient = renderLoadFailure(<KanbanPage />);
    await screen.findByRole("region", { name: "Casa" });

    await refetchBoard(queryClient);

    expect(screen.getByRole("region", { name: "Casa" })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });
});

describe("KanbanPage: lote under_10_min", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
  });

  it("solo las tarjetas del lote tienen checkbox, con el título como nombre", async () => {
    mockBoard([group(BATCH, [CALL]), group(CASA, [action(3, "Regar las plantas", CASA)])]);
    renderKanban();

    expect(await screen.findByRole("checkbox", { name: "Llamar al contador" })).toBeTruthy();
    expect(screen.getAllByRole("checkbox")).toHaveLength(1);
  });

  it("la barra aparece con la selección y el botón se habilita solo con 2 a 10", async () => {
    const actions = Array.from({ length: 11 }, (_, i) => action(i + 1, `Acción ${String(i + 1)}`));
    mockBoard([group(BATCH, actions)]);
    renderKanban();
    const boxes = await screen.findAllByRole("checkbox");

    fireEvent.click(boxes[0]);
    expect(screen.getByText(strings.kanban.batch.selected(1))).toBeTruthy();
    expect(screen.getByText(strings.kanban.batch.range)).toBeTruthy();
    expect(submitButton()).toHaveProperty("disabled", true);

    fireEvent.click(boxes[1]);
    expect(submitButton()).toHaveProperty("disabled", false);

    for (const box of boxes.slice(2, 10)) fireEvent.click(box);
    expect(screen.getByText(strings.kanban.batch.selected(10))).toBeTruthy();
    expect(submitButton()).toHaveProperty("disabled", false);

    fireEvent.click(boxes[10]);
    expect(submitButton()).toHaveProperty("disabled", true);
  });

  it("marca como hechas las elegidas, en orden del tablero, y limpia la selección", async () => {
    mockBoard([group(BATCH, [CALL, BUY])]);
    post.mockResolvedValueOnce({
      data: { done_ids: [CALL.id, BUY.id] },
      response: new Response(null, { status: 200 }),
    });
    renderKanban();
    const [call, buy] = await screen.findAllByRole("checkbox");

    fireEvent.click(buy);
    fireEvent.click(call);
    fireEvent.click(submitButton());

    await waitFor(() => {
      expect(screen.queryByRole("button", { name: strings.kanban.batch.submit })).toBeNull();
    });
    expect(post).toHaveBeenCalledWith("/next-actions/batch-done", {
      body: { ids: [CALL.id, BUY.id] },
    });
    expect(call).toHaveProperty("checked", false);
    expect(announce).toHaveBeenCalledWith("2 acciones marcadas como hechas");
    expect(document.activeElement).toBe(screen.getByRole("heading", { level: 1 }));
  });

  it("mientras el lote va en vuelo la barra sigue con su cantidad y el botón ocupado, aunque el refresco saque las tarjetas", async () => {
    mockRefetch([group(BATCH, [CALL, BUY])], [group(BATCH)]);
    let finish!: (value: Awaited<ReturnType<typeof post>>) => void;
    post.mockReturnValueOnce(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    const { queryClient } = renderKanban();
    const [call, buy] = await screen.findAllByRole("checkbox");
    fireEvent.click(call);
    fireEvent.click(buy);
    fireEvent.click(submitButton());
    await waitFor(() => {
      expect(submitButton().getAttribute("aria-busy")).toBe("true");
    });
    expect(submitButton()).toHaveProperty("disabled", true);

    await refetchBoard(queryClient);

    // Ya no quedan tarjetas en el lote, pero la barra cuenta las del pedido en vuelo.
    await waitFor(() => {
      expect(screen.queryByRole("checkbox")).toBeNull();
    });
    expect(screen.getByText(strings.kanban.batch.selected(2))).toBeTruthy();
    expect(submitButton().getAttribute("aria-busy")).toBe("true");

    finish({
      data: { done_ids: [CALL.id, BUY.id] },
      response: new Response(null, { status: 200 }),
    });
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: strings.kanban.batch.submit })).toBeNull();
    });
  });

  it("al marcar con éxito salen solo las enviadas: lo marcado mientras tanto sigue marcado", async () => {
    const WATER = action(3, "Regar las plantas");
    mockBoard([group(BATCH, [CALL, BUY, WATER])]);
    post.mockResolvedValueOnce({
      data: { done_ids: [CALL.id, BUY.id] },
      response: new Response(null, { status: 200 }),
    });
    renderKanban();
    const [call, buy, water] = await screen.findAllByRole("checkbox");

    fireEvent.click(call);
    fireEvent.click(buy);
    fireEvent.click(submitButton());
    fireEvent.click(water);

    await waitFor(() => {
      expect(announce).toHaveBeenCalledWith("2 acciones marcadas como hechas");
    });
    expect(water).toHaveProperty("checked", true);
    expect(screen.getByText(strings.kanban.batch.selected(1))).toBeTruthy();
  });

  it("un aviso de lote sigue visible si el refresco vacía la selección", async () => {
    mockRefetch([group(BATCH, [CALL, BUY])], [group(BATCH)]);
    post.mockResolvedValueOnce({
      error: problem("validation-error", 422),
      response: new Response(null, { status: 422 }),
    });
    renderKanban();
    const [call, buy] = await screen.findAllByRole("checkbox");
    fireEvent.click(call);
    fireEvent.click(buy);
    fireEvent.click(submitButton());

    await waitFor(() => {
      expect(screen.queryByRole("checkbox")).toBeNull();
    });
    expect(screen.queryByRole("button", { name: strings.kanban.batch.submit })).toBeNull();
    expect(screen.getByRole("alert")).toHaveProperty(
      "textContent",
      strings.kanban.errors.batchInvalid,
    );
  });

  it("una tarjeta que sale del lote y vuelve no aparece marcada", async () => {
    mockGets({
      board: [[group(BATCH, [CALL, BUY])], [group(BATCH, [BUY])], [group(BATCH, [CALL, BUY])]],
    });
    const { queryClient } = renderKanban();
    fireEvent.click(await screen.findByRole("checkbox", { name: CALL.title }));

    await refetchBoard(queryClient);
    await waitFor(() => {
      expect(screen.queryByRole("checkbox", { name: CALL.title })).toBeNull();
    });
    await refetchBoard(queryClient);

    await waitFor(() => {
      expect(screen.getByRole("checkbox", { name: CALL.title })).toHaveProperty("checked", false);
    });
    expect(screen.queryByRole("button", { name: strings.kanban.batch.submit })).toBeNull();
  });

  it("con 500 abre el diálogo de error, vuelve a pedir el tablero y Reintentar manda el mismo lote", async () => {
    mockBoard([group(BATCH, [CALL, BUY])]);
    post
      .mockResolvedValueOnce({
        error: problem("internal-error", 500),
        response: new Response(null, { status: 500 }),
      })
      .mockResolvedValueOnce({ data: { updated: 2 }, response: new Response() });
    renderKanban();
    const [call, buy] = await screen.findAllByRole("checkbox");
    fireEvent.click(call);
    fireEvent.click(buy);
    fireEvent.click(submitButton());

    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText(strings.kanban.errors.batchTitle)).toBeTruthy();
    await waitFor(() => {
      expect(boardRequests()).toHaveLength(2);
    });

    fireEvent.click(within(dialog).getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(post).toHaveBeenCalledTimes(2);
    });
    expect(post.mock.calls[1]).toEqual(post.mock.calls[0]);
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
  });

  it.each([
    [422, "validation-error", strings.kanban.errors.batchInvalid],
    [404, "not-found", strings.kanban.errors.batchNotFound],
  ])("con %i (%s) muestra su aviso y vuelve a pedir el tablero", async (status, code, message) => {
    mockBoard([group(BATCH, [CALL, BUY])]);
    post.mockResolvedValueOnce({
      error: problem(code, status),
      response: new Response(null, { status }),
    });
    renderKanban();
    const [call, buy] = await screen.findAllByRole("checkbox");
    fireEvent.click(call);
    fireEvent.click(buy);
    fireEvent.click(submitButton());

    expect(await screen.findByRole("alert")).toHaveProperty("textContent", message);
    await waitFor(() => {
      expect(boardRequests()).toHaveLength(2);
    });
  });
});

describe("KanbanPage: nuevo contexto", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    mockBoard([group(BATCH)]);
  });

  it("rechaza el nombre vacío o de más de 60 caracteres tras recortar", async () => {
    renderKanban();
    await screen.findByRole("heading", { level: 2 });
    const input = openNewContextForm();

    fireEvent.change(input, { target: { value: "   " } });
    expect(createButton()).toHaveProperty("disabled", true);

    fireEvent.change(input, { target: { value: "a".repeat(61) } });
    expect(createButton()).toHaveProperty("disabled", true);
    expect(screen.getByText(strings.kanban.contextNameTooLong)).toBeTruthy();
    // El aviso describe el campo y lo marca como inválido.
    expect(
      screen.getByRole("textbox", {
        name: strings.kanban.contextNameLabel,
        description: strings.kanban.contextNameTooLong,
      }),
    ).toBe(input);
    expect(input.getAttribute("aria-invalid")).toBe("true");

    fireEvent.change(input, { target: { value: `  ${"a".repeat(60)}  ` } });
    expect(createButton()).toHaveProperty("disabled", false);
    expect(input.getAttribute("aria-invalid")).toBe("false");
    expect(post).not.toHaveBeenCalled();
  });

  it("cuenta caracteres como el servidor: 60 emojis entran y 61 no", async () => {
    renderKanban();
    await screen.findByRole("heading", { level: 2 });
    const input = openNewContextForm();

    fireEvent.change(input, { target: { value: "😀".repeat(60) } });
    expect(createButton()).toHaveProperty("disabled", false);

    fireEvent.change(input, { target: { value: "😀".repeat(61) } });
    expect(createButton()).toHaveProperty("disabled", true);
  });

  it("crea el contexto con el nombre recortado y cierra el formulario", async () => {
    post.mockResolvedValueOnce({
      data: TRABAJO,
      response: new Response(null, { status: 201 }),
    });
    renderKanban();
    await screen.findByRole("heading", { level: 2 });
    const input = openNewContextForm();

    fireEvent.change(input, { target: { value: "  Trabajo  " } });
    fireEvent.click(createButton());

    await waitFor(() => {
      expect(screen.queryByRole("form", { name: strings.kanban.newContextForm })).toBeNull();
    });
    expect(post).toHaveBeenCalledWith("/contexts", {
      headers: { "Idempotency-Key": expect.any(String) as unknown },
      body: { name: "Trabajo", color: "stone" },
    });
    expect(announce).toHaveBeenCalledWith("Contexto creado: Trabajo");
    await waitFor(() => {
      expect(document.activeElement).toBe(
        screen.getByRole("button", { name: strings.kanban.newContext }),
      );
    });
  });

  it("el color elegido viaja al crear el contexto", async () => {
    post.mockResolvedValueOnce({
      data: TRABAJO,
      response: new Response(null, { status: 201 }),
    });
    renderKanban();
    await screen.findByRole("heading", { level: 2 });
    fireEvent.change(openNewContextForm(), { target: { value: "Trabajo" } });
    fireEvent.click(screen.getByRole("radio", { name: "Celeste" }));
    fireEvent.click(createButton());

    await waitFor(() => {
      expect(post).toHaveBeenCalledWith("/contexts", {
        headers: { "Idempotency-Key": expect.any(String) as unknown },
        body: { name: "Trabajo", color: "celeste" },
      });
    });
  });

  it("tras crear, la columna nueva aparece en el tablero", async () => {
    post.mockImplementationOnce(() => {
      mockBoard([group(BATCH), group(TRABAJO)]);
      return Promise.resolve({ data: TRABAJO, response: new Response(null, { status: 201 }) });
    });
    renderKanban();
    await screen.findByRole("heading", { level: 2 });
    const input = openNewContextForm();

    fireEvent.change(input, { target: { value: "Trabajo" } });
    fireEvent.click(createButton());

    expect(await screen.findByRole("region", { name: "Trabajo" })).toBeTruthy();
  });

  it("un 422 del servidor muestra el aviso y conserva el nombre", async () => {
    post.mockResolvedValueOnce({
      error: problem("validation-error", 422),
      response: new Response(null, { status: 422 }),
    });
    renderKanban();
    await screen.findByRole("heading", { level: 2 });
    const input = openNewContextForm();

    fireEvent.change(input, { target: { value: "Trabajo" } });
    fireEvent.click(createButton());

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.kanban.errors.contextName,
    );
    expect(input).toHaveProperty("value", "Trabajo");
  });

  it("Cancelar cierra el formulario sin crear nada", async () => {
    renderKanban();
    await screen.findByRole("heading", { level: 2 });
    openNewContextForm();

    fireEvent.click(screen.getByRole("button", { name: strings.kanban.cancel }));

    expect(screen.queryByRole("form", { name: strings.kanban.newContextForm })).toBeNull();
    expect(post).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: strings.kanban.newContext }),
    );
  });
});

describe("KanbanPage: filtros guardados", () => {
  beforeEach(() => {
    get.mockReset();
    put.mockReset();
  });

  it("si falla la limpieza, el tablero usa Todos y conserva el segmento", async () => {
    const project = { id: "viaje", title: "Viaje", status: "paused" };
    mockGets({
      board: [[group(BATCH, [CALL])]],
      projects: [project],
      filters: [ok({ ...NO_FILTERS, segment_id: SEGMENT_ID, project_id: project.id })],
    });
    put.mockResolvedValueOnce(fail(500));
    renderKanban();

    await screen.findByText(strings.kanban.filters.clearError);
    await waitFor(() => {
      expect(put).toHaveBeenCalledTimes(1);
      expect(boardRequests().at(-1)).toEqual([
        "/kanban",
        {
          signal: expect.any(AbortSignal) as unknown,
          params: { query: { segment_id: SEGMENT_ID, show_paused: false } },
        },
      ]);
    });
    expect(screen.getByRole("combobox", { name: strings.kanban.filters.project })).toHaveProperty(
      "value",
      "",
    );
  });

  it("el tablero se pide con los filtros guardados", async () => {
    mockGets({
      board: [[group(BATCH, [CALL])]],
      filters: [ok({ ...NO_FILTERS, segment_id: SEGMENT_ID })],
    });
    renderKanban();

    await screen.findByRole("region", { name: BATCH.name });
    expect(get).toHaveBeenCalledWith("/kanban", {
      signal: expect.any(AbortSignal) as unknown,
      params: { query: { segment_id: SEGMENT_ID, show_paused: false } },
    });
  });

  it("sin tocar nada, los pausados no se piden: show_paused va en false", async () => {
    mockBoard([group(BATCH, [CALL])]);
    renderKanban();

    await screen.findByRole("region", { name: BATCH.name });
    expect(get).toHaveBeenCalledWith("/kanban", {
      signal: expect.any(AbortSignal) as unknown,
      params: { query: { show_paused: false } },
    });
    expect(screen.getByRole("switch", { name: strings.kanban.filters.showPaused })).toHaveProperty(
      "checked",
      false,
    );
  });

  it("Mostrar pausados guarda el filtro y el tablero se vuelve a pedir con show_paused en true", async () => {
    mockGets({ board: [[group(BATCH, [CALL])]] });
    put.mockResolvedValueOnce({
      data: { ...NO_FILTERS, show_paused: true },
      response: new Response(),
    });
    renderKanban();
    await screen.findByRole("region", { name: BATCH.name });
    const toggle = screen.getByRole("switch", { name: strings.kanban.filters.showPaused });
    await waitFor(() => {
      expect(toggle).toHaveProperty("disabled", false);
    });

    fireEvent.click(toggle);

    await waitFor(() => {
      expect(get).toHaveBeenCalledWith("/kanban", {
        signal: expect.any(AbortSignal) as unknown,
        params: { query: { show_paused: true } },
      });
    });
    expect(put).toHaveBeenCalledWith("/kanban/filters", {
      body: { segment_id: null, project_id: null, show_paused: true },
    });
  });

  it("si fallan los filtros guardados cae en ErrorView, y Reintentar los lee antes de pedir el tablero", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    mockGets({ board: [[group(CASA)]], filters: [fail(500), ok(NO_FILTERS)] });
    renderLoadFailure(<KanbanPage />);

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
    expect(boardRequests()).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByRole("region", { name: "Casa" })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
  });

  it("si los filtros guardados fallan con un 429, tampoco queda un esqueleto eterno: cae en ErrorView con el aviso de esperar", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    mockGets({ board: [[group(CASA)]], filters: [fail(429)] });
    renderLoadFailure(<KanbanPage />);

    expect(await screen.findByText(strings.errors.rateLimited)).toBeTruthy();
    expect(queryStatusWith(strings.kanban.loading)).toBeNull();
    expect(boardRequests()).toHaveLength(0);
  });

  it("si los filtros guardados fallan con un 401 (lo resuelve la sesión), no deja un esqueleto eterno", async () => {
    mockGets({ board: [[group(CASA)]], filters: [fail(401)] });
    const queryClient = renderLoadFailure(<KanbanPage />);

    await waitFor(() => {
      expect(queryClient.getQueryState(["kanban-filters"])?.status).toBe("error");
    });
    // El esqueleto aparece un turno después de montar: se espera ese turno antes de afirmar que no está.
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(queryStatusWith(strings.kanban.loading)).toBeNull();
    expect(boardRequests()).toHaveLength(0);
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
  });

  it("cambiar el segmento guarda el filtro y el tablero se vuelve a pedir con él", async () => {
    mockGets({ board: [[group(BATCH, [CALL])]] });
    put.mockResolvedValueOnce({
      data: { ...NO_FILTERS, segment_id: SEGMENT_ID },
      response: new Response(),
    });
    renderKanban();
    await screen.findByRole("region", { name: BATCH.name });
    const segment = screen.getByRole("combobox", { name: strings.kanban.filters.segment });
    await screen.findByRole("option", { name: "Laboral" });
    await waitFor(() => {
      expect(segment).toHaveProperty("disabled", false);
    });

    fireEvent.change(segment, { target: { value: SEGMENT_ID } });

    await waitFor(() => {
      expect(get).toHaveBeenCalledWith("/kanban", {
        signal: expect.any(AbortSignal) as unknown,
        params: { query: { segment_id: SEGMENT_ID, show_paused: false } },
      });
    });
    expect(put).toHaveBeenCalledWith("/kanban/filters", {
      body: { ...NO_FILTERS, segment_id: SEGMENT_ID },
    });
  });
});

// Antes y después de mover: el refetch del tablero devuelve la segunda foto.
function mockRefetch(before: Group[], after: Group[]) {
  mockGets({ board: [before, after] });
}

// Las veces que se pidió el tablero: los filtros y las listas tienen sus propias consultas.
function boardRequests() {
  return get.mock.calls.filter(([path]) => path === "/kanban");
}

function showActions(title: string) {
  const button = screen.getByRole("button", { name: strings.kanban.actionsFor(title) });
  fireEvent.click(button);
  // jsdom oculta [popover] pero no implementa popovertarget. El E2E verifica la apertura real.
  const menu = document.getElementById(button.getAttribute("popovertarget") ?? "");
  if (menu && !("showPopover" in HTMLElement.prototype)) {
    menu.style.display = "block";
    menu.hidePopover = () => {
      menu.style.display = "none";
    };
  }
}

async function cardAction(title: string, name: string) {
  await screen.findByRole("button", { name: strings.kanban.actionsFor(title) });
  showActions(title);
  return screen.getByRole("button", { name });
}

function openMoveMenu(title: string) {
  showActions(title);
  fireEvent.click(screen.getByRole("button", { name: strings.kanban.moveFor(title) }));
  return screen.getByRole("dialog", { name: strings.kanban.moveDialogTitle });
}

describe("KanbanPage: mover a columna", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    patch.mockReset();
    vi.mocked(announce).mockClear();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("el menú ofrece las demás columnas y no la de la acción", async () => {
    mockBoard([group(BATCH, [CALL]), group(CASA), group(TRABAJO)]);
    renderKanban();
    await screen.findByRole("heading", { level: 2, name: "Menos de 10 min" });

    const dialog = openMoveMenu(CALL.title);
    const options = within(dialog)
      .getAllByRole("button")
      .map((button) => button.textContent);
    expect(options).toEqual(["Casa", "Trabajo", strings.kanban.cancel]);
    expect(patch).not.toHaveBeenCalled();
  });

  it("elegir otra columna llama PATCH con el id de la acción y el contexto destino", async () => {
    mockBoard([group(BATCH, [CALL]), group(CASA)]);
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });

    fireEvent.click(within(openMoveMenu(CALL.title)).getByRole("button", { name: "Casa" }));

    await waitFor(() => {
      expect(patch).toHaveBeenCalledTimes(1);
    });
    expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: CALL.id } },
      body: { context_id: CASA.id },
    });
  });

  it("al mover anuncia la columna nueva y el foco va a la tarjeta ahí", async () => {
    mockRefetch([group(BATCH, [CALL]), group(CASA)], [group(BATCH), group(CASA, [CALL])]);
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });

    fireEvent.click(within(openMoveMenu(CALL.title)).getByRole("button", { name: "Casa" }));

    await waitFor(() => {
      expect(announce).toHaveBeenCalledWith("Acción movida a Casa");
    });
    await waitFor(() => {
      const card = screen.getByText(CALL.title).closest("li");
      expect(document.activeElement).toBe(card);
    });
  });

  it("dos movimientos conservan su propia espera y liberan cada tarjeta al terminar", async () => {
    mockBoard([group(BATCH, [CALL, BUY]), group(CASA)]);
    const response = { data: undefined, response: new Response(null, { status: 204 }) };
    let finishFirst!: (value: typeof response) => void;
    let finishSecond!: (value: typeof response) => void;
    patch
      .mockReturnValueOnce(
        new Promise((resolve) => {
          finishFirst = resolve;
        }),
      )
      .mockReturnValueOnce(
        new Promise((resolve) => {
          finishSecond = resolve;
        }),
      );
    renderKanban();
    const first = await screen.findByRole("button", {
      name: strings.kanban.actionsFor(CALL.title),
    });
    const second = screen.getByRole("button", { name: strings.kanban.actionsFor(BUY.title) });
    const moveToCasa = (title: string) => {
      fireEvent.click(within(openMoveMenu(title)).getByRole("button", { name: "Casa" }));
    };

    moveToCasa(CALL.title);
    expect(first).toHaveProperty("disabled", true);
    expect(second).toHaveProperty("disabled", false);
    moveToCasa(BUY.title);
    expect(first).toHaveProperty("disabled", true);
    expect(second).toHaveProperty("disabled", true);

    finishSecond(response);
    await waitFor(() => {
      expect(second).toHaveProperty("disabled", false);
    });
    expect(first).toHaveProperty("disabled", true);
    finishFirst(response);
    await waitFor(() => {
      expect(first).toHaveProperty("disabled", false);
    });
  });

  it("el anillo y el aviso de demora salen solo en la tarjeta que espera, a los 300 ms y a los 3 s", async () => {
    mockBoard([group(BATCH, [CALL, BUY]), group(CASA)]);
    patch.mockReturnValueOnce(new Promise(() => undefined));
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });
    const waiting = screen.getByText(CALL.title).closest("li");
    const idle = screen.getByText(BUY.title).closest("li");
    if (!waiting || !idle) throw new Error("faltan las tarjetas");
    // Los timers falsos arrancan con el tablero ya cargado: findBy y waitFor usan los reales.
    vi.useFakeTimers();

    fireEvent.click(within(openMoveMenu(CALL.title)).getByRole("button", { name: "Casa" }));
    act(() => {
      vi.advanceTimersByTime(SPINNER_DELAY_MS - 1);
    });
    expect(waiting.querySelector(".spinner")).toBeNull();

    act(() => {
      vi.advanceTimersByTime(1);
    });
    expect(waiting.querySelector(".spinner")).not.toBeNull();
    expect(within(waiting).queryByText(strings.errors.slow)).toBeNull();

    act(() => {
      vi.advanceTimersByTime(SLOW_DELAY_MS - SPINNER_DELAY_MS);
    });
    expect(within(waiting).getByText(strings.errors.slow)).toBeTruthy();
    expect(idle.querySelector(".spinner")).toBeNull();
    expect(within(idle).queryByText(strings.errors.slow)).toBeNull();
  });

  it("la tarjeta movida queda en la columna nueva, cuyo color es el que hereda", async () => {
    mockRefetch([group(BATCH, [CALL]), group(CASA)], [group(BATCH), group(CASA, [CALL])]);
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });

    fireEvent.click(within(openMoveMenu(CALL.title)).getByRole("button", { name: "Casa" }));

    await waitFor(() => {
      const column = screen.getByRole("region", { name: CASA.name });
      expect(column.contains(screen.getByText(CALL.title).closest("li"))).toBe(true);
      expect(column.style.getPropertyValue("--ctx")).toBe("var(--ctx-yellow)");
    });
  });

  it("si la acción ya no está en el tablero tras mover, el foco va al encabezado", async () => {
    mockRefetch([group(BATCH, [CALL]), group(CASA)], [group(BATCH), group(CASA)]);
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });

    fireEvent.click(within(openMoveMenu(CALL.title)).getByRole("button", { name: "Casa" }));

    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("heading", { level: 1 }));
    });
  });

  it.each([
    [409, "already-done", strings.kanban.errors.moveDone],
    [404, "not-found", strings.kanban.errors.moveNotFound],
  ])("con %i (%s) muestra su aviso y vuelve a pedir el tablero", async (status, code, message) => {
    mockBoard([group(BATCH, [CALL]), group(CASA)]);
    patch.mockResolvedValueOnce({
      error: problem(code, status),
      response: new Response(null, { status }),
    });
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });

    fireEvent.click(within(openMoveMenu(CALL.title)).getByRole("button", { name: "Casa" }));

    expect(await screen.findByRole("alert")).toHaveProperty("textContent", message);
    await waitFor(() => {
      expect(boardRequests()).toHaveLength(2);
    });
    expect(announce).not.toHaveBeenCalled();
    // Aunque el movimiento falle, la tarjeta sale de la espera y vuelve a poder abrirse.
    await waitFor(() => {
      expect(
        screen.getByRole("button", { name: strings.kanban.actionsFor(CALL.title) }),
      ).toHaveProperty("disabled", false);
    });
  });

  it("Esc y Cancelar cierran el menú y devuelven el foco al botón que lo abrió", async () => {
    mockBoard([group(BATCH, [CALL]), group(CASA)]);
    renderKanban();
    const opener = await screen.findByRole("button", {
      name: strings.kanban.actionsFor(CALL.title),
    });

    openMoveMenu(CALL.title);
    fireEvent(screen.getByRole("dialog"), new Event("cancel", { cancelable: true }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement).toBe(opener);

    openMoveMenu(CALL.title);
    fireEvent.click(screen.getByRole("button", { name: strings.kanban.cancel }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement).toBe(opener);
    expect(patch).not.toHaveBeenCalled();
  });

  it("Tab no sale del menú: del último botón vuelve al primero", async () => {
    mockBoard([group(BATCH, [CALL]), group(CASA), group(TRABAJO)]);
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });

    const dialog = openMoveMenu(CALL.title);
    const buttons = within(dialog).getAllByRole("button");
    buttons[buttons.length - 1].focus();
    fireEvent.keyDown(dialog, { key: "Tab" });

    expect(document.activeElement).toBe(buttons[0]);
  });
});

describe("KanbanPage: delegar (RN-37)", () => {
  const DELEGAR: Context = {
    id: "c0000000-0000-4000-8000-000000000004",
    code: "delegate",
    name: "Delegar",
    color: "violet",
    is_system: true,
  };
  const DELEGATED = action(3, "Pedir presupuesto", DELEGAR);

  beforeEach(() => {
    get.mockReset();
    patch.mockReset();
    vi.mocked(announce).mockClear();
  });

  function delegateDialog() {
    return screen.getByRole("dialog", { name: strings.kanban.delegateDialogTitle });
  }

  function chooseFromMenu(title: string, column: string) {
    fireEvent.click(within(openMoveMenu(title)).getByRole("button", { name: column }));
  }

  it("elegir Delegar en el menú abre el diálogo con foco en la persona y no mueve", async () => {
    mockBoard([group(BATCH, [CALL]), group(DELEGAR)]);
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });

    chooseFromMenu(CALL.title, DELEGAR.name);

    await screen.findByRole("dialog", { name: strings.kanban.delegateDialogTitle });
    expect(document.activeElement).toBe(
      within(delegateDialog()).getByLabelText(strings.delegation.delegatedToLabel),
    );
    expect(patch).not.toHaveBeenCalled();
  });

  it("soltar una tarjeta en Delegar también abre el diálogo y no mueve", async () => {
    mockBoard([group(BATCH, [CALL]), group(DELEGAR)]);
    renderKanban();
    await screen.findByRole("region", { name: DELEGAR.name });

    dropCard(CALL.title, DELEGAR.name, DELEGAR.id);

    await screen.findByRole("dialog", { name: strings.kanban.delegateDialogTitle });
    expect(patch).not.toHaveBeenCalled();
  });

  it("Delegar queda deshabilitado hasta tener persona y fecha", async () => {
    mockBoard([group(BATCH, [CALL]), group(DELEGAR)]);
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });
    chooseFromMenu(CALL.title, DELEGAR.name);
    const dialog = await screen.findByRole("dialog", { name: strings.kanban.delegateDialogTitle });
    const person = within(dialog).getByLabelText(strings.delegation.delegatedToLabel);
    const date = within(dialog).getByLabelText(strings.delegation.followUpLabel);
    const confirm = within(dialog).getByRole("button", { name: strings.kanban.delegateConfirm });

    expect(confirm).toHaveProperty("disabled", true);
    fireEvent.change(person, { target: { value: "Ana" } });
    expect(confirm).toHaveProperty("disabled", true);
    fireEvent.change(person, { target: { value: "   " } });
    fireEvent.change(date, { target: { value: "2026-12-20" } });
    expect(confirm).toHaveProperty("disabled", true);
    fireEvent.change(person, { target: { value: "Ana" } });
    expect(confirm).toHaveProperty("disabled", false);
  });

  it("confirmar llama PATCH con Delegar, la persona sin espacios y la fecha; la tarjeta queda ahí", async () => {
    mockRefetch([group(BATCH, [CALL]), group(DELEGAR)], [group(BATCH), group(DELEGAR, [CALL])]);
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });
    chooseFromMenu(CALL.title, DELEGAR.name);
    const dialog = await screen.findByRole("dialog", { name: strings.kanban.delegateDialogTitle });
    fireEvent.change(within(dialog).getByLabelText(strings.delegation.delegatedToLabel), {
      target: { value: " Ana " },
    });
    fireEvent.change(within(dialog).getByLabelText(strings.delegation.followUpLabel), {
      target: { value: "2026-12-20" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: strings.kanban.delegateConfirm }));

    await waitFor(() => {
      expect(patch).toHaveBeenCalledTimes(1);
    });
    expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: CALL.id } },
      body: { context_id: DELEGAR.id, delegated_to: "Ana", follow_up_date: "2026-12-20" },
    });
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(announce).toHaveBeenCalledWith("Acción movida a Delegar");
    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByText(CALL.title).closest("li"));
    });
  });

  it("un 422 del servidor muestra el aviso dentro del diálogo y no lo cierra", async () => {
    mockBoard([group(BATCH, [CALL]), group(DELEGAR)]);
    patch.mockResolvedValueOnce({
      error: problem("validation-error", 422),
      response: new Response(null, { status: 422 }),
    });
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });
    chooseFromMenu(CALL.title, DELEGAR.name);
    const dialog = await screen.findByRole("dialog", { name: strings.kanban.delegateDialogTitle });
    fireEvent.change(within(dialog).getByLabelText(strings.delegation.delegatedToLabel), {
      target: { value: "Ana" },
    });
    fireEvent.change(within(dialog).getByLabelText(strings.delegation.followUpLabel), {
      target: { value: "2026-12-20" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: strings.kanban.delegateConfirm }));

    expect(await within(dialog).findByRole("alert")).toHaveProperty(
      "textContent",
      strings.kanban.errors.move,
    );
    expect(delegateDialog()).toBe(dialog);
    expect(announce).not.toHaveBeenCalled();
  });

  it("Cancelar cierra sin llamar a la red, la tarjeta sigue en su columna y el foco vuelve a ella", async () => {
    mockBoard([group(BATCH, [CALL]), group(DELEGAR)]);
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });
    chooseFromMenu(CALL.title, DELEGAR.name);
    const dialog = await screen.findByRole("dialog", { name: strings.kanban.delegateDialogTitle });

    fireEvent.click(within(dialog).getByRole("button", { name: strings.kanban.cancel }));

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(patch).not.toHaveBeenCalled();
    expect(
      within(screen.getByRole("region", { name: BATCH.name })).getByText(CALL.title),
    ).toBeTruthy();
    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByText(CALL.title).closest("li"));
    });
  });

  it("Esc cierra el diálogo como Cancelar y no mueve", async () => {
    mockBoard([group(BATCH, [CALL]), group(DELEGAR)]);
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });
    chooseFromMenu(CALL.title, DELEGAR.name);
    await screen.findByRole("dialog", { name: strings.kanban.delegateDialogTitle });

    fireEvent(delegateDialog(), new Event("cancel", { cancelable: true }));

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(patch).not.toHaveBeenCalled();
  });

  it("Tab no sale del diálogo: del último control vuelve a la persona, y Shift+Tab al revés", async () => {
    mockBoard([group(BATCH, [CALL]), group(DELEGAR)]);
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(CALL.title) });
    chooseFromMenu(CALL.title, DELEGAR.name);
    const dialog = await screen.findByRole("dialog", { name: strings.kanban.delegateDialogTitle });
    const person = within(dialog).getByLabelText(strings.delegation.delegatedToLabel);
    const cancel = within(dialog).getByRole("button", { name: strings.kanban.cancel });

    cancel.focus();
    fireEvent.keyDown(dialog, { key: "Tab" });
    expect(document.activeElement).toBe(person);

    fireEvent.keyDown(dialog, { key: "Tab", shiftKey: true });
    expect(document.activeElement).toBe(cancel);
  });

  it("mover desde Delegar a otra columna no pide persona ni fecha: PATCH solo con el contexto", async () => {
    mockBoard([group(BATCH), group(CASA), group(DELEGAR, [DELEGATED])]);
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    renderKanban();
    await screen.findByRole("button", { name: strings.kanban.actionsFor(DELEGATED.title) });

    chooseFromMenu(DELEGATED.title, CASA.name);

    await waitFor(() => {
      expect(patch).toHaveBeenCalledTimes(1);
    });
    expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: DELEGATED.id } },
      body: { context_id: CASA.id },
    });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("una tarjeta de Delegar no ofrece Para hoy, pero sí mover", async () => {
    mockBoard([group(BATCH, [CALL]), group(DELEGAR, [DELEGATED])]);
    renderKanban();
    await cardAction(CALL.title, strings.today.toggleFor(CALL.title));

    showActions(DELEGATED.title);
    expect(
      screen.queryByRole("button", { name: strings.today.toggleFor(DELEGATED.title) }),
    ).toBeNull();
    expect(
      screen.getByRole("button", { name: strings.kanban.moveFor(DELEGATED.title) }),
    ).toBeTruthy();
  });
});

describe("KanbanPage: Para hoy", () => {
  const TODAY_DATE = "2026-12-09";

  beforeEach(() => {
    get.mockReset();
    patch.mockReset();
  });

  it("el botón Para hoy va marcado solo en las acciones con fecha", async () => {
    mockBoard([group(BATCH, [{ ...CALL, action_date: TODAY_DATE }, BUY]), group(CASA)]);
    renderKanban();

    const marked = await cardAction(CALL.title, strings.today.toggleFor(CALL.title));
    expect(marked.getAttribute("aria-pressed")).toBe("true");
    // El estado también se ve como texto, no solo por color.
    expect(marked.textContent).toBe(strings.today.marked);
    const unmarked = await cardAction(BUY.title, strings.today.toggleFor(BUY.title));
    expect(unmarked.getAttribute("aria-pressed")).toBe("false");
    expect(unmarked.textContent).toBe(strings.today.label);
  });

  it("sin /today no confunde una fecha futura con hoy", async () => {
    mockGets({ board: [[group(BATCH, [{ ...BUY, action_date: "2026-12-10T03:00:00Z" }])]] });
    renderKanban();
    const toggle = await cardAction(BUY.title, strings.today.toggleFor(BUY.title));
    expect(toggle.getAttribute("aria-pressed")).toBe("false");
    expect(toggle).toHaveProperty("disabled", true);
  });

  it("una acción con fecha futura no va marcada Para hoy (RN-53)", async () => {
    const today = { ...CALL, action_date: TODAY_DATE };
    const tomorrow = { ...BUY, action_date: "2026-12-10" };
    mockGets({ board: [[group(BATCH, [today, tomorrow]), group(CASA)]], today: [today] });
    renderKanban();

    const future = await cardAction(BUY.title, strings.today.toggleFor(BUY.title));
    await waitFor(() => {
      expect(future.getAttribute("aria-pressed")).toBe("false");
    });
    const marked = await cardAction(CALL.title, strings.today.toggleFor(CALL.title));
    expect(marked.getAttribute("aria-pressed")).toBe("true");
  });

  it("marcar Para hoy llama PATCH con today true", async () => {
    mockBoard([group(BATCH, [CALL, BUY]), group(CASA)]);
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    renderKanban();

    fireEvent.click(await cardAction(BUY.title, strings.today.toggleFor(BUY.title)));

    await waitFor(() => {
      expect(patch).toHaveBeenCalledTimes(1);
    });
    expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: BUY.id } },
      body: { today: true },
    });
  });

  it("quitar Para hoy llama PATCH con today false", async () => {
    mockBoard([group(BATCH, [{ ...CALL, action_date: TODAY_DATE }]), group(CASA)]);
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    renderKanban();

    fireEvent.click(await cardAction(CALL.title, strings.today.toggleFor(CALL.title)));

    await waitFor(() => {
      expect(patch).toHaveBeenCalledTimes(1);
    });
    expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: CALL.id } },
      body: { today: false },
    });
  });

  it("si falla, muestra el aviso junto a la tarjeta", async () => {
    mockBoard([group(BATCH, [CALL]), group(CASA)]);
    patch.mockResolvedValueOnce({
      error: problem("validation-error", 422),
      response: new Response(null, { status: 422 }),
    });
    renderKanban();

    fireEvent.click(await cardAction(CALL.title, strings.today.toggleFor(CALL.title)));

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.today.errors.set,
    );
  });

  it("un recordatorio que no va a hoy muestra su aviso propio", async () => {
    mockBoard([group(BATCH, [CALL]), group(CASA)]);
    patch.mockResolvedValueOnce({
      error: problem("reminder-not-todayable", 422),
      response: new Response(null, { status: 422 }),
    });
    renderKanban();

    fireEvent.click(await cardAction(CALL.title, strings.today.toggleFor(CALL.title)));

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.today.errors.reminderNotTodayable,
    );
  });

  it("marcar Para hoy vuelve a pedir los planes del día, que el servidor también sincroniza", async () => {
    mockBoard([group(BATCH, [CALL, BUY]), group(CASA)]);
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    const { queryClient } = renderKanban();
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");

    fireEvent.click(await cardAction(BUY.title, strings.today.toggleFor(BUY.title)));

    await waitFor(() => {
      expect(invalidate).toHaveBeenCalledWith({ queryKey: DAILY_PLANS_KEY });
    });
  });

  it.each([
    ["plan-full", strings.today.errors.planFull],
    ["action-not-plannable", strings.today.errors.notPlannable],
  ])("si falla con %s, muestra su aviso junto a la tarjeta", async (code, message) => {
    mockBoard([group(BATCH, [CALL]), group(CASA)]);
    patch.mockResolvedValueOnce({
      error: problem(code, 422),
      response: new Response(null, { status: 422 }),
    });
    renderKanban();

    fireEvent.click(await cardAction(CALL.title, strings.today.toggleFor(CALL.title)));

    expect(await screen.findByRole("alert")).toHaveProperty("textContent", message);
  });
});

describe("KanbanPage: Para mañana", () => {
  const ZONE = "America/Argentina/Buenos_Aires";
  // GET /today responde hoy 2026-12-09, así que mañana es el 10. Buenos Aires va tres horas atrás de UTC.
  const TOMORROW = "2026-12-10T03:00:00Z";
  const DELEGAR: Context = {
    id: "c0000000-0000-4000-8000-000000000004",
    code: "delegate",
    name: "Delegar",
    color: "violet",
    is_system: true,
  };

  function toggle(title: string) {
    return cardAction(title, strings.today.tomorrow.toggleFor(title));
  }

  beforeEach(() => {
    get.mockReset();
    patch.mockReset();
    // /me solo se pide con la sesión iniciada.
    startSession("test-token", 900);
  });

  afterEach(() => {
    endSession();
  });

  it("el botón Para mañana va marcado solo en la acción con el día de mañana en la zona del usuario", async () => {
    const tomorrow = { ...CALL, action_date: TOMORROW };
    // 02:59:59 UTC del 10 es todavía el 9 en Buenos Aires: hoy, no mañana.
    const lateToday = { ...BUY, action_date: "2026-12-10T02:59:59Z" };
    const later = { ...action(4, "Pagar patente"), action_date: "2026-12-11T03:00:00Z" };
    mockGets({
      board: [[group(BATCH, [tomorrow, lateToday, later]), group(CASA)]],
      today: [lateToday],
      timezone: ZONE,
    });
    renderKanban();

    const marked = await toggle(CALL.title);
    await waitFor(() => {
      expect(marked.getAttribute("aria-pressed")).toBe("true");
    });
    // El estado también se ve como texto, no solo por color.
    expect(marked.textContent).toBe(strings.today.tomorrow.marked);
    for (const other of [BUY, later]) {
      const unmarked = await cardAction(other.title, strings.today.tomorrow.toggleFor(other.title));
      expect(unmarked.getAttribute("aria-pressed")).toBe("false");
      expect(unmarked.textContent).toBe(strings.today.tomorrow.label);
    }
  });

  it("sin la zona del usuario no marca Para mañana", async () => {
    mockGets({
      board: [[group(BATCH, [{ ...CALL, action_date: TOMORROW }]), group(CASA)]],
      today: [],
    });
    renderKanban();

    const button = await toggle(CALL.title);
    await waitFor(() => {
      expect(get).toHaveBeenCalledWith("/me", { signal: expect.any(AbortSignal) as unknown });
    });
    expect(button.getAttribute("aria-pressed")).toBe("false");
  });

  it("marcar Para mañana llama PATCH con tomorrow true", async () => {
    mockGets({ board: [[group(BATCH, [CALL, BUY]), group(CASA)]], today: [], timezone: ZONE });
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    renderKanban();

    const button = await toggle(BUY.title);
    await waitFor(() => {
      expect(button).toHaveProperty("disabled", false);
    });
    fireEvent.click(button);

    await waitFor(() => {
      expect(patch).toHaveBeenCalledTimes(1);
    });
    expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: BUY.id } },
      body: { tomorrow: true },
    });
  });

  it("quitar Para mañana llama PATCH con tomorrow false", async () => {
    mockGets({
      board: [[group(BATCH, [{ ...CALL, action_date: TOMORROW }]), group(CASA)]],
      today: [],
      timezone: ZONE,
    });
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    renderKanban();

    const marked = await toggle(CALL.title);
    await waitFor(() => {
      expect(marked.getAttribute("aria-pressed")).toBe("true");
    });
    fireEvent.click(marked);

    await waitFor(() => {
      expect(patch).toHaveBeenCalledTimes(1);
    });
    expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: CALL.id } },
      body: { tomorrow: false },
    });
  });

  it("si el plan de mañana no tiene lugar, muestra el aviso de plan lleno", async () => {
    mockGets({ board: [[group(BATCH, [CALL]), group(CASA)]], today: [], timezone: ZONE });
    patch.mockResolvedValueOnce({
      error: problem("plan-full", 422),
      response: new Response(null, { status: 422 }),
    });
    renderKanban();

    const button = await toggle(CALL.title);
    await waitFor(() => {
      expect(button).toHaveProperty("disabled", false);
    });
    fireEvent.click(button);

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.today.errors.planFull,
    );
  });

  it("una tarjeta de Delegar no ofrece Para mañana", async () => {
    const delegated = action(3, "Pedir presupuesto", DELEGAR);
    mockGets({
      board: [[group(BATCH, [CALL]), group(DELEGAR, [delegated])]],
      today: [],
      timezone: ZONE,
    });
    renderKanban();
    await toggle(CALL.title);
    showActions(delegated.title);

    expect(
      screen.queryByRole("button", { name: strings.today.tomorrow.toggleFor(delegated.title) }),
    ).toBeNull();
  });
});

describe("KanbanPage: Algún día/Tal vez", () => {
  const PARKED = { ...action(7, "Aprender a tejer", CASA), someday: true };

  beforeEach(() => {
    get.mockReset();
    patch.mockReset();
    vi.mocked(announce).mockReset();
  });

  it("Pasar a Algún día llama PATCH con someday true, vuelve a pedir lo que cambia y anuncia", async () => {
    mockGets({
      board: [
        [group(BATCH, [CALL, BUY]), group(CASA)],
        [group(BATCH, [BUY]), group(CASA)],
      ],
      someday: [[], [{ ...CALL, someday: true }]],
    });
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    const { queryClient } = renderKanban();
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");

    fireEvent.click(await cardAction(CALL.title, strings.kanban.someday.sendFor(CALL.title)));

    await waitFor(() => {
      expect(patch).toHaveBeenCalledTimes(1);
    });
    expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: CALL.id } },
      body: { someday: true },
    });
    await waitFor(() => {
      expect(announce).toHaveBeenCalledWith(strings.kanban.someday.sent);
    });
    // Tablero, Para hoy, proyectos (acciones sin próxima acción), recordatorios y la propia lista.
    const keys = invalidate.mock.calls.map(([filters]) => filters?.queryKey);
    for (const key of [["kanban"], ["today"], ["projects"], ["reminders"], ["someday"]]) {
      expect(keys).toContainEqual(key);
    }
    // La tarjeta sale del tablero y entra a la lista de abajo.
    const list = screen.getByRole("region", { name: strings.kanban.someday.title });
    await waitFor(() => {
      expect(within(list).getByText(CALL.title)).toBeTruthy();
    });
    expect(
      screen.queryByRole("button", { name: strings.kanban.someday.sendFor(CALL.title) }),
    ).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole("heading", { level: 1 }));
  });

  it("cada tarjeta del tablero ofrece Pasar a Algún día, también las de Delegar", async () => {
    const delegated = action(8, "Esperar al plomero", TRABAJO);
    mockBoard([group(BATCH, [CALL]), group({ ...TRABAJO, code: "delegate" }, [delegated])]);
    renderKanban();

    expect(await cardAction(CALL.title, strings.kanban.someday.sendFor(CALL.title))).toBeTruthy();
    expect(
      await cardAction(delegated.title, strings.kanban.someday.sendFor(delegated.title)),
    ).toBeTruthy();
  });

  it("si falla Pasar a Algún día, abre el diálogo y la tarjeta sigue en el tablero", async () => {
    mockBoard([group(BATCH, [CALL])]);
    patch.mockResolvedValueOnce(fail(500));
    renderKanban();

    fireEvent.click(await cardAction(CALL.title, strings.kanban.someday.sendFor(CALL.title)));

    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText(strings.kanban.someday.errorTitle)).toBeTruthy();
    expect(screen.getByText(CALL.title)).toBeTruthy();
  });

  it("reúne el contexto activo y la espera en una sola sección plegada", async () => {
    const context = { ...CASA, code: "someday_maybe", name: strings.kanban.someday.title };
    mockGets({
      board: [[group(context, [action(18, "Idea activa", context)])]],
      someday: [[PARKED]],
    });
    renderKanban();
    await screen.findByText("Idea activa");
    const toggle = screen.getByRole("button", { name: context.name });
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(toggle);
    expect(screen.getByRole("heading", { name: /Activas en este contexto/ })).toBeTruthy();
    expect(screen.getByRole("heading", { name: /En espera/ })).toBeTruthy();
    expect(
      screen.getByRole("button", { name: strings.kanban.someday.reactivateFor(PARKED.title) }),
    ).toBeTruthy();
  });

  it("la lista muestra las acciones de Algún día con su cantidad", async () => {
    mockGets({ board: [[group(BATCH, [CALL])]], someday: [[PARKED]] });
    renderKanban();

    const list = await screen.findByRole("region", { name: strings.kanban.someday.title });
    expect(await within(list).findByText(PARKED.title)).toBeTruthy();
    expect(within(list).getByText("1")).toBeTruthy();
    expect(within(list).queryByText(strings.kanban.someday.empty)).toBeNull();
  });

  it("sin acciones en Algún día lo dice", async () => {
    mockBoard([group(BATCH, [CALL])]);
    renderKanban();

    expect(await screen.findByText(strings.kanban.someday.empty)).toBeTruthy();
  });

  it("si falla la lista muestra el aviso y el tablero sigue (no es la pantalla)", async () => {
    mockGets({ board: [[group(BATCH, [CALL])]], someday: [fail(500)] });
    renderLoadFailure(<KanbanPage />);

    expect(await screen.findByText(CALL.title)).toBeTruthy();
    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.kanban.someday.loadError,
    );
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
  });

  it("Reactivar llama PATCH con someday false y la acción sale de la lista", async () => {
    mockGets({
      board: [
        [group(BATCH, [CALL]), group(CASA)],
        [group(BATCH, [CALL]), group(CASA, [{ ...PARKED, someday: false }])],
      ],
      someday: [[PARKED], []],
    });
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    renderKanban();

    fireEvent.click(screen.getByRole("button", { name: strings.kanban.someday.title }));
    fireEvent.click(
      await screen.findByRole("button", {
        name: strings.kanban.someday.reactivateFor(PARKED.title),
      }),
    );

    await waitFor(() => {
      expect(patch).toHaveBeenCalledTimes(1);
    });
    expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: PARKED.id } },
      body: { someday: false },
    });
    await waitFor(() => {
      expect(announce).toHaveBeenCalledWith(strings.kanban.someday.reactivated);
    });
    const list = screen.getByRole("region", { name: strings.kanban.someday.title });
    await waitFor(() => {
      expect(within(list).getByText(strings.kanban.someday.empty)).toBeTruthy();
    });
    // Vuelve al tablero, en su columna.
    expect(
      within(screen.getByRole("region", { name: CASA.name })).getByText(PARKED.title),
    ).toBeTruthy();
  });

  it("dos Reactivar en vuelo esperan por separado y cada uno se libera al terminar", async () => {
    const SECOND = { ...action(9, "Armar un huerto", CASA), someday: true };
    mockGets({ board: [[group(BATCH), group(CASA)]], someday: [[PARKED, SECOND]] });
    const response = { data: undefined, response: new Response(null, { status: 204 }) };
    let finishFirst!: (value: typeof response) => void;
    let finishSecond!: (value: typeof response) => void;
    patch
      .mockReturnValueOnce(
        new Promise((resolve) => {
          finishFirst = resolve;
        }),
      )
      .mockReturnValueOnce(
        new Promise((resolve) => {
          finishSecond = resolve;
        }),
      );
    renderKanban();
    fireEvent.click(await screen.findByRole("button", { name: strings.kanban.someday.title }));
    const first = await screen.findByRole("button", {
      name: strings.kanban.someday.reactivateFor(PARKED.title),
    });
    const second = screen.getByRole("button", {
      name: strings.kanban.someday.reactivateFor(SECOND.title),
    });

    fireEvent.click(first);
    expect(first).toHaveProperty("disabled", true);
    expect(first.getAttribute("aria-busy")).toBe("true");
    expect(second).toHaveProperty("disabled", false);
    fireEvent.click(second);
    expect(second).toHaveProperty("disabled", true);
    expect(second.getAttribute("aria-busy")).toBe("true");

    finishSecond(response);
    await waitFor(() => {
      expect(second).toHaveProperty("disabled", false);
    });
    expect(first).toHaveProperty("disabled", true);
    expect(first.getAttribute("aria-busy")).toBe("true");
    finishFirst(response);
    await waitFor(() => {
      expect(first).toHaveProperty("disabled", false);
    });
  });

  it("si falla Reactivar muestra el aviso y la acción sigue en la lista", async () => {
    mockGets({ board: [[group(BATCH)]], someday: [[PARKED]] });
    patch.mockResolvedValueOnce(fail(409, "already-done"));
    renderKanban();

    fireEvent.click(screen.getByRole("button", { name: strings.kanban.someday.title }));
    fireEvent.click(
      await screen.findByRole("button", {
        name: strings.kanban.someday.reactivateFor(PARKED.title),
      }),
    );

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.kanban.someday.error,
    );
    expect(screen.getByText(PARKED.title)).toBeTruthy();
  });
});

// Dato de arrastre de la tarjeta con ese título: el getInitialData que registró el componente.
// Se llama con un input vacío: el getInitialData de la app no lo lee.
const NO_INPUT = {
  altKey: false,
  button: 0,
  buttons: 0,
  ctrlKey: false,
  metaKey: false,
  shiftKey: false,
  clientX: 0,
  clientY: 0,
  pageX: 0,
  pageY: 0,
};

type DropPayload = Parameters<
  NonNullable<Parameters<typeof dropTargetForElements>[0]["onDrop"]>
>[0];

describe("KanbanPage: editar tarea", () => {
  const ZONE = "America/Argentina/Buenos_Aires";
  const DELEGAR: Context = {
    id: "c0000000-0000-4000-8000-000000000004",
    code: "delegate",
    name: "Delegar",
    color: "violet",
    is_system: true,
  };
  const DELEGATED = {
    ...action(3, "Pedir presupuesto", DELEGAR),
    delegated_to: "Ana",
    follow_up_date: "2026-12-20T03:00:00Z",
  };
  const SAVED = new Response(null, { status: 204 });

  beforeEach(() => {
    get.mockReset();
    put.mockReset();
    // /me solo se pide con la sesión iniciada: la zona de la cuenta habilita Editar.
    startSession("test-token", 900);
  });

  afterEach(() => {
    endSession();
  });

  // Espera la zona (sin ella Editar está deshabilitado) y abre el panel desde el menú de la tarjeta.
  async function openEditor(title: string) {
    const edit = await cardAction(title, strings.actions.edit.openFor(title));
    await waitFor(() => {
      expect(edit).toHaveProperty("disabled", false);
    });
    fireEvent.click(edit);
    return screen.findByRole("dialog", { name: strings.actions.edit.taskTitle });
  }

  function save(dialog: HTMLElement) {
    fireEvent.click(within(dialog).getByRole("button", { name: strings.actions.edit.save }));
  }

  it("Editar muestra el título, la descripción y la fecha actuales", async () => {
    const planned = {
      ...CALL,
      description: "Preguntar por el saldo",
      action_date: "2026-12-09T03:00:00Z",
    };
    mockGets({ board: [[group(BATCH, [planned]), group(CASA)]], today: [], timezone: ZONE });
    renderKanban();

    const dialog = await openEditor(CALL.title);

    expect(within(dialog).getByLabelText(strings.actions.edit.titleLabel)).toHaveProperty(
      "value",
      CALL.title,
    );
    expect(within(dialog).getByLabelText(strings.actions.edit.descriptionLabel)).toHaveProperty(
      "value",
      "Preguntar por el saldo",
    );
    expect(within(dialog).getByLabelText(strings.actions.edit.dateLabel)).toHaveProperty(
      "value",
      "2026-12-09",
    );
  });

  it("Guardar llama PUT con título, descripción y fecha, cierra el panel y devuelve el foco", async () => {
    mockGets({ board: [[group(BATCH, [CALL]), group(CASA)]], today: [], timezone: ZONE });
    put.mockResolvedValueOnce({ data: undefined, response: SAVED });
    renderKanban();
    const dialog = await openEditor(CALL.title);
    const opener = screen.getByRole("button", { name: strings.kanban.actionsFor(CALL.title) });

    fireEvent.change(within(dialog).getByLabelText(strings.actions.edit.titleLabel), {
      target: { value: "Llamar al contador de la casa" },
    });
    fireEvent.change(within(dialog).getByLabelText(strings.actions.edit.descriptionLabel), {
      target: { value: "Preguntar por el balance" },
    });
    fireEvent.change(within(dialog).getByLabelText(strings.actions.edit.dateLabel), {
      target: { value: "2026-12-15" },
    });
    // En el navegador showModal lleva el foco al primer control del panel; jsdom no lo hace.
    within(dialog).getByLabelText(strings.actions.edit.titleLabel).focus();
    save(dialog);

    await waitFor(() => {
      expect(screen.queryByRole("dialog", { name: strings.actions.edit.taskTitle })).toBeNull();
    });
    // El foco lo devuelve la limpieza del efecto, que puede correr después de quitar el diálogo del DOM.
    await waitFor(() => {
      expect(document.activeElement).toBe(opener);
    });
    expect(put).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: CALL.id } },
      body: {
        title: "Llamar al contador de la casa",
        description: "Preguntar por el balance",
        updated_at: CALL.updated_at,
        action_date: "2026-12-15",
      },
    });
  });

  it("una delegada muestra persona y seguimiento, sin Fecha, y guardar no manda action_date", async () => {
    mockGets({ board: [[group(BATCH), group(DELEGAR, [DELEGATED])]], today: [], timezone: ZONE });
    put.mockResolvedValueOnce({ data: undefined, response: SAVED });
    renderKanban();
    const dialog = await openEditor(DELEGATED.title);

    expect(within(dialog).getByLabelText(strings.delegation.delegatedToLabel)).toHaveProperty(
      "value",
      "Ana",
    );
    expect(within(dialog).getByLabelText(strings.delegation.followUpLabel)).toHaveProperty(
      "value",
      "2026-12-20",
    );
    expect(within(dialog).queryByLabelText(strings.actions.edit.dateLabel)).toBeNull();
    save(dialog);

    await waitFor(() => {
      expect(put).toHaveBeenCalledTimes(1);
    });
    expect(put).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: DELEGATED.id } },
      body: {
        title: DELEGATED.title,
        description: "",
        updated_at: DELEGATED.updated_at,
        delegated_to: "Ana",
        follow_up_date: "2026-12-20",
      },
    });
    expect(put.mock.calls[0]?.[1]).not.toHaveProperty("body.action_date");
  });

  it("con la fecha vacía, guardar manda action_date null", async () => {
    mockGets({
      board: [[group(BATCH, [{ ...CALL, action_date: "2026-12-09T03:00:00Z" }]), group(CASA)]],
      today: [],
      timezone: ZONE,
    });
    put.mockResolvedValueOnce({ data: undefined, response: SAVED });
    renderKanban();
    const dialog = await openEditor(CALL.title);

    fireEvent.change(within(dialog).getByLabelText(strings.actions.edit.dateLabel), {
      target: { value: "" },
    });
    save(dialog);

    await waitFor(() => {
      expect(put).toHaveBeenCalledTimes(1);
    });
    expect(put).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: CALL.id } },
      body: { title: CALL.title, description: "", updated_at: CALL.updated_at, action_date: null },
    });
  });

  it("Cancelar y Esc cierran sin llamar a PUT y devuelven el foco al botón Acciones", async () => {
    mockGets({ board: [[group(BATCH, [CALL]), group(CASA)]], today: [], timezone: ZONE });
    renderKanban();
    const opener = await screen.findByRole("button", {
      name: strings.kanban.actionsFor(CALL.title),
    });

    const dialog = await openEditor(CALL.title);
    fireEvent.click(within(dialog).getByRole("button", { name: strings.actions.edit.cancel }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement).toBe(opener);

    fireEvent(await openEditor(CALL.title), new Event("cancel", { cancelable: true }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement).toBe(opener);
    expect(put).not.toHaveBeenCalled();
  });

  it("un plan lleno deja el panel abierto con lo escrito y el aviso", async () => {
    mockGets({ board: [[group(BATCH, [CALL]), group(CASA)]], today: [], timezone: ZONE });
    put.mockResolvedValueOnce(fail(422, "plan-full"));
    renderKanban();
    const dialog = await openEditor(CALL.title);
    fireEvent.change(within(dialog).getByLabelText(strings.actions.edit.titleLabel), {
      target: { value: "Llamar mañana" },
    });
    save(dialog);

    expect(await within(dialog).findByRole("alert")).toHaveProperty(
      "textContent",
      strings.today.errors.planFull,
    );
    expect(screen.getByRole("dialog", { name: strings.actions.edit.taskTitle })).toBe(dialog);
    expect(within(dialog).getByLabelText(strings.actions.edit.titleLabel)).toHaveProperty(
      "value",
      "Llamar mañana",
    );
  });

  it("si la tarea está en Algún día, pide borrar la fecha para guardar", async () => {
    mockGets({ board: [[group(BATCH, [CALL]), group(CASA)]], today: [], timezone: ZONE });
    put.mockResolvedValueOnce(fail(422, "action-not-plannable"));
    renderKanban();
    const dialog = await openEditor(CALL.title);
    fireEvent.change(within(dialog).getByLabelText(strings.actions.edit.dateLabel), {
      target: { value: "2026-12-15" },
    });
    save(dialog);

    expect(await within(dialog).findByRole("alert")).toHaveProperty(
      "textContent",
      "Las tareas de Algún día/Tal vez no admiten fecha. Borrá la fecha para guardar los cambios.",
    );
  });

  it("con otra zona muestra el día de la cuenta, y guardar sin tocarlo manda ese mismo día", async () => {
    // En Auckland (UTC+13 en diciembre) el 10 empieza el 9 a las 11:00 UTC: en UTC se vería el 9.
    mockGets({
      board: [[group(BATCH, [{ ...CALL, action_date: "2026-12-09T11:00:00Z" }]), group(CASA)]],
      today: [],
      timezone: "Pacific/Auckland",
    });
    put.mockResolvedValueOnce({ data: undefined, response: SAVED });
    renderKanban();
    const dialog = await openEditor(CALL.title);

    expect(within(dialog).getByLabelText(strings.actions.edit.dateLabel)).toHaveProperty(
      "value",
      "2026-12-10",
    );
    save(dialog);

    await waitFor(() => {
      expect(put).toHaveBeenCalledTimes(1);
    });
    expect(put).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: CALL.id } },
      body: {
        title: CALL.title,
        description: "",
        updated_at: CALL.updated_at,
        action_date: "2026-12-10",
      },
    });
  });

  it("una descripción vaciada manda description vacía, que la API borra", async () => {
    mockGets({
      board: [[group(BATCH, [{ ...CALL, description: "Preguntar por el saldo" }]), group(CASA)]],
      today: [],
      timezone: ZONE,
    });
    put.mockResolvedValueOnce({ data: undefined, response: SAVED });
    renderKanban();
    const dialog = await openEditor(CALL.title);

    fireEvent.change(within(dialog).getByLabelText(strings.actions.edit.descriptionLabel), {
      target: { value: "" },
    });
    save(dialog);

    await waitFor(() => {
      expect(put).toHaveBeenCalledTimes(1);
    });
    expect(put).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: CALL.id } },
      body: { title: CALL.title, description: "", updated_at: CALL.updated_at, action_date: null },
    });
  });

  it("un refetch del tablero no pisa lo escrito", async () => {
    mockGets({
      board: [
        [group(BATCH, [CALL]), group(CASA)],
        [group(BATCH, [{ ...CALL, title: "Llamar al contador (nuevo)" }]), group(CASA)],
      ],
      today: [],
      timezone: ZONE,
    });
    const { queryClient } = renderKanban();
    const dialog = await openEditor(CALL.title);
    fireEvent.change(within(dialog).getByLabelText(strings.actions.edit.titleLabel), {
      target: { value: "Título escrito" },
    });

    await refetchBoard(queryClient);

    expect(within(dialog).getByLabelText(strings.actions.edit.titleLabel)).toHaveProperty(
      "value",
      "Título escrito",
    );
  });

  it("sin la zona de la cuenta, Editar queda deshabilitado", async () => {
    mockGets({ board: [[group(BATCH, [CALL]), group(CASA)]], today: [] });
    renderKanban();
    const edit = await cardAction(CALL.title, strings.actions.edit.openFor(CALL.title));

    await waitFor(() => {
      expect(get).toHaveBeenCalledWith("/me", { signal: expect.any(AbortSignal) as unknown });
    });
    expect(edit).toHaveProperty("disabled", true);
  });

  // Si la acción ya está hecha o no existe, el refresco la saca del tablero.
  function boardLosesCardOnFailure(status: number, code: string) {
    mockGets({
      board: [
        [group(BATCH, [CALL]), group(CASA)],
        [group(BATCH), group(CASA)],
      ],
      today: [],
      timezone: ZONE,
    });
    put.mockResolvedValueOnce(fail(status, code));
    renderKanban();
  }

  async function cardIsGone() {
    await waitFor(() => {
      expect(
        screen.queryByRole("button", { name: strings.kanban.actionsFor(CALL.title) }),
      ).toBeNull();
    });
  }

  it.each([
    [409, "already-done", strings.actions.edit.errors.done],
    [404, "not-found", strings.actions.edit.errors.notFound],
  ])(
    "si un %s saca la tarjeta del tablero, el panel mantiene lo escrito y muestra el aviso",
    async (status, code, message) => {
      boardLosesCardOnFailure(status, code);
      const dialog = await openEditor(CALL.title);
      fireEvent.change(within(dialog).getByLabelText(strings.actions.edit.titleLabel), {
        target: { value: "Título escrito" },
      });
      save(dialog);

      expect(await within(dialog).findByRole("alert")).toHaveProperty("textContent", message);
      await cardIsGone();
      expect(screen.getByRole("dialog", { name: strings.actions.edit.taskTitle })).toBe(dialog);
      expect(within(dialog).getByLabelText(strings.actions.edit.titleLabel)).toHaveProperty(
        "value",
        "Título escrito",
      );
    },
  );

  it("con la tarjeta ya fuera del tablero, Cancelar devuelve el foco al encabezado", async () => {
    boardLosesCardOnFailure(409, "already-done");
    const dialog = await openEditor(CALL.title);
    save(dialog);
    await within(dialog).findByRole("alert");
    await cardIsGone();

    fireEvent.click(within(dialog).getByRole("button", { name: strings.actions.edit.cancel }));

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement).toBe(
      screen.getByRole("heading", { level: 1, name: strings.kanban.title }),
    );
  });

  it("el panel no se monta dentro de la tarjeta arrastrable", async () => {
    mockGets({ board: [[group(BATCH, [CALL]), group(CASA)]], today: [], timezone: ZONE });
    renderKanban();

    const dialog = await openEditor(CALL.title);

    // Dentro de la tarjeta, Firefox corta la selección de texto al arrastrar.
    expect(dialog.closest("li, [draggable]")).toBeNull();
  });

  it("título y descripción tienen el largo máximo del servidor", async () => {
    mockGets({ board: [[group(BATCH, [CALL]), group(CASA)]], today: [], timezone: ZONE });
    renderKanban();

    const dialog = await openEditor(CALL.title);

    expect(within(dialog).getByLabelText(strings.actions.edit.titleLabel)).toHaveProperty(
      "maxLength",
      200,
    );
    expect(within(dialog).getByLabelText(strings.actions.edit.descriptionLabel)).toHaveProperty(
      "maxLength",
      5000,
    );
  });

  it("un 422 muestra el motivo del servidor y deja el panel abierto", async () => {
    mockGets({ board: [[group(BATCH, [CALL]), group(CASA)]], today: [], timezone: ZONE });
    put.mockResolvedValueOnce({
      error: {
        ...problem("validation-error", 422),
        errors: [{ field: "title", message: "El título es muy largo." }],
      },
      response: new Response(null, { status: 422 }),
    });
    renderKanban();
    const dialog = await openEditor(CALL.title);

    save(dialog);

    expect(await within(dialog).findByRole("alert")).toHaveProperty(
      "textContent",
      strings.actions.edit.errors.unprocessable("El título es muy largo."),
    );
    expect(screen.getByRole("dialog", { name: strings.actions.edit.taskTitle })).toBe(dialog);
  });

  // Sin tocar el tablero: la tarjeta sigue ahí y el aviso sale en el panel.
  it.each([
    [409, "action-changed", strings.actions.edit.errors.changed],
    [400, "bad-request", strings.actions.edit.errors.generic],
  ])(
    "con %i (%s) el aviso sale en el panel, que sigue abierto con lo escrito",
    async (status, code, message) => {
      mockGets({ board: [[group(BATCH, [CALL]), group(CASA)]], today: [], timezone: ZONE });
      put.mockResolvedValueOnce(fail(status, code));
      renderKanban();
      const dialog = await openEditor(CALL.title);
      fireEvent.change(within(dialog).getByLabelText(strings.actions.edit.titleLabel), {
        target: { value: "Título escrito" },
      });
      save(dialog);

      expect(await within(dialog).findByRole("alert")).toHaveProperty("textContent", message);
      expect(screen.getByRole("dialog", { name: strings.actions.edit.taskTitle })).toBe(dialog);
      expect(within(dialog).getByLabelText(strings.actions.edit.titleLabel)).toHaveProperty(
        "value",
        "Título escrito",
      );
    },
  );

  // ADR-0020: tras un Reintentar que sale bien el foco va al botón que abrió el diálogo de error si sigue usable; si no, al título.
  it("con 500, Reintentar guarda, cierra el panel y el foco queda en la pantalla (ADR-0020)", async () => {
    mockGets({ board: [[group(BATCH, [CALL]), group(CASA)]], today: [], timezone: ZONE });
    put
      .mockResolvedValueOnce(fail(500))
      .mockResolvedValueOnce({ data: undefined, response: SAVED });
    renderKanban();
    const dialog = await openEditor(CALL.title);
    // En el navegador el botón tocado tiene el foco: es el que abre el diálogo de error y se desmonta con el panel.
    const saveButton = within(dialog).getByRole("button", { name: strings.actions.edit.save });
    saveButton.focus();
    fireEvent.click(saveButton);

    const failed = await screen.findByRole("alertdialog");
    fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog", { name: strings.actions.edit.taskTitle })).toBeNull();
    });
    // El botón de Guardar ya no existe: el foco va al título, aunque el panel devuelva el foco a Acciones.
    const heading = screen.getByRole("heading", { level: 1, name: strings.kanban.title });
    await waitFor(() => {
      expect(document.activeElement).toBe(heading);
    });
    expect(put).toHaveBeenCalledTimes(2);
  });

  it("una fecha a medio escribir no se guarda: pide completarla o borrarla", async () => {
    mockGets({ board: [[group(BATCH, [CALL]), group(CASA)]], today: [], timezone: ZONE });
    renderKanban();
    const dialog = await openEditor(CALL.title);
    const date = within(dialog).getByLabelText(strings.actions.edit.dateLabel);
    // jsdom no marca badInput: el navegador lo hace cuando la fecha queda a medio escribir.
    Object.defineProperty(date, "validity", { value: { badInput: true }, configurable: true });

    save(dialog);

    expect(await within(dialog).findByRole("alert")).toHaveProperty(
      "textContent",
      strings.actions.edit.errors.incomplete,
    );
    expect(put).not.toHaveBeenCalled();
    // Al completarla el navegador deja de marcar badInput: el aviso se va.
    Object.defineProperty(date, "validity", { value: { badInput: false }, configurable: true });
    fireEvent.change(date, { target: { value: "2026-12-15" } });
    expect(within(dialog).queryByRole("alert")).toBeNull();
  });
});

/** Suelta la tarjeta con ese título sobre la columna con ese nombre, como lo haría pdnd. */
function dropCard(title: string, column: string, contextId: string) {
  const card = screen.getByText(title).closest("li");
  const section = screen.getByRole("region", { name: column });
  const drag = vi.mocked(draggable).mock.calls.find(([args]) => args.element === card)?.[0];
  const drop = vi
    .mocked(dropTargetForElements)
    .mock.calls.find(([args]) => args.element === section)?.[0];
  const data = card && drag?.getInitialData?.({ element: card, dragHandle: null, input: NO_INPUT });
  const onDrop = drop?.onDrop;
  if (!data || !onDrop) throw new Error(`sin registro de arrastre para "${title}" en "${column}"`);
  // pdnd manda más campos (location, etc.); el handler de la columna solo lee source y self.
  const payload = { source: { data }, self: { data: { contextId } } };
  act(() => {
    onDrop(payload as unknown as DropPayload);
  });
}

describe("KanbanPage: arrastre", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    patch.mockReset();
    vi.mocked(draggable).mockClear();
    vi.mocked(dropTargetForElements).mockClear();
    pdnd.unregisterDraggable.mockClear();
    pdnd.unregisterDrop.mockClear();
  });

  it("soltar una tarjeta en otra columna la mueve al contexto destino", async () => {
    mockBoard([group(BATCH, [CALL]), group(CASA)]);
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    renderKanban();
    await screen.findByRole("region", { name: CASA.name });

    dropCard(CALL.title, CASA.name, CASA.id);

    await waitFor(() => {
      expect(patch).toHaveBeenCalledTimes(1);
    });
    expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: CALL.id } },
      body: { context_id: CASA.id },
    });
  });

  it("soltar en la columna de origen no pide ningún movimiento", async () => {
    mockBoard([group(BATCH, [CALL]), group(CASA)]);
    renderKanban();
    await screen.findByRole("region", { name: CASA.name });

    dropCard(CALL.title, BATCH.name, BATCH.id);

    expect(patch).not.toHaveBeenCalled();
  });

  it("al desmontar, la tarjeta y las columnas se desregistran", async () => {
    mockBoard([group(BATCH, [CALL]), group(CASA)]);
    const { unmount } = renderKanban();
    await screen.findByRole("region", { name: CASA.name });
    expect(pdnd.unregisterDraggable).not.toHaveBeenCalled();

    unmount();

    expect(pdnd.unregisterDraggable).toHaveBeenCalledTimes(1);
    expect(pdnd.unregisterDrop).toHaveBeenCalledTimes(2);
  });

  it("mientras una tarjeta se mueve, su menú y su arrastre quedan deshabilitados", async () => {
    mockBoard([group(BATCH, [CALL]), group(CASA)]);
    patch.mockImplementationOnce(() => new Promise<never>(() => undefined));
    renderKanban();
    const opener = await screen.findByRole("button", {
      name: strings.kanban.actionsFor(CALL.title),
    });

    fireEvent.click(within(openMoveMenu(CALL.title)).getByRole("button", { name: "Casa" }));

    await waitFor(() => {
      expect(opener).toHaveProperty("disabled", true);
    });
    expect(pdnd.unregisterDraggable).toHaveBeenCalledTimes(1);
    // La tarjeta no vuelve a registrarse para arrastrar mientras se mueve.
    expect(draggable).toHaveBeenCalledTimes(1);
  });
});
