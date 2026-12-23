import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { HabitsPage } from "./HabitsPage";
import type { HabitPeriod, TrackedHabit } from "./queries";

vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));

const t = strings.habits;
const saved = {
  id: "id",
  name: "Leer",
  frequency: "monthly",
  goal_days: 10,
  weight: null,
  emoji: null,
  reminder_time: null,
} as const;
const date = "2028-04-30";
const tracked = { ...saved, completed_today: false, completed_days: 0 };
const getList = vi.fn<() => ReturnType<typeof api.GET>>();
const getProgress = vi.fn<() => ReturnType<typeof api.GET>>();
const getArchived = vi.fn<() => ReturnType<typeof api.GET>>();
const monthly = [
  "2027-11-01",
  "2027-12-01",
  "2028-01-01",
  "2028-02-01",
  "2028-03-01",
  "2028-04-01",
];
const weekly = ["2028-03-20", "2028-03-27", "2028-04-03", "2028-04-10", "2028-04-17", "2028-04-24"];

function progress(hasRecords: boolean, currentMonthDays = 0) {
  const periods = (dates: string[], goal: number | null, currentDays: number): HabitPeriod[] =>
    dates.map((starts_on, i) => ({
      starts_on,
      goal_days: goal,
      completed_days: i === dates.length - 1 ? currentDays : 0,
      in_progress: i === dates.length - 1,
    }));
  return {
    data: {
      has_records: hasRecords,
      streak: { current: 0, best: 0, paused: false },
      weekly: periods(weekly, null, Math.min(currentMonthDays, 2)),
      monthly: periods(monthly, 10, currentMonthDays),
    },
    response: new Response(),
  };
}

beforeEach(() => {
  vi.resetAllMocks();
  getProgress.mockResolvedValue(progress(false));
  vi.mocked(api.GET).mockImplementation((path) => {
    if (path === "/habits/{id}/progress") return getProgress();
    if (path === "/habits/archived") return getArchived();
    return getList();
  });
});

afterEach(() => vi.restoreAllMocks());

function show(habits: TrackedHabit[] = [], initialPath = "/habitos") {
  const list = initialPath === "/habitos/archivados" ? getArchived : getList;
  list.mockResolvedValueOnce({ data: { date, habits }, response: new Response() });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <ErrorDialogProvider>
        <MemoryRouter initialEntries={[initialPath]}>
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
  getList.mockResolvedValueOnce({
    data: { date, habits: [tracked] },
    response: new Response(),
  });
  fireEvent.click(editor.getByRole("button", { name: t.create }));
  await screen.findByRole("link", { name: saved.name });
  const list = within(screen.getByRole("region", { name: t.list }));
  expect(list.getByRole("heading", { name: "Leer" })).toBeTruthy();
  expect(list.getByText("10 días por mes")).toBeTruthy();
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  expect(api.POST).toHaveBeenCalledWith("/habits", {
    body: {
      name: "Leer",
      frequency: "monthly",
      goal_days: 10,
      weight: null,
      emoji: null,
      reminder_time: null,
    },
    headers: { "Idempotency-Key": expect.any(String) as unknown },
  });
});

it("marca y deshace el día que vino del servidor, con su avance actualizado", async () => {
  show([tracked]);
  const toggle = await screen.findByRole("button", {
    name: t.todayFor(saved.name),
    pressed: false,
  });
  expect(screen.getByText(/30 de abril de 2028/).getAttribute("datetime")).toBe(date);

  vi.mocked(api.PUT).mockResolvedValue({ response: new Response(null, { status: 204 }) });
  getList.mockResolvedValueOnce({
    data: { date, habits: [{ ...tracked, completed_today: true, completed_days: 1 }] },
    response: new Response(),
  });
  await screen.findByText(t.trackingEmpty);
  getProgress.mockResolvedValueOnce(progress(true, 1));
  fireEvent.click(toggle);
  await screen.findByRole("button", { name: t.todayFor(saved.name), pressed: true });
  const detail = within(screen.getByRole("region", { name: saved.name }));
  expect(detail.getByText("1 de 10 días")).toBeTruthy();
  expect(
    await detail.findByText("abril de 2028 · 1 día · Objetivo 10 días · En curso"),
  ).toBeTruthy();

  getList.mockResolvedValueOnce({
    data: { date, habits: [tracked] },
    response: new Response(),
  });
  expect(detail.getByText(t.doneToday)).toBeTruthy();
  fireEvent.click(detail.getByRole("button", { name: t.undoToday }));
  await screen.findByRole("button", { name: t.todayFor(saved.name), pressed: false });
  expect(detail.queryByText(t.doneToday)).toBeNull();
  expect(detail.getByRole("button", { name: t.markToday })).toBeTruthy();
  expect(detail.getByText("0 de 10 días")).toBeTruthy();
  expect(await detail.findByText(t.trackingEmpty)).toBeTruthy();
  const params = { path: { id: saved.id } };
  expect(api.PUT).toHaveBeenNthCalledWith(1, "/habits/{id}/today", {
    params,
    body: { date, completed: true },
    signal: undefined,
  });
  expect(api.PUT).toHaveBeenNthCalledWith(2, "/habits/{id}/today", {
    params,
    body: { date, completed: false },
    signal: undefined,
  });
});

it("actualiza el listado y avisa si cambió el día de la cuenta", async () => {
  show([tracked]);
  const toggle = await screen.findByRole("button", {
    name: t.todayFor(saved.name),
    pressed: false,
  });
  vi.mocked(api.PUT).mockResolvedValueOnce({
    response: new Response(null, { status: 409 }),
    error: {
      status: 409,
      title: "Cambió el día",
      type: "https://example.test/habit-day-changed",
      code: "habit-day-changed",
    },
  });
  const newDate = "2028-05-01";
  getList.mockResolvedValueOnce({
    data: { date: newDate, habits: [tracked] },
    response: new Response(),
  });
  fireEvent.click(toggle);
  expect(await screen.findByText(t.dayChanged)).toBeTruthy();
  expect(screen.getByText(/1 de mayo de 2028/).getAttribute("datetime")).toBe(newDate);
  expect(api.PUT).toHaveBeenCalledTimes(1);
});

it("alterna meses y semanas y muestra el objetivo solo en la frecuencia del hábito", async () => {
  getProgress.mockResolvedValue(progress(true, 12));
  show([tracked]);
  const chart = within(await screen.findByRole("region", { name: t.tracking }));
  expect(await chart.findByRole("button", { name: t.periods.monthly, pressed: true })).toBeTruthy();
  expect(chart.getByText("abril de 2028 · 12 días · Objetivo 10 días · En curso")).toBeTruthy();
  expect(chart.getByText("Objetivo · 10 días")).toBeTruthy();

  fireEvent.click(chart.getByRole("button", { name: t.periods.weekly }));
  expect(chart.getByRole("button", { name: t.periods.weekly, pressed: true })).toBeTruthy();
  expect(chart.getByText("Semana del 24 de abril de 2028 · 2 días · En curso")).toBeTruthy();
  expect(chart.queryByText("Objetivo · 10 días")).toBeNull();
  expect(getProgress).toHaveBeenCalledTimes(1);
});

function mobile() {
  const matchMedia = window.matchMedia.bind(window);
  vi.spyOn(window, "matchMedia").mockImplementation((query) => {
    const media = matchMedia(query);
    Object.defineProperty(media, "matches", { value: false });
    return media;
  });
}

it("en móvil abre el detalle del hábito y vuelve al listado", async () => {
  mobile();
  show([tracked]);
  const card = await screen.findByRole("link", { name: saved.name });
  expect(getProgress).not.toHaveBeenCalled();
  fireEvent.click(card);
  const title = await screen.findByRole("heading", { level: 1, name: saved.name });
  expect(document.activeElement).toBe(title);
  expect(await screen.findByText(t.trackingEmpty)).toBeTruthy();
  fireEvent.click(screen.getByRole("link", { name: t.title }));
  expect(await screen.findByRole("link", { name: saved.name })).toBeTruthy();
  expect(screen.queryByRole("region", { name: t.tracking })).toBeNull();
});

it("precarga el hábito y cancela la edición de escritorio sin guardar", async () => {
  show([tracked]);
  const edit = await screen.findByRole("button", { name: t.edit });
  fireEvent.click(edit);
  const editor = within(await screen.findByRole("dialog", { name: t.editTitle }));
  const name = editor.getByRole<HTMLInputElement>("textbox", { name: t.name });
  expect(name.value).toBe(saved.name);
  expect(editor.getByRole<HTMLInputElement>("radio", { name: t.frequencies.monthly }).checked).toBe(
    true,
  );
  const goal = editor.getByRole<HTMLInputElement>("spinbutton", { name: t.goal });
  expect(goal.value).toBe("10");
  fireEvent.change(name, { target: { value: "Leer ficción" } });
  fireEvent.click(editor.getByRole("radio", { name: t.frequencies.weekly }));
  fireEvent.click(editor.getByRole("button", { name: t.saveChanges }));
  expect(editor.getByText(t.goalError(7))).toBeTruthy();
  expect(api.PUT).not.toHaveBeenCalled();
  fireEvent.change(goal, { target: { value: "4" } });
  expect(editor.getByText(/4 días por semana empieza el 1 de mayo de 2028/)).toBeTruthy();
  fireEvent.click(editor.getByRole("button", { name: t.cancel }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(await screen.findByRole("link", { name: saved.name })).toBeTruthy();
  expect(api.PUT).not.toHaveBeenCalled();
});

it("guarda desde el formulario móvil y distingue la meta vigente de la programada", async () => {
  mobile();
  show([{ ...tracked, completed_days: 2, completed_today: true }]);
  fireEvent.click(await screen.findByRole("link", { name: saved.name }));
  fireEvent.click(await screen.findByRole("button", { name: t.edit }));
  const heading = await screen.findByRole("heading", { level: 1, name: t.editTitle });
  expect(document.activeElement).toBe(heading);
  fireEvent.change(screen.getByRole("textbox", { name: t.name }), {
    target: { value: "Leer ficción" },
  });
  fireEvent.change(screen.getByRole("spinbutton", { name: t.goal }), { target: { value: "12" } });
  expect(screen.getByText(/12 días por mes empieza el 1 de mayo de 2028/)).toBeTruthy();

  vi.mocked(api.PUT).mockResolvedValue({ response: new Response(null, { status: 204 }) });
  getList.mockResolvedValue({
    data: {
      date,
      habits: [
        {
          ...tracked,
          name: "Leer ficción",
          completed_days: 2,
          completed_today: true,
          next_goal: { starts_on: "2028-05-01", frequency: "monthly", goal_days: 12 },
        },
      ],
    },
    response: new Response(),
  });
  fireEvent.click(screen.getByRole("button", { name: t.saveChanges }));
  await screen.findByRole("heading", { level: 1, name: "Leer ficción" });
  expect(screen.getByText("2 de 10 días")).toBeTruthy();
  expect(screen.getByText(/12 días por mes empieza el 1 de mayo de 2028/)).toBeTruthy();
  expect(api.PUT).toHaveBeenCalledWith("/habits/{id}", {
    params: { path: { id: saved.id } },
    body: {
      name: "Leer ficción",
      frequency: "monthly",
      goal_days: 12,
      weight: null,
      emoji: null,
      reminder_time: null,
    },
  });
  fireEvent.click(screen.getByRole("button", { name: t.edit }));
  expect((await screen.findByRole<HTMLInputElement>("spinbutton", { name: t.goal })).value).toBe(
    "12",
  );
});

it("archiva desde el detalle activo y permite ver el hábito en Archivados", async () => {
  getProgress.mockResolvedValue(progress(true, 2));
  const habit = { ...tracked, completed_days: 2 };
  show([habit]);
  const archive = await screen.findByRole("button", { name: t.archive });
  expect(screen.queryByRole("button", { name: t.remove })).toBeNull();
  vi.mocked(api.PUT).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 204 }),
  });
  getList.mockResolvedValue({ data: { date, habits: [] }, response: new Response() });
  getArchived.mockResolvedValue({ data: { date, habits: [habit] }, response: new Response() });
  fireEvent.click(archive);

  await screen.findByRole("heading", { name: t.empty });
  expect(await screen.findByText(t.archived)).toBeTruthy();
  expect(api.PUT).toHaveBeenCalledExactlyOnceWith("/habits/{id}/archive", {
    params: { path: { id: saved.id } },
  });
  fireEvent.click(screen.getByRole("link", { name: t.archivedList }));
  expect(await screen.findByRole("link", { name: saved.name })).toBeTruthy();
  expect(
    await screen.findByText("abril de 2028 · 2 días · Objetivo 10 días · En curso"),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: t.remove })).toBeTruthy();
  expect(screen.queryByRole("button", { name: t.edit })).toBeNull();
  expect(screen.queryByRole("button", { name: t.markToday })).toBeNull();
});

it("desarchiva el hábito elegido y vuelve a mostrar sus registros en Mis hábitos", async () => {
  const habit = { ...tracked, completed_days: 2 };
  const other = { ...tracked, id: "otro", name: "Caminar" };
  getProgress.mockResolvedValue(progress(true, 2));
  show([habit, other], "/habitos/archivados");
  const unarchive = await screen.findByRole("button", { name: t.unarchive });
  vi.mocked(api.DELETE).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 204 }),
  });
  getList.mockResolvedValue({ data: { date, habits: [habit] }, response: new Response() });
  getArchived.mockResolvedValue({ data: { date, habits: [other] }, response: new Response() });
  fireEvent.click(unarchive);

  expect(await screen.findByText(t.unarchived)).toBeTruthy();
  expect(screen.queryByRole("link", { name: habit.name })).toBeNull();
  expect(screen.getByRole("link", { name: other.name })).toBeTruthy();
  expect(api.DELETE).toHaveBeenCalledExactlyOnceWith("/habits/{id}/archive", {
    params: { path: { id: saved.id } },
  });

  fireEvent.click(screen.getByRole("link", { name: t.list }));
  expect(await screen.findByRole("link", { name: habit.name })).toBeTruthy();
  expect(
    await screen.findByText("abril de 2028 · 2 días · Objetivo 10 días · En curso"),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: t.edit })).toBeTruthy();
});

async function openDelete() {
  fireEvent.click(await screen.findByRole("button", { name: t.remove }));
  return within(await screen.findByRole("dialog", { name: t.removeTitle(saved.name) }));
}

it.each(["escritorio", "móvil"])(
  "identifica el hábito y conserva el gráfico al cancelar la eliminación en %s",
  async (viewport) => {
    if (viewport === "móvil") mobile();
    getProgress.mockResolvedValue(progress(true, 2));
    show([{ ...tracked, completed_days: 2 }], "/habitos/archivados");
    if (viewport === "móvil")
      fireEvent.click(await screen.findByRole("link", { name: saved.name }));
    const confirmation = await openDelete();
    expect(confirmation.getByText(t.removeConsequence)).toBeTruthy();
    const cancel = confirmation.getByRole("button", { name: t.cancel });
    expect(document.activeElement).toBe(cancel);
    fireEvent.click(cancel);

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: t.remove }));
    expect(
      await screen.findByText("abril de 2028 · 2 días · Objetivo 10 días · En curso"),
    ).toBeTruthy();
    expect(api.DELETE).not.toHaveBeenCalled();
  },
);

it("confirma en móvil y vuelve a Archivados al eliminar el último hábito archivado", async () => {
  mobile();
  show([tracked], "/habitos/archivados");
  fireEvent.click(await screen.findByRole("link", { name: saved.name }));
  const confirmation = await openDelete();
  vi.mocked(api.DELETE).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 204 }),
  });
  getArchived.mockResolvedValue({ data: { date, habits: [] }, response: new Response() });
  fireEvent.click(confirmation.getByRole("button", { name: t.remove }));

  expect(await screen.findByRole("heading", { name: t.emptyArchived })).toBeTruthy();
  expect(screen.getByText(t.removed)).toBeTruthy();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.queryByRole("region", { name: t.tracking })).toBeNull();
  expect(api.DELETE).toHaveBeenCalledExactlyOnceWith("/habits/{id}", {
    params: { path: { id: saved.id } },
  });
});

it("muestra distintas metas históricas y conserva la leyenda cuando el período actual no tiene meta", async () => {
  const snapshot = progress(true, 12);
  snapshot.data.weekly[3].goal_days = 3;
  snapshot.data.weekly[4].goal_days = 4;
  getProgress.mockResolvedValue(snapshot);
  show([tracked]);
  const chart = within(await screen.findByRole("region", { name: t.tracking }));
  fireEvent.click(await chart.findByRole("button", { name: t.periods.weekly }));
  expect(chart.getByText("Semana del 10 de abril de 2028 · 0 días · Objetivo 3 días")).toBeTruthy();
  expect(chart.getByText("Semana del 17 de abril de 2028 · 0 días · Objetivo 4 días")).toBeTruthy();
  expect(chart.getByText("Semana del 24 de abril de 2028 · 2 días · En curso")).toBeTruthy();
  expect(chart.getByText(t.goal)).toBeTruthy();
});

it("muestra la mejor racha antes que la actual y avisa la pausa con texto", async () => {
  const snapshot = progress(true, 2);
  snapshot.data.streak = { current: 1, best: 4, paused: true };
  getProgress.mockResolvedValueOnce(snapshot);
  show([tracked]);
  const tracking = within(await screen.findByRole("region", { name: t.tracking }));
  await tracking.findByText(t.streakPaused);
  const texts = (role: string) => tracking.getAllByRole(role).map((node) => node.textContent);
  expect(texts("term")).toEqual([t.bestStreak, t.currentStreak]);
  expect(texts("definition")).toEqual(["4 períodos", "1 período", t.streakPaused]);
});

it("actualiza la racha al marcar hoy", async () => {
  getProgress.mockResolvedValueOnce(progress(true, 9));
  const done = progress(true, 10);
  done.data.streak = { current: 1, best: 1, paused: false };
  show([tracked]);
  expect(await screen.findAllByText("0 períodos")).toHaveLength(2);
  getProgress.mockResolvedValue(done);
  getList.mockResolvedValue({
    data: { date, habits: [{ ...tracked, completed_today: true, completed_days: 10 }] },
    response: new Response(),
  });
  vi.mocked(api.PUT).mockResolvedValueOnce({ response: new Response(null, { status: 204 }) });

  fireEvent.click(screen.getByRole("button", { name: t.todayFor(saved.name) }));
  await screen.findByText("🔥");
  const values = () => screen.getAllByRole("definition").map((node) => node.textContent);
  expect(values()).toEqual(["1 período 🎉", "1 período 🔥"]);
});

it("celebra solo cuando la racha activa iguala la mejor", async () => {
  const snapshot = progress(true, 10);
  snapshot.data.streak = { current: 2, best: 4, paused: false };
  getProgress.mockResolvedValueOnce(snapshot);
  show([tracked]);
  await screen.findByText("🔥");
  const values = screen.getAllByRole("definition").map((node) => node.textContent);
  expect(values).toEqual(["4 períodos", "2 períodos 🔥"]);
});

it("permite reintentar la carga del gráfico", async () => {
  getProgress.mockResolvedValueOnce({
    response: new Response(null, { status: 503 }),
    error: { type: "about:blank", title: "Indisponible", status: 503, code: "unavailable" },
  });
  show([tracked]);
  const chart = within(await screen.findByRole("region", { name: t.tracking }));
  expect((await chart.findByRole("alert")).textContent).toBe(t.progressError);
  fireEvent.click(chart.getByRole("button", { name: strings.errors.retry }));
  expect(await chart.findByText(t.trackingEmpty)).toBeTruthy();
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

const suggested = { ...tracked, suggestion: { completed_days: 1, expected_days: 4 } };

it("sugiere ajustar el objetivo solo si el hábito lo tiene", async () => {
  show([suggested]);
  const link = await screen.findByRole("link", { name: t.suggestionFor(saved.name) });
  expect(link.textContent).toBe(t.suggestion);
});

it("no muestra sugerencia si el hábito no la trae", async () => {
  show([tracked]);
  expect(await screen.findByRole("link", { name: saved.name })).toBeTruthy();
  expect(screen.queryByText(t.suggestion)).toBeNull();
});

it("explica el cumplimiento en el detalle con los números del servidor", async () => {
  show([suggested]);
  const detail = within(await screen.findByRole("region", { name: saved.name }));
  expect(detail.getByText("En las últimas 4 semanas cumpliste 1 de 4 días.")).toBeTruthy();
  expect(detail.getByRole("link", { name: t.suggestion })).toBeTruthy();
});

it("en escritorio, la sugerencia abre el editor con la meta enfocada y el foco vuelve al enlace al cerrar", async () => {
  show([suggested]);
  const link = await screen.findByRole("link", { name: t.suggestionFor(saved.name) });
  fireEvent.click(link);
  const editor = within(await screen.findByRole("dialog", { name: t.editTitle }));
  expect(document.activeElement).toBe(editor.getByRole("spinbutton", { name: t.goal }));
  fireEvent.click(editor.getByRole("button", { name: t.cancel }));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  expect(document.activeElement).toBe(link);
});

it("en escritorio, desde el detalle también abre el editor con la meta enfocada", async () => {
  show([suggested]);
  const detail = within(await screen.findByRole("region", { name: saved.name }));
  fireEvent.click(detail.getByRole("link", { name: t.suggestion }));
  const editor = within(await screen.findByRole("dialog", { name: t.editTitle }));
  expect(document.activeElement).toBe(editor.getByRole("spinbutton", { name: t.goal }));
});

it("en escritorio, el botón Editar no enfoca la meta", async () => {
  show([suggested]);
  fireEvent.click(await screen.findByRole("button", { name: t.edit }));
  const editor = within(await screen.findByRole("dialog", { name: t.editTitle }));
  expect(document.activeElement).not.toBe(editor.getByRole("spinbutton", { name: t.goal }));
});

it("en móvil, la sugerencia abre el editor con la meta enfocada", async () => {
  mobile();
  show([suggested]);
  fireEvent.click(await screen.findByRole("link", { name: t.suggestionFor(saved.name) }));
  await screen.findByRole("heading", { level: 1, name: t.editTitle });
  expect(document.activeElement).toBe(screen.getByRole("spinbutton", { name: t.goal }));
});

it("en móvil, el botón Editar deja el foco en el título", async () => {
  mobile();
  show([suggested]);
  fireEvent.click(await screen.findByRole("link", { name: saved.name }));
  fireEvent.click(await screen.findByRole("button", { name: t.edit }));
  const heading = await screen.findByRole("heading", { level: 1, name: t.editTitle });
  expect(document.activeElement).toBe(heading);
});

it("marcar hoy no queda bloqueado por la sugerencia y la quita al refrescar", async () => {
  show([suggested]);
  vi.mocked(api.PUT).mockResolvedValueOnce({ response: new Response(null, { status: 204 }) });
  getList.mockResolvedValueOnce({
    data: { date, habits: [{ ...tracked, completed_today: true, completed_days: 2 }] },
    response: new Response(),
  });
  fireEvent.click(await screen.findByRole("button", { name: t.todayFor(saved.name) }));
  await screen.findByRole("button", { name: t.todayFor(saved.name), pressed: true });
  expect(api.PUT).toHaveBeenCalledTimes(1);
  expect(screen.queryByRole("link", { name: t.suggestionFor(saved.name) })).toBeNull();
});

it("muestra el cumplimiento del día sobre todos los activos, redondeado hacia abajo", async () => {
  show(["a", "b", "c"].map((id) => ({ ...tracked, id, name: id, completed_today: id !== "c" })));
  const ring = await screen.findByRole("img", { name: "Hoy: 2 de 3 hábitos (66 %)" });
  expect(ring.textContent).toBe("");
  expect(ring.dataset.tip).toBe("66 %");
  expect(ring.tabIndex).toBe(0);
  expect(ring.style.getPropertyValue("--percent")).toBe("66");
});

it("actualiza el cumplimiento al marcar hoy", async () => {
  show([tracked]);
  expect(await screen.findByRole("img", { name: "Hoy: 0 de 1 hábito (0 %)" })).toBeTruthy();
  vi.mocked(api.PUT).mockResolvedValue({ response: new Response(null, { status: 204 }) });
  getList.mockResolvedValueOnce({
    data: { date, habits: [{ ...tracked, completed_today: true, completed_days: 1 }] },
    response: new Response(),
  });
  fireEvent.click(screen.getByRole("button", { name: t.todayFor(saved.name), pressed: false }));
  expect(await screen.findByRole("img", { name: "Hoy: 1 de 1 hábito (100 %)" })).toBeTruthy();
});

it("no muestra el cumplimiento sin hábitos activos ni en Archivados", async () => {
  show();
  await screen.findByRole("heading", { name: t.empty });
  expect(screen.queryByRole("img", { name: /^Hoy: / })).toBeNull();
  cleanup();
  show([tracked], "/habitos/archivados");
  await screen.findByRole("link", { name: saved.name });
  expect(screen.queryByRole("img", { name: /^Hoy: / })).toBeNull();
});

it("pondera el cumplimiento del día: sin peso cuenta como 1 y el porcentaje se redondea hacia abajo", async () => {
  show([
    { ...tracked, id: "a", name: "a", weight: 3, completed_today: true },
    { ...tracked, id: "b", name: "b", weight: 1, completed_today: false },
    { ...tracked, id: "c", name: "c", completed_today: true },
  ]);
  // Hechos: 3 + 1 de 5 pesos (80 %). La cuenta sigue siendo 2 de 3.
  expect(await screen.findByRole("img", { name: "Hoy: 2 de 3 hábitos (80 %)" })).toBeTruthy();
  cleanup();
  // 2 de 3 pesos iguales: 66,7 % se muestra como 66 %, no 67 %.
  show([
    { ...tracked, id: "a", name: "a", weight: 2, completed_today: true },
    { ...tracked, id: "b", name: "b", weight: 2, completed_today: true },
    { ...tracked, id: "c", name: "c", weight: 2, completed_today: false },
  ]);
  expect(await screen.findByRole("img", { name: "Hoy: 2 de 3 hábitos (66 %)" })).toBeTruthy();
  cleanup();
  // 100 hecho y 1 pendiente: 99,0 % se muestra como 99 %, no como 100 %.
  show([
    { ...tracked, id: "a", name: "a", weight: 100, completed_today: true },
    { ...tracked, id: "b", name: "b", weight: 1, completed_today: false },
  ]);
  expect(await screen.findByRole("img", { name: "Hoy: 1 de 2 hábitos (99 %)" })).toBeTruthy();
});

it("valida el peso entre 1 y 100 y muestra el error del servidor", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: t.create }));
  const editor = within(await screen.findByRole("dialog", { name: t.add }));
  const weight = editor.getByRole<HTMLInputElement>("textbox", { name: t.weight });
  fireEvent.change(editor.getByRole("textbox", { name: t.name }), { target: { value: "Leer" } });
  fireEvent.change(editor.getByRole("spinbutton", { name: t.goal }), { target: { value: "2" } });
  for (const value of ["0", "1.5", "-1", "101"]) {
    fireEvent.change(weight, { target: { value } });
    fireEvent.click(editor.getByRole("button", { name: t.create }));
    expect(editor.getByRole("alert").textContent).toBe(t.weightError);
    expect(weight.getAttribute("aria-describedby")).toBe("habit-weight-hint habit-weight-error");
    expect(api.POST).not.toHaveBeenCalled();
  }

  vi.mocked(api.POST).mockResolvedValueOnce({
    response: new Response(null, { status: 422 }),
    error: {
      status: 422,
      title: "Datos inválidos",
      type: "https://example.test/validation-error",
      code: "validation-error",
      errors: [{ field: "weight", message: t.weightError }],
    },
  });
  fireEvent.change(weight, { target: { value: "50" } });
  fireEvent.click(editor.getByRole("button", { name: t.create }));
  expect(await editor.findByText(t.weightError)).toBeTruthy();
  expect(weight.getAttribute("aria-describedby")).toBe("habit-weight-hint habit-weight-error");
});

it("el alta con peso lo manda; sin peso manda null", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: t.create }));
  const editor = within(await screen.findByRole("dialog", { name: t.add }));
  fireEvent.change(editor.getByRole("textbox", { name: t.name }), { target: { value: "Leer" } });
  fireEvent.change(editor.getByRole("spinbutton", { name: t.goal }), { target: { value: "2" } });
  fireEvent.change(editor.getByRole("textbox", { name: t.weight }), { target: { value: "40" } });
  vi.mocked(api.POST).mockResolvedValueOnce({
    data: { ...saved, frequency: "weekly", goal_days: 2, weight: 40 },
    response: new Response(),
  });
  getList.mockResolvedValueOnce({ data: { date, habits: [] }, response: new Response() });
  fireEvent.click(editor.getByRole("button", { name: t.create }));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  expect(api.POST).toHaveBeenCalledWith("/habits", {
    body: {
      name: "Leer",
      frequency: "weekly",
      goal_days: 2,
      weight: 40,
      emoji: null,
      reminder_time: null,
    },
    headers: { "Idempotency-Key": expect.any(String) as unknown },
  });
});

it("al editar carga el peso actual y dejarlo vacío lo quita al guardar", async () => {
  show([{ ...tracked, weight: 25 }]);
  fireEvent.click(await screen.findByRole("button", { name: t.edit }));
  const weight = await screen.findByRole<HTMLInputElement>("textbox", { name: t.weight });
  expect(weight.value).toBe("25");
  fireEvent.change(weight, { target: { value: "" } });

  vi.mocked(api.PUT).mockResolvedValue({ response: new Response(null, { status: 204 }) });
  getList.mockResolvedValue({ data: { date, habits: [tracked] }, response: new Response() });
  fireEvent.click(screen.getByRole("button", { name: t.saveChanges }));
  await waitFor(() => {
    expect(api.PUT).toHaveBeenCalledWith("/habits/{id}", {
      params: { path: { id: saved.id } },
      body: {
        name: "Leer",
        frequency: "monthly",
        goal_days: 10,
        weight: null,
        emoji: null,
        reminder_time: null,
      },
    });
  });
});

it("el ajuste sugerido guarda con el peso actual del hábito", async () => {
  show([{ ...suggested, weight: 25 }]);
  fireEvent.click(await screen.findByRole("link", { name: t.suggestionFor(saved.name) }));
  const goal = await screen.findByRole("spinbutton", { name: t.goal });
  fireEvent.change(goal, { target: { value: "4" } });

  vi.mocked(api.PUT).mockResolvedValue({ response: new Response(null, { status: 204 }) });
  getList.mockResolvedValue({
    data: { date, habits: [{ ...suggested, weight: 25 }] },
    response: new Response(),
  });
  fireEvent.click(screen.getByRole("button", { name: t.saveChanges }));
  await waitFor(() => {
    expect(api.PUT).toHaveBeenCalledWith("/habits/{id}", {
      params: { path: { id: saved.id } },
      body: {
        name: "Leer",
        frequency: "monthly",
        goal_days: 4,
        weight: 25,
        emoji: null,
        reminder_time: null,
      },
    });
  });
});

it("un peso a medio escribir no se guarda como sin peso", async () => {
  show([{ ...tracked, weight: 25 }]);
  fireEvent.click(await screen.findByRole("button", { name: t.edit }));
  const weight = await screen.findByRole<HTMLInputElement>("textbox", { name: t.weight });
  fireEvent.change(weight, { target: { value: "-" } });
  fireEvent.click(screen.getByRole("button", { name: t.saveChanges }));
  expect(await screen.findByText(t.weightError)).toBeTruthy();
  expect(api.PUT).not.toHaveBeenCalled();
});

it("muestra el emoji en la lista, el detalle y Archivados sin cambiar el nombre accesible", async () => {
  show([{ ...tracked, emoji: "📚" }]);
  const link = await screen.findByRole("link", { name: saved.name });
  expect(within(link).getByText("📚").getAttribute("aria-hidden")).toBe("true");
  const detail = within(screen.getByRole("region", { name: saved.name }));
  expect(detail.getByText("📚").getAttribute("aria-hidden")).toBe("true");
});

it("muestra el emoji en Archivados", async () => {
  show([{ ...tracked, emoji: "📚" }], "/habitos/archivados");
  const link = await screen.findByRole("link", { name: saved.name });
  expect(within(link).getByText("📚").getAttribute("aria-hidden")).toBe("true");
});

it("el alta con emoji lo manda recortado; un emoji vacío manda null", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: t.create }));
  const editor = within(await screen.findByRole("dialog", { name: t.add }));
  fireEvent.change(editor.getByRole("textbox", { name: t.name }), { target: { value: "Leer" } });
  fireEvent.change(editor.getByRole("spinbutton", { name: t.goal }), { target: { value: "2" } });
  fireEvent.change(editor.getByRole("textbox", { name: t.emoji }), { target: { value: " 📚 " } });
  vi.mocked(api.POST).mockResolvedValueOnce({
    data: { ...saved, frequency: "weekly", goal_days: 2, emoji: "📚" },
    response: new Response(),
  });
  getList.mockResolvedValueOnce({ data: { date, habits: [] }, response: new Response() });
  fireEvent.click(editor.getByRole("button", { name: t.create }));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  expect(api.POST).toHaveBeenCalledWith("/habits", {
    body: {
      name: "Leer",
      frequency: "weekly",
      goal_days: 2,
      weight: null,
      emoji: "📚",
      reminder_time: null,
    },
    headers: { "Idempotency-Key": expect.any(String) as unknown },
  });
});

it("al editar conserva el emoji si no se toca", async () => {
  show([{ ...tracked, emoji: "📚" }]);
  fireEvent.click(await screen.findByRole("button", { name: t.edit }));
  const emoji = await screen.findByRole<HTMLInputElement>("textbox", { name: t.emoji });
  expect(emoji.value).toBe("📚");

  vi.mocked(api.PUT).mockResolvedValue({ response: new Response(null, { status: 204 }) });
  getList.mockResolvedValue({
    data: { date, habits: [{ ...tracked, emoji: "📚" }] },
    response: new Response(),
  });
  fireEvent.click(screen.getByRole("button", { name: t.saveChanges }));
  await waitFor(() => {
    expect(api.PUT).toHaveBeenCalledWith("/habits/{id}", {
      params: { path: { id: saved.id } },
      body: {
        name: "Leer",
        frequency: "monthly",
        goal_days: 10,
        weight: null,
        emoji: "📚",
        reminder_time: null,
      },
    });
  });
});

it("al editar, dejar el emoji vacío lo quita al guardar", async () => {
  show([{ ...tracked, emoji: "📚" }]);
  fireEvent.click(await screen.findByRole("button", { name: t.edit }));
  fireEvent.change(await screen.findByRole("textbox", { name: t.emoji }), {
    target: { value: "" },
  });

  vi.mocked(api.PUT).mockResolvedValue({ response: new Response(null, { status: 204 }) });
  getList.mockResolvedValue({ data: { date, habits: [tracked] }, response: new Response() });
  fireEvent.click(screen.getByRole("button", { name: t.saveChanges }));
  await waitFor(() => {
    expect(api.PUT).toHaveBeenCalledWith("/habits/{id}", {
      params: { path: { id: saved.id } },
      body: {
        name: "Leer",
        frequency: "monthly",
        goal_days: 10,
        weight: null,
        emoji: null,
        reminder_time: null,
      },
    });
  });
});

it("muestra el error del servidor del emoji junto a su campo", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: t.create }));
  const editor = within(await screen.findByRole("dialog", { name: t.add }));
  const emoji = editor.getByRole<HTMLInputElement>("textbox", { name: t.emoji });
  fireEvent.change(editor.getByRole("textbox", { name: t.name }), { target: { value: "Leer" } });
  fireEvent.change(editor.getByRole("spinbutton", { name: t.goal }), { target: { value: "2" } });
  fireEvent.change(emoji, { target: { value: "🏃🏃" } });
  vi.mocked(api.POST).mockResolvedValueOnce({
    response: new Response(null, { status: 422 }),
    error: {
      status: 422,
      title: "Datos inválidos",
      type: "https://example.test/validation-error",
      code: "validation-error",
      errors: [{ field: "emoji", message: "Ingresá un solo emoji." }],
    },
  });
  fireEvent.click(editor.getByRole("button", { name: t.create }));
  expect(await editor.findByText("Ingresá un solo emoji.")).toBeTruthy();
  expect(emoji.getAttribute("aria-invalid")).toBe("true");
  expect(emoji.getAttribute("aria-describedby")).toBe("habit-emoji-error");
});

it("el ajuste sugerido conserva el emoji y la hora de aviso del hábito", async () => {
  show([{ ...suggested, emoji: "📚", reminder_time: "07:30" }]);
  fireEvent.click(await screen.findByRole("link", { name: t.suggestionFor(saved.name) }));
  const goal = await screen.findByRole("spinbutton", { name: t.goal });
  fireEvent.change(goal, { target: { value: "4" } });

  vi.mocked(api.PUT).mockResolvedValue({ response: new Response(null, { status: 204 }) });
  getList.mockResolvedValue({
    data: { date, habits: [{ ...suggested, emoji: "📚", reminder_time: "07:30" }] },
    response: new Response(),
  });
  fireEvent.click(screen.getByRole("button", { name: t.saveChanges }));
  await waitFor(() => {
    expect(api.PUT).toHaveBeenCalledWith("/habits/{id}", {
      params: { path: { id: saved.id } },
      body: {
        name: "Leer",
        frequency: "monthly",
        goal_days: 4,
        weight: null,
        emoji: "📚",
        reminder_time: "07:30",
      },
    });
  });
});

it("el alta con hora de aviso la manda y aclara que no se envían avisos", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: t.create }));
  const editor = within(await screen.findByRole("dialog", { name: t.add }));
  const time = editor.getByLabelText<HTMLInputElement>(t.reminderTime);
  expect(time.type).toBe("time");
  expect(time.getAttribute("aria-describedby")).toBe("habit-reminder-hint");
  expect(editor.getByText(t.reminderHint).id).toBe("habit-reminder-hint");
  fireEvent.change(editor.getByRole("textbox", { name: t.name }), { target: { value: "Leer" } });
  fireEvent.change(editor.getByRole("spinbutton", { name: t.goal }), { target: { value: "2" } });
  fireEvent.change(time, { target: { value: "07:30" } });
  vi.mocked(api.POST).mockResolvedValueOnce({
    data: { ...saved, reminder_time: "07:30" },
    response: new Response(),
  });
  getList.mockResolvedValueOnce({ data: { date, habits: [] }, response: new Response() });
  fireEvent.click(editor.getByRole("button", { name: t.create }));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  expect(api.POST).toHaveBeenCalledWith("/habits", {
    body: {
      name: "Leer",
      frequency: "weekly",
      goal_days: 2,
      weight: null,
      emoji: null,
      reminder_time: "07:30",
    },
    headers: { "Idempotency-Key": expect.any(String) as unknown },
  });
});

it("muestra la hora de aviso en el detalle con la aclaración", async () => {
  show([{ ...tracked, reminder_time: "21:05" }]);
  const detail = within(await screen.findByRole("region", { name: saved.name }));
  expect(detail.getByText(`${t.reminderDetail("21:05")} ${t.reminderHint}`)).toBeTruthy();
});

it.each([
  ["conserva la hora al editar otro campo", undefined, "21:05"],
  ["cambia la hora", "06:00", "06:00"],
  ["quita la hora al dejarla vacía", "", null],
])("al editar %s", async (_, typed, sent) => {
  show([{ ...tracked, reminder_time: "21:05" }]);
  fireEvent.click(await screen.findByRole("button", { name: t.edit }));
  const time = await screen.findByLabelText<HTMLInputElement>(t.reminderTime);
  expect(time.value).toBe("21:05");
  fireEvent.change(screen.getByRole("textbox", { name: t.name }), {
    target: { value: "Leer más" },
  });
  if (typed !== undefined) fireEvent.change(time, { target: { value: typed } });

  vi.mocked(api.PUT).mockResolvedValue({ response: new Response(null, { status: 204 }) });
  getList.mockResolvedValue({ data: { date, habits: [tracked] }, response: new Response() });
  fireEvent.click(screen.getByRole("button", { name: t.saveChanges }));
  await waitFor(() => {
    expect(api.PUT).toHaveBeenCalledWith("/habits/{id}", {
      params: { path: { id: saved.id } },
      body: {
        name: "Leer más",
        frequency: "monthly",
        goal_days: 10,
        weight: null,
        emoji: null,
        reminder_time: sent,
      },
    });
  });
});

it("una hora a medio escribir no se guarda como sin hora", async () => {
  show([tracked]);
  fireEvent.click(await screen.findByRole("button", { name: t.edit }));
  const time = await screen.findByLabelText<HTMLInputElement>(t.reminderTime);
  // jsdom no marca badInput: el navegador lo hace cuando la hora queda a medio escribir.
  Object.defineProperty(time, "validity", { value: { badInput: true }, configurable: true });
  fireEvent.click(screen.getByRole("button", { name: t.saveChanges }));
  expect(await screen.findByText(t.reminderError)).toBeTruthy();
  expect(time.getAttribute("aria-invalid")).toBe("true");
  expect(document.activeElement).toBe(time);
  expect(api.PUT).not.toHaveBeenCalled();
});

it("muestra el error del servidor de la hora junto a su campo", async () => {
  show([tracked]);
  fireEvent.click(await screen.findByRole("button", { name: t.edit }));
  const time = await screen.findByLabelText<HTMLInputElement>(t.reminderTime);
  vi.mocked(api.PUT).mockResolvedValueOnce({
    response: new Response(null, { status: 422 }),
    error: {
      status: 422,
      title: "Datos inválidos",
      type: "https://example.test/validation-error",
      code: "validation-error",
      errors: [{ field: "reminder_time", message: "Ingresá una hora de 00:00 a 23:59." }],
    },
  });
  fireEvent.click(screen.getByRole("button", { name: t.saveChanges }));
  expect(await screen.findByText("Ingresá una hora de 00:00 a 23:59.")).toBeTruthy();
  expect(time.getAttribute("aria-describedby")).toBe("habit-reminder-hint habit-reminder-error");
});
