import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { MemoryRouter } from "react-router";
import { beforeEach, describe, expect, it, vi, type Mock } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import type { Area } from "../planning/areaQueries";
import type { Goal } from "../planning/goalQueries";
import { PROJECTS_KEY } from "../kanban/queries";
import { ProjectLinkSection } from "./ProjectLinkSection";
import { useProject, type Project } from "./queries";
import { delayNotifications } from "../../test/notifyDelay";
import { queryStatusWith, statusWith } from "../../test/status";
import { throwOnLoadFailure } from "../../state/queryClient";

vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), PUT: vi.fn() } }));

const get = vi.mocked(api.GET) as unknown as Mock<
  (path: string, ...rest: unknown[]) => Promise<unknown>
>;
const put = vi.mocked(api.PUT) as unknown as Mock<
  (path: string, init?: unknown) => Promise<unknown>
>;
const t = strings.projectLink;

const SALUD: Area = {
  id: "a0000000-0000-4000-8000-000000000001",
  name: "Salud",
  color: "green",
  emoji: "🌱",
  priority: true,
};
const CARRERA: Area = {
  ...SALUD,
  id: "a0000000-0000-4000-8000-000000000002",
  name: "Carrera",
  color: "celeste",
  emoji: "💼",
  priority: false,
};
const VACIA: Area = {
  ...SALUD,
  id: "a0000000-0000-4000-8000-000000000003",
  name: "Hogar",
  priority: false,
};
const COMER: Goal = {
  id: "b0000000-0000-4000-8000-000000000001",
  title: "Comer mejor",
  area_id: SALUD.id,
  horizon: "medium_term",
  quarter: null,
  year: null,
};
const CORRER: Goal = {
  ...COMER,
  id: "b0000000-0000-4000-8000-000000000002",
  title: "Correr 10 km",
  horizon: "quarter",
  quarter: 1,
  year: 2027,
};
const PORTFOLIO: Goal = {
  ...COMER,
  id: "b0000000-0000-4000-8000-000000000003",
  title: "Publicar portfolio",
  area_id: CARRERA.id,
  horizon: "long_term",
};

const PROJECT: Project = {
  id: "c0000000-0000-4000-8000-000000000001",
  segment_id: "50000000-0000-4000-8000-000000000001",
  area_ids: [],
  goal_ids: [],
  title: "Huerta de verano",
  status: "active",
  description: null,
  target_date: null,
  actions_total: 0,
  actions_done: 0,
  actions_someday: 0,
};
const LINKED: Project = { ...PROJECT, area_ids: [SALUD.id], goal_ids: [COMER.id] };

function ok(data: unknown) {
  return { data: data as never, response: new Response() };
}

function validation(errors: { field: string; message: string }[]) {
  return {
    error: {
      type: "https://kaicho.jocasforge.com.ar/problems/validation-error",
      title: "Error",
      status: 422,
      code: "validation-error",
      errors,
    },
    response: new Response(null, { status: 422 }),
  };
}

function serve(
  areas: Area[] = [SALUD, CARRERA, VACIA],
  goals: Goal[] = [COMER, CORRER, PORTFOLIO],
) {
  get.mockImplementation((path) => {
    if (path === "/areas") return Promise.resolve(ok({ areas, emojis: [] }));
    if (path === "/goals") return Promise.resolve(ok({ goals }));
    throw new Error(`GET inesperado: ${path}`);
  });
}

function renderUi(ui: ReactElement) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, throwOnError: throwOnLoadFailure } },
  });
  const invalidate = vi.spyOn(client, "invalidateQueries");
  render(
    <QueryClientProvider client={client}>
      <ErrorDialogProvider>
        <MemoryRouter>{ui}</MemoryRouter>
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  return { invalidate };
}

function renderSection(project: Project) {
  return renderUi(<ProjectLinkSection project={project} />);
}

/** Como en el detalle del proyecto: el proyecto sale de una consulta del padre, no de un valor fijo. */
function LinkedProject() {
  const project = useProject(PROJECT.id);
  return project.data ? <ProjectLinkSection project={project.data} /> : null;
}

async function openEditor(name: string) {
  const button = await screen.findByRole<HTMLButtonElement>("button", { name });
  await waitFor(() => {
    expect(button.disabled).toBe(false);
  });
  fireEvent.click(button);
  return screen.getByRole("dialog");
}

const areaSelect = () => screen.getByRole<HTMLSelectElement>("combobox", { name: t.area });
const goalSelect = () => screen.getByRole<HTMLSelectElement>("combobox", { name: t.goal });
const optionNames = (select: HTMLElement) =>
  within(select)
    .getAllByRole("option")
    .map((option) => option.textContent);

describe("ProjectLinkSection: vista", () => {
  beforeEach(() => {
    get.mockReset();
    put.mockReset();
  });

  it("con vínculo muestra el área, ★ y el objetivo con su horizonte", async () => {
    serve();
    renderSection(LINKED);

    expect(await screen.findByText(SALUD.name)).toBeTruthy();
    expect(screen.getByText(SALUD.emoji)).toBeTruthy();
    expect(screen.getByRole("img", { name: strings.goals.priority })).toBeTruthy();
    const goalLine = screen.getByText("Comer mejor · Mediano plazo");
    expect(goalLine.textContent).toBe("🎯 Objetivo: Comer mejor · Mediano plazo");
    expect(goalLine.querySelector("[aria-hidden='true']")?.textContent).toBe("🎯");
    expect(screen.getByRole("button", { name: t.edit })).toBeTruthy();
    expect(screen.queryByText(t.empty)).toBeNull();
  });

  it("un objetivo trimestral lleva el trimestre y el año", async () => {
    serve();
    renderSection({ ...LINKED, goal_ids: [CORRER.id] });

    expect(await screen.findByText("Correr 10 km · T1 2027")).toBeTruthy();
  });

  it("con área y sin objetivo no muestra segunda línea", async () => {
    serve();
    renderSection({ ...LINKED, goal_ids: [] });

    expect(await screen.findByText(SALUD.name)).toBeTruthy();
    expect(screen.queryByText(/ · /)).toBeNull();
  });

  it("con varias áreas muestra la primera con un objetivo suyo, no el de otra", async () => {
    serve();
    renderSection({ ...LINKED, area_ids: [SALUD.id, CARRERA.id], goal_ids: [PORTFOLIO.id] });

    expect(await screen.findByText(SALUD.name)).toBeTruthy();
    expect(screen.queryByText(/Publicar portfolio/)).toBeNull();
  });

  it("sin vínculo muestra el aviso y Vincular", async () => {
    serve();
    renderSection(PROJECT);

    expect(await screen.findByText(t.empty)).toBeTruthy();
    expect(screen.getByRole("button", { name: t.link })).toBeTruthy();
    expect(screen.queryByRole("button", { name: t.edit })).toBeNull();
  });

  it("con un área que ya no está en la lista muestra el aviso y Vincular, sin tarjeta vacía", async () => {
    serve([CARRERA], [PORTFOLIO]);
    renderSection(LINKED);

    expect(await screen.findByText(t.empty)).toBeTruthy();
    expect(screen.getByRole("button", { name: t.link })).toBeTruthy();
    expect(screen.queryByRole("button", { name: t.edit })).toBeNull();
  });

  it("mientras cargan las listas no muestra el área ni rompe, y Vincular espera", () => {
    get.mockImplementation(() => new Promise(() => undefined));
    renderSection(LINKED);

    expect(screen.getByRole("heading", { name: t.title })).toBeTruthy();
    expect(screen.queryByText(SALUD.name)).toBeNull();
    expect(screen.getByRole<HTMLButtonElement>("button", { name: t.edit }).disabled).toBe(true);
  });
});

describe("ProjectLinkSection: editor", () => {
  beforeEach(() => {
    get.mockReset();
    put.mockReset();
  });

  it("filtra los objetivos por el área elegida", async () => {
    serve();
    renderSection(PROJECT);
    await openEditor(t.link);

    expect(optionNames(areaSelect())).toEqual([
      t.areaPlaceholder,
      "🌱 Salud ★",
      "💼 Carrera",
      "🌱 Hogar",
    ]);
    expect(screen.getByRole<HTMLButtonElement>("button", { name: t.save }).disabled).toBe(true);

    fireEvent.change(areaSelect(), { target: { value: SALUD.id } });
    expect(optionNames(goalSelect())).toEqual([
      t.noGoal,
      "Comer mejor · Mediano plazo",
      "Correr 10 km · T1 2027",
    ]);
    expect(screen.getByText(t.goalHint)).toBeTruthy();

    fireEvent.change(areaSelect(), { target: { value: CARRERA.id } });
    expect(optionNames(goalSelect())).toEqual([t.noGoal, "Publicar portfolio · Largo plazo"]);
  });

  it("al cambiar de área con un objetivo elegido lo quita y avisa", async () => {
    serve();
    renderSection(LINKED);
    await openEditor(t.edit);
    expect(goalSelect().value).toBe(COMER.id);

    fireEvent.change(areaSelect(), { target: { value: CARRERA.id } });

    expect(goalSelect().value).toBe("");
    expect(statusWith(t.goalReset).textContent).toBe(t.goalReset);
  });

  it("un objetivo que no está en la lista no se elige ni se manda", async () => {
    serve([SALUD, CARRERA, VACIA], [CORRER]);
    put.mockResolvedValue(ok({ ...LINKED, goal_ids: [] }));
    renderSection(LINKED);
    await openEditor(t.edit);

    expect(areaSelect().value).toBe(SALUD.id);
    expect(goalSelect().value).toBe("");
    fireEvent.click(screen.getByRole("button", { name: t.save }));

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/projects/{id}/link", {
        params: { path: { id: LINKED.id } },
        body: { area_ids: [SALUD.id], goal_ids: [] },
      });
    });
  });

  it("un objetivo de otra área que la del proyecto no se elige", async () => {
    serve();
    renderSection({ ...LINKED, goal_ids: [PORTFOLIO.id] });
    await openEditor(t.edit);

    expect(areaSelect().value).toBe(SALUD.id);
    expect(goalSelect().value).toBe("");
  });

  it("el aviso de objetivo quitado vive siempre y solo se llena al cambiar de área", async () => {
    serve();
    renderSection(LINKED);
    await openEditor(t.edit);
    expect(queryStatusWith(t.goalReset)).toBeNull();

    fireEvent.change(areaSelect(), { target: { value: CARRERA.id } });
    expect(statusWith(t.goalReset).textContent).toBe(t.goalReset);
  });

  it("un área sin objetivos deshabilita el objetivo y ofrece crear uno", async () => {
    serve();
    renderSection(PROJECT);
    await openEditor(t.link);

    fireEvent.change(areaSelect(), { target: { value: VACIA.id } });

    expect(goalSelect().disabled).toBe(true);
    expect(screen.getByText(t.noGoals)).toBeTruthy();
    expect(screen.getByRole("link", { name: strings.goals.create }).getAttribute("href")).toBe(
      "/planificacion/objetivos",
    );
    expect(screen.queryByText(t.goalHint)).toBeNull();
  });

  it("sin áreas explica y lleva a crear una", async () => {
    serve([], []);
    renderSection(PROJECT);
    await openEditor(t.link);

    expect(screen.getByText(t.noAreas, { exact: false })).toBeTruthy();
    expect(screen.getByRole("link", { name: strings.goals.createArea }).getAttribute("href")).toBe(
      "/planificacion/areas",
    );
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.getByRole<HTMLButtonElement>("button", { name: t.save }).disabled).toBe(true);
  });

  it("guardar manda el área y el objetivo, refresca los proyectos y cierra", async () => {
    serve();
    put.mockResolvedValue(ok({ ...PROJECT, area_ids: [SALUD.id], goal_ids: [COMER.id] }));
    const { invalidate } = renderSection(PROJECT);
    await openEditor(t.link);

    fireEvent.change(areaSelect(), { target: { value: SALUD.id } });
    fireEvent.change(goalSelect(), { target: { value: COMER.id } });
    fireEvent.click(screen.getByRole("button", { name: t.save }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(put).toHaveBeenCalledWith("/projects/{id}/link", {
      params: { path: { id: PROJECT.id } },
      body: { area_ids: [SALUD.id], goal_ids: [COMER.id] },
    });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: PROJECTS_KEY });
  });

  it("al vincular, el foco queda en el botón de editar aunque el padre tarde en recibir el proyecto", async () => {
    // Query avisa a React con un setTimeout: se demora para que el botón cambie después del próximo cuadro.
    const restore = delayNotifications(100);
    try {
      let server = PROJECT;
      get.mockImplementation((path) => {
        if (path === "/areas") return Promise.resolve(ok({ areas: [SALUD], emojis: [] }));
        if (path === "/goals") return Promise.resolve(ok({ goals: [COMER] }));
        if (path === "/projects/{id}") return Promise.resolve(ok(server));
        throw new Error(`GET inesperado: ${path}`);
      });
      put.mockImplementation(() => {
        server = LINKED;
        return Promise.resolve(ok(LINKED));
      });
      renderUi(<LinkedProject />);
      await openEditor(t.link);
      const select = areaSelect();
      select.focus();
      fireEvent.change(select, { target: { value: SALUD.id } });
      fireEvent.click(screen.getByRole("button", { name: t.save }));
      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      const edit = await screen.findByRole("button", { name: t.edit });
      expect(document.activeElement).toBe(edit);
    } finally {
      restore();
    }
  });

  it("guardar con solo el área manda goal_ids vacía", async () => {
    serve();
    put.mockResolvedValue(ok({ ...PROJECT, area_ids: [CARRERA.id] }));
    renderSection(PROJECT);
    await openEditor(t.link);

    fireEvent.change(areaSelect(), { target: { value: CARRERA.id } });
    fireEvent.click(screen.getByRole("button", { name: t.save }));

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/projects/{id}/link", {
        params: { path: { id: PROJECT.id } },
        body: { area_ids: [CARRERA.id], goal_ids: [] },
      });
    });
  });

  it("Quitar vínculo manda nulls y solo aparece con vínculo", async () => {
    serve();
    put.mockResolvedValue(ok(PROJECT));
    renderSection(LINKED);
    await openEditor(t.edit);

    fireEvent.click(screen.getByRole("button", { name: t.unlink }));

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/projects/{id}/link", {
        params: { path: { id: LINKED.id } },
        body: { area_ids: [], goal_ids: [] },
      });
    });
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
  });

  it("sin vínculo no ofrece Quitar vínculo", async () => {
    serve();
    renderSection(PROJECT);
    await openEditor(t.link);

    expect(screen.queryByRole("button", { name: t.unlink })).toBeNull();
  });

  it("un 422 muestra el motivo junto a su campo y deja el diálogo abierto", async () => {
    serve();
    put.mockResolvedValue(
      validation([{ field: "goal_ids", message: "El objetivo es de otra área." }]),
    );
    renderSection(PROJECT);
    await openEditor(t.link);

    fireEvent.change(areaSelect(), { target: { value: SALUD.id } });
    fireEvent.click(screen.getByRole("button", { name: t.save }));

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toBe("El objetivo es de otra área.");
    expect(alert.closest("[aria-busy]")).toBeNull();
    expect(goalSelect().getAttribute("aria-invalid")).toBe("true");
    expect(goalSelect().getAttribute("aria-describedby")).toBe(alert.id);
    expect(areaSelect().getAttribute("aria-describedby")).toBeNull();
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("un 422 del área la enlaza a su error con aria-describedby", async () => {
    serve();
    put.mockResolvedValue(validation([{ field: "area_ids", message: "El área no existe." }]));
    renderSection(PROJECT);
    await openEditor(t.link);

    fireEvent.change(areaSelect(), { target: { value: SALUD.id } });
    fireEvent.click(screen.getByRole("button", { name: t.save }));

    const alert = await screen.findByRole("alert");
    expect(areaSelect().getAttribute("aria-describedby")).toBe(alert.id);
    expect(goalSelect().getAttribute("aria-describedby")).toBeNull();
  });

  it("un 404 muestra que el proyecto ya no existe y bloquea guardar", async () => {
    serve();
    put.mockResolvedValue({
      error: { type: "x", title: "x", status: 404, code: "project-not-found" },
      response: new Response(null, { status: 404 }),
    });
    renderSection(PROJECT);
    await openEditor(t.link);

    fireEvent.change(areaSelect(), { target: { value: SALUD.id } });
    fireEvent.click(screen.getByRole("button", { name: t.save }));

    expect((await screen.findByRole("alert")).textContent).toBe(strings.projectDetail.notFound);
    expect(screen.getByRole<HTMLButtonElement>("button", { name: t.save }).disabled).toBe(true);
  });
});
