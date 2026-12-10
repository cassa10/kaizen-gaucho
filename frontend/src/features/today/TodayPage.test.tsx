import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { TodayPage } from "./TodayPage";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), PATCH: vi.fn() } }));

type TodayAction = components["schemas"]["TodayAction"];

// openapi-fetch tipa GET genérico: la forma de la llamada se tipa a mano.
const get = vi.mocked(api.GET) as unknown as Mock<
  (path: string, ...rest: unknown[]) => Promise<unknown>
>;
const patch = vi.mocked(api.PATCH);

const TODAY_DATE = "2026-12-09";
const SEGMENT_ID = "50000000-0000-4000-8000-000000000001";
const CONTEXT_ID = "c0000000-0000-4000-8000-000000000001";

function action(
  n: number,
  title: string,
  dueStatus: TodayAction["due_status"] = "none",
): TodayAction {
  return {
    id: `a0000000-0000-4000-8000-${String(n).padStart(12, "0")}`,
    title,
    context_id: CONTEXT_ID,
    segment_id: SEGMENT_ID,
    project_id: null,
    segment_name: "Laboral",
    done: false,
    is_reminder: false,
    action_date: dueStatus === "overdue" ? "2026-12-07" : TODAY_DATE,
    due_status: dueStatus,
  };
}

const CALL = action(1, "Llamar al contador");
const BILL = action(2, "Pagar expensas", "overdue");

function ok(data: unknown) {
  // El mock no tipa el cuerpo de cada ruta: el tipo real lo fija el cliente generado.
  return { data: data as never, response: new Response() };
}

function problem(status: number) {
  return {
    type: "https://kaicho.jocasforge.com.ar/problems/internal-error",
    title: "Error",
    status,
    code: "internal-error",
  };
}

function failure(status: number) {
  return { error: problem(status), response: new Response(null, { status }) };
}

function todayReply(actions: TodayAction[]) {
  return ok({ date: TODAY_DATE, actions });
}

/** Cada GET /today responde el siguiente turno; el último se repite. El plan del día llega vacío. */
function mockToday(...replies: unknown[]) {
  let call = 0;
  get.mockImplementation((path) => {
    if (path !== "/today") return Promise.resolve(emptyPlanReply());
    const reply = replies[Math.min(call, replies.length - 1)];
    call += 1;
    return Promise.resolve(reply);
  });
}

function emptyPlanReply() {
  const ritual = {
    calendar: false,
    free_time: false,
    inbox: false,
    waiting: false,
    weekly_priorities: false,
    next_actions: false,
  };
  return ok({ date: TODAY_DATE, rock: null, secondary: [], ritual });
}

function todayReads() {
  return get.mock.calls.filter(([path]) => path === "/today");
}

function renderToday() {
  // Sin espera entre reintentos: useToday reintenta los errores del servidor y el test no tiene que esperarlos.
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, retryDelay: 0 } },
  });
  render(
    <QueryClientProvider client={queryClient}>
      <TodayPage />
    </QueryClientProvider>,
  );
}

function rowOf(title: string): HTMLElement {
  const row = screen.getByText(title).closest("li");
  if (!row) throw new Error(`sin fila para "${title}"`);
  return row;
}

describe("TodayPage", () => {
  beforeEach(() => {
    get.mockReset();
    patch.mockReset();
  });

  it("mientras llega la lista muestra que está cargando", async () => {
    get.mockImplementation(() => new Promise<never>(() => undefined));
    renderToday();

    expect(await screen.findByRole("status")).toHaveProperty("textContent", strings.today.loading);
  });

  it("sin acciones para hoy muestra el estado vacío y la fecha que manda el servidor", async () => {
    mockToday(todayReply([]));
    renderToday();

    expect(await screen.findByText(strings.today.empty)).toBeTruthy();
    expect(screen.getByText(TODAY_DATE)).toBeTruthy();
    // Se cuentan las regiones que no son el Plan, tengan nombre o no: una región "Para hoy" vacía y sin nombre también falla.
    const plan = screen.getByRole("region", { name: strings.today.plan.title });
    expect(screen.getAllByRole("region").filter((region) => region !== plan)).toHaveLength(0);
  });

  it("monta el Plan con la fecha de hoy que manda el servidor", async () => {
    mockToday(todayReply([]));
    renderToday();

    expect(await screen.findByRole("region", { name: strings.today.plan.title })).toBeTruthy();
    expect(await screen.findByRole("button", { name: strings.today.plan.chooseRock })).toBeTruthy();
    expect(get).toHaveBeenCalledWith("/daily-plans/{date}", {
      params: { path: { date: TODAY_DATE } },
    });
  });

  it("las vencidas van arriba, con badge rojo, y las de hoy abajo", async () => {
    mockToday(todayReply([BILL, CALL]));
    renderToday();

    const overdue = await screen.findByRole("region", { name: strings.today.overdue });
    const today = screen.getByRole("region", { name: strings.today.label });
    expect(within(overdue).getByText(BILL.title)).toBeTruthy();
    expect(within(today).getByText(CALL.title)).toBeTruthy();
    expect(within(today).queryByText(BILL.title)).toBeNull();
    expect(within(rowOf(BILL.title)).getByText(strings.today.overdue)).toBeTruthy();
    expect(within(rowOf(CALL.title)).queryByText(strings.today.overdue)).toBeNull();
    expect(overdue.compareDocumentPosition(today) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("Quitar de hoy manda PATCH con today false y la acción sale de la lista", async () => {
    mockToday(todayReply([CALL]), todayReply([]));
    patch.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    renderToday();

    fireEvent.click(
      await screen.findByRole("button", { name: strings.today.removeFor(CALL.title) }),
    );

    await waitFor(() => {
      expect(screen.getByText(strings.today.empty)).toBeTruthy();
    });
    expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
      params: { path: { id: CALL.id } },
      body: { today: false },
    });
  });

  it("si falla quitar de hoy muestra el aviso y la acción sigue en la lista", async () => {
    mockToday(todayReply([CALL]));
    patch.mockResolvedValueOnce({
      error: problem(500),
      response: new Response(null, { status: 500 }),
    });
    renderToday();

    fireEvent.click(
      await screen.findByRole("button", { name: strings.today.removeFor(CALL.title) }),
    );

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.today.errors.set,
    );
    expect(screen.getByText(CALL.title)).toBeTruthy();
  });

  it("si falla la carga muestra el aviso", async () => {
    mockToday(failure(500));
    renderToday();

    expect(await screen.findByRole("alert")).toHaveProperty("textContent", strings.today.loadError);
  });

  it("un 404 se pide una sola vez: no se reintenta", async () => {
    mockToday(failure(404));
    renderToday();

    expect(await screen.findByRole("alert")).toHaveProperty("textContent", strings.today.loadError);
    expect(todayReads()).toHaveLength(1);
  });
});
