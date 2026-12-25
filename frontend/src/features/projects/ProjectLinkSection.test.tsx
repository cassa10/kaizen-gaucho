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
  return { client, invalidate };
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

const areaGroup = (area: Area) => screen.getByRole("group", { name: area.name });
const areaBox = (area: Area) =>
  within(areaGroup(area)).getAllByRole<HTMLInputElement>("checkbox")[0];
const goalBox = (name: RegExp) => screen.getByRole<HTMLInputElement>("checkbox", { name });
const saveButton = () => screen.getByRole<HTMLButtonElement>("button", { name: t.save });

async function expectSaved(body: { area_ids: string[]; goal_ids: string[] }) {
  await waitFor(() => {
    expect(put).toHaveBeenCalledWith("/projects/{id}/link", {
      params: { path: { id: PROJECT.id } },
      body,
    });
  });
}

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

  it("con varias áreas muestra todas, en el orden del proyecto y con sus objetivos", async () => {
    serve();
    renderSection({
      ...LINKED,
      area_ids: [CARRERA.id, SALUD.id, VACIA.id],
      goal_ids: [COMER.id, CORRER.id, PORTFOLIO.id],
    });

    await screen.findByText(SALUD.name);
    const blocks = [...document.querySelectorAll(".project-link-area")].map(
      (block) => block.textContent,
    );
    expect(blocks).toEqual([
      "💼Carrera🎯 Objetivo: Publicar portfolio · Largo plazo",
      "🌱Salud★🎯 Objetivo: Comer mejor · Mediano plazo🎯 Objetivo: Correr 10 km · T1 2027",
      "🌱Hogar",
    ]);
    expect(screen.getAllByRole("button", { name: t.edit })).toHaveLength(1);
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

  it("el título pliega y despliega la tarjeta", async () => {
    serve();
    renderSection(LINKED);
    await screen.findByText(SALUD.name);
    const toggle = screen.getByRole("button", { name: t.title });
    const card = document.getElementById(toggle.getAttribute("aria-controls") ?? "");
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    expect(card?.hidden).toBe(false);

    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(card?.hidden).toBe(true);

    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    expect(card?.hidden).toBe(false);
  });

  it("sin vínculo no hay botón para plegar", async () => {
    serve();
    renderSection(PROJECT);

    expect(await screen.findByText(t.empty)).toBeTruthy();
    expect(screen.queryByRole("button", { name: t.title })).toBeNull();
  });

  it("si el vínculo se quita con la tarjeta plegada, la tarjeta se ve", async () => {
    serve();
    const client = new QueryClient();
    const ui = (project: Project) => (
      <QueryClientProvider client={client}>
        <ErrorDialogProvider>
          <ProjectLinkSection project={project} />
        </ErrorDialogProvider>
      </QueryClientProvider>
    );
    const { rerender } = render(ui(LINKED));
    await screen.findByText(SALUD.name);
    fireEvent.click(screen.getByRole("button", { name: t.title }));

    rerender(ui(PROJECT));

    expect(screen.getByRole("button", { name: t.link }).closest("[hidden]")).toBeNull();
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

  it("muestra una casilla por área con sus objetivos, sin aviso para la que no tiene", async () => {
    serve();
    renderSection(PROJECT);
    await openEditor(t.link);

    expect(screen.getByRole("group", { name: t.intro })).toBeTruthy();
    expect(within(areaGroup(SALUD)).getAllByRole("checkbox")).toHaveLength(3);
    expect(within(areaGroup(CARRERA)).getAllByRole("checkbox")).toHaveLength(2);
    expect(within(areaGroup(VACIA)).getAllByRole("checkbox")).toHaveLength(1);
    expect(screen.queryByText("Esta área no tiene objetivos.")).toBeNull();
    expect(screen.getAllByRole<HTMLInputElement>("checkbox").some((box) => box.checked)).toBe(
      false,
    );
  });

  it("el plazo del objetivo va en su propia línea, sin el punto", async () => {
    serve();
    renderSection(PROJECT);
    await openEditor(t.link);

    const term = (name: RegExp) =>
      goalBox(name).closest("label")?.querySelector(".project-link-term")?.textContent;
    expect(term(/Comer mejor/)).toBe(strings.goals.horizons.medium_term);
    expect(term(/Correr/)).toBe(t.quarter(1, 2027));
    expect(
      screen.getByRole("checkbox", { name: `Comer mejor ${strings.goals.horizons.medium_term}` }),
    ).toBeTruthy();
    expect(screen.queryByText(/ · /)).toBeNull();
  });

  it("las áreas ya vinculadas van primero, y tildar no las reordena", async () => {
    serve();
    renderSection({ ...PROJECT, area_ids: [CARRERA.id] });
    await openEditor(t.edit);

    const order = () =>
      within(screen.getByRole("group", { name: t.intro }))
        .getAllByRole("group")
        .map((group) => group.getAttribute("aria-label"));
    expect(order()).toEqual([CARRERA.name, SALUD.name, VACIA.name]);

    fireEvent.click(areaBox(VACIA));
    fireEvent.click(areaBox(SALUD));
    expect(order()).toEqual([CARRERA.name, SALUD.name, VACIA.name]);
  });

  it("marcar un objetivo marca su área y avisa; otro cambio borra el aviso", async () => {
    serve();
    renderSection(PROJECT);
    await openEditor(t.link);

    fireEvent.click(goalBox(/Comer mejor/));
    expect(areaBox(SALUD).checked).toBe(true);
    expect(statusWith(t.areaChecked(SALUD.name)).textContent).toBe(t.areaChecked(SALUD.name));

    fireEvent.click(goalBox(/Correr/));
    expect(queryStatusWith(t.areaChecked(SALUD.name))).toBeNull();
  });

  it("desmarcar un área desmarca sus objetivos y avisa en singular", async () => {
    serve();
    renderSection(LINKED);
    await openEditor(t.edit);

    fireEvent.click(areaBox(SALUD));

    expect(goalBox(/Comer mejor/).checked).toBe(false);
    const message = "También se desmarcó 1 objetivo de Salud.";
    expect(statusWith(message).textContent).toBe(message);
  });

  it("desmarcar un área con varios objetivos avisa en plural", async () => {
    serve();
    renderSection({ ...LINKED, goal_ids: [COMER.id, CORRER.id] });
    await openEditor(t.edit);

    fireEvent.click(areaBox(SALUD));

    const message = "También se desmarcaron 2 objetivos de Salud.";
    expect(statusWith(message).textContent).toBe(message);
    fireEvent.click(areaBox(SALUD));
    expect(queryStatusWith(message)).toBeNull();
    expect(goalBox(/Comer mejor/).checked).toBe(false);
  });

  it("desmarcar un objetivo deja su área y los demás, y borra el aviso", async () => {
    serve();
    put.mockResolvedValue(ok(PROJECT));
    renderSection(PROJECT);
    await openEditor(t.link);

    fireEvent.click(goalBox(/Comer mejor/));
    fireEvent.click(goalBox(/Correr/));
    fireEvent.click(goalBox(/Publicar portfolio/));
    fireEvent.click(goalBox(/Comer mejor/));

    expect(areaBox(SALUD).checked).toBe(true);
    expect(queryStatusWith(t.areaChecked(CARRERA.name))).toBeNull();
    fireEvent.click(saveButton());
    await expectSaved({ area_ids: [SALUD.id, CARRERA.id], goal_ids: [CORRER.id, PORTFOLIO.id] });
  });

  it.each([
    ["marcar el área", () => areaBox(CARRERA)],
    ["marcar otro objetivo del área", () => goalBox(/Publicar portfolio/)],
  ])("un objetivo movido a un área sin elegir no se marca solo al %s", async (_, box) => {
    serve();
    const { client } = renderSection(LINKED);
    await openEditor(t.edit);

    serve(undefined, [{ ...COMER, area_id: CARRERA.id }, PORTFOLIO]);
    await client.invalidateQueries({ queryKey: ["goals"] });
    await waitFor(() => {
      expect(
        within(areaGroup(CARRERA)).getByRole("checkbox", { name: /Comer mejor/ }),
      ).toBeTruthy();
    });
    fireEvent.click(box());

    expect(areaBox(CARRERA).checked).toBe(true);
    expect(goalBox(/Comer mejor/).checked).toBe(false);
  });

  it("guardar manda todas las áreas y los objetivos elegidos", async () => {
    serve();
    put.mockResolvedValue(ok(PROJECT));
    renderSection(PROJECT);
    await openEditor(t.link);

    fireEvent.click(goalBox(/Comer mejor/));
    fireEvent.click(goalBox(/Publicar portfolio/));
    fireEvent.click(areaBox(VACIA));
    expect(put).not.toHaveBeenCalled();
    fireEvent.click(saveButton());

    await expectSaved({
      area_ids: [SALUD.id, CARRERA.id, VACIA.id],
      goal_ids: [COMER.id, PORTFOLIO.id],
    });
  });

  it("Cancelar no manda nada", async () => {
    serve();
    renderSection(LINKED);
    await openEditor(t.edit);

    fireEvent.click(areaBox(CARRERA));
    fireEvent.click(screen.getByRole("button", { name: strings.projects.cancel }));

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(put).not.toHaveBeenCalled();
  });

  it("guardar sin nada marcado quita el vínculo", async () => {
    serve();
    put.mockResolvedValue(ok(PROJECT));
    renderSection(LINKED);
    await openEditor(t.edit);

    fireEvent.click(areaBox(SALUD));
    fireEvent.click(saveButton());

    await expectSaved({ area_ids: [], goal_ids: [] });
  });

  it("los ids que ya no están en las listas no se eligen ni se mandan", async () => {
    serve([SALUD, VACIA], [CORRER, PORTFOLIO]);
    put.mockResolvedValue(ok(PROJECT));
    renderSection({
      ...LINKED,
      area_ids: [SALUD.id, CARRERA.id],
      goal_ids: [COMER.id, PORTFOLIO.id],
    });
    await openEditor(t.edit);

    expect(areaBox(SALUD).checked).toBe(true);
    expect(goalBox(/Correr/).checked).toBe(false);
    fireEvent.click(saveButton());

    await expectSaved({ area_ids: [SALUD.id], goal_ids: [] });
  });

  it("un objetivo de un área que el proyecto no tiene no se elige", async () => {
    serve();
    renderSection({ ...LINKED, goal_ids: [PORTFOLIO.id] });
    await openEditor(t.edit);

    expect(areaBox(CARRERA).checked).toBe(false);
    expect(goalBox(/Publicar portfolio/).checked).toBe(false);
  });

  it("sin áreas explica y lleva a crear una", async () => {
    serve([], []);
    renderSection(PROJECT);
    await openEditor(t.link);

    expect(screen.getByText(t.noAreas, { exact: false })).toBeTruthy();
    expect(screen.getByRole("link", { name: strings.goals.createArea }).getAttribute("href")).toBe(
      "/planificacion/areas",
    );
    expect(screen.queryByRole("checkbox")).toBeNull();
    expect(screen.getByRole<HTMLButtonElement>("button", { name: t.save }).disabled).toBe(true);
  });

  it("guardar refresca los proyectos y cierra", async () => {
    serve();
    put.mockResolvedValue(ok(LINKED));
    const { invalidate } = renderSection(PROJECT);
    await openEditor(t.link);

    fireEvent.click(goalBox(/Comer mejor/));
    fireEvent.click(saveButton());

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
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
      const box = areaBox(SALUD);
      box.focus();
      fireEvent.click(box);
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

  it("Quitar vínculo manda listas vacías y solo aparece con vínculo", async () => {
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

  it("un 422 muestra el motivo, lo asocia a la lista y conserva la selección", async () => {
    serve();
    put.mockResolvedValue(
      validation([
        { field: "area_ids", message: "El área no existe." },
        { field: "goal_ids", message: "El objetivo es de otra área." },
      ]),
    );
    renderSection(PROJECT);
    await openEditor(t.link);

    fireEvent.click(goalBox(/Comer mejor/));
    fireEvent.click(saveButton());

    const alerts = await screen.findAllByRole("alert");
    expect(alerts.map((alert) => alert.textContent)).toEqual([
      "El área no existe.",
      "El objetivo es de otra área.",
    ]);
    expect(alerts[0].closest("[aria-busy]")).toBeNull();
    expect(screen.getByRole("group", { name: t.intro }).getAttribute("aria-describedby")).toBe(
      alerts.map((alert) => alert.id).join(" "),
    );
    expect(areaBox(SALUD).checked).toBe(true);
    expect(goalBox(/Comer mejor/).checked).toBe(true);
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it.each(["area_ids", "goal_ids"])(
    "un 422 de %s recarga las listas, saca lo borrado y conserva el resto y el mensaje",
    async (field) => {
      serve();
      put.mockImplementation(() => {
        serve([SALUD, VACIA], [COMER, CORRER]);
        return Promise.resolve(validation([{ field, message: "Ya no existe." }]));
      });
      renderSection(PROJECT);
      await openEditor(t.link);

      fireEvent.click(goalBox(/Comer mejor/));
      fireEvent.click(areaBox(CARRERA));
      fireEvent.click(saveButton());

      await waitFor(() => {
        expect(screen.queryByRole("group", { name: CARRERA.name })).toBeNull();
      });
      expect(screen.getByRole("alert").textContent).toBe("Ya no existe.");
      expect(areaBox(SALUD).checked).toBe(true);
      expect(goalBox(/Comer mejor/).checked).toBe(true);
    },
  );

  it("un 404 muestra que el proyecto ya no existe y bloquea guardar", async () => {
    serve();
    put.mockResolvedValue({
      error: { type: "x", title: "x", status: 404, code: "project-not-found" },
      response: new Response(null, { status: 404 }),
    });
    renderSection(PROJECT);
    await openEditor(t.link);

    fireEvent.click(areaBox(SALUD));
    fireEvent.click(screen.getByRole("button", { name: t.save }));

    expect((await screen.findByRole("alert")).textContent).toBe(strings.projectDetail.notFound);
    expect(screen.getByRole<HTMLButtonElement>("button", { name: t.save }).disabled).toBe(true);
  });
});
