import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { MemoryRouter } from "react-router";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { endSession, startSession } from "../../state/session";
import { formatDay } from "../inbox/time";
import { TodayPage } from "./TodayPage";
import { findStatusWith, queryStatusWith } from "../../test/status";
import { throwOnLoadFailure } from "../../state/queryClient";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), PATCH: vi.fn(), POST: vi.fn(), PUT: vi.fn() },
}));

type WaitingItem = components["schemas"]["WaitingItem"];

// openapi-fetch tipa GET genérico: la forma de la llamada se tipa a mano.
const get = vi.mocked(api.GET) as unknown as Mock<
  (path: string, ...rest: unknown[]) => Promise<unknown>
>;
const patch = vi.mocked(api.PATCH);
const post = vi.mocked(api.POST);
const put = vi.mocked(api.PUT);

const TODAY_DATE = "2026-12-09";
const ZONE = "America/Argentina/Buenos_Aires";
const CONTEXT_ID = "c0000000-0000-4000-8000-000000000001";
const DELEGATE_ID = "c0000000-0000-4000-8000-0000000000d1";
const PERSON = "Ana Pérez";
const VERSION = "2026-12-08T12:34:56.123456Z";
const CONTEXTS = [
  { id: CONTEXT_ID, code: "computer", name: "Compu", color: "celeste", is_system: true },
  { id: DELEGATE_ID, code: "delegate", name: "Delegar", color: "violet", is_system: true },
];

function waitingId(n: number): string {
  return `b0000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
}

function delegated(n: number, title: string, dueStatus: "none" | "overdue" = "none"): WaitingItem {
  return {
    id: waitingId(n),
    title,
    context_id: DELEGATE_ID,
    kind: "delegated",
    delegated_to: PERSON,
    // Inicio del día en Buenos Aires (03:00 UTC), como lo manda la API (ADR-0014).
    follow_up_date: dueStatus === "overdue" ? "2026-12-07T03:00:00Z" : `${TODAY_DATE}T03:00:00Z`,
    reminder_at: null,
    warn_before_hours: null,
    action_date: null,
    days_pending: null,
    updated_at: null,
    due_status: dueStatus,
  };
}

function reminder(
  n: number,
  title: string,
  dueStatus: "upcoming" | "overdue" = "upcoming",
  overrides: Partial<WaitingItem> = {},
): WaitingItem {
  return {
    id: waitingId(n),
    title,
    context_id: CONTEXT_ID,
    kind: "reminder",
    delegated_to: null,
    follow_up_date: null,
    reminder_at: "2026-12-12T17:00:00-03:00",
    warn_before_hours: 24,
    action_date: null,
    days_pending: null,
    updated_at: null,
    due_status: dueStatus,
    ...overrides,
  };
}

const REPORT = delegated(1, "Mandar el informe", "overdue");
const QUOTE = delegated(2, "Esperar el presupuesto");
const CALL_BACK = reminder(3, "Llamar al proveedor");
const RENEW = reminder(4, "Renovar la póliza", "overdue", {
  reminder_at: "2026-12-07T08:00:00-03:00",
});

/** Acción de la semana (week) o estancada (stale): sin persona ni recordatorio, con action_date. */
function dated(
  n: number,
  title: string,
  kind: "week" | "stale",
  overrides: Partial<WaitingItem> = {},
): WaitingItem {
  return {
    id: waitingId(n),
    title,
    context_id: CONTEXT_ID,
    kind,
    delegated_to: null,
    follow_up_date: null,
    reminder_at: null,
    warn_before_hours: null,
    // Inicio del día en Buenos Aires (03:00 UTC), como lo manda la API (ADR-0014).
    action_date: "2026-12-08T03:00:00Z",
    days_pending: null,
    updated_at: VERSION,
    due_status: "overdue",
    ...overrides,
  };
}

const WEEKLY = dated(5, "Armar el presupuesto", "week");
const STUCK = dated(6, "Renovar el seguro", "stale", {
  action_date: "2026-12-04T03:00:00Z",
  days_pending: 5,
});

const EMPTY_REVIEWS = {
  current_week_start: "2026-12-07",
  next_week_start: "2026-12-14",
  reviews: [],
};
// Lo que responde GET /weekly-reviews: cada test lo cambia antes de montar la pantalla.
let weeklyReviews: unknown = EMPTY_REVIEWS;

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

function todayReply(
  actions: never[],
  waiting: WaitingItem[] = [],
  waitingTomorrow: WaitingItem[] = [],
) {
  return ok({ date: TODAY_DATE, actions, waiting, waiting_tomorrow: waitingTomorrow });
}

/** Cada GET /today responde el siguiente turno; el último se repite. El plan del día llega vacío. */
function mockToday(...replies: unknown[]) {
  let call = 0;
  get.mockImplementation((path) => {
    if (path === "/me") return Promise.resolve(meReply());
    if (path !== "/today") return Promise.resolve(otherReply(path));
    const reply = replies[Math.min(call, replies.length - 1)];
    call += 1;
    return Promise.resolve(reply);
  });
}

/** Lo que no es /today ni /me: las metas de la semana, las preferencias y, para el resto, el plan del día vacío. */
function otherReply(path: string) {
  if (path === "/weekly-reviews") return ok(weeklyReviews);
  if (path === "/contexts") return ok({ items: CONTEXTS });
  if (path === "/settings") {
    return ok({
      default_segment_id: null,
      weekly_review: null,
      monthly_review: null,
      notebooklm_url: null,
      max_secondaries: 5,
    });
  }
  return emptyPlanReply();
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

/** La zona de la cuenta: el diálogo de recordatorios la necesita para mostrar y mandar la hora. */
function meReply() {
  return ok({
    id: "44444444-4444-4444-8444-444444444444",
    email: "ana@kaizen.test",
    display_name: "Ana",
    role: "member",
    timezone: ZONE,
  });
}

function weeklyReads() {
  return get.mock.calls.filter(([path]) => path === "/weekly-reviews");
}

/** Meta como la manda la API: el conteo sale de sus acciones. */
function goal(
  n: number,
  title: string,
  actions: { title: string; done: boolean; project_title: string | null }[] = [],
  progress = 0,
) {
  return {
    id: `g${String(n)}`,
    title,
    progress,
    actions: actions.map((action, i) => ({ id: `g${String(n)}-a${String(i)}`, ...action })),
    actions_done: actions.filter((action) => action.done).length,
    actions_total: actions.length,
    area_ids: [],
    goal_ids: [],
  };
}

const SITE_ACTIONS = [
  { title: "Definir el mapa", done: true, project_title: "Sitio web" },
  { title: "Mandar el borrador", done: false, project_title: null },
];

function withGoals(...goals: ReturnType<typeof goal>[]) {
  weeklyReviews = {
    ...EMPTY_REVIEWS,
    reviews: [{ week_start: "2026-12-07", checklist: {}, goals }],
  };
}

function todayReads() {
  return get.mock.calls.filter(([path]) => path === "/today");
}

function renderToday(path = "/hoy") {
  // Sin espera entre reintentos: useToday reintenta los errores del servidor y el test no tiene que esperarlos.
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, retryDelay: 0, throwOnError: throwOnLoadFailure } },
  });
  render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <MemoryRouter initialEntries={[path]}>
          <TodayPage />
        </MemoryRouter>
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
}

function rowOf(title: string): HTMLElement {
  const row = screen.getByText(title).closest("li");
  if (!row) throw new Error(`sin fila para "${title}"`);
  return row;
}

function waitingSection(): HTMLElement {
  return screen.getByRole("region", { name: strings.today.waiting.title });
}

async function openWaitingReschedule(target: WaitingItem): Promise<HTMLElement> {
  const button = await screen.findByRole("button", {
    name: strings.today.waiting.rescheduleFor(target.title),
  });
  // El recordatorio necesita la zona de la cuenta: su botón se habilita cuando llega /me.
  await waitFor(() => {
    expect(button).toHaveProperty("disabled", false);
  });
  fireEvent.click(button);
  return screen.getByRole("dialog");
}

function fill(dialog: HTMLElement, label: string, value: string) {
  fireEvent.change(within(dialog).getByLabelText(label), { target: { value } });
}

const saveIn = (dialog: HTMLElement) =>
  within(dialog).getByRole("button", { name: strings.inbox.save });

describe("TodayPage", () => {
  beforeEach(() => {
    get.mockReset();
    patch.mockReset();
    post.mockReset();
    put.mockReset();
    weeklyReviews = EMPTY_REVIEWS;
    startSession("test-token", 900);
  });

  afterEach(() => {
    endSession();
  });

  it("mientras llega la lista muestra que está cargando", async () => {
    get.mockImplementation(() => new Promise<never>(() => undefined));
    renderToday();

    expect(await findStatusWith(strings.today.loading)).toBeTruthy();
  });

  it("sin acciones para hoy muestra el estado vacío y la fecha que manda el servidor", async () => {
    mockToday(todayReply([]));
    renderToday();

    expect(await screen.findByText(strings.today.empty)).toBeTruthy();
    expect(screen.getByText(formatDay(TODAY_DATE)).tagName).toBe("TIME");
    // Se cuentan las regiones que no son el Plan ni las Metas, tengan nombre o no: una región "Para hoy" vacía y sin nombre también falla.
    const plan = screen.getByRole("region", { name: strings.today.plan.title });
    const goals = await screen.findByRole("region", { name: strings.today.goals.title });
    expect(
      screen.getAllByRole("region").filter((region) => region !== plan && region !== goals),
    ).toHaveLength(0);
  });

  describe("Metas de la semana", () => {
    const goalsRegion = () => screen.findByRole("region", { name: strings.today.goals.title });
    const toggleName = (title: string, done: number, total: number) =>
      `${title} ${strings.review.goals.progress(done, total)}`;

    it("muestra las metas de la semana actual con su conteo, sin las de otras semanas", async () => {
      weeklyReviews = {
        ...EMPTY_REVIEWS,
        reviews: [
          { week_start: "2026-12-14", checklist: {}, goals: [goal(1, "De la próxima")] },
          {
            week_start: "2026-12-07",
            checklist: {},
            goals: [goal(2, "Renovar el sitio", SITE_ACTIONS)],
          },
          { week_start: "2026-11-30", checklist: {}, goals: [goal(3, "De la anterior")] },
        ],
      };
      mockToday(todayReply([]));
      renderToday();

      const goals = await goalsRegion();
      expect(get).toHaveBeenCalledWith("/weekly-reviews", {
        signal: expect.any(AbortSignal) as unknown,
        params: { query: { scope: "current" } },
      });
      expect(within(goals).getAllByRole("listitem")).toHaveLength(1);
      const toggle = within(goals).getByRole("button", {
        name: toggleName("Renovar el sitio", 1, 2),
      });
      expect(within(toggle).getByText("1 / 2").getAttribute("aria-hidden")).toBe("true");
      const bar = goals.querySelector("progress");
      expect(bar).toMatchObject({ value: 1, max: 2 });
      expect(bar?.getAttribute("aria-hidden")).toBe("true");
      expect(within(goals).queryByRole("link")).toBeNull();
    });

    it("despliega y pliega las tareas, de solo lectura, en el orden de la API", async () => {
      withGoals(goal(1, "Renovar el sitio", SITE_ACTIONS));
      mockToday(todayReply([]));
      renderToday();

      const goals = await goalsRegion();
      const toggle = within(goals).getByRole("button");
      const list = document.getElementById(toggle.getAttribute("aria-controls") ?? "");
      expect(toggle.getAttribute("aria-expanded")).toBe("false");
      expect(list?.hidden).toBe(true);

      fireEvent.click(toggle);
      expect(toggle.getAttribute("aria-expanded")).toBe("true");
      expect(list?.hidden).toBe(false);
      const rows = within(list as HTMLElement).getAllByRole("listitem");
      expect(rows.map((row) => row.textContent)).toEqual([
        `Definir el mapaSitio web${strings.review.goals.done}`,
        `Mandar el borrador${strings.review.goals.pending}`,
      ]);
      expect(rows.map((row) => row.className)).toEqual(["is-done", ""]);
      expect(within(goals).queryByRole("checkbox")).toBeNull();
      expect(within(goals).getAllByRole("button")).toHaveLength(1);

      fireEvent.click(toggle);
      expect(toggle.getAttribute("aria-expanded")).toBe("false");
      expect(list?.hidden).toBe(true);
    });

    it("sin acciones enlaza a la Revisión semanal y no muestra porcentaje ni barra", async () => {
      withGoals(goal(1, "Volver a entrenar", [], 40));
      mockToday(todayReply([]));
      renderToday();

      const goals = await goalsRegion();
      expect(within(goals).getByText(strings.review.goals.noActions)).toBeTruthy();
      const link = within(goals).getByRole("link", {
        name: strings.today.goals.chooseTasksFor("Volver a entrenar"),
      });
      expect(link.getAttribute("href")).toBe("/revision");
      expect(link.textContent).toBe(strings.review.goals.chooseTasks);
      expect(goals.textContent).not.toContain("40");
      expect(goals.querySelector("progress")).toBeNull();
      expect(within(goals).queryByRole("button")).toBeNull();
    });

    it("al completar una acción vuelve a pedir las metas", async () => {
      withGoals(goal(1, "Renovar el sitio", SITE_ACTIONS));
      mockToday(todayReply([], [CALL_BACK]), todayReply([]));
      post.mockResolvedValueOnce({ data: {} as never, response: new Response() });
      renderToday();
      await goalsRegion();
      expect(weeklyReads()).toHaveLength(1);

      withGoals(goal(1, "Renovar el sitio", [SITE_ACTIONS[0], { ...SITE_ACTIONS[1], done: true }]));
      fireEvent.click(
        screen.getByRole("button", {
          name: strings.today.waiting.completeFor(CALL_BACK.title),
        }),
      );

      expect(
        await screen.findByRole("button", { name: toggleName("Renovar el sitio", 2, 2) }),
      ).toBeTruthy();
      expect(weeklyReads()).toHaveLength(2);
    });

    it.each([
      ["sin revisión de la semana", EMPTY_REVIEWS.reviews],
      ["con la revisión sin metas", [{ week_start: "2026-12-07", checklist: {}, goals: [] }]],
    ])("%s muestra el enlace a la Revisión semanal", async (_caso, reviews) => {
      weeklyReviews = { ...EMPTY_REVIEWS, reviews };
      mockToday(todayReply([]));
      renderToday();

      const goals = await screen.findByRole("region", { name: strings.today.goals.title });
      expect(within(goals).getByText(strings.today.goals.empty)).toBeTruthy();
      expect(
        within(goals).getByRole("link", { name: strings.today.goals.link }).getAttribute("href"),
      ).toBe("/revision");
    });
  });

  it("monta el Plan con la fecha de hoy que manda el servidor", async () => {
    mockToday(todayReply([]));
    renderToday();

    expect(await screen.findByRole("region", { name: strings.today.plan.title })).toBeTruthy();
    expect(await screen.findByRole("button", { name: strings.today.plan.chooseRock })).toBeTruthy();
    expect(get).toHaveBeenCalledWith("/daily-plans/{date}", {
      signal: expect.any(AbortSignal) as unknown,
      params: { path: { date: TODAY_DATE } },
    });
  });

  describe("Reprogramar fecha", () => {
    const dateIn = (dialog: HTMLElement) =>
      within(dialog).getByLabelText<HTMLInputElement>(strings.actions.edit.dateLabel);

    const noContent = { data: undefined, response: new Response(null, { status: 204 }) };

    it("abre con el día de la cuenta y manda PUT con la fecha nueva, título y versión", async () => {
      // 01:00 UTC del 10 todavía es el 9 en Buenos Aires.
      const late = { ...WEEKLY, action_date: "2026-12-10T01:00:00Z", description: "Nota" };
      mockToday(todayReply([], [late]), todayReply([]));
      put.mockResolvedValueOnce(noContent);
      renderToday();

      const dialog = await openWaitingReschedule(late);
      expect(dateIn(dialog).value).toBe(TODAY_DATE);
      fill(dialog, strings.actions.edit.dateLabel, "2026-12-15");
      fireEvent.click(saveIn(dialog));

      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      expect(put).toHaveBeenCalledWith("/next-actions/{id}", {
        params: { path: { id: WEEKLY.id } },
        body: {
          title: WEEKLY.title,
          description: "Nota",
          updated_at: VERSION,
          action_date: "2026-12-15",
        },
      });
      await waitFor(() => {
        expect(todayReads()).toHaveLength(2);
      });
      await waitFor(() => {
        expect(weeklyReads()).toHaveLength(2);
      });
    });

    it("con la fecha vacía la deja sin fecha", async () => {
      mockToday(todayReply([], [WEEKLY]));
      put.mockResolvedValueOnce(noContent);
      renderToday();

      const dialog = await openWaitingReschedule(WEEKLY);
      expect(within(dialog).getByText(strings.today.reschedule.hint)).toBeTruthy();
      fill(dialog, strings.actions.edit.dateLabel, "");
      fireEvent.click(saveIn(dialog));

      await waitFor(() => {
        expect(put).toHaveBeenCalledWith("/next-actions/{id}", {
          params: { path: { id: WEEKLY.id } },
          body: { title: WEEKLY.title, description: "", updated_at: VERSION, action_date: null },
        });
      });
    });

    it("con la fecha a medio escribir avisa y no guarda", async () => {
      mockToday(todayReply([], [WEEKLY]));
      renderToday();

      const dialog = await openWaitingReschedule(WEEKLY);
      // jsdom no calcula badInput: se simula lo que marca el navegador.
      Object.defineProperty(dateIn(dialog), "validity", { value: { badInput: true } });
      fireEvent.click(saveIn(dialog));

      expect(within(dialog).getByRole("alert").textContent).toBe(
        strings.actions.edit.errors.incomplete,
      );
      expect(put).not.toHaveBeenCalled();
    });

    it("Cancelar cierra sin guardar y devuelve el foco al botón", async () => {
      mockToday(todayReply([], [WEEKLY]));
      renderToday();

      const dialog = await openWaitingReschedule(WEEKLY);
      fireEvent.click(within(dialog).getByRole("button", { name: strings.inbox.cancel }));

      expect(screen.queryByRole("dialog")).toBeNull();
      expect(document.activeElement).toBe(
        screen.getByRole("button", { name: strings.today.waiting.rescheduleFor(WEEKLY.title) }),
      );
      expect(put).not.toHaveBeenCalled();
    });

    it.each([
      ["409", 409, "action-changed", strings.actions.edit.errors.changed, true],
      ["422 plan lleno", 422, "plan-full", strings.today.errors.planFull, false],
    ])("con un %s avisa y el diálogo sigue", async (_caso, status, code, message, disabled) => {
      mockToday(todayReply([], [WEEKLY]));
      put.mockResolvedValueOnce({
        error: { ...problem(status), code },
        response: new Response(null, { status }),
      });
      renderToday();

      const dialog = await openWaitingReschedule(WEEKLY);
      fireEvent.click(saveIn(dialog));

      expect(await within(dialog).findByText(message)).toBeTruthy();
      await waitFor(() => {
        expect(saveIn(dialog)).toHaveProperty("disabled", disabled);
      });
    });

    it("sin la zona de la cuenta el botón queda deshabilitado", async () => {
      get.mockImplementation((path) => {
        if (path === "/me") return new Promise<never>(() => undefined);
        return Promise.resolve(path === "/today" ? todayReply([], [WEEKLY]) : otherReply(path));
      });
      renderToday();

      expect(
        await screen.findByRole("button", {
          name: strings.today.waiting.rescheduleFor(WEEKLY.title),
        }),
      ).toHaveProperty("disabled", true);
    });
  });

  it("las filas muestran la píldora de su contexto y las delegadas la de Delegar", async () => {
    // El context_id de la delegada no importa: la píldora es la de Delegar.
    mockToday(todayReply([], [WEEKLY, { ...QUOTE, context_id: CONTEXT_ID }, CALL_BACK]));
    renderToday();

    await waitFor(() => {
      expect(within(rowOf(WEEKLY.title)).getByText("Compu")).toBeTruthy();
    });
    expect(within(rowOf(QUOTE.title)).getByText("Delegar")).toBeTruthy();
    expect(within(rowOf(CALL_BACK.title)).getByText("Compu")).toBeTruthy();
  });

  it("si falla la carga cae en ErrorView, y Reintentar la vuelve a pedir", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    mockToday(failure(500));
    renderLoadFailure(<TodayPage />);

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();

    mockToday(todayReply([], [WEEKLY]));
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByText(WEEKLY.title)).toBeTruthy();
  });

  it("mientras llega la lista muestra el esqueleto", async () => {
    get.mockImplementation(() => new Promise<never>(() => undefined));
    renderToday();

    expect(await findStatusWith(strings.today.loading)).toBeTruthy();
  });

  it("un 404 en Hoy no tiene pantalla propia: cae en ErrorView y se pide una sola vez, sin reintentar", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    mockToday(failure(404));
    renderLoadFailure(<TodayPage />);

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
    expect(queryStatusWith(strings.today.loading)).toBeNull();
    expect(todayReads()).toHaveLength(1);
  });

  it("si fallan las metas de la semana (no son la pantalla), Hoy sigue sin esa sección", async () => {
    mockToday(todayReply([], [WEEKLY]));
    const withToday = get.getMockImplementation();
    get.mockImplementation((path, ...rest) =>
      path === "/weekly-reviews"
        ? Promise.resolve(failure(500))
        : (withToday?.(path, ...rest) ?? Promise.reject(new Error("sin mock"))),
    );
    renderLoadFailure(<TodayPage />);

    expect(await screen.findByText(WEEKLY.title)).toBeTruthy();
    await waitFor(() => {
      expect(get).toHaveBeenCalledWith("/weekly-reviews", expect.anything());
    });
    expect(screen.queryByText(strings.today.goals.title)).toBeNull();
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
  });

  describe("Recordatorios / En Espera", () => {
    const TITLE = strings.today.waiting.title;
    const findBlock = () => screen.findByRole("region", { name: TITLE });
    const day = (name: string) =>
      within(screen.getByRole("group", { name: strings.today.plan.day })).getByRole("button", {
        name,
      });

    it("es un solo bloque dentro del Plan del día, entre la Roca y las Secundarias", async () => {
      mockToday(todayReply([], [QUOTE, CALL_BACK]));
      renderToday();

      const block = await findBlock();
      const plan = screen.getByRole("region", { name: strings.today.plan.title });
      expect(plan.contains(block)).toBe(true);
      const headings = within(plan)
        .getAllByRole("heading", { level: 3 })
        .map((heading) => heading.textContent);
      expect(headings[0]).toMatch(/^Roca/);
      expect(headings[1]).toContain(TITLE);
      expect(headings[2]).toMatch(/^Secundarias/);
      expect(screen.getAllByRole("region", { name: TITLE })).toHaveLength(1);
      expect(screen.queryByRole("region", { name: strings.reminders.title })).toBeNull();
      expect(within(block).getAllByRole("listitem")).toHaveLength(2);
    });

    it("el enlace de la Revisión semanal lo ubica y le da el foco, sin quitárselo a otro control", async () => {
      const scroll = vi.fn();
      Element.prototype.scrollIntoView = scroll;
      mockToday(todayReply([], [QUOTE], [CALL_BACK]));
      renderToday("/hoy#today-waiting");

      const toggle = within(await findBlock()).getByRole("button", { name: new RegExp(TITLE) });
      expect(document.activeElement).toBe(toggle);
      expect(scroll).toHaveBeenCalledTimes(1);

      // Safari no enfoca el botón al tocarlo: el foco queda en el body cuando el bloque se vuelve a montar.
      fireEvent.click(day(strings.today.plan.tomorrow));
      await within(await findBlock()).findByText(CALL_BACK.title);
      expect(document.activeElement).toBe(document.body);
      expect(scroll).toHaveBeenCalledTimes(1);
    });

    it("sigue el filtro: Mañana muestra lo de mañana y Hoy vuelve a lo de hoy", async () => {
      mockToday(todayReply([], [QUOTE], [CALL_BACK]));
      renderToday();

      await findBlock();
      expect(screen.queryByText(CALL_BACK.title)).toBeNull();

      fireEvent.click(day(strings.today.plan.tomorrow));
      expect(await within(await findBlock()).findByText(CALL_BACK.title)).toBeTruthy();
      expect(screen.queryByText(QUOTE.title)).toBeNull();

      fireEvent.click(day(strings.today.plan.today));
      expect(within(await findBlock()).getByText(QUOTE.title)).toBeTruthy();
    });

    it("sin ítems para el día elegido no muestra el bloque", async () => {
      mockToday(todayReply([], [QUOTE]));
      renderToday();

      await findBlock();
      fireEvent.click(day(strings.today.plan.tomorrow));
      expect(
        await screen.findByRole("button", { name: strings.today.plan.chooseRock }),
      ).toBeTruthy();
      expect(screen.queryByRole("region", { name: TITLE })).toBeNull();
    });

    it("con solo ítems de mañana dice que no hay nada para hoy", async () => {
      mockToday(todayReply([], [], [CALL_BACK]));
      renderToday();

      expect(await screen.findByText(strings.today.empty)).toBeTruthy();
      expect(
        await screen.findByRole("button", { name: strings.today.plan.chooseRock }),
      ).toBeTruthy();
      expect(screen.queryByRole("region", { name: TITLE })).toBeNull();
    });

    it("en Mañana se reprograma y se completa desde el bloque", async () => {
      mockToday(todayReply([], [], [CALL_BACK]));
      post.mockResolvedValueOnce({ data: {} as never, response: new Response() });
      renderToday();

      await screen.findByRole("button", { name: strings.today.plan.chooseRock });
      fireEvent.click(day(strings.today.plan.tomorrow));
      const dialog = await openWaitingReschedule(CALL_BACK);
      fireEvent.click(within(dialog).getByRole("button", { name: strings.inbox.cancel }));
      fireEvent.click(
        screen.getByRole("button", {
          name: strings.today.waiting.completeFor(CALL_BACK.title),
        }),
      );

      await waitFor(() => {
        expect(post).toHaveBeenCalledWith("/next-actions/{id}/done", {
          params: { path: { id: CALL_BACK.id } },
        });
      });
    });

    it("muestra los vencidos y los próximos con el estado en texto", async () => {
      mockToday(todayReply([], [RENEW, REPORT, CALL_BACK]));
      renderToday();

      const rows = within(await findBlock()).getAllByRole("listitem");
      expect(rows).toHaveLength(3);
      expect(await within(rows[0]).findByText(strings.reminders.overdue)).toBeTruthy();
      expect(rows[0].textContent).toContain(RENEW.title);
      expect(await within(rows[2]).findByText(strings.reminders.upcoming)).toBeTruthy();
      expect(rows[2].textContent).toContain(CALL_BACK.title);
    });

    it("sin vencidos el contador avisa como próximo", async () => {
      mockToday(todayReply([], [CALL_BACK]));
      renderToday();

      const toggle = await screen.findByRole("button", {
        name: `${TITLE} 1 ${strings.reminders.upcoming}`,
      });
      expect(toggle.getAttribute("aria-expanded")).toBe("true");
      expect(toggle.querySelector(".reminder-badge-upcoming")?.textContent).toBe("1");
    });

    it("con algo en el bloque no dice que no hay nada para hoy", async () => {
      mockToday(todayReply([], [QUOTE]));
      renderToday();

      await screen.findByRole("region", { name: strings.today.waiting.title });
      expect(screen.queryByText(strings.today.empty)).toBeNull();
    });

    it("muestra los ítems en el orden que llega del servidor, sin reordenarlos", async () => {
      mockToday(todayReply([], [QUOTE, WEEKLY, REPORT]));
      renderToday();

      await screen.findByRole("region", { name: strings.today.waiting.title });
      const rows = within(waitingSection()).getAllByRole("listitem");
      expect(rows).toHaveLength(3);
      [QUOTE, WEEKLY, REPORT].forEach((item, index) => {
        expect(rows[index].textContent).toContain(item.title);
      });
    });

    it("una delegada con su contexto se muestra", async () => {
      mockToday(todayReply([], [QUOTE]));
      renderToday();

      expect(await screen.findByText(QUOTE.title)).toBeTruthy();
    });

    it("un ítem sin los campos de su kind no se muestra, y los demás sí", async () => {
      const broken = { ...QUOTE, delegated_to: null };
      mockToday(todayReply([], [broken, WEEKLY]));
      renderToday();

      await screen.findByRole("region", { name: strings.today.waiting.title });
      const rows = within(waitingSection()).getAllByRole("listitem");
      expect(rows).toHaveLength(1);
      expect(rows[0].textContent).toContain(WEEKLY.title);
    });

    it("rotula cada fila: Vencido la atrasada y Próximo a vencer el resto", async () => {
      mockToday(todayReply([], [REPORT, QUOTE]));
      renderToday();

      await screen.findByRole("region", { name: strings.today.waiting.title });
      expect(within(rowOf(REPORT.title)).getByText(strings.reminders.overdue)).toBeTruthy();
      expect(within(rowOf(QUOTE.title)).getByText(strings.reminders.upcoming)).toBeTruthy();
    });

    it("se pliega, y el contador muestra el total con el color de lo más grave", async () => {
      mockToday(todayReply([], [REPORT, QUOTE]));
      renderToday();

      const toggle = await screen.findByRole("button", {
        name: `${strings.today.waiting.title} 2 ${strings.reminders.overdue}`,
      });
      expect(toggle.querySelector(".reminder-badge-overdue")?.textContent).toBe("2");

      fireEvent.click(toggle);
      expect(toggle.getAttribute("aria-expanded")).toBe("false");
      expect(within(waitingSection()).queryAllByRole("listitem")).toHaveLength(0);
    });

    it("una delegada muestra la persona y la fecha de seguimiento", async () => {
      mockToday(todayReply([], [REPORT]));
      renderToday();

      expect(await screen.findByText("Delegado a Ana Pérez · seguimiento 7 dic 2026")).toBeTruthy();
    });

    it("un recordatorio muestra su fecha en la zona de la cuenta", async () => {
      mockToday(todayReply([], [CALL_BACK]));
      renderToday();

      await screen.findByRole("region", { name: strings.today.waiting.title });
      expect(await within(rowOf(CALL_BACK.title)).findByText(/12.*dic.*2026, 17:00/)).toBeTruthy();
    });

    it("una de la semana muestra su fecha y una estancada, los días pendientes", async () => {
      mockToday(todayReply([], [STUCK, WEEKLY]));
      renderToday();

      await screen.findByRole("region", { name: strings.today.waiting.title });
      // La fecha espera la zona de la cuenta: llega con /me.
      expect(await within(rowOf(WEEKLY.title)).findByText("8 dic 2026")).toBeTruthy();
      expect(within(rowOf(WEEKLY.title)).queryByText(/Pendiente desde/)).toBeNull();
      expect(within(rowOf(STUCK.title)).getByText("Pendiente desde hace 5 días")).toBeTruthy();
    });

    it("una de la semana y una estancada se completan y se reprograman", async () => {
      mockToday(todayReply([], [STUCK, WEEKLY]));
      renderToday();

      await screen.findByRole("region", { name: strings.today.waiting.title });
      for (const item of [STUCK, WEEKLY]) {
        expect(
          within(rowOf(item.title)).getByRole("button", {
            name: strings.today.waiting.completeFor(item.title),
          }),
        ).toBeTruthy();
        expect(
          screen.getByRole("button", { name: strings.today.waiting.rescheduleFor(item.title) }),
        ).toBeTruthy();
      }
    });

    it("mezcla delegadas, semana y estancadas en el orden que llega del servidor", async () => {
      const items = [REPORT, STUCK, WEEKLY];
      mockToday(todayReply([], items));
      renderToday();

      await screen.findByRole("region", { name: strings.today.waiting.title });
      const rows = within(waitingSection()).getAllByRole("listitem");
      expect(rows).toHaveLength(3);
      items.forEach((item, index) => {
        expect(rows[index].textContent).toContain(item.title);
      });
    });

    it("una estancada sin days_pending no se muestra", async () => {
      mockToday(todayReply([], [{ ...STUCK, days_pending: null }, WEEKLY]));
      renderToday();

      await screen.findByRole("region", { name: strings.today.waiting.title });
      expect(within(waitingSection()).getAllByRole("listitem")).toHaveLength(1);
      expect(screen.queryByText(STUCK.title)).toBeNull();
    });

    describe("Reprogramar delegada", () => {
      it("abre un diálogo solo con la fecha de seguimiento actual", async () => {
        mockToday(todayReply([], [QUOTE]));
        renderToday();

        const dialog = await openWaitingReschedule(QUOTE);

        expect(within(dialog).getByLabelText(strings.delegation.followUpLabel)).toHaveProperty(
          "value",
          TODAY_DATE,
        );
        expect(within(dialog).queryByLabelText(strings.delegation.delegatedToLabel)).toBeNull();
      });

      it("muestra el día de la cuenta y lo manda como AAAA-MM-DD sin cambios", async () => {
        // 02:00 UTC del 9 son las 23:00 del 8 en Buenos Aires: el campo y el PATCH llevan el 8.
        const late = { ...QUOTE, follow_up_date: "2026-12-09T02:00:00Z" };
        mockToday(todayReply([], [late]));
        patch.mockResolvedValueOnce({
          data: undefined,
          response: new Response(null, { status: 204 }),
        });
        renderToday();

        const dialog = await openWaitingReschedule(late);
        expect(within(dialog).getByLabelText(strings.delegation.followUpLabel)).toHaveProperty(
          "value",
          "2026-12-08",
        );
        fireEvent.click(saveIn(dialog));

        await waitFor(() => {
          expect(screen.queryByRole("dialog")).toBeNull();
        });
        expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
          params: { path: { id: late.id } },
          body: { context_id: DELEGATE_ID, delegated_to: PERSON, follow_up_date: "2026-12-08" },
        });
      });

      it("sin la zona de la cuenta no muestra la fecha de seguimiento ni deja reprogramarla", async () => {
        get.mockImplementation((path) => {
          if (path === "/me") return new Promise<never>(() => undefined);
          return Promise.resolve(path === "/today" ? todayReply([], [QUOTE]) : otherReply(path));
        });
        renderToday();

        const button = await screen.findByRole("button", {
          name: strings.today.waiting.rescheduleFor(QUOTE.title),
        });
        expect(button).toHaveProperty("disabled", true);
        expect(within(rowOf(QUOTE.title)).queryByText(/seguimiento/)).toBeNull();
      });

      it("manda PATCH con context_id, delegated_to y la fecha nueva", async () => {
        mockToday(todayReply([], [QUOTE]), todayReply([], [QUOTE]));
        patch.mockResolvedValueOnce({
          data: undefined,
          response: new Response(null, { status: 204 }),
        });
        renderToday();

        const dialog = await openWaitingReschedule(QUOTE);
        fill(dialog, strings.delegation.followUpLabel, "2026-12-16");
        fireEvent.click(saveIn(dialog));

        await waitFor(() => {
          expect(screen.queryByRole("dialog")).toBeNull();
        });
        expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
          params: { path: { id: QUOTE.id } },
          body: { context_id: DELEGATE_ID, delegated_to: PERSON, follow_up_date: "2026-12-16" },
        });
      });

      it("al guardar vuelve a pedir Para hoy", async () => {
        mockToday(todayReply([], [QUOTE]), todayReply([], [QUOTE]));
        patch.mockResolvedValueOnce({
          data: undefined,
          response: new Response(null, { status: 204 }),
        });
        renderToday();

        const dialog = await openWaitingReschedule(QUOTE);
        fill(dialog, strings.delegation.followUpLabel, "2026-12-16");
        fireEvent.click(saveIn(dialog));

        await waitFor(() => {
          expect(todayReads()).toHaveLength(2);
        });
      });

      it("si falla el PATCH abre el diálogo de error y deja abierto el de reprogramar", async () => {
        mockToday(todayReply([], [QUOTE]));
        patch.mockResolvedValueOnce({
          error: problem(500),
          response: new Response(null, { status: 500 }),
        });
        renderToday();

        const dialog = await openWaitingReschedule(QUOTE);
        fill(dialog, strings.delegation.followUpLabel, "2026-12-16");
        fireEvent.click(saveIn(dialog));

        const failed = await screen.findByRole("alertdialog");
        expect(within(failed).getByText(strings.today.waiting.errors.rescheduleTitle)).toBeTruthy();
        expect(screen.getByRole("dialog")).toBe(dialog);
      });

      it("Tab no sale del diálogo: del último control vuelve al primero, y Shift+Tab al revés", async () => {
        mockToday(todayReply([], [QUOTE]));
        renderToday();

        const dialog = await openWaitingReschedule(QUOTE);
        const save = saveIn(dialog);
        const first = dialog.querySelector<HTMLElement>("input");

        save.focus();
        fireEvent.keyDown(dialog, { key: "Tab" });
        expect(document.activeElement).toBe(first);

        fireEvent.keyDown(dialog, { key: "Tab", shiftKey: true });
        expect(document.activeElement).toBe(save);
      });

      it("con la fecha vacía Guardar queda deshabilitado", async () => {
        mockToday(todayReply([], [QUOTE]));
        renderToday();

        const dialog = await openWaitingReschedule(QUOTE);
        fill(dialog, strings.delegation.followUpLabel, "");

        expect(saveIn(dialog)).toHaveProperty("disabled", true);
      });
    });

    describe("Reprogramar recordatorio", () => {
      it("abre el diálogo con la fecha y la hora actuales", async () => {
        mockToday(todayReply([], [CALL_BACK]));
        renderToday();

        const dialog = await openWaitingReschedule(CALL_BACK);

        expect(within(dialog).getByLabelText(strings.inbox.dateLabel)).toHaveProperty(
          "value",
          "2026-12-12",
        );
        expect(within(dialog).getByLabelText(strings.inbox.timeLabel)).toHaveProperty(
          "value",
          "17:00",
        );
      });

      it("Tab no sale del diálogo: del último control vuelve al primero, y Shift+Tab al revés", async () => {
        mockToday(todayReply([], [CALL_BACK]));
        renderToday();

        const dialog = await openWaitingReschedule(CALL_BACK);
        const save = saveIn(dialog);
        const first = dialog.querySelector<HTMLElement>("input");

        save.focus();
        fireEvent.keyDown(dialog, { key: "Tab" });
        expect(document.activeElement).toBe(first);

        fireEvent.keyDown(dialog, { key: "Tab", shiftKey: true });
        expect(document.activeElement).toBe(save);
      });

      it("manda PATCH con reminder_at y warn_before_hours, y vuelve a pedir Para hoy", async () => {
        mockToday(todayReply([], [CALL_BACK]), todayReply([], [CALL_BACK]));
        patch.mockResolvedValueOnce({
          data: undefined,
          response: new Response(null, { status: 204 }),
        });
        renderToday();

        const dialog = await openWaitingReschedule(CALL_BACK);
        fill(dialog, strings.inbox.timeLabel, "18:45");
        fireEvent.click(saveIn(dialog));

        await waitFor(() => {
          expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
            params: { path: { id: CALL_BACK.id } },
            body: { reminder: { reminder_at: "2026-12-12T18:45:00-03:00", warn_before_hours: 24 } },
          });
        });
        await waitFor(() => {
          expect(todayReads()).toHaveLength(2);
        });
      });
    });

    describe("Completar", () => {
      it.each([
        ["una delegada", QUOTE, CALL_BACK],
        ["un recordatorio", CALL_BACK, QUOTE],
      ])("en %s manda POST /done y la saca de la lista", async (_kind, done, kept) => {
        mockToday(todayReply([], [QUOTE, CALL_BACK]), todayReply([], [kept]));
        post.mockResolvedValueOnce({ data: {} as never, response: new Response() });
        renderToday();

        fireEvent.click(
          await screen.findByRole("button", {
            name: strings.today.waiting.completeFor(done.title),
          }),
        );

        await waitFor(() => {
          expect(screen.queryByText(done.title)).toBeNull();
        });
        expect(post).toHaveBeenCalledWith("/next-actions/{id}/done", {
          params: { path: { id: done.id } },
        });
        expect(screen.getByText(kept.title)).toBeTruthy();
      });

      it("si falla abre el diálogo de error y la acción sigue en la lista", async () => {
        mockToday(todayReply([], [CALL_BACK]));
        post.mockResolvedValueOnce(failure(500));
        renderToday();

        fireEvent.click(
          await screen.findByRole("button", {
            name: strings.today.waiting.completeFor(CALL_BACK.title),
          }),
        );

        const failed = await screen.findByRole("alertdialog");
        expect(within(failed).getByText(strings.today.waiting.errors.completeTitle)).toBeTruthy();
        expect(screen.getByText(CALL_BACK.title)).toBeTruthy();
      });
    });
  });
});
