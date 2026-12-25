import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { Link, MemoryRouter, Route, Routes } from "react-router";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { endSession, startSession } from "../../state/session";
import { formatDay } from "../inbox/time";
import { WEEKLY_REVIEWS_KEY, type WeekReview, type WeekReviewInput } from "./queries";
import { ReviewDrafts } from "./ReviewDrafts";
import { ReviewReturn } from "./ReviewReturn";
import { WeeklyReviewPage } from "./WeeklyReviewPage";
import { findStatusWith } from "../../test/status";
import { queryStatusWith, statusWith } from "../../test/status";
import { throwOnLoadFailure } from "../../state/queryClient";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), PUT: vi.fn() } }));

// openapi-fetch tipa GET genérico: la forma de la llamada se tipa a mano.
const get = vi.mocked(api.GET) as unknown as Mock<
  (path: string, ...rest: unknown[]) => Promise<unknown>
>;
const put = vi.mocked(api.PUT);

const copy = strings.review;
const CURRENT = "2026-12-07";
const NEXT = "2026-12-14";
const PAST = "2026-11-30";
const STEP_NAMES = Object.keys(copy.checklist).filter((key) => key !== "legend");

function ok(data: unknown) {
  // El mock no tipa el cuerpo de cada ruta: el tipo real lo fija el cliente generado.
  return { data: data as never, response: new Response() };
}

function fail(status: number, code: string, errors: { field: string; message: string }[] = []) {
  return {
    error: {
      type: `https://kaicho.jocasforge.com.ar/problems/${code}`,
      title: "Problem",
      status,
      code,
      errors,
    },
    response: new Response(null, { status }),
  };
}

/** Nota con lo que mira isUnfiled. */
function note(type: string, pending = false) {
  return { place: { type }, pending };
}

/** Completa los campos que la pantalla todavía no usa. */
function savedGoals(goals: { title: string; progress: number }[]): WeekReview["goals"] {
  return goals.map(({ title, progress }, index) => ({
    id: `goal-${String(index + 1)}`,
    title,
    progress,
    actions: [],
    actions_done: 0,
    actions_total: 0,
    area_ids: [],
    goal_ids: [],
  }));
}

function review(
  weekStart: string,
  checked: string[] = [],
  goals: { title: string; progress: number }[] = [],
): WeekReview {
  return {
    week_start: weekStart,
    checklist: Object.fromEntries(
      STEP_NAMES.map((step) => [step, checked.includes(step)]),
    ) as WeekReview["checklist"],
    goals: savedGoals(goals),
  };
}

const delegated = { kind: "delegated", delegated_to: "Ana", follow_up_date: CURRENT };

/** Proyecto con lo que mira hasNextAction (RN-43). */
function project(done: number, total: number) {
  return { actions_done: done, actions_total: total, actions_someday: 0 };
}

interface Server {
  reviews?: WeekReview[];
  current?: string;
  next?: string;
}

/** Responde por ruta: las revisiones y los datos de cada paso (Inbox, proyectos activos y en pausa, En Espera). */
function mockApi({ reviews = [], current = CURRENT, next = NEXT }: Server = {}) {
  get.mockImplementation((path, ...rest) => {
    if (path === "/weekly-reviews") {
      return Promise.resolve(ok({ current_week_start: current, next_week_start: next, reviews }));
    }
    if (path === "/inbox-items/count") return Promise.resolve(ok({ count: 3 }));
    if (path === "/projects") {
      const { status } = (rest[0] as { params: { query: { status: string } } }).params.query;
      // Activos: uno con próxima acción, uno sin acciones y uno con todas hechas.
      const projects =
        status === "active" ? [project(1, 3), project(0, 0), project(3, 3)] : [project(0, 1)];
      return Promise.resolve(ok({ projects }));
    }
    if (path === "/today") {
      return Promise.resolve(
        ok({
          date: CURRENT,
          actions: [],
          // En Espera cuenta solo las delegadas: los recordatorios tienen su paso.
          waiting: [delegated, delegated, { kind: "reminder" }, { kind: "week" }],
          waiting_tomorrow: [],
        }),
      );
    }
    if (path === "/me") return Promise.resolve(ok({ timezone: "America/Argentina/Buenos_Aires" }));
    if (path === "/reminders") {
      // Uno vencido, el último minuto de la semana en Buenos Aires (ya es lunes en UTC) y el primero de la próxima, que no cuenta.
      const items = [
        { reminder_at: "2026-12-01T12:00:00Z" },
        { reminder_at: "2026-12-14T02:59:00Z" },
        { reminder_at: "2026-12-14T03:00:00Z" },
      ];
      return Promise.resolve(ok({ items }));
    }
    // Cuentan la sin clasificar y la pendiente; las otras ya tienen lugar.
    if (path === "/notes") {
      const notes = [note("unfiled"), note("project", true), note("project"), note("archive")];
      return Promise.resolve(ok({ notes }));
    }
    throw new Error(`GET inesperado: ${path}`);
  });
}

function renderPage() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, throwOnError: throwOnLoadFailure } },
  });
  render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <MemoryRouter initialEntries={["/revision"]}>
          <ReviewReturn />
          <ReviewDrafts>
            <Routes>
              <Route path="/revision" element={<WeeklyReviewPage />} />
              <Route path="/" element={<Link to="/revision">Volver</Link>} />
              <Route path="/recordatorios" element={null} />
            </Routes>
          </ReviewDrafts>
        </MemoryRouter>
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  return queryClient;
}

const saveButton = () => screen.getByRole("button", { name: copy.save });
const step = (name: string) => screen.getByRole("checkbox", { name });
/** Las barras son decorativas (aria-hidden): la primera es la de los pasos y el resto, las de las metas. */
const bars = () =>
  screen
    .queryAllByRole<HTMLProgressElement>("progressbar", { hidden: true })
    .map(({ value, max }) => [value, max]);
const weekButton = (name: string) => screen.getByRole("button", { name });

/** Texto del mensaje que el control referencia con aria-describedby. */
function errorOf(control: HTMLElement): string {
  return document.getElementById(control.getAttribute("aria-describedby") ?? "")?.textContent ?? "";
}

function addGoal(title: string, progress: string, n: number) {
  fireEvent.click(screen.getByRole("button", { name: copy.goals.add }));
  fireEvent.change(screen.getByLabelText(copy.goals.titleFor(n)), { target: { value: title } });
  fireEvent.change(screen.getByLabelText(copy.goals.progressFor(n)), {
    target: { value: progress },
  });
}

describe("WeeklyReviewPage", () => {
  beforeEach(() => {
    get.mockReset();
    put.mockReset();
    startSession("test-token", 900);
  });

  afterEach(() => {
    endSession();
  });

  it("mientras llega la revisión muestra el esqueleto", async () => {
    get.mockImplementation(() => new Promise<never>(() => undefined));
    renderPage();

    expect(await findStatusWith(copy.loading)).toBeTruthy();
    expect(screen.queryByRole("button", { name: copy.save })).toBeNull();
  });

  it("si falla la carga cae en ErrorView, y Reintentar la vuelve a pedir", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    get.mockResolvedValue({ error: undefined, response: new Response(null, { status: 500 }) });
    renderLoadFailure(
      <ReviewDrafts>
        <WeeklyReviewPage />
      </ReviewDrafts>,
    );

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
    mockApi();
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty })).toBeTruthy();
  });

  it("ofrece la semana actual y la próxima que manda el servidor, y arranca en la actual", async () => {
    mockApi();
    renderPage();

    expect(
      await screen.findByRole("heading", { level: 2, name: copy.forWeek(formatDay(CURRENT)) }),
    ).toBeTruthy();
    expect(weekButton(copy.thisWeek).getAttribute("aria-pressed")).toBe("true");
    expect(weekButton(copy.nextWeek).getAttribute("aria-pressed")).toBe("false");

    fireEvent.click(weekButton(copy.nextWeek));

    expect(
      screen.getByRole("heading", { level: 2, name: copy.forWeek(formatDay(NEXT)) }),
    ).toBeTruthy();
    expect(weekButton(copy.nextWeek).getAttribute("aria-pressed")).toBe("true");
    expect(weekButton(copy.thisWeek).getAttribute("aria-pressed")).toBe("false");
  });

  it("muestra los pasos y las metas guardados de la semana", async () => {
    mockApi({
      reviews: [review(CURRENT, ["inbox_empty"], [{ title: "Cerrar el informe", progress: 40 }])],
    });
    renderPage();

    const inbox = await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });
    expect(inbox).toHaveProperty("checked", true);
    expect(step(copy.checklist.goals_reviewed)).toHaveProperty("checked", false);
    expect(screen.getByLabelText(copy.goals.titleFor(1))).toHaveProperty(
      "value",
      "Cerrar el informe",
    );
    expect(screen.getByLabelText(copy.goals.progressFor(1))).toHaveProperty("value", "40");
  });

  it("actualiza el avance al editar y al cambiar de semana", async () => {
    mockApi({ reviews: [review(NEXT, STEP_NAMES)] });
    renderPage();
    await screen.findByText("0 / 7");
    expect(bars()).toEqual([[0, 7]]);
    fireEvent.click(step(copy.checklist.inbox_empty));
    expect(screen.getByText("1 / 7")).toBeTruthy();
    addGoal("Terminar el informe", "65", 1);
    expect(bars()).toEqual([
      [1, 7],
      [65, 100],
    ]);
    fireEvent.click(weekButton(copy.nextWeek));
    expect(screen.getByText("7 / 7")).toBeTruthy();
    expect(bars()).toEqual([[7, 7]]);
    // Abrir una revisión que ya estaba completa no festeja.
    expect(queryStatusWith(copy.completed)).toBeNull();
  });

  it("festeja al tildar el último paso, sin mover el foco, y deja de hacerlo al destildar", async () => {
    mockApi({ reviews: [review(CURRENT, STEP_NAMES.slice(2))] });
    renderPage();
    fireEvent.click(await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty }));
    expect(queryStatusWith(copy.completed)).toBeNull();

    const last = step(copy.checklist.projects_next_action);
    last.focus();
    fireEvent.click(last);
    expect(statusWith(copy.completed)).toBeTruthy();
    expect(document.activeElement).toBe(last);

    fireEvent.click(last);
    expect(queryStatusWith(copy.completed)).toBeNull();
  });

  it("volver a una semana con el borrador completo no festeja de nuevo", async () => {
    mockApi({ reviews: [review(CURRENT, STEP_NAMES.slice(1))] });
    renderPage();
    fireEvent.click(await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty }));
    expect(statusWith(copy.completed)).toBeTruthy();

    fireEvent.click(weekButton(copy.nextWeek));
    fireEvent.click(weekButton(copy.thisWeek));
    expect(screen.getByText("7 / 7")).toBeTruthy();
    expect(queryStatusWith(copy.completed)).toBeNull();
  });

  it("si falla el guardado el mensaje sigue: todavía falta guardar", async () => {
    mockApi({ reviews: [review(CURRENT, STEP_NAMES.slice(1))] });
    put.mockResolvedValueOnce(fail(500, "internal"));
    renderPage();
    fireEvent.click(await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty }));
    fireEvent.click(saveButton());

    expect(await screen.findByText(copy.errors.saveTitle)).toBeTruthy();
    expect(statusWith(copy.completed)).toBeTruthy();
  });

  it("el festejo no impide guardar y se va al guardar, aunque después se edite una meta", async () => {
    mockApi({ reviews: [review(CURRENT, STEP_NAMES.slice(1))] });
    put.mockResolvedValueOnce(ok(review(CURRENT, STEP_NAMES)));
    renderPage();
    fireEvent.click(await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty }));
    expect(statusWith(copy.completed)).toBeTruthy();

    fireEvent.click(saveButton());
    expect(await findStatusWith(copy.saved)).toBeTruthy();
    expect(queryStatusWith(copy.completed)).toBeNull();
    addGoal("Informe", "10", 1);
    expect(queryStatusWith(copy.completed)).toBeNull();
  });

  it("conserva borradores independientes al alternar semanas y volver de un paso", async () => {
    mockApi();
    renderPage();
    fireEvent.click(await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty }));
    addGoal("Informe", "", 1);
    fireEvent.click(weekButton(copy.nextWeek));
    expect(step(copy.checklist.inbox_empty)).toHaveProperty("checked", false);
    addGoal("Archivo", "45", 1);
    fireEvent.click(screen.getByRole("link", { name: copy.links.inbox }));
    fireEvent.click(await screen.findByRole("link", { name: "Volver" }));
    expect(await screen.findByDisplayValue("Archivo")).toBeTruthy();
    expect(screen.getByLabelText(copy.goals.progressFor(1))).toHaveProperty("value", "45");
    fireEvent.click(weekButton(copy.thisWeek));
    expect(step(copy.checklist.inbox_empty)).toHaveProperty("checked", true);
    expect(screen.getByDisplayValue("Informe")).toBeTruthy();
    expect(screen.getByLabelText(copy.goals.progressFor(1))).toHaveProperty("value", "");
    expect(put).not.toHaveBeenCalled();
  });

  it("mantiene el borrador si falla el guardado y vuelve a los datos del servidor al guardar", async () => {
    const reviews: WeekReview[] = [];
    mockApi({ reviews });
    put.mockResolvedValueOnce(fail(500, "internal-error"));
    renderPage();
    await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });
    addGoal("  Informe  ", "30", 1);
    fireEvent.click(saveButton());
    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(copy.errors.saveTitle)).toBeTruthy();
    fireEvent.click(within(failed).getByRole("button", { name: strings.errors.close }));
    fireEvent.click(weekButton(copy.nextWeek));
    fireEvent.click(weekButton(copy.thisWeek));
    expect(screen.getByLabelText(copy.goals.titleFor(1))).toHaveProperty("value", "  Informe  ");
    const saved = review(CURRENT, [], [{ title: "Informe", progress: 30 }]);
    reviews.push(saved);
    put.mockResolvedValueOnce(ok(saved));
    fireEvent.click(saveButton());
    await screen.findByText(copy.saved);
    expect(screen.getByLabelText(copy.goals.titleFor(1))).toHaveProperty("value", "Informe");
    fireEvent.click(step(copy.checklist.inbox_empty));
    expect(screen.queryByText(copy.saved)).toBeNull();
  });

  it.each([
    [
      "editar el título",
      () =>
        fireEvent.change(screen.getByLabelText(copy.goals.titleFor(1)), {
          target: { value: "Otra meta" },
        }),
    ],
    [
      "editar el avance",
      () =>
        fireEvent.change(screen.getByLabelText(copy.goals.progressFor(1)), {
          target: { value: "50" },
        }),
    ],
    [
      "agregar una meta",
      () => fireEvent.click(screen.getByRole("button", { name: copy.goals.add })),
    ],
    [
      "quitar una meta",
      () => fireEvent.click(screen.getByRole("button", { name: copy.goals.removeFor(1) })),
    ],
  ] as const)("oculta la confirmación al %s", async (_, edit) => {
    const saved = review(CURRENT, [], [{ title: "Informe", progress: 30 }]);
    mockApi({ reviews: [saved] });
    put.mockResolvedValueOnce(ok(saved));
    renderPage();
    await screen.findByLabelText(copy.goals.titleFor(1));
    fireEvent.click(saveButton());
    await screen.findByText(copy.saved);

    edit();
    expect(screen.queryByText(copy.saved)).toBeNull();
  });

  it("una respuesta tardía conserva las ediciones posteriores al envío", async () => {
    mockApi();
    let resolve!: (result: ReturnType<typeof ok>) => void;
    put.mockReturnValueOnce(
      new Promise<ReturnType<typeof ok>>((finish) => {
        resolve = finish;
      }),
    );
    renderPage();
    await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });
    addGoal("Original", "10", 1);
    fireEvent.click(saveButton());
    await waitFor(() => {
      expect(put).toHaveBeenCalledOnce();
    });
    fireEvent.change(screen.getByLabelText(copy.goals.titleFor(1)), { target: { value: "Nueva" } });
    resolve(ok(review(CURRENT, [], [{ title: "Original", progress: 10 }])));
    await waitFor(() => {
      expect(saveButton()).toHaveProperty("disabled", false);
    });
    expect(screen.queryByText(copy.saved)).toBeNull();
    fireEvent.click(weekButton(copy.nextWeek));
    fireEvent.click(weekButton(copy.thisWeek));
    expect(screen.getByDisplayValue("Nueva")).toBeTruthy();
  });

  it("al volver con el botón conserva la semana sin cambios y pone el foco en el paso del que se salió", async () => {
    mockApi();
    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: copy.nextWeek }));
    fireEvent.click(screen.getByRole("link", { name: copy.links.inbox }));
    fireEvent.click(screen.getByRole("link", { name: copy.back }));

    expect(weekButton(copy.nextWeek).getAttribute("aria-pressed")).toBe("true");
    expect(document.activeElement).toBe(screen.getByRole("link", { name: copy.links.inbox }));
    // Cambiar de semana después no devuelve el foco al paso.
    weekButton(copy.thisWeek).focus();
    fireEvent.click(weekButton(copy.thisWeek));
    expect(document.activeElement).toBe(weekButton(copy.thisWeek));
  });

  it("vuelve a la semana de la que se salió, no a una elegida en otra visita", async () => {
    mockApi();
    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: copy.nextWeek }));
    fireEvent.click(screen.getByRole("link", { name: copy.links.inbox }));
    fireEvent.click(screen.getByRole("link", { name: "Volver" }));
    expect(weekButton(copy.thisWeek).getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(screen.getByRole("link", { name: copy.links.reminders }));
    fireEvent.click(screen.getByRole("link", { name: copy.back }));
    expect(weekButton(copy.thisWeek).getAttribute("aria-pressed")).toBe("true");
  });

  it("cada paso muestra cuánto hay por revisar y enlaza a su pantalla", async () => {
    mockApi();
    renderPage();
    await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });

    const rows = [
      ["inbox_empty", copy.counts.inbox(3), copy.links.inbox, "/"],
      [
        "projects_next_action",
        copy.counts.projects(2),
        copy.links.projects,
        "/proyectos?filtro=no_next_action",
      ],
      ["waiting_reviewed", copy.counts.waiting(2), copy.links.waiting, "/hoy#today-waiting"],
      ["reminders_reviewed", copy.counts.reminders(2), copy.links.reminders, "/recordatorios"],
      ["paused_reviewed", copy.counts.paused(1), copy.links.paused, "/proyectos?vista=paused"],
      ["notes_placed", copy.counts.notes(2), copy.links.notes, "/aprendizaje/notas?filtro=unfiled"],
    ] as const;
    for (const [name, count, link, href] of rows) {
      const row = step(copy.checklist[name]).closest("div");
      if (!row) throw new Error(`sin fila para ${name}`);
      await within(row).findByText(count);
      expect(within(row).getByRole("link", { name: link }).getAttribute("href")).toBe(href);
    }
    // Las metas se editan en la misma pantalla: ese paso no lleva ni cuenta ni enlace.
    const goals = step(copy.checklist.goals_reviewed).closest("div");
    expect(within(goals as HTMLElement).queryByRole("link")).toBeNull();
  });

  it("si fallan los datos de los pasos (son pistas), la revisión sigue y cada paso queda con su enlace", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    mockApi();
    const withHints = get.getMockImplementation();
    get.mockImplementation((path, ...rest) => {
      if (["/inbox-items/count", "/projects", "/today", "/reminders", "/notes"].includes(path)) {
        return Promise.resolve({ error: undefined, response: new Response(null, { status: 500 }) });
      }
      return withHints?.(path, ...rest) ?? Promise.reject(new Error("sin mock"));
    });
    renderLoadFailure(
      <ReviewDrafts>
        <WeeklyReviewPage />
      </ReviewDrafts>,
    );

    await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });
    for (const [name, link] of [
      ["inbox_empty", copy.links.inbox],
      ["projects_next_action", copy.links.projects],
      ["waiting_reviewed", copy.links.waiting],
      ["reminders_reviewed", copy.links.reminders],
      ["paused_reviewed", copy.links.paused],
      ["notes_placed", copy.links.notes],
    ] as const) {
      const row = step(copy.checklist[name]).closest("div");
      if (!row) throw new Error(`sin fila para ${name}`);
      expect(within(row).getByRole("link", { name: link })).toBeTruthy();
    }
    await waitFor(() => {
      expect(get.mock.calls.filter(([path]) => path === "/today")).toHaveLength(1);
    });
    expect(screen.queryByText(copy.counts.inbox(3))).toBeNull();
    expect(screen.queryByText(copy.counts.notes(2))).toBeNull();
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
    put.mockResolvedValueOnce(ok(review(CURRENT)));
    fireEvent.click(step(copy.checklist.notes_placed));
    fireEvent.click(saveButton());
    expect(await screen.findByText(copy.saved)).toBeTruthy();
  });

  /** Cuántas veces se pidió cada recurso de los pasos (proyectos separados por estado). */
  function hintRequests() {
    const counts: Record<string, number> = {};
    for (const [path, ...rest] of get.mock.calls) {
      if (path === "/weekly-reviews") continue;
      const status =
        path === "/projects"
          ? `?${(rest[0] as { params: { query: { status: string } } }).params.query.status}`
          : "";
      counts[path + status] = (counts[path + status] ?? 0) + 1;
    }
    return counts;
  }

  const ONCE_EACH = {
    "/inbox-items/count": 1,
    "/projects?active": 1,
    "/projects?paused": 1,
    "/today": 1,
    "/reminders": 1,
    "/me": 1,
    "/notes": 1,
  };

  it("en una semana editable pide una sola vez los datos de cada paso", async () => {
    mockApi();
    renderPage();
    await screen.findByText(copy.counts.paused(1));
    expect(hintRequests()).toEqual(ONCE_EACH);
  });

  it("alternar entre esta semana y la próxima no vuelve a pedir los datos de los pasos", async () => {
    mockApi();
    renderPage();
    await screen.findByText(copy.counts.paused(1));

    fireEvent.click(weekButton(copy.nextWeek));
    fireEvent.click(weekButton(copy.thisWeek));
    await screen.findByText(copy.counts.paused(1));
    expect(hintRequests()).toEqual(ONCE_EACH);
  });

  it("al quedar de solo lectura deja de pedir los datos de los pasos", async () => {
    mockApi();
    const queryClient = renderPage();
    await screen.findByText(copy.counts.paused(1));

    mockApi({ current: NEXT, next: "2026-12-21" });
    await act(async () => {
      await queryClient.invalidateQueries({ queryKey: WEEKLY_REVIEWS_KEY });
    });
    await screen.findByText(copy.readOnly);
    get.mockClear();

    // Lo que invalida cualquier otra pantalla (guardar un proyecto, capturar en Inbox…) no puede refrescar acá.
    await act(async () => {
      await queryClient.invalidateQueries();
    });
    expect(hintRequests()).toEqual({});
  });

  it("guarda los pasos y las metas con PUT y avisa", async () => {
    mockApi();
    put.mockResolvedValueOnce(ok(review(CURRENT)));
    renderPage();
    await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });

    fireEvent.click(step(copy.checklist.inbox_empty));
    fireEvent.click(step(copy.checklist.notes_placed));
    fireEvent.click(step(copy.checklist.goals_reviewed));
    addGoal("Cerrar el informe", "40", 1);
    addGoal("Ordenar el archivo", "100", 2);
    fireEvent.click(saveButton());

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/weekly-reviews/{week_start}", {
        params: { path: { week_start: CURRENT } },
        body: {
          checklist: {
            inbox_empty: true,
            projects_next_action: false,
            waiting_reviewed: false,
            reminders_reviewed: false,
            paused_reviewed: false,
            notes_placed: true,
            goals_reviewed: true,
          },
          goals: [
            { title: "Cerrar el informe", progress: 40 },
            { title: "Ordenar el archivo", progress: 100 },
          ],
        },
      });
    });
    await waitFor(() => {
      expect(statusWith(copy.saved).textContent).toBe(copy.saved);
    });
  });

  it("al guardar la semana próxima manda su week_start", async () => {
    mockApi();
    put.mockResolvedValueOnce(ok(review(NEXT)));
    renderPage();
    await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });

    fireEvent.click(weekButton(copy.nextWeek));
    fireEvent.click(saveButton());

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/weekly-reviews/{week_start}", {
        params: { path: { week_start: NEXT } },
        body: { checklist: review(NEXT).checklist, goals: [] },
      });
    });
  });

  it("la revisión guardada queda en la lista: al volver a la semana se ve lo que se guardó", async () => {
    const reviews: WeekReview[] = [];
    mockApi({ reviews });
    // El servidor guarda y desde ahí responde con la revisión nueva.
    put.mockImplementationOnce(((_path: string, { body }: { body: WeekReviewInput }) => {
      const saved = { week_start: CURRENT, ...body, goals: savedGoals(body.goals) };
      reviews.push(saved);
      return Promise.resolve(ok(saved));
    }) as never);
    renderPage();
    await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });

    fireEvent.click(step(copy.checklist.inbox_empty));
    fireEvent.click(saveButton());
    await waitFor(() => {
      expect(statusWith(copy.saved).textContent).toBe(copy.saved);
    });
    fireEvent.click(weekButton(copy.nextWeek));
    fireEvent.click(weekButton(copy.thisWeek));

    expect(step(copy.checklist.inbox_empty)).toHaveProperty("checked", true);
  });

  it("hasta 3 metas, y se pueden quitar", async () => {
    mockApi();
    renderPage();
    await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });

    addGoal("Uno", "0", 1);
    addGoal("Dos", "0", 2);
    addGoal("Tres", "0", 3);
    expect(screen.queryByRole("button", { name: copy.goals.add })).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: copy.goals.removeFor(2) }));

    expect(screen.getByLabelText(copy.goals.titleFor(2))).toHaveProperty("value", "Tres");
    expect(screen.queryByLabelText(copy.goals.titleFor(3))).toBeNull();
    expect(screen.getByRole("button", { name: copy.goals.add })).toBeTruthy();
  });

  it("con 422 marca el campo, muestra el mensaje del servidor al lado y enfoca el título", async () => {
    mockApi();
    const message = "Escribí entre 1 y 200 caracteres.";
    put.mockResolvedValueOnce(fail(422, "validation-error", [{ field: "goals.title", message }]));
    renderPage();
    await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });
    // Solo espacios: pasa el required del navegador y el servidor lo rechaza.
    addGoal("   ", "0", 1);

    fireEvent.click(saveButton());

    const title = screen.getByLabelText(copy.goals.titleFor(1));
    await waitFor(() => {
      expect(errorOf(title)).toBe(message);
    });
    expect(title.getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByLabelText(copy.goals.progressFor(1)).getAttribute("aria-invalid")).toBe(
      "false",
    );
    expect(document.activeElement).toBe(title);
    expect(screen.getByRole("alert").textContent).toBe(copy.errors.invalid(message));
  });

  it("con dos metas y el título de la segunda en blanco, solo esa se marca y se enfoca", async () => {
    mockApi();
    const message = "Escribí entre 1 y 200 caracteres.";
    put.mockResolvedValueOnce(fail(422, "validation-error", [{ field: "goals.title", message }]));
    renderPage();
    await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });
    addGoal("Cerrar el informe", "40", 1);
    fireEvent.click(screen.getByRole("button", { name: copy.goals.add }));
    const first = screen.getByLabelText(copy.goals.titleFor(1));
    const second = screen.getByLabelText(copy.goals.titleFor(2));

    // Vacío: el título es required y el navegador no deja guardar.
    expect(second).toHaveProperty("required", true);
    fireEvent.click(saveButton());
    expect(put).not.toHaveBeenCalled();

    // Solo espacios: llega al servidor, que responde 422 sin decir cuál meta falla.
    fireEvent.change(second, { target: { value: "   " } });
    fireEvent.click(saveButton());

    await waitFor(() => {
      expect(errorOf(second)).toBe(message);
    });
    expect(second.getAttribute("aria-invalid")).toBe("true");
    expect(first.getAttribute("aria-invalid")).toBe("false");
    expect(document.activeElement).toBe(second);
  });

  it("con week-not-editable avisa que esa semana ya no se edita", async () => {
    mockApi();
    put.mockResolvedValueOnce(fail(422, "week-not-editable"));
    renderPage();
    await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });

    fireEvent.click(saveButton());

    expect((await screen.findByRole("alert")).textContent).toBe(copy.errors.notEditable);
  });

  it("si falla el guardado con un 5xx abre el diálogo de error y Reintentar manda la misma revisión", async () => {
    mockApi();
    put
      .mockResolvedValueOnce(fail(500, "internal-error"))
      .mockResolvedValueOnce(ok(review(CURRENT)));
    renderPage();
    await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });

    fireEvent.click(saveButton());

    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(copy.errors.saveTitle)).toBeTruthy();
    fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(put).toHaveBeenCalledTimes(2);
    });
    expect(put.mock.calls[1]).toEqual(put.mock.calls[0]);
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
    expect(statusWith(copy.saved).textContent).toBe(copy.saved);
  });

  it("las semanas pasadas son un historial de solo lectura", async () => {
    mockApi({
      reviews: [
        review(CURRENT),
        review(
          PAST,
          ["inbox_empty", "goals_reviewed"],
          [{ title: "Cerrar el informe", progress: 40 }],
        ),
      ],
    });
    renderPage();

    const history = await screen.findByRole("region", { name: copy.history.title });
    fireEvent.click(step(copy.checklist.inbox_empty));
    const summary = within(history).getByText(copy.history.title);
    expect(summary.closest("details")).toHaveProperty("open", false);
    fireEvent.click(summary);
    const date = within(history).getByText(formatDay(PAST));
    expect(date.tagName).toBe("TIME");
    expect(date.closest("details")).toHaveProperty("open", false);
    fireEvent.click(date);
    expect(date.closest("details")).toHaveProperty("open", true);
    expect(within(history).getAllByText("(" + copy.done + ")")).toHaveLength(2);
    expect(within(history).getAllByText("(" + copy.pending + ")")).toHaveLength(5);
    expect(within(history).getByText(new RegExp(copy.history.stepsDone(2, 7)))).toBeTruthy();
    expect(within(history).getByText(copy.history.goal("Cerrar el informe", 40))).toBeTruthy();
    // Sin campos ni botones: no hay cómo editarla. La semana actual no entra al historial.
    expect(within(history).queryByRole("textbox")).toBeNull();
    expect(within(history).queryByRole("checkbox")).toBeNull();
    expect(within(history).queryByRole("button")).toBeNull();
    expect(within(history).getAllByRole("listitem").length).toBeGreaterThan(0);
    expect(within(history).queryByText(formatDay(CURRENT))).toBeNull();
    fireEvent.click(summary);
    expect(step(copy.checklist.inbox_empty)).toHaveProperty("checked", true);
  });

  /** Revisión guardada con los pasos agregados después (recordatorios y notas) en `value`; los otros cinco, hechos. */
  function withAdded(weekStart: string, value: boolean | null): WeekReview {
    const full = review(weekStart, STEP_NAMES);
    return {
      ...full,
      checklist: { ...full.checklist, reminders_reviewed: value, notes_placed: value },
    };
  }

  it.each([
    ["en null no los muestra", null, 5, 0],
    ["en false los muestra pendientes", false, 7, 2],
  ] as const)("una semana pasada con los pasos agregados %s", async (_, value, total, pending) => {
    mockApi({ reviews: [withAdded(PAST, value)] });
    renderPage();

    const history = await screen.findByRole("region", { name: copy.history.title });
    expect(within(history).getByText(new RegExp(copy.history.stepsDone(5, total)))).toBeTruthy();
    for (const name of [copy.checklist.reminders_reviewed, copy.checklist.notes_placed]) {
      expect(within(history).queryAllByText(name)).toHaveLength(pending / 2);
    }
    expect(within(history).queryAllByText("(" + copy.pending + ")")).toHaveLength(pending);
  });

  it("una semana que pasa a solo lectura con los pasos agregados en null cuenta sobre 5", async () => {
    mockApi({ reviews: [withAdded(CURRENT, null)] });
    const queryClient = renderPage();
    await screen.findByText("5 / 7");

    mockApi({ reviews: [withAdded(CURRENT, null)], current: NEXT, next: "2026-12-21" });
    await act(async () => {
      await queryClient.invalidateQueries({ queryKey: WEEKLY_REVIEWS_KEY });
    });

    expect(await screen.findByText("5 / 5")).toBeTruthy();
    expect(bars()).toEqual([[5, 5]]);
    expect(queryStatusWith(copy.completed)).toBeNull();
    expect(screen.queryByRole("checkbox", { name: copy.checklist.reminders_reviewed })).toBeNull();
    expect(screen.queryByRole("checkbox", { name: copy.checklist.notes_placed })).toBeNull();
  });

  it("la semana actual guardada sin los pasos agregados los muestra sin tildar y guarda false", async () => {
    mockApi({ reviews: [withAdded(CURRENT, null)] });
    put.mockResolvedValueOnce(ok(withAdded(CURRENT, false)));
    renderPage();

    const notes = await screen.findByRole("checkbox", { name: copy.checklist.notes_placed });
    expect(notes).toHaveProperty("checked", false);
    expect(step(copy.checklist.reminders_reviewed)).toHaveProperty("checked", false);
    fireEvent.click(saveButton());

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/weekly-reviews/{week_start}", {
        params: { path: { week_start: CURRENT } },
        body: { checklist: withAdded(CURRENT, false).checklist, goals: [] },
      });
    });
  });

  it("el historial solo tiene semanas anteriores a la actual", async () => {
    // Tras cambiar el día de la revisión puede haber una guardada posterior a la próxima.
    const LATER = "2026-12-21";
    mockApi({
      reviews: [
        review(LATER, [], [{ title: "Futura", progress: 5 }]),
        review(NEXT),
        review(CURRENT),
        review(PAST),
      ],
    });
    renderPage();

    const history = await screen.findByRole("region", { name: copy.history.title });
    expect(within(history).getByText(formatDay(PAST))).toBeTruthy();
    expect(within(history).queryByText(formatDay(LATER))).toBeNull();
    expect(within(history).queryByText(formatDay(NEXT))).toBeNull();
    expect(within(history).queryByText(formatDay(CURRENT))).toBeNull();
  });

  it("sin semanas pasadas dice que no hay", async () => {
    mockApi({ reviews: [review(CURRENT)] });
    renderPage();

    const history = await screen.findByRole("region", { name: copy.history.title });
    expect(within(history).getByText(copy.history.empty)).toBeTruthy();
  });

  it("si la semana que se mira deja de ser editable, queda de solo lectura y sin Guardar", async () => {
    mockApi({ reviews: [review(CURRENT, ["inbox_empty"], [{ title: "Meta", progress: 10 }])] });
    const queryClient = renderPage();
    await screen.findByRole("checkbox", { name: copy.checklist.inbox_empty });
    expect(saveButton()).toBeTruthy();

    // La pestaña quedó abierta y el servidor ya cuenta otra semana como la actual.
    mockApi({
      reviews: [review(CURRENT, ["inbox_empty"], [{ title: "Meta", progress: 10 }])],
      current: NEXT,
      next: "2026-12-21",
    });
    await act(async () => {
      await queryClient.invalidateQueries({ queryKey: WEEKLY_REVIEWS_KEY });
    });

    await waitFor(() => {
      expect(screen.getByText(copy.readOnly)).toBeTruthy();
    });
    expect(step(copy.checklist.inbox_empty)).toHaveProperty("disabled", true);
    expect(step(copy.checklist.inbox_empty)).toHaveProperty("checked", true);
    expect(screen.getByLabelText(copy.goals.titleFor(1))).toHaveProperty("disabled", true);
    expect(screen.getByLabelText(copy.goals.progressFor(1))).toHaveProperty("disabled", true);
    expect(screen.queryByRole("button", { name: copy.save })).toBeNull();
    expect(screen.queryByRole("button", { name: copy.goals.add })).toBeNull();
    expect(screen.queryByRole("button", { name: copy.goals.removeFor(1) })).toBeNull();
    expect(screen.queryByRole("link", { name: copy.links.inbox })).toBeNull();
    expect(weekButton(copy.thisWeek).getAttribute("aria-pressed")).toBe("false");
    expect(weekButton(copy.nextWeek).getAttribute("aria-pressed")).toBe("false");
  });
});
