import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router";
import { beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { formatDay } from "../inbox/time";
import { PlanSection } from "./PlanSection";
import { findStatusWith } from "../../test/status";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), PUT: vi.fn() } }));

type PlanView = components["schemas"]["DailyPlanView"];
type PlanItem = components["schemas"]["DailyPlanItem"];
type PlanInput = components["schemas"]["DailyPlanInput"];
type Ritual = components["schemas"]["DailyPlanRitual"];

// openapi-fetch tipa GET y PUT genéricos: la forma de la llamada se tipa a mano.
type Call = (path: string, options?: unknown) => Promise<unknown>;
const get = vi.mocked(api.GET) as unknown as Mock<Call>;
const put = vi.mocked(api.PUT) as unknown as Mock<Call>;

const PLAN_PATH = "/daily-plans/{date}";
const TODAY = "2026-12-09";
const TOMORROW = "2026-12-10";
const plan = strings.today.plan;

function item(n: number, title: string, done = false): PlanItem {
  return {
    id: `a0000000-0000-4000-8000-${String(n).padStart(12, "0")}`,
    title,
    context_id: "c0000000-0000-4000-8000-000000000003",
    done,
    due_status: "none",
  };
}

const CALL = item(1, "Llamar al contador");
const BILLS = item(2, "Pagar expensas");
const SLIDES = item(3, "Preparar la presentación");
const DESK = item(4, "Ordenar el escritorio");
const SENT = item(5, "Mandar la factura", true);
const CATALOG = [CALL, BILLS, SLIDES, DESK, SENT];

const NO_RITUAL: Ritual = {
  calendar: false,
  free_time: false,
  inbox: false,
  waiting: false,
  weekly_priorities: false,
  next_actions: false,
};

function view(date: string, parts: Partial<PlanView> = {}): PlanView {
  return { date, rock: null, secondary: [], ritual: NO_RITUAL, ...parts };
}

function byId(id: string): PlanItem {
  const found = CATALOG.find((candidate) => candidate.id === id);
  if (!found) throw new Error(`sin acción ${id}`);
  return found;
}

function ok(data: unknown) {
  // El mock no tipa el cuerpo de cada ruta: el tipo real lo fija el cliente generado.
  return { data: data as never, response: new Response() };
}

function failure(status: number, code = "internal-error", message?: string) {
  return {
    error: {
      type: `https://kaicho.jocasforge.com.ar/problems/${code}`,
      title: "Error",
      status,
      code,
      ...(message ? { errors: [{ field: "ritual.free_time", message }] } : {}),
    },
    response: new Response(null, { status }),
  };
}

// Un recordatorio abierto del tablero: no es plan elegible (RN-35) y no está en CATALOG.
const REMINDER = item(6, "Renovar el seguro");
// Una delegada abierta del tablero: no es plan elegible (RN-35, RN-38) y no está en CATALOG.
const DELEGATED = item(7, "Esperar el presupuesto");
// Una acción abierta fuera de Roca: el listado del plan no la ofrece.
const OTHER = item(8, "Comprar yerba");
const ROCK_CONTEXT = {
  id: "c0000000-0000-4000-8000-000000000001",
  code: "rock",
  name: "Roca",
  color: "red",
  is_system: true,
};
const NEXT_CONTEXT = {
  id: "c0000000-0000-4000-8000-000000000003",
  code: "next",
  name: "Siguientes",
  color: "celeste",
  is_system: true,
};
const DELEGATE_CONTEXT = {
  id: "c0000000-0000-4000-8000-000000000002",
  code: "delegate",
  name: "Delegar",
  color: "violet",
  is_system: true,
};

function boardAction({ id, title, done }: PlanItem, contextId: string) {
  return {
    id,
    title,
    done,
    is_reminder: id === REMINDER.id,
    context_id: contextId,
    segment_id: "50000000-0000-4000-8000-000000000001",
    project_id: null,
    segment_name: "Laboral",
  };
}

function boardReply() {
  return ok({
    groups: [
      {
        context: ROCK_CONTEXT,
        actions: [...CATALOG, REMINDER].map((entry) => boardAction(entry, ROCK_CONTEXT.id)),
      },
      {
        context: NEXT_CONTEXT,
        actions: [boardAction(OTHER, NEXT_CONTEXT.id)],
      },
      {
        context: DELEGATE_CONTEXT,
        actions: [boardAction(DELEGATED, DELEGATE_CONTEXT.id)],
      },
    ],
  });
}

function pathDate(options: unknown): string {
  return (options as { params: { path: { date: string } } }).params.path.date;
}

/** Un servidor mínimo: el GET devuelve lo último que guardó el PUT. planReply fuerza la respuesta del GET del plan. maxSecondaries es el máximo de las preferencias. */
function serve(saved: PlanView[] = [], planReply?: unknown, maxSecondaries = 5) {
  const plans = new Map(saved.map((entry) => [entry.date, entry]));
  get.mockImplementation((path, options) => {
    if (path === "/kanban") return Promise.resolve(boardReply());
    if (path === "/contexts") {
      return Promise.resolve(ok({ items: [ROCK_CONTEXT, NEXT_CONTEXT, DELEGATE_CONTEXT] }));
    }
    if (path === "/settings") return Promise.resolve(ok({ max_secondaries: maxSecondaries }));
    if (planReply !== undefined) return Promise.resolve(planReply);
    const date = pathDate(options);
    return Promise.resolve(ok(plans.get(date) ?? view(date)));
  });
  put.mockImplementation((_path, options) => {
    const { rock_id, secondary_ids, ritual } = (options as { body: PlanInput }).body;
    const saved = view(pathDate(options), {
      rock: rock_id === null ? null : byId(rock_id),
      secondary: secondary_ids.map(byId),
      ritual,
    });
    plans.set(saved.date, saved);
    return Promise.resolve(ok(saved));
  });
}

function planReads() {
  return get.mock.calls.filter(([path]) => path === PLAN_PATH);
}

function renderPlan(today = TODAY) {
  // retry 3 sin espera: el 404 solo se pide una vez si el hook corta el reintento; el resto sí reintenta.
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: 3, retryDelay: 0 } },
  });
  function wrapper({ children }: { children: ReactNode }) {
    return (
      <MemoryRouter>
        <QueryClientProvider client={queryClient}>
          <ErrorDialogProvider>{children}</ErrorDialogProvider>
        </QueryClientProvider>
      </MemoryRouter>
    );
  }
  return render(<PlanSection today={today} waiting={[]} waitingTomorrow={[]} />, { wrapper });
}

function button(name: string) {
  return screen.getByRole("button", { name });
}

async function openRitual() {
  const toggle = await screen.findByRole("button", { name: plan.ritual.legend });
  fireEvent.click(toggle);
  return toggle;
}

function checkbox(name: string) {
  return screen.getByRole<HTMLInputElement>("checkbox", { name });
}

function expectPut(date: string, body: PlanInput) {
  expect(put).toHaveBeenCalledTimes(1);
  expect(put).toHaveBeenCalledWith(PLAN_PATH, { params: { path: { date } }, body });
}

/** Deja el próximo PUT en vuelo (como con la red real) hasta llamar a lo que devuelve; después responde lo que respondería el servidor. Se llama después de serve(). */
function holdNextPut() {
  const real = put.getMockImplementation();
  if (!real) throw new Error("serve() primero");
  let release = () => {};
  put.mockImplementationOnce(
    (path, options) =>
      new Promise((resolve) => {
        release = () => {
          resolve(real(path, options));
        };
      }),
  );
  return () => {
    release();
  };
}

describe("PlanSection", () => {
  beforeEach(() => {
    get.mockReset();
    put.mockReset();
  });

  it("sin plan guardado ofrece elegir la Roca y agregar secundarias, con el ritual sin tildar", async () => {
    serve();
    renderPlan();

    expect(await screen.findByRole("button", { name: plan.chooseRock })).toBeTruthy();
    expect(screen.getByRole("region", { name: plan.title })).toBeTruthy();
    expect(button(plan.addSecondary)).toBeTruthy();
    expect(screen.getByText(plan.forDate(formatDay(TODAY)))).toBeTruthy();
    const toggle = await screen.findByRole("button", { name: plan.ritual.legend });
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(toggle.textContent).toContain("0 / 6");
    expect(screen.queryAllByRole("checkbox")).toHaveLength(0);

    fireEvent.click(toggle);
    expect(screen.getAllByRole("checkbox")).toHaveLength(6);
    for (const box of screen.getAllByRole<HTMLInputElement>("checkbox")) {
      expect(box.checked).toBe(false);
    }
    expect(get).toHaveBeenCalledWith(PLAN_PATH, {
      signal: expect.any(AbortSignal) as unknown,
      params: { path: { date: TODAY } },
    });
  });

  it("con Roca y secundarias las muestra y marca el ritual guardado", async () => {
    serve([
      view(TODAY, {
        rock: CALL,
        secondary: [BILLS],
        ritual: { ...NO_RITUAL, calendar: true, inbox: true },
      }),
    ]);
    renderPlan();

    expect(await screen.findByText(CALL.title)).toBeTruthy();
    expect(screen.getByText(BILLS.title)).toBeTruthy();
    expect(button(plan.chooseAnotherRock)).toBeTruthy();
    expect(screen.queryByRole("button", { name: plan.chooseRock })).toBeNull();
    expect(button(plan.addSecondary)).toBeTruthy();
    const toggle = await openRitual();
    expect(toggle.textContent).toContain("2 / 6");
    expect(checkbox(plan.ritual.calendar).checked).toBe(true);
    expect(checkbox(plan.ritual.inbox).checked).toBe(true);
    expect(checkbox(plan.ritual.waiting).checked).toBe(false);
  });

  it("los encabezados cuentan la Roca y las secundarias contra su límite", async () => {
    serve([view(TODAY, { rock: CALL, secondary: [BILLS, SLIDES] })]);
    renderPlan();

    expect(await screen.findByRole("heading", { name: "Roca (1/1)" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Secundarias (2/5)" })).toBeTruthy();
  });

  it("el límite de secundarias es el máximo del usuario, y sin Roca el encabezado marca 0/1", async () => {
    serve([view(TODAY, { secondary: [BILLS] })], undefined, 3);
    renderPlan();

    expect(await screen.findByRole("heading", { name: "Secundarias (1/3)" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Roca (0/1)" })).toBeTruthy();
  });

  it("la fecha del plan viene como AAAA-MM-DD y el día y la clave son los de hoy", async () => {
    serve([], ok(view(TODAY, { rock: CALL })));
    renderPlan();

    expect(await screen.findByText(CALL.title)).toBeTruthy();
    expect(screen.getByText(plan.forDate(formatDay(TODAY)))).toBeTruthy();
    expect(get).toHaveBeenCalledWith(PLAN_PATH, {
      signal: expect.any(AbortSignal) as unknown,
      params: { path: { date: TODAY } },
    });
  });

  it("una Roca ya hecha se sigue mostrando, marcada como hecha", async () => {
    serve([view(TODAY, { rock: SENT })]);
    renderPlan();

    expect(await screen.findByText(SENT.title)).toBeTruthy();
    expect(screen.getByText(plan.done)).toBeTruthy();
  });

  it("elegir la Roca manda el plan completo: Roca nueva, secundarias y ritual actuales", async () => {
    const ritual = { ...NO_RITUAL, calendar: true, inbox: true };
    serve([view(TODAY, { secondary: [BILLS], ritual })]);
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.chooseRock }));
    const picker = await screen.findByRole("dialog", { name: plan.pickRock });
    fireEvent.click(await within(picker).findByRole("button", { name: CALL.title }));

    await waitFor(() => {
      expect(put).toHaveBeenCalledTimes(1);
    });
    expectPut(TODAY, { rock_id: CALL.id, secondary_ids: [BILLS.id], ritual });
    expect(await screen.findByRole("button", { name: plan.chooseAnotherRock })).toBeTruthy();
    expect(screen.queryByRole("dialog", { name: plan.pickRock })).toBeNull();
  });

  it("guardar el plan refresca Hoy y el tablero: el backend fija la fecha de las acciones nuevas (RN-53)", async () => {
    const invalidate = vi.spyOn(QueryClient.prototype, "invalidateQueries");
    serve();
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.chooseRock }));
    const picker = await screen.findByRole("dialog", { name: plan.pickRock });
    fireEvent.click(await within(picker).findByRole("button", { name: CALL.title }));

    await waitFor(() => {
      expect(put).toHaveBeenCalledTimes(1);
    });
    await waitFor(() => {
      const keys = invalidate.mock.calls.map(([filters]) => filters?.queryKey);
      expect(keys).toContainEqual(["today"]);
      expect(keys).toContainEqual(["kanban"]);
    });
    invalidate.mockRestore();
  });

  it("el listado también pide las acciones de proyectos En Pausa (RN-46)", async () => {
    serve();
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.chooseRock }));
    await screen.findByRole("dialog", { name: plan.pickRock });

    await waitFor(() => {
      expect(get).toHaveBeenCalledWith("/kanban", {
        signal: expect.any(AbortSignal) as unknown,
        params: { query: { show_paused: true } },
      });
    });
  });

  it("el listado no ofrece recordatorios abiertos (RN-35)", async () => {
    serve();
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.chooseRock }));
    const picker = await screen.findByRole("dialog", { name: plan.pickRock });

    expect(await within(picker).findByRole("button", { name: CALL.title })).toBeTruthy();
    expect(within(picker).queryByRole("button", { name: REMINDER.title })).toBeNull();
  });

  it("el listado de la Roca no ofrece delegadas (RN-38)", async () => {
    serve();
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.chooseRock }));
    const picker = await screen.findByRole("dialog", { name: plan.pickRock });

    expect(await within(picker).findByRole("button", { name: CALL.title })).toBeTruthy();
    expect(within(picker).queryByRole("button", { name: DELEGATED.title })).toBeNull();
  });

  it("el listado solo ofrece acciones del contexto Roca, no las de otros contextos", async () => {
    serve();
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.chooseRock }));
    const picker = await screen.findByRole("dialog", { name: plan.pickRock });

    expect(await within(picker).findByRole("button", { name: CALL.title })).toBeTruthy();
    expect(within(picker).queryByRole("button", { name: OTHER.title })).toBeNull();
  });

  it("sin acciones en Roca el listado avisa que hay que pasarlas desde el tablero", async () => {
    serve();
    get.mockImplementation((path, options) => {
      if (path === "/kanban") {
        return Promise.resolve(
          ok({
            groups: [
              {
                context: NEXT_CONTEXT,
                actions: [boardAction(OTHER, NEXT_CONTEXT.id)],
              },
            ],
          }),
        );
      }
      if (path === "/settings") return Promise.resolve(ok({ max_secondaries: 5 }));
      return Promise.resolve(ok(view(pathDate(options))));
    });
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.chooseRock }));
    const picker = await screen.findByRole("dialog", { name: plan.pickRock });

    expect(await within(picker).findByText(plan.rockPickerEmpty, { exact: false })).toBeTruthy();
    expect(
      within(picker).getByRole("link", { name: plan.rockPickerEmptyLink }).getAttribute("href"),
    ).toBe("/kanban");
  });

  it("el listado de secundarias ofrece acciones de otros contextos, no solo las de Roca", async () => {
    serve([view(TODAY, { rock: CALL })]);
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.addSecondary }));
    const picker = await screen.findByRole("dialog", { name: plan.pickSecondary });

    expect(await within(picker).findByRole("button", { name: OTHER.title })).toBeTruthy();
  });

  it("sin acciones para elegir, el listado de secundarias avisa sin enlace al tablero", async () => {
    serve([view(TODAY, { rock: CALL })]);
    get.mockImplementation((path, options) => {
      if (path === "/kanban") return Promise.resolve(ok({ groups: [] }));
      if (path === "/settings") return Promise.resolve(ok({ max_secondaries: 5 }));
      return Promise.resolve(ok(view(pathDate(options))));
    });
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.addSecondary }));
    const picker = await screen.findByRole("dialog", { name: plan.pickSecondary });

    expect(await within(picker).findByText(plan.pickerEmpty)).toBeTruthy();
    expect(within(picker).queryByRole("link")).toBeNull();
  });

  it("si falla la lista de acciones para elegir, el selector lo avisa en línea (no es la pantalla)", async () => {
    serve([view(TODAY, { rock: CALL })]);
    get.mockImplementation((path, options) => {
      if (path === "/kanban") {
        return Promise.resolve({ error: undefined, response: new Response(null, { status: 500 }) });
      }
      if (path === "/settings") return Promise.resolve(ok({ max_secondaries: 5 }));
      return Promise.resolve(ok(view(pathDate(options))));
    });
    renderLoadFailure(<PlanSection today={TODAY} waiting={[]} waitingTomorrow={[]} />);

    fireEvent.click(await screen.findByRole("button", { name: plan.addSecondary }));
    const picker = await screen.findByRole("dialog", { name: plan.pickSecondary });

    expect(await within(picker).findByText(plan.pickerError)).toBeTruthy();
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
  });

  it("guardar el plan refresca el tablero y Hoy, porque la Roca pasa al contexto Roca", async () => {
    serve();
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.chooseRock }));
    const picker = await screen.findByRole("dialog", { name: plan.pickRock });
    const invalidate = vi.spyOn(QueryClient.prototype, "invalidateQueries");
    try {
      fireEvent.click(await within(picker).findByRole("button", { name: CALL.title }));

      await waitFor(() => {
        expect(invalidate).toHaveBeenCalledWith({ queryKey: ["kanban"] });
      });
      expect(invalidate).toHaveBeenCalledWith({ queryKey: ["today"] });
    } finally {
      invalidate.mockRestore();
    }
  });

  it("el listado de secundarias no ofrece delegadas (RN-38)", async () => {
    serve([view(TODAY, { rock: CALL })]);
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.addSecondary }));
    const picker = await screen.findByRole("dialog", { name: plan.pickSecondary });

    expect(await within(picker).findByRole("button", { name: BILLS.title })).toBeTruthy();
    expect(within(picker).queryByRole("button", { name: DELEGATED.title })).toBeNull();
  });

  it("el listado ofrece solo acciones abiertas que no están ya en el plan", async () => {
    serve([view(TODAY, { rock: CALL, secondary: [BILLS] })]);
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.addSecondary }));
    const picker = await screen.findByRole("dialog", { name: plan.pickSecondary });

    expect(await within(picker).findByRole("button", { name: SLIDES.title })).toBeTruthy();
    expect(within(picker).getByRole("button", { name: DESK.title })).toBeTruthy();
    expect(within(picker).queryByRole("button", { name: CALL.title })).toBeNull();
    expect(within(picker).queryByRole("button", { name: BILLS.title })).toBeNull();
    expect(within(picker).queryByRole("button", { name: SENT.title })).toBeNull();
  });

  it("cada opción del listado muestra su contexto en su color y su segmento", async () => {
    serve([view(TODAY, { rock: CALL })]);
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.addSecondary }));
    const picker = await screen.findByRole("dialog", { name: plan.pickSecondary });
    const option = await within(picker).findByRole("button", { name: SLIDES.title });

    const badges = within(picker).getAllByText(ROCK_CONTEXT.name);
    expect(badges.length).toBeGreaterThan(0);
    for (const badge of badges) {
      expect(badge.className).toBe("context-badge");
      expect(badge.style.getPropertyValue("--ctx")).toBe("var(--ctx-red)");
    }
    // El nombre accesible de la opción sigue siendo la acción; contexto y segmento van en la descripción.
    const description = document.getElementById(option.getAttribute("aria-describedby") ?? "");
    expect(description?.textContent).toContain(ROCK_CONTEXT.name);
    expect(description?.textContent).toContain("Laboral");
  });

  it("agregar una secundaria manda el plan completo con la nueva al final", async () => {
    serve([view(TODAY, { rock: CALL, secondary: [BILLS] })]);
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.addSecondary }));
    const picker = await screen.findByRole("dialog", { name: plan.pickSecondary });
    fireEvent.click(await within(picker).findByRole("button", { name: SLIDES.title }));

    await waitFor(() => {
      expect(put).toHaveBeenCalledTimes(1);
    });
    expectPut(TODAY, { rock_id: CALL.id, secondary_ids: [BILLS.id, SLIDES.id], ritual: NO_RITUAL });
  });

  it("con dos secundarias y máximo 2 no se ofrece una tercera", async () => {
    serve([view(TODAY, { rock: CALL, secondary: [BILLS, SLIDES] })], undefined, 2);
    renderPlan();

    expect(await screen.findByText(SLIDES.title)).toBeTruthy();
    // El máximo llega con las preferencias: se espera a que lleguen antes de afirmar que no está.
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: plan.addSecondary })).toBeNull();
    });
  });

  it("el máximo viene de las preferencias: con máximo 1 y una secundaria no se ofrece otra", async () => {
    serve([view(TODAY, { rock: CALL, secondary: [BILLS] })], undefined, 1);
    renderPlan();

    expect(await screen.findByText(BILLS.title)).toBeTruthy();
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: plan.addSecondary })).toBeNull();
    });
  });

  it("con máximo 3 se agrega una tercera secundaria y después ya no se ofrece más", async () => {
    serve([view(TODAY, { rock: CALL, secondary: [BILLS, SLIDES] })], undefined, 3);
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.addSecondary }));
    const picker = await screen.findByRole("dialog", { name: plan.pickSecondary });
    fireEvent.click(await within(picker).findByRole("button", { name: DESK.title }));

    await waitFor(() => {
      expect(put).toHaveBeenCalledTimes(1);
    });
    expectPut(TODAY, {
      rock_id: CALL.id,
      secondary_ids: [BILLS.id, SLIDES.id, DESK.id],
      ritual: NO_RITUAL,
    });
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: plan.addSecondary })).toBeNull();
    });
  });

  it("quitar la Roca manda el plan sin Roca y con las mismas secundarias", async () => {
    serve([view(TODAY, { rock: CALL, secondary: [BILLS] })]);
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.removeFor(CALL.title) }));

    await waitFor(() => {
      expect(put).toHaveBeenCalledTimes(1);
    });
    expectPut(TODAY, { rock_id: null, secondary_ids: [BILLS.id], ritual: NO_RITUAL });
  });

  it("quitar una secundaria manda el plan sin ella y con la misma Roca", async () => {
    serve([view(TODAY, { rock: CALL, secondary: [BILLS, SLIDES] })]);
    renderPlan();

    fireEvent.click(await screen.findByRole("button", { name: plan.removeFor(BILLS.title) }));

    await waitFor(() => {
      expect(put).toHaveBeenCalledTimes(1);
    });
    expectPut(TODAY, { rock_id: CALL.id, secondary_ids: [SLIDES.id], ritual: NO_RITUAL });
  });

  describe("controles y píldoras", () => {
    it("la palabra Roca es la píldora con el color de Roca y las secundarias muestran su contexto", async () => {
      serve([view(TODAY, { rock: CALL, secondary: [BILLS] })]);
      renderPlan();

      const heading = await screen.findByRole("heading", { name: "Roca (1/1)" });
      await waitFor(() => {
        expect(heading.querySelector(".context-badge")?.textContent).toBe(ROCK_CONTEXT.name);
      });
      expect(
        heading.querySelector<HTMLElement>(".context-badge")?.style.getPropertyValue("--ctx"),
      ).toBe("var(--ctx-red)");
      // La fila de la Roca no suma otra píldora; la secundaria sí.
      expect(
        screen.getByText(CALL.title).parentElement?.querySelector(".context-badge"),
      ).toBeNull();
      expect(
        screen.getByText(BILLS.title).parentElement?.querySelector(".context-badge")?.textContent,
      ).toBe(NEXT_CONTEXT.name);
    });

    it("sin contextos cargados la Roca va como texto y no hay píldoras", async () => {
      serve([view(TODAY, { rock: CALL, secondary: [BILLS] })]);
      const replies = get.getMockImplementation();
      get.mockImplementation((path, options) =>
        path === "/contexts" || !replies ? Promise.resolve(failure(500)) : replies(path, options),
      );
      renderPlan();

      expect(await screen.findByRole("heading", { name: "Roca (1/1)" })).toBeTruthy();
      expect(document.querySelector(".context-badge")).toBeNull();
    });

    it("Quitar es un botón con ícono y tooltip", async () => {
      serve([view(TODAY, { rock: CALL })]);
      renderPlan();

      const remove = await screen.findByRole("button", { name: plan.removeFor(CALL.title) });
      expect(remove.getAttribute("title")).toBe(plan.remove);
      expect(remove.textContent).toBe("");
      expect(remove.querySelector("svg")).toBeTruthy();
    });

    it("Esc cierra el listado sin guardar y devuelve el foco al botón que lo abrió", async () => {
      serve([view(TODAY, { rock: CALL })]);
      renderPlan();
      const opener = await screen.findByRole("button", { name: plan.chooseAnotherRock });
      fireEvent.click(opener);
      const picker = await screen.findByRole("dialog", { name: plan.pickRock });

      fireEvent(picker, new Event("cancel", { bubbles: false, cancelable: true }));

      expect(screen.queryByRole("dialog")).toBeNull();
      expect(document.activeElement).toBe(opener);
      expect(put).not.toHaveBeenCalled();
    });
  });

  describe("segunda Roca", () => {
    async function pickSecondRock(saved: PlanView, maxSecondaries = 5) {
      serve([saved], undefined, maxSecondaries);
      renderPlan();
      fireEvent.click(await screen.findByRole("button", { name: plan.chooseAnotherRock }));
      const picker = await screen.findByRole("dialog", { name: plan.pickRock });
      fireEvent.click(await within(picker).findByRole("button", { name: SLIDES.title }));
      return screen.findByRole("dialog", { name: plan.secondRock.title });
    }

    it("abre el modal con sus tres opciones y el foco adentro, sin guardar todavía", async () => {
      const dialog = await pickSecondRock(view(TODAY, { rock: CALL }));

      expect(
        within(dialog).getByText(plan.secondRock.question(CALL.title, SLIDES.title)),
      ).toBeTruthy();
      expect(within(dialog).getByRole("button", { name: plan.secondRock.replace })).toBeTruthy();
      expect(
        within(dialog).getByRole<HTMLButtonElement>("button", {
          name: plan.secondRock.useSecondary,
        }).disabled,
      ).toBe(false);
      expect(within(dialog).getByRole("button", { name: plan.secondRock.cancel })).toBeTruthy();
      expect(dialog.contains(document.activeElement)).toBe(true);
      expect(put).not.toHaveBeenCalled();
    });

    it("Reemplazar: la nueva pasa a Roca y la anterior sale del plan", async () => {
      const dialog = await pickSecondRock(view(TODAY, { rock: CALL, secondary: [BILLS] }));

      fireEvent.click(within(dialog).getByRole("button", { name: plan.secondRock.replace }));

      await waitFor(() => {
        expect(put).toHaveBeenCalledTimes(1);
      });
      expectPut(TODAY, { rock_id: SLIDES.id, secondary_ids: [BILLS.id], ritual: NO_RITUAL });
      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      expect(await screen.findByText(SLIDES.title)).toBeTruthy();
      expect(screen.queryByText(CALL.title)).toBeNull();
    });

    it("Usar como secundaria: la Roca queda y la nueva se suma a las secundarias", async () => {
      const dialog = await pickSecondRock(view(TODAY, { rock: CALL, secondary: [BILLS] }));

      fireEvent.click(within(dialog).getByRole("button", { name: plan.secondRock.useSecondary }));

      await waitFor(() => {
        expect(put).toHaveBeenCalledTimes(1);
      });
      expectPut(TODAY, {
        rock_id: CALL.id,
        secondary_ids: [BILLS.id, SLIDES.id],
        ritual: NO_RITUAL,
      });
    });

    it("Cancelar cierra el modal y no manda nada", async () => {
      const dialog = await pickSecondRock(view(TODAY, { rock: CALL }));

      fireEvent.click(within(dialog).getByRole("button", { name: plan.secondRock.cancel }));

      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      expect(put).not.toHaveBeenCalled();
      expect(screen.getByText(CALL.title)).toBeTruthy();
    });

    it("Esc también cierra el modal sin guardar", async () => {
      const dialog = await pickSecondRock(view(TODAY, { rock: CALL }));

      fireEvent(dialog, new Event("cancel", { cancelable: true }));

      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      expect(put).not.toHaveBeenCalled();
    });

    it("con dos secundarias, Usar como secundaria queda deshabilitada y Reemplazar sigue", async () => {
      const dialog = await pickSecondRock(view(TODAY, { rock: CALL, secondary: [BILLS, DESK] }), 2);

      await waitFor(() => {
        expect(
          within(dialog).getByRole<HTMLButtonElement>("button", {
            name: plan.secondRock.useSecondary,
          }).disabled,
        ).toBe(true);
      });
      fireEvent.click(within(dialog).getByRole("button", { name: plan.secondRock.replace }));

      await waitFor(() => {
        expect(put).toHaveBeenCalledTimes(1);
      });
      expectPut(TODAY, {
        rock_id: SLIDES.id,
        secondary_ids: [BILLS.id, DESK.id],
        ritual: NO_RITUAL,
      });
    });
  });

  describe("ritual", () => {
    it("tiempo libre queda deshabilitado mientras el calendario esté destildado", async () => {
      serve();
      renderPlan();

      await screen.findByRole("button", { name: plan.chooseRock });
      await openRitual();
      expect(checkbox(plan.ritual.free_time).disabled).toBe(true);
      expect(checkbox(plan.ritual.calendar).disabled).toBe(false);

      fireEvent.click(checkbox(plan.ritual.calendar));

      await waitFor(() => {
        expect(checkbox(plan.ritual.free_time).disabled).toBe(false);
      });
    });

    it("tildar un paso manda el plan completo con la Roca y las secundarias actuales", async () => {
      serve([
        view(TODAY, { rock: CALL, secondary: [BILLS], ritual: { ...NO_RITUAL, inbox: true } }),
      ]);
      renderPlan();

      await openRitual();
      fireEvent.click(await screen.findByRole("checkbox", { name: plan.ritual.waiting }));

      await waitFor(() => {
        expect(put).toHaveBeenCalledTimes(1);
      });
      expectPut(TODAY, {
        rock_id: CALL.id,
        secondary_ids: [BILLS.id],
        ritual: { ...NO_RITUAL, inbox: true, waiting: true },
      });
      await waitFor(() => {
        expect(button(plan.ritual.legend).textContent).toContain("2 / 6");
      });
    });

    it("muestra seis pasos guardados y reinicia el plegado al cambiar de fecha", async () => {
      serve([
        view(TODAY, {
          ritual: {
            calendar: true,
            free_time: true,
            inbox: true,
            waiting: true,
            weekly_priorities: true,
            next_actions: true,
          },
        }),
      ]);
      renderPlan();

      const toggle = await openRitual();
      expect(toggle.textContent).toContain("6 / 6");
      const panelId = toggle.getAttribute("aria-controls") ?? "";
      expect(document.getElementById(panelId)?.hidden).toBe(false);
      fireEvent.click(toggle);
      expect(document.getElementById(panelId)?.hidden).toBe(true);
      expect(screen.queryAllByRole("checkbox")).toHaveLength(0);
      fireEvent.click(toggle);

      fireEvent.click(button(plan.tomorrow));
      const tomorrow = await screen.findByRole("button", { name: plan.ritual.legend });
      expect(tomorrow.getAttribute("aria-expanded")).toBe("false");
      expect(tomorrow.textContent).toContain("0 / 6");
      fireEvent.click(button(plan.today));
      const today = await screen.findByRole("button", { name: plan.ritual.legend });
      expect(today.getAttribute("aria-expanded")).toBe("false");
      expect(today.textContent).toContain("6 / 6");
      expect(put).not.toHaveBeenCalled();
    });

    it("destildar el calendario destilda también el tiempo libre: el servidor rechaza lo contrario", async () => {
      serve([view(TODAY, { ritual: { ...NO_RITUAL, calendar: true, free_time: true } })]);
      renderPlan();

      await openRitual();
      fireEvent.click(await screen.findByRole("checkbox", { name: plan.ritual.calendar }));

      await waitFor(() => {
        expect(put).toHaveBeenCalledTimes(1);
      });
      expectPut(TODAY, { rock_id: null, secondary_ids: [], ritual: NO_RITUAL });
    });
  });

  describe("Hoy y Mañana", () => {
    it.each([
      ["2026-12-09", "2026-12-10"],
      ["2026-12-31", "2027-01-01"],
      ["2028-02-28", "2028-02-29"],
    ])(
      "con hoy %s, Mañana es %s y el plan se pide y se guarda con esa fecha",
      async (today, tomorrow) => {
        serve();
        renderPlan(today);

        fireEvent.click(await screen.findByRole("button", { name: plan.tomorrow }));

        expect(await screen.findByText(plan.forDate(formatDay(tomorrow)))).toBeTruthy();
        expect(get).toHaveBeenCalledWith(PLAN_PATH, {
          signal: expect.any(AbortSignal) as unknown,
          params: { path: { date: tomorrow } },
        });
        expect(button(plan.tomorrow).getAttribute("aria-pressed")).toBe("true");
        expect(button(plan.today).getAttribute("aria-pressed")).toBe("false");

        fireEvent.click(await screen.findByRole("button", { name: plan.chooseRock }));
        const picker = await screen.findByRole("dialog", { name: plan.pickRock });
        fireEvent.click(await within(picker).findByRole("button", { name: CALL.title }));

        await waitFor(() => {
          expect(put).toHaveBeenCalledTimes(1);
        });
        expectPut(tomorrow, { rock_id: CALL.id, secondary_ids: [], ritual: NO_RITUAL });
      },
    );

    it("el plan de mañana es editable y volver a Hoy pide el plan de hoy", async () => {
      serve([view(TOMORROW, { rock: BILLS })]);
      renderPlan();

      fireEvent.click(await screen.findByRole("button", { name: plan.tomorrow }));
      expect(await screen.findByText(BILLS.title)).toBeTruthy();
      expect(button(plan.chooseAnotherRock)).toBeTruthy();

      fireEvent.click(button(plan.today));

      expect(await screen.findByRole("button", { name: plan.chooseRock })).toBeTruthy();
      expect(screen.queryByText(BILLS.title)).toBeNull();
      expect(get).toHaveBeenCalledWith(PLAN_PATH, {
        signal: expect.any(AbortSignal) as unknown,
        params: { path: { date: TODAY } },
      });
    });
  });

  it("una fecha que ya no es hoy ni mañana es de solo lectura", async () => {
    serve([
      view(TODAY, { rock: CALL, secondary: [BILLS], ritual: { ...NO_RITUAL, calendar: true } }),
    ]);
    const { rerender } = renderPlan();
    expect(await screen.findByText(CALL.title)).toBeTruthy();

    // La pestaña quedó abierta y "hoy" avanzó tres días: el plan que se mira ya no se puede editar.
    rerender(<PlanSection today="2026-12-12" waiting={[]} waitingTomorrow={[]} />);

    expect(await screen.findByText(plan.readOnly)).toBeTruthy();
    expect(screen.getByText(CALL.title)).toBeTruthy();
    expect(screen.getByText(BILLS.title)).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Roca (1/1)" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Secundarias (1/5)" })).toBeTruthy();
    for (const name of [
      plan.chooseRock,
      plan.chooseAnotherRock,
      plan.addSecondary,
      plan.removeFor(CALL.title),
      plan.removeFor(BILLS.title),
    ]) {
      expect(screen.queryByRole("button", { name })).toBeNull();
    }
    await openRitual();
    for (const box of screen.getAllByRole<HTMLInputElement>("checkbox")) {
      expect(box.disabled).toBe(true);
    }
    expect(checkbox(plan.ritual.calendar).checked).toBe(true);
    expect(put).not.toHaveBeenCalled();
  });

  it("un 404 al pedir el plan se pide una sola vez y muestra el plan vacío, sin error", async () => {
    serve([], failure(404, "not-found"));
    renderPlan();

    expect(await screen.findByRole("button", { name: plan.chooseRock })).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(planReads()).toHaveLength(1);
  });

  it("si falla la carga del plan cae en ErrorView, y Reintentar lo vuelve a pedir", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    serve([], failure(500));
    renderLoadFailure(<PlanSection today={TODAY} waiting={[]} waitingTomorrow={[]} />);

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
    expect(screen.queryByRole("button", { name: plan.chooseRock })).toBeNull();

    serve([]);
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByRole("button", { name: plan.chooseRock })).toBeTruthy();
  });

  it("mientras llega el plan muestra el esqueleto", async () => {
    get.mockImplementation(() => new Promise<never>(() => undefined));
    renderPlan();

    expect(await findStatusWith(plan.loading)).toBeTruthy();
  });

  describe("errores del PUT", () => {
    async function toggleWaitingWith(reply: unknown) {
      serve([view(TODAY, { rock: CALL })]);
      put.mockResolvedValueOnce(reply);
      renderPlan();
      await openRitual();
      fireEvent.click(await screen.findByRole("checkbox", { name: plan.ritual.waiting }));
      return screen.findByRole("alert");
    }

    it("action-not-plannable se avisa con un mensaje propio y el plan queda como estaba", async () => {
      const alert = await toggleWaitingWith(failure(422, "action-not-plannable"));

      expect(alert.textContent).toBe(plan.errors.notPlannable);
      const toggle = button(plan.ritual.legend);
      expect(toggle.getAttribute("aria-expanded")).toBe("true");
      expect(toggle.textContent).toContain("0 / 6");
      await waitFor(() => {
        expect(checkbox(plan.ritual.waiting).checked).toBe(false);
      });
      expect(screen.getByText(CALL.title)).toBeTruthy();
    });

    it("plan-date-not-editable se avisa con un mensaje propio", async () => {
      const alert = await toggleWaitingWith(failure(422, "plan-date-not-editable"));

      expect(alert.textContent).toBe(plan.errors.notEditable);
    });

    it("validation-error muestra el motivo que manda el servidor", async () => {
      const alert = await toggleWaitingWith(
        failure(422, "validation-error", "Falta el calendario."),
      );

      expect(alert.textContent).toBe(plan.errors.invalid("Falta el calendario."));
    });

    it("un 404 avisa que la acción ya no existe", async () => {
      const alert = await toggleWaitingWith(failure(404, "not-found"));

      expect(alert.textContent).toBe(plan.errors.notFound);
    });

    it("cualquier otro error abre el diálogo de error y Reintentar manda el mismo plan", async () => {
      serve([view(TODAY, { rock: CALL })]);
      put.mockResolvedValueOnce(failure(500));
      renderPlan();
      await openRitual();
      fireEvent.click(await screen.findByRole("checkbox", { name: plan.ritual.waiting }));

      const failed = await screen.findByRole("alertdialog");
      expect(within(failed).getByText(plan.errors.saveTitle)).toBeTruthy();
      expect(screen.queryByRole("alert")).toBeNull();

      fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));

      await waitFor(() => {
        expect(put).toHaveBeenCalledTimes(2);
      });
      expect(put.mock.calls[1]).toEqual(put.mock.calls[0]);
      await waitFor(() => {
        expect(screen.queryByRole("alertdialog")).toBeNull();
      });
      await waitFor(() => {
        expect(checkbox(plan.ritual.waiting).checked).toBe(true);
      });
    });
  });

  describe("mientras se guarda", () => {
    it("con un PUT en vuelo deshabilita los controles y avisa que está guardando", async () => {
      serve([view(TODAY, { rock: CALL, secondary: [BILLS] })]);
      const release = holdNextPut();
      renderPlan();

      await openRitual();
      fireEvent.click(await screen.findByRole("checkbox", { name: plan.ritual.waiting }));

      expect(await screen.findByText(plan.saving)).toBeTruthy();
      for (const box of screen.getAllByRole<HTMLInputElement>("checkbox")) {
        expect(box.disabled).toBe(true);
      }
      for (const name of [
        plan.removeFor(CALL.title),
        plan.removeFor(BILLS.title),
        plan.chooseAnotherRock,
        plan.addSecondary,
      ]) {
        expect(screen.getByRole<HTMLButtonElement>("button", { name }).disabled).toBe(true);
      }

      release();
      await waitFor(() => {
        expect(screen.queryByText(plan.saving)).toBeNull();
      });
      expect(checkbox(plan.ritual.waiting).disabled).toBe(false);
      expect(button(plan.removeFor(CALL.title)).hasAttribute("disabled")).toBe(false);
      expect(button(plan.addSecondary).hasAttribute("disabled")).toBe(false);
    });

    it("no se pierde ningún cambio: el siguiente parte del plan ya guardado", async () => {
      serve([view(TODAY, { rock: CALL })]);
      const release = holdNextPut();
      renderPlan();

      await openRitual();
      fireEvent.click(await screen.findByRole("checkbox", { name: plan.ritual.waiting }));
      await screen.findByText(plan.saving);
      // Con el PUT en vuelo no se puede tocar nada: el clic no arma otro PUT.
      fireEvent.click(button(plan.removeFor(CALL.title)));
      expect(put).toHaveBeenCalledTimes(1);

      release();
      await waitFor(() => {
        expect(checkbox(plan.ritual.inbox).disabled).toBe(false);
      });
      fireEvent.click(checkbox(plan.ritual.inbox));

      await waitFor(() => {
        expect(put).toHaveBeenCalledTimes(2);
      });
      expect(put).toHaveBeenLastCalledWith(PLAN_PATH, {
        params: { path: { date: TODAY } },
        body: {
          rock_id: CALL.id,
          secondary_ids: [],
          ritual: { ...NO_RITUAL, waiting: true, inbox: true },
        },
      });
    });

    it("con el listado abierto, las acciones a elegir esperan al PUT y Cancelar sigue activo", async () => {
      serve([view(TODAY, { rock: CALL })]);
      const release = holdNextPut();
      renderPlan();

      fireEvent.click(await screen.findByRole("button", { name: plan.addSecondary }));
      const picker = await screen.findByRole("dialog", { name: plan.pickSecondary });
      await within(picker).findByRole("button", { name: SLIDES.title });
      await openRitual();
      fireEvent.click(checkbox(plan.ritual.calendar));
      await screen.findByText(plan.saving);

      const slides = () =>
        within(picker).getByRole<HTMLButtonElement>("button", { name: SLIDES.title });
      expect(slides().disabled).toBe(true);
      expect(
        within(picker).getByRole<HTMLButtonElement>("button", { name: plan.cancel }).disabled,
      ).toBe(false);

      release();
      await waitFor(() => {
        expect(slides().disabled).toBe(false);
      });
      fireEvent.click(slides());

      await waitFor(() => {
        expect(put).toHaveBeenCalledTimes(2);
      });
      expect(put).toHaveBeenLastCalledWith(PLAN_PATH, {
        params: { path: { date: TODAY } },
        body: {
          rock_id: CALL.id,
          secondary_ids: [SLIDES.id],
          ritual: { ...NO_RITUAL, calendar: true },
        },
      });
    });
  });

  describe("foco al terminar de guardar", () => {
    const secondaryHeading = () => screen.getByRole("heading", { name: /^Secundarias/ });

    it("si el control que pidió guardar desaparece (Quitar), el foco pasa al encabezado Secundarias", async () => {
      serve([view(TODAY, { rock: CALL, secondary: [BILLS] })]);
      const release = holdNextPut();
      renderPlan();

      const remove = await screen.findByRole("button", { name: plan.removeFor(BILLS.title) });
      remove.focus();
      fireEvent.click(remove);
      await screen.findByText(plan.saving);
      release();

      await waitFor(() => {
        expect(screen.queryByText(BILLS.title)).toBeNull();
      });
      await waitFor(() => {
        expect(document.activeElement).toBe(secondaryHeading());
      });
      expect(secondaryHeading().getAttribute("tabindex")).toBe("-1");
    });

    it("al llegar a dos secundarias desaparece Agregar secundaria y el foco pasa al encabezado", async () => {
      serve([view(TODAY, { rock: CALL, secondary: [BILLS] })], undefined, 2);
      const release = holdNextPut();
      renderPlan();

      const add = await screen.findByRole("button", { name: plan.addSecondary });
      add.focus();
      fireEvent.click(add);
      const picker = await screen.findByRole("dialog", { name: plan.pickSecondary });
      fireEvent.click(await within(picker).findByRole("button", { name: SLIDES.title }));
      await screen.findByText(plan.saving);
      release();

      await waitFor(() => {
        expect(screen.queryByRole("button", { name: plan.addSecondary })).toBeNull();
      });
      await waitFor(() => {
        expect(document.activeElement).toBe(secondaryHeading());
      });
    });

    it("si el control sigue ahí (un paso del ritual), el foco no se le saca", async () => {
      serve([view(TODAY, { rock: CALL })]);
      const release = holdNextPut();
      renderPlan();

      await openRitual();
      const waiting = await screen.findByRole<HTMLInputElement>("checkbox", {
        name: plan.ritual.waiting,
      });
      waiting.focus();
      fireEvent.click(waiting);
      await screen.findByText(plan.saving);
      release();

      await waitFor(() => {
        expect(checkbox(plan.ritual.waiting).checked).toBe(true);
        expect(checkbox(plan.ritual.waiting).disabled).toBe(false);
      });
      expect(document.activeElement).toBe(waiting);
    });
  });
});
