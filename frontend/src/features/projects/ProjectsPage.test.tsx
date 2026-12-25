import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import {
  draggable,
  dropTargetForElements,
} from "@atlaskit/pragmatic-drag-and-drop/adapter/element-adapter";
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { MemoryRouter } from "react-router";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { ProjectsPage } from "./ProjectsPage";
import type { Area } from "../planning/areaQueries";
import type { Goal } from "../planning/goalQueries";
import type { Project } from "./queries";
import { findStatusWith } from "../../test/status";
import { throwOnLoadFailure } from "../../state/queryClient";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), POST: vi.fn(), PUT: vi.fn() } }));
// El anuncio va a un nodo en body con retardo: se verifica el texto, no el nodo.
vi.mock("@atlaskit/pragmatic-drag-and-drop-live-region", () => ({
  announce: vi.fn(),
  cleanup: vi.fn(),
}));
// Los registros de pdnd se mockean: los tests capturan sus callbacks y los disparan a mano.
const pdnd = vi.hoisted(() => ({ unregister: vi.fn() }));
vi.mock("@atlaskit/pragmatic-drag-and-drop/adapter/element-adapter", () => ({
  draggable: vi.fn(() => pdnd.unregister),
  dropTargetForElements: vi.fn(() => pdnd.unregister),
}));

// openapi-fetch tipa GET genérico: con /projects/{id} en el spec, mock.calls quedaba never. La forma de la llamada se tipa a mano.
const get = vi.mocked(api.GET) as unknown as Mock<
  (path: string, ...rest: unknown[]) => Promise<unknown>
>;
const post = vi.mocked(api.POST);
const put = vi.mocked(api.PUT);

const LABORAL = { id: "50000000-0000-4000-8000-000000000001", name: "Laboral" };
const PERSONAL = { id: "50000000-0000-4000-8000-000000000002", name: "Personal" };
const SALUD: Area = {
  id: "a0000000-0000-4000-8000-000000000001",
  name: "Salud",
  color: "green",
  emoji: "🌱",
  priority: true,
};
const HOGAR: Area = {
  ...SALUD,
  id: "a0000000-0000-4000-8000-000000000002",
  name: "Hogar",
  priority: false,
};

const COMER: Goal = {
  id: "c0000000-0000-4000-8000-000000000001",
  title: "Comer mejor",
  area_id: SALUD.id,
  horizon: "medium_term",
  quarter: null,
  year: null,
};

function project(n: number, overrides: Partial<Project> = {}): Project {
  return {
    id: `b0000000-0000-4000-8000-${String(n).padStart(12, "0")}`,
    segment_id: LABORAL.id,
    area_ids: [],
    goal_ids: [],
    title: `Proyecto ${String(n)}`,
    status: "active",
    description: null,
    target_date: null,
    actions_total: 0,
    actions_done: 0,
    actions_someday: 0,
    ...overrides,
  };
}

function many(count: number, status: Project["status"] = "active"): Project[] {
  return Array.from({ length: count }, (_, i) => project(i + 1, { status }));
}

function ok(data: unknown) {
  // El mock no tipa el cuerpo de cada ruta: el tipo real lo fija el cliente generado.
  return { data: data as never, response: new Response() };
}

function fail(status: number, code: string, errors?: { field: string; message: string }[]) {
  return {
    error: {
      type: `https://kaicho.jocasforge.com.ar/problems/${code}`,
      title: "Error",
      status,
      code,
      errors,
    },
    response: new Response(null, { status }),
  };
}

function segmentsOk() {
  return Promise.resolve(ok({ segments: [LABORAL, PERSONAL] }));
}

/** GET /projects responde la lista del estado pedido; sin lista para ese estado, vacía. */
function mockGets(
  byStatus: Record<string, Project[]>,
  segments: () => Promise<unknown> = segmentsOk,
  defaultSegmentId: string | null = null,
  areas: Area[] = [],
  goals: Goal[] = [],
) {
  get.mockImplementation(((path: string, init?: { params?: { query?: { status?: string } } }) => {
    if (path === "/segments") return segments();
    if (path === "/areas") return Promise.resolve(ok({ areas, emojis: [] }));
    if (path === "/goals") return Promise.resolve(ok({ goals }));
    if (path === "/settings") {
      return Promise.resolve(
        ok({ default_segment_id: defaultSegmentId, weekly_review: null, notebooklm_url: null }),
      );
    }
    if (path === "/projects") {
      return Promise.resolve(ok({ projects: byStatus[init?.params?.query?.status ?? ""] ?? [] }));
    }
    throw new Error(`GET sin mock: ${path}`);
  }) as never);
}

function renderProjects(staleTime = 0, path = "/proyectos") {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime, throwOnError: throwOnLoadFailure } },
  });
  render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <MemoryRouter initialEntries={[path]}>
          <ProjectsPage />
        </MemoryRouter>
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
}

function projectCalls() {
  return get.mock.calls.filter(([path]) => path === "/projects");
}

async function openDialog() {
  fireEvent.click(screen.getByRole("button", { name: strings.projects.newProject }));
  const dialog = screen.getByRole("dialog");
  // Los segmentos ya pueden estar en caché; si no, el select no tiene opciones todavía.
  await within(dialog).findByRole("option", { name: LABORAL.name });
  return dialog;
}

function createButton() {
  return screen.getByRole("button", { name: strings.projects.create });
}

function cancelButton() {
  return screen.getByRole("button", { name: strings.projects.cancel });
}

function chooseSegment(segment: { id: string }) {
  fireEvent.change(screen.getByRole("combobox", { name: strings.projects.segmentLabel }), {
    target: { value: segment.id },
  });
}

function typeTitle(value: string) {
  fireEvent.change(screen.getByRole("textbox", { name: strings.projects.titleLabel }), {
    target: { value },
  });
}

/** Un POST que se resuelve cuando el test lo decide: sirve para ver el estado "enviando". */
function deferredPost() {
  let resolve!: (value: unknown) => void;
  post.mockReturnValueOnce(
    new Promise((r) => {
      resolve = r;
    }),
  );
  return () => {
    resolve({ data: project(9), response: new Response(null, { status: 201 }) });
  };
}

describe("ProjectsPage: listado", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    vi.mocked(announce).mockReset();
  });

  it("lista los activos con su segmento y su progreso redondeado", async () => {
    mockGets({
      active: [
        project(1, { title: "Armar el huerto", actions_total: 4, actions_done: 1 }),
        project(2, {
          title: "Mudanza",
          segment_id: PERSONAL.id,
          actions_total: 3,
          actions_done: 2,
        }),
      ],
    });
    renderProjects();

    const huerto = (await screen.findByText("Armar el huerto")).closest("li");
    const mudanza = screen.getByText("Mudanza").closest("li");
    const bar = screen.getByRole("progressbar", { name: "Armar el huerto" });
    expect(bar.getAttribute("value")).toBe("25");
    expect(bar.getAttribute("aria-valuetext")).toBe("25 % · 4 acciones");
    expect(huerto).not.toBeNull();
    expect(mudanza).not.toBeNull();
    await waitFor(() => {
      expect(within(huerto as HTMLElement).getByText(LABORAL.name)).toBeTruthy();
    });
    expect(within(huerto as HTMLElement).getByText("25 % · 4 acciones")).toBeTruthy();
    expect(within(mudanza as HTMLElement).getByText(PERSONAL.name)).toBeTruthy();
    expect(within(mudanza as HTMLElement).getByText("67 % · 3 acciones")).toBeTruthy();
    expect(get).toHaveBeenCalledWith("/projects", {
      signal: expect.any(AbortSignal) as unknown,
      params: { query: { status: "active" } },
    });
  });

  it("la URL elige la pestaña y el filtro iniciales", async () => {
    mockGets({
      active: [
        project(1, { title: "Armar el huerto", actions_total: 4, actions_done: 1 }),
        project(2, { title: "Mudanza", actions_total: 0, actions_done: 0 }),
      ],
      paused: [project(3, { title: "Curso de cerámica" })],
    });
    renderProjects(0, "/proyectos?vista=paused");
    expect(await screen.findByText("Curso de cerámica")).toBeTruthy();
    cleanup();

    renderProjects(0, "/proyectos?filtro=no_next_action");
    expect(await screen.findByText("Mudanza")).toBeTruthy();
    expect(screen.queryByText("Armar el huerto")).toBeNull();
    cleanup();

    renderProjects(0, "/proyectos?vista=otra");
    expect(await screen.findByText("Armar el huerto")).toBeTruthy();
  });

  it("muestra el área tras el segmento, con ★ si es prioritaria, y nada si no hay vínculo", async () => {
    mockGets(
      {
        active: [
          project(1, { title: "Armar el huerto", area_ids: [SALUD.id] }),
          project(2, { title: "Pintar la pieza", area_ids: [HOGAR.id] }),
          project(3, { title: "Mudanza" }),
        ],
      },
      segmentsOk,
      null,
      [SALUD, HOGAR],
    );
    renderProjects();

    const huerto = (await screen.findByText("Armar el huerto")).closest("li") as HTMLElement;
    const pieza = screen.getByText("Pintar la pieza").closest("li") as HTMLElement;
    const mudanza = screen.getByText("Mudanza").closest("li") as HTMLElement;
    expect(await within(huerto).findByText(SALUD.name)).toBeTruthy();
    expect(within(huerto).getByText(SALUD.emoji)).toBeTruthy();
    expect(within(huerto).getByRole("img", { name: strings.goals.priority })).toBeTruthy();
    expect(within(pieza).getByText(HOGAR.name)).toBeTruthy();
    expect(within(pieza).queryByRole("img", { name: strings.goals.priority })).toBeNull();
    expect(within(mudanza).queryByText(SALUD.name)).toBeNull();
    expect(mudanza.querySelector(".project-area-mark")).toBeNull();
  });

  describe("objetivo en la fila", () => {
    afterEach(() => {
      vi.restoreAllMocks();
    });
    const withGoal = () => {
      mockGets(
        {
          active: [
            project(1, { title: "Armar el huerto", area_ids: [SALUD.id], goal_ids: [COMER.id] }),
            project(2, { title: "Pintar la pieza", area_ids: [HOGAR.id] }),
          ],
        },
        segmentsOk,
        null,
        [SALUD, HOGAR],
        [COMER],
      );
      renderProjects();
    };
    const overflowing = (clipped: boolean) => {
      vi.spyOn(HTMLElement.prototype, "scrollWidth", "get").mockReturnValue(clipped ? 300 : 100);
      vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(100);
    };
    const more = () => screen.queryByRole("button", { name: strings.projects.showGoal });

    it("muestra el título del objetivo tras el área, y nada sin objetivo", async () => {
      overflowing(false);
      withGoal();
      const huerto = (await screen.findByText("Armar el huerto")).closest("li") as HTMLElement;
      const pieza = screen.getByText("Pintar la pieza").closest("li") as HTMLElement;
      const meta = huerto.querySelector(".projects-row-meta") as HTMLElement;
      const goal = await within(meta).findByText(COMER.title);
      expect(
        goal.compareDocumentPosition(meta.querySelector(".project-area-mark") as Element),
      ).toBe(Node.DOCUMENT_POSITION_PRECEDING);
      expect(within(meta).queryByText(/Mediano plazo/)).toBeNull();
      const row = meta.querySelector(".projects-row-goal") as HTMLElement;
      expect(row.textContent).toBe(`🎯Objetivo: ${COMER.title}`);
      expect(row.querySelector("[aria-hidden='true']")?.textContent).toBe("🎯");
      expect(meta.textContent).not.toContain("·");
      expect(pieza.querySelector(".projects-row-goal")).toBeNull();
    });

    it('el botón "…" aparece solo si el título no entra', async () => {
      overflowing(false);
      withGoal();
      await screen.findByText(COMER.title);
      expect(more()).toBeNull();
      cleanup();
      vi.restoreAllMocks();
      overflowing(true);
      withGoal();
      await screen.findByText(COMER.title);
      expect(more()).toBeTruthy();
    });

    it("el botón muestra y oculta el título completo, con aria-expanded", async () => {
      overflowing(true);
      withGoal();
      const button = await screen.findByRole("button", { name: strings.projects.showGoal });
      const row = button.closest("li") as HTMLElement;
      expect(button.getAttribute("aria-expanded")).toBe("false");
      const text = row.querySelector(".projects-row-goal-text") as HTMLElement;
      expect(text.classList.contains("is-clipped")).toBe(true);
      expect(text.getAttribute("title")).toBe(COMER.title);
      fireEvent.click(button);
      expect(button.getAttribute("aria-expanded")).toBe("true");
      expect(text.classList.contains("is-clipped")).toBe(false);
      expect(text.hasAttribute("title")).toBe(false);
      expect(row.textContent.split(COMER.title)).toHaveLength(2);
      fireEvent.click(button);
      expect(button.getAttribute("aria-expanded")).toBe("false");
      expect(text.classList.contains("is-clipped")).toBe(true);
    });

    describe("con el objetivo abierto y la ventana redimensionada", () => {
      let resized: ResizeObserverCallback;
      beforeEach(() => {
        class FakeResizeObserver {
          constructor(callback: ResizeObserverCallback) {
            resized = callback;
          }
          observe() {}
          unobserve() {}
          disconnect() {}
        }
        vi.stubGlobal("ResizeObserver", FakeResizeObserver);
      });
      afterEach(() => {
        vi.unstubAllGlobals();
      });

      it("al cerrar con teclado el botón sigue montado y con foco", async () => {
        overflowing(true);
        withGoal();
        const button = await screen.findByRole("button", { name: strings.projects.showGoal });
        button.focus();
        fireEvent.click(button);
        overflowing(false);
        act(() => {
          resized([], {} as ResizeObserver);
        });
        overflowing(true);
        fireEvent.click(button);
        expect(button.isConnected).toBe(true);
        expect(document.activeElement).toBe(button);
      });

      it("al cerrar con teclado, si el título ya entra, el botón sigue con foco hasta salir de él", async () => {
        overflowing(true);
        withGoal();
        const button = await screen.findByRole("button", { name: strings.projects.showGoal });
        button.focus();
        fireEvent.click(button);
        overflowing(false);
        fireEvent.click(button);
        expect(button.isConnected).toBe(true);
        expect(document.activeElement).toBe(button);
        // Alt-tab: blur con el foco todavía en el botón.
        fireEvent.blur(button);
        expect(button.isConnected).toBe(true);
        expect(document.activeElement).toBe(button);
        act(() => {
          button.blur();
        });
        expect(more()).toBeNull();
      });

      it("al cerrar sin foco, el botón desaparece si el título ya entra", async () => {
        overflowing(true);
        withGoal();
        const button = await screen.findByRole("button", { name: strings.projects.showGoal });
        fireEvent.click(button);
        overflowing(false);
        fireEvent.click(button);
        expect(more()).toBeNull();
      });
    });
  });

  describe("varias áreas y objetivos en la fila", () => {
    afterEach(() => {
      vi.restoreAllMocks();
    });
    const CARRERA: Area = { ...SALUD, id: "a0000000-0000-4000-8000-000000000003", name: "Carrera" };
    const FAMILIA: Area = {
      ...HOGAR,
      id: "a0000000-0000-4000-8000-000000000004",
      name: "Familia, amistades y vida en comunidad",
    };
    const goal = (n: number, title: string, area: Area): Goal => ({
      ...COMER,
      id: `c0000000-0000-4000-8000-00000000000${String(n)}`,
      title,
      area_id: area.id,
    });
    const CORRER = goal(2, "Correr 10 km", SALUD);
    const ESTUDIO = goal(3, "Lanzar el estudio propio con tres clientes estables", CARRERA);
    const GALERIA = goal(4, "Terminar la galería", HOGAR);
    const AREAS = [SALUD, CARRERA, HOGAR, FAMILIA];
    const GOALS = [COMER, CORRER, ESTUDIO, GALERIA];
    const TITLE = "Huerta de verano";
    const suffix = ` de "${TITLE}"`;

    async function renderRow(
      areas: Area[],
      goals: Goal[],
      loaded = { areas: AREAS, goals: GOALS },
      clipped = false,
    ) {
      vi.spyOn(HTMLElement.prototype, "scrollWidth", "get").mockReturnValue(clipped ? 300 : 100);
      vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(100);
      mockGets(
        {
          active: [
            project(1, {
              title: TITLE,
              area_ids: areas.map((area) => area.id),
              goal_ids: goals.map((item) => item.id),
            }),
          ],
        },
        segmentsOk,
        null,
        loaded.areas,
        loaded.goals,
      );
      renderProjects();
      const row = (await screen.findByText(TITLE)).closest("li") as HTMLElement;
      await within(row).findByText(LABORAL.name);
      await waitFor(() => {
        expect(get.mock.calls.map(([path]) => path)).toContain("/goals");
      });
      await act(() => new Promise((resolve) => setTimeout(resolve, 0)));
      return row;
    }
    const meta = (row: HTMLElement) => row.querySelector(".projects-row-meta") as HTMLElement;
    const marks = (element: Element) =>
      [...element.querySelectorAll(".project-area-mark")].map((mark) => mark.textContent);
    const shownGoals = (element: Element) =>
      [...element.querySelectorAll(".projects-row-goal-text")].map((text) => text.textContent);
    const toggle = (row: HTMLElement) => within(row).queryByRole("button", { name: /^Ver / });

    it("sin vínculo, o con uno solo, no hay botón ni cambia la línea de meta", async () => {
      const empty = await renderRow([], []);
      expect(meta(empty).textContent).toBe(LABORAL.name);
      expect(toggle(empty)).toBeNull();
      cleanup();

      const single = await renderRow([SALUD], [COMER]);
      expect(marks(meta(single))).toHaveLength(1);
      expect(shownGoals(single)).toEqual([COMER.title]);
      expect(meta(single).className).toBe("projects-row-meta");
      expect(toggle(single)).toBeNull();
    });

    it("en el tope (2 áreas y 1 objetivo) muestra todo y no hay botón", async () => {
      const row = await renderRow([SALUD, CARRERA], [COMER]);

      expect(marks(meta(row))).toEqual(["🌱Salud★", "🌱Carrera★"]);
      expect(shownGoals(row)).toEqual([COMER.title]);
      expect(meta(row).classList.contains("is-multi")).toBe(true);
      expect(toggle(row)).toBeNull();
    });

    it("pasado el tope resume, y el botón abre y cierra la lista por área sin perder el foco", async () => {
      const row = await renderRow(AREAS, GOALS);
      const closed = `Ver 2 áreas y 3 objetivos más${suffix}`;

      expect(marks(meta(row))).toEqual(["🌱Salud★", "🌱Carrera★"]);
      expect(shownGoals(row)).toEqual([COMER.title]);
      const button = within(row).getByRole("button", { name: closed });
      expect(button.textContent).toBe(closed);
      expect(button.getAttribute("aria-expanded")).toBe("false");

      button.focus();
      fireEvent.click(button);
      expect(button.textContent).toBe(`Ver menos${suffix}`);
      expect(button.getAttribute("aria-expanded")).toBe("true");
      expect(document.activeElement).toBe(button);
      expect(meta(row).textContent).toBe(LABORAL.name);
      const items = [...row.querySelectorAll(".projects-row-areas > li")];
      expect(items.map((item) => marks(item)[0])).toEqual([
        "🌱Salud★",
        "🌱Carrera★",
        "🌱Hogar",
        "🌱Familia, amistades y vida en comunidad",
      ]);
      expect(
        items.map((item) => [...item.querySelectorAll("li")].map((li) => li.textContent)),
      ).toEqual(
        [[COMER, CORRER], [ESTUDIO], [GALERIA], []].map((group) =>
          group.map((item) => `🎯Objetivo: ${item.title}`),
        ),
      );
      expect(items[3].querySelector("ul")).toBeNull();

      fireEvent.click(button);
      expect(button.textContent).toBe(closed);
      expect(button.getAttribute("aria-expanded")).toBe("false");
      expect(document.activeElement).toBe(button);
      expect(row.querySelector(".projects-row-areas")).toBeNull();
      expect(shownGoals(row)).toEqual([COMER.title]);
    });

    it("con el objetivo abierto, al plegar y desplegar la lista y cerrar con teclado el botón sigue con foco", async () => {
      const row = await renderRow(AREAS, GOALS, undefined, true);
      const goalButton = () => within(row).getByRole("button", { name: strings.projects.showGoal });
      fireEvent.click(goalButton());
      fireEvent.click(
        within(row).getByRole("button", { name: `Ver 2 áreas y 3 objetivos más${suffix}` }),
      );
      fireEvent.click(within(row).getByRole("button", { name: `Ver menos${suffix}` }));
      const button = goalButton();
      button.focus();
      fireEvent.click(button);
      expect(button.isConnected).toBe(true);
      expect(document.activeElement).toBe(button);
    });

    it("tras replegar la lista, si el título entra al cerrar con teclado, el botón sigue con foco hasta perderlo", async () => {
      const row = await renderRow(AREAS, GOALS, undefined, true);
      const goalButton = () => within(row).getByRole("button", { name: strings.projects.showGoal });
      fireEvent.click(goalButton());
      fireEvent.click(
        within(row).getByRole("button", { name: `Ver 2 áreas y 3 objetivos más${suffix}` }),
      );
      fireEvent.click(within(row).getByRole("button", { name: `Ver menos${suffix}` }));
      vi.spyOn(HTMLElement.prototype, "scrollWidth", "get").mockReturnValue(100);
      const button = goalButton();
      button.focus();
      fireEvent.click(button);
      expect(button.isConnected).toBe(true);
      expect(document.activeElement).toBe(button);
      act(() => {
        button.blur();
      });
      expect(within(row).queryByRole("button", { name: strings.projects.showGoal })).toBeNull();
    });

    it.each([
      ["Ver 1 área más", [SALUD, CARRERA, HOGAR], [COMER]],
      ["Ver 2 áreas más", AREAS, []],
      ["Ver 1 objetivo más", [SALUD], [COMER, CORRER]],
      ["Ver 2 objetivos más", [SALUD, CARRERA], [COMER, CORRER, ESTUDIO]],
      ["Ver 1 área y 1 objetivo más", [SALUD, CARRERA, HOGAR], [COMER, CORRER]],
    ])("dice «%s»", async (text, areas, goals) => {
      const row = await renderRow(areas, goals);

      expect(toggle(row)?.textContent).toBe(`${text}${suffix}`);
      expect(meta(row).classList.contains("is-multi")).toBe(true);
    });

    it("si la primera área no tiene objetivos, dice de qué área es el que se ve", async () => {
      const row = await renderRow([SALUD, CARRERA], [ESTUDIO]);

      expect(shownGoals(row)).toEqual([`Carrera: ${ESTUDIO.title}`]);
      cleanup();

      // También si es de un área que quedó afuera del tope.
      const hidden = await renderRow([SALUD, CARRERA, HOGAR], [GALERIA]);
      expect(shownGoals(hidden)).toEqual([`Hogar: ${GALERIA.title}`]);
      expect(toggle(hidden)?.textContent).toBe(`Ver 1 área más${suffix}`);
    });

    it("no muestra ni cuenta áreas u objetivos que no llegaron", async () => {
      const row = await renderRow(AREAS, GOALS, { areas: [SALUD, HOGAR], goals: [COMER, ESTUDIO] });

      expect(marks(meta(row))).toEqual(["🌱Salud★", "🌱Hogar"]);
      expect(shownGoals(row)).toEqual([COMER.title]);
      expect(toggle(row)).toBeNull();
    });
  });

  it("el título de cada fila es un link a su detalle", async () => {
    const huerto = project(1, { title: "Armar el huerto" });
    mockGets({ active: [huerto] });
    renderProjects();

    const link = await screen.findByRole("link", { name: "Armar el huerto" });
    expect(link.getAttribute("href")).toBe(`/proyectos/${huerto.id}`);
  });

  it("mientras llegan los segmentos, o si fallan, la fila muestra un texto neutro", async () => {
    mockGets({ active: [project(1, { title: "Armar el huerto" })] }, () => new Promise(() => {}));
    renderProjects();

    const row = (await screen.findByText("Armar el huerto")).closest("li") as HTMLElement;
    expect(within(row).getByText(strings.projects.segmentUnknown)).toBeTruthy();
  });

  it("un proyecto sin acciones muestra 0 %", async () => {
    mockGets({ active: [project(1, { actions_total: 0, actions_done: 0 })] });
    renderProjects();

    expect(await screen.findByText("0 % · 0 acciones")).toBeTruthy();
  });

  it("con una sola acción dice acción, no acciones", async () => {
    mockGets({ active: [project(1, { actions_total: 1, actions_done: 1 })] });
    renderProjects();

    expect(await screen.findByText("100 % · 1 acción")).toBeTruthy();
  });

  it("sin proyectos muestra el estado vacío de la pestaña", async () => {
    mockGets({});
    renderProjects();

    expect(await screen.findByText(strings.projects.empty.active)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: strings.projects.tabs.future }));
    expect(await screen.findByText(strings.projects.empty.future)).toBeTruthy();
  });

  it("mientras llega la lista muestra que está cargando", async () => {
    get.mockImplementation(() => new Promise<never>(() => undefined));
    renderProjects();

    expect(await findStatusWith(strings.projects.loading)).toBeTruthy();
  });

  it("si falla la lista sin datos en caché, cae en ErrorView en vez de quedar en blanco", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    get.mockResolvedValue(fail(500, "internal-error"));
    renderLoadFailure(<ProjectsPage />);

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
    expect(screen.queryByRole("list")).toBeNull();
  });

  it("si falla la lista, Reintentar de ErrorView la vuelve a pedir", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    get.mockResolvedValue(fail(500, "internal-error"));
    renderLoadFailure(<ProjectsPage />);
    await screen.findByRole("heading", { name: strings.errors.view.title });
    mockGets({ active: [project(1, { title: "Mudanza" })] });

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByText("Mudanza")).toBeTruthy();
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
  });

  it("si fallan los segmentos, las áreas y los objetivos (etiquetas), la lista sigue y el diálogo avisa en línea", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    const down = () =>
      Promise.resolve({ error: undefined, response: new Response(null, { status: 500 }) });
    mockGets({ active: [project(1, { title: "Mudanza" })] }, down);
    const withLists = get.getMockImplementation();
    get.mockImplementation(((path: string, init?: unknown) =>
      path === "/areas" || path === "/goals"
        ? down()
        : (withLists as (path: string, init?: unknown) => unknown)(path, init)) as never);
    renderLoadFailure(<ProjectsPage />);

    expect(await screen.findByText("Mudanza")).toBeTruthy();
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: strings.projects.newProject }));
    const dialog = await screen.findByRole("dialog");
    expect(await within(dialog).findByText(strings.inbox.errors.segments)).toBeTruthy();
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
  });

  it("con 5 proyectos activos no avisa el foco", async () => {
    mockGets({ active: many(5) });
    renderProjects();

    await waitFor(() => {
      expect(screen.getAllByRole("listitem")).toHaveLength(5);
    });
    expect(screen.queryByText(strings.projects.focusNote(5))).toBeNull();
  });

  it("con 6 proyectos activos avisa el foco, lo anuncia como estado y lista los 6", async () => {
    mockGets({ active: many(6) });
    renderProjects();

    const note = await screen.findByText(strings.projects.focusNote(6));
    expect(note.getAttribute("role")).toBe("status");
    expect(screen.getAllByRole("listitem")).toHaveLength(6);
  });

  it("el progreso no muestra 100 % mientras queden acciones", async () => {
    mockGets({ active: [project(1, { actions_total: 200, actions_done: 199 })] });
    renderProjects();

    expect(await screen.findByText("99 % · 200 acciones")).toBeTruthy();
  });

  it("la Bolsa no dispara el aviso aunque tenga más de 5", async () => {
    mockGets({ active: many(2), future: many(8, "future") });
    renderProjects();
    await screen.findByText("Proyecto 1");

    fireEvent.click(screen.getByRole("button", { name: strings.projects.tabs.future }));

    await waitFor(() => {
      expect(screen.getAllByRole("listitem")).toHaveLength(8);
    });
    expect(screen.queryByText(strings.projects.focusNote(8))).toBeNull();
  });

  it("cambiar de pestaña pide los proyectos de ese estado", async () => {
    mockGets({
      active: [project(1, { title: "Armar el huerto" })],
      future: [project(2, { title: "Aprender carpintería", status: "future" })],
    });
    renderProjects();
    await screen.findByText("Armar el huerto");
    const active = screen.getByRole("button", { name: strings.projects.tabs.active });
    const future = screen.getByRole("button", { name: strings.projects.tabs.future });
    expect(active.getAttribute("aria-pressed")).toBe("true");
    expect(future.getAttribute("aria-pressed")).toBe("false");

    fireEvent.click(future);

    expect(await screen.findByText("Aprender carpintería")).toBeTruthy();
    expect(screen.queryByText("Armar el huerto")).toBeNull();
    expect(future.getAttribute("aria-pressed")).toBe("true");
    expect(get).toHaveBeenCalledWith("/projects", {
      signal: expect.any(AbortSignal) as unknown,
      params: { query: { status: "future" } },
    });
    expect(projectCalls()).toHaveLength(2);

    fireEvent.click(active);
    expect(await screen.findByText("Armar el huerto")).toBeTruthy();
  });
});

describe("ProjectsPage: próxima acción", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    vi.mocked(announce).mockReset();
  });

  it("marca los activos sin acciones pendientes, incluido uno sin acciones", async () => {
    mockGets({
      active: [
        project(1, { title: "Sin acciones" }),
        project(2, { title: "Todo hecho", actions_total: 2, actions_done: 2 }),
        project(3, { title: "Con pendientes", actions_total: 3, actions_done: 1 }),
      ],
    });
    renderProjects();

    const sinAcciones = (await screen.findByText("Sin acciones")).closest("li") as HTMLElement;
    const todoHecho = screen.getByText("Todo hecho").closest("li") as HTMLElement;
    const pendientes = screen.getByText("Con pendientes").closest("li") as HTMLElement;
    expect(within(sinAcciones).getByText(strings.projects.noNextAction)).toBeTruthy();
    expect(within(todoHecho).getByText(strings.projects.noNextAction)).toBeTruthy();
    expect(within(pendientes).queryByText(strings.projects.noNextAction)).toBeNull();
  });

  it("las acciones de Algún día no cuentan como próxima acción (RN-43)", async () => {
    mockGets({
      active: [
        project(1, {
          title: "Solo Algún día",
          actions_total: 3,
          actions_done: 1,
          actions_someday: 2,
        }),
        project(2, {
          title: "Con una activa",
          actions_total: 3,
          actions_done: 1,
          actions_someday: 1,
        }),
      ],
    });
    renderProjects();

    const soloAlgunDia = (await screen.findByText("Solo Algún día")).closest("li") as HTMLElement;
    const conActiva = screen.getByText("Con una activa").closest("li") as HTMLElement;
    expect(within(soloAlgunDia).getByText(strings.projects.noNextAction)).toBeTruthy();
    expect(within(conActiva).queryByText(strings.projects.noNextAction)).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: strings.projects.onlyNoNextAction }));

    expect(screen.getAllByRole("listitem")).toHaveLength(1);
    expect(screen.getByText("Solo Algún día")).toBeTruthy();
  });

  it("en la Bolsa no marca proyectos ni muestra el filtro", async () => {
    mockGets({ future: [project(1, { title: "Aprender carpintería", status: "future" })] });
    renderProjects();

    fireEvent.click(screen.getByRole("button", { name: strings.projects.tabs.future }));

    expect(await screen.findByText("Aprender carpintería")).toBeTruthy();
    expect(screen.queryByText(strings.projects.noNextAction)).toBeNull();
    expect(screen.queryByRole("button", { name: strings.projects.onlyNoNextAction })).toBeNull();
  });

  it("En Pausa lista los pausados sin marca ni filtro, y no están en Activos (RN-46)", async () => {
    // Sin acciones pendientes: en Activos tendría la marca; En Pausa no se la pone.
    const paused = project(2, { title: "Aprender carpintería", status: "paused" });
    mockGets({ active: [project(1, { title: "Armar el huerto" })], paused: [paused] });
    renderProjects();
    await screen.findByText("Armar el huerto");
    expect(screen.queryByText(paused.title)).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: strings.projects.tabs.paused }));

    expect(await screen.findByText(paused.title)).toBeTruthy();
    expect(screen.queryByText("Armar el huerto")).toBeNull();
    expect(get).toHaveBeenCalledWith("/projects", {
      signal: expect.any(AbortSignal) as unknown,
      params: { query: { status: "paused" } },
    });
    expect(screen.queryByText(strings.projects.noNextAction)).toBeNull();
    expect(screen.queryByRole("button", { name: strings.projects.onlyNoNextAction })).toBeNull();
  });

  it("En Pausa sin proyectos lo dice", async () => {
    mockGets({});
    renderProjects();

    fireEvent.click(screen.getByRole("button", { name: strings.projects.tabs.paused }));

    expect(await screen.findByText(strings.projects.empty.paused)).toBeTruthy();
  });

  it("el filtro deja solo los activos sin próxima acción y al apagarlo vuelven todos", async () => {
    mockGets({
      active: [
        project(1, { title: "Sin acciones" }),
        project(2, { title: "Con pendientes", actions_total: 3, actions_done: 1 }),
        project(3, { title: "Todo hecho", actions_total: 2, actions_done: 2 }),
      ],
    });
    renderProjects();
    await screen.findByText("Sin acciones");
    const toggle = screen.getByRole("button", { name: strings.projects.onlyNoNextAction });
    expect(toggle.getAttribute("aria-pressed")).toBe("false");

    fireEvent.click(toggle);

    expect(toggle.getAttribute("aria-pressed")).toBe("true");
    expect(screen.getAllByRole("listitem")).toHaveLength(2);
    expect(screen.queryByText("Con pendientes")).toBeNull();

    fireEvent.click(toggle);

    expect(toggle.getAttribute("aria-pressed")).toBe("false");
    expect(screen.getAllByRole("listitem")).toHaveLength(3);
    expect(screen.getByText("Con pendientes")).toBeTruthy();
  });

  it("con el filtro y ningún proyecto sin próxima acción, lo dice", async () => {
    mockGets({
      active: [project(1, { title: "Con pendientes", actions_total: 3, actions_done: 1 })],
    });
    renderProjects();
    await screen.findByText("Con pendientes");

    fireEvent.click(screen.getByRole("button", { name: strings.projects.onlyNoNextAction }));

    expect(screen.getByText(strings.projects.emptyNoNextAction)).toBeTruthy();
    expect(screen.queryByRole("list")).toBeNull();
  });

  it("con el filtro puesto, Bolsa muestra todo sin marcas y al volver a Activos sigue filtrado", async () => {
    mockGets({
      active: [
        project(1, { title: "Sin acciones" }),
        project(2, { title: "Con pendientes", actions_total: 3, actions_done: 1 }),
      ],
      future: [
        project(3, { title: "Aprender carpintería", status: "future" }),
        project(4, { title: "Aprender cocina", status: "future", actions_total: 2 }),
      ],
    });
    renderProjects();
    await screen.findByText("Sin acciones");
    const toggle = screen.getByRole("button", { name: strings.projects.onlyNoNextAction });
    fireEvent.click(toggle);
    expect(screen.queryByText("Con pendientes")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: strings.projects.tabs.future }));

    expect(await screen.findByText("Aprender carpintería")).toBeTruthy();
    expect(screen.getAllByRole("listitem")).toHaveLength(2);
    expect(screen.queryByText(strings.projects.noNextAction)).toBeNull();
    expect(screen.queryByRole("button", { name: strings.projects.onlyNoNextAction })).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: strings.projects.tabs.active }));

    expect(await screen.findByText("Sin acciones")).toBeTruthy();
    expect(screen.queryByText("Con pendientes")).toBeNull();
    expect(
      screen
        .getByRole("button", { name: strings.projects.onlyNoNextAction })
        .getAttribute("aria-pressed"),
    ).toBe("true");
  });

  it("con el filtro puesto y sin proyectos activos, solo dice que no hay activos", async () => {
    mockGets({});
    renderProjects();
    expect(await screen.findByText(strings.projects.empty.active)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: strings.projects.onlyNoNextAction }));

    expect(screen.getByText(strings.projects.empty.active)).toBeTruthy();
    expect(screen.queryByText(strings.projects.emptyNoNextAction)).toBeNull();
  });

  it("con más de 5 activos, el filtro no cambia el aviso de foco", async () => {
    mockGets({
      active: [
        ...many(3),
        project(4, { actions_total: 2 }),
        project(5, { actions_total: 2 }),
        project(6, { actions_total: 2 }),
      ],
    });
    renderProjects();
    await screen.findByText(strings.projects.focusNote(6));

    fireEvent.click(screen.getByRole("button", { name: strings.projects.onlyNoNextAction }));

    expect(screen.getAllByRole("listitem")).toHaveLength(3);
    expect(screen.getByText(strings.projects.focusNote(6))).toBeTruthy();
  });
});

describe("ProjectsPage: nuevo proyecto", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    vi.mocked(announce).mockReset();
  });

  it("abre el diálogo con Activo elegido y sin segmento, y Crear deshabilitado", async () => {
    mockGets({});
    renderProjects();

    const dialog = await openDialog();

    const segment = within(dialog).getByRole("combobox", { name: strings.projects.segmentLabel });
    expect(segment).toHaveProperty("value", "");
    expect(
      within(dialog).getByRole("option", { name: strings.projects.segmentPlaceholder }),
    ).toHaveProperty("disabled", true);
    expect(
      within(dialog).getByRole("radio", { name: strings.projects.status.active }),
    ).toHaveProperty("checked", true);
    expect(createButton()).toHaveProperty("disabled", true);
  });

  it("preselecciona el segmento por defecto si sigue en la lista", async () => {
    mockGets({}, segmentsOk, LABORAL.id);
    renderProjects();
    const dialog = await openDialog();

    const segment = within(dialog).getByRole("combobox", { name: strings.projects.segmentLabel });
    await waitFor(() => {
      expect(segment).toHaveProperty("value", LABORAL.id);
    });
    typeTitle("Armar el huerto");
    expect(createButton()).toHaveProperty("disabled", false);
  });

  it("si el segmento por defecto ya no está en la lista, no se elige otro", async () => {
    mockGets({}, segmentsOk, "50000000-0000-4000-8000-00000000ffff");
    renderProjects();
    const dialog = await openDialog();
    await waitFor(() => {
      expect(get).toHaveBeenCalledWith("/settings", { signal: expect.any(AbortSignal) as unknown });
    });

    expect(
      within(dialog).getByRole("combobox", { name: strings.projects.segmentLabel }),
    ).toHaveProperty("value", "");
    typeTitle("Armar el huerto");
    expect(createButton()).toHaveProperty("disabled", true);
  });

  it("Crear sigue deshabilitado hasta elegir un segmento", async () => {
    mockGets({});
    renderProjects();
    await openDialog();

    typeTitle("Armar el huerto");
    expect(createButton()).toHaveProperty("disabled", true);

    chooseSegment(PERSONAL);
    expect(createButton()).toHaveProperty("disabled", false);
  });

  it("mientras llegan los segmentos lo avisa y Crear sigue deshabilitado", async () => {
    mockGets({}, () => new Promise<never>(() => undefined));
    renderProjects();
    fireEvent.click(screen.getByRole("button", { name: strings.projects.newProject }));
    const dialog = screen.getByRole("dialog");

    const hint = await within(dialog).findByText(strings.projects.segmentsLoading);
    expect(hint.getAttribute("role")).toBe("status");
    typeTitle("Armar el huerto");
    expect(createButton()).toHaveProperty("disabled", true);
  });

  it("si fallan los segmentos muestra el aviso y Crear sigue deshabilitado", async () => {
    mockGets({}, () =>
      Promise.resolve({ error: undefined, response: new Response(null, { status: 500 }) }),
    );
    renderProjects();
    fireEvent.click(screen.getByRole("button", { name: strings.projects.newProject }));
    const dialog = screen.getByRole("dialog");

    const alert = await within(dialog).findByText(strings.inbox.errors.segments);
    expect(alert.getAttribute("role")).toBe("alert");
    expect(within(dialog).queryByText(strings.projects.segmentsLoading)).toBeNull();
    typeTitle("Armar el huerto");
    expect(createButton()).toHaveProperty("disabled", true);
  });

  it("un título de 201 caracteres avisa y deshabilita Crear; uno de 200 runas, no", async () => {
    mockGets({});
    renderProjects();
    await openDialog();
    chooseSegment(LABORAL);

    typeTitle("a".repeat(201));
    expect(screen.getByText(strings.projects.titleTooLong)).toBeTruthy();
    expect(createButton()).toHaveProperty("disabled", true);

    typeTitle("a".repeat(200));
    expect(screen.queryByText(strings.projects.titleTooLong)).toBeNull();
    expect(createButton()).toHaveProperty("disabled", false);

    // 200 emojis son 400 unidades UTF-16 pero 200 runas: el servidor los acepta.
    typeTitle("😀".repeat(200));
    expect(screen.queryByText(strings.projects.titleTooLong)).toBeNull();
    expect(createButton()).toHaveProperty("disabled", false);
  });

  it("crea con el título recortado y manda solo lo que se llenó", async () => {
    mockGets({});
    post.mockResolvedValueOnce({
      data: project(9, { title: "Armar el huerto" }),
      response: new Response(null, { status: 201 }),
    });
    renderProjects();
    await screen.findByText(strings.projects.empty.active);
    await openDialog();

    typeTitle("  Armar el huerto  ");
    chooseSegment(LABORAL);
    fireEvent.click(createButton());

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(post).toHaveBeenCalledTimes(1);
    // toHaveBeenCalledWith trata undefined como ausente, pero "" no: descripción y fecha vacías no viajan.
    expect(post).toHaveBeenCalledWith("/projects", {
      headers: { "Idempotency-Key": expect.any(String) as unknown },
      body: { title: "Armar el huerto", segment_id: LABORAL.id, status: "active" },
    });
    expect(announce).toHaveBeenCalledWith(strings.projects.created("Armar el huerto"));
    // La lista se vuelve a pedir tras crear.
    await waitFor(() => {
      expect(projectCalls()).toHaveLength(2);
    });
  });

  it("crea un proyecto de la Bolsa desde Activos: lo anuncia y pasa a esa pestaña", async () => {
    const carpinteria = project(9, { title: "Aprender carpintería", status: "future" });
    mockGets({ future: [carpinteria] });
    post.mockResolvedValueOnce({
      data: carpinteria,
      response: new Response(null, { status: 201 }),
    });
    renderProjects();
    await screen.findByText(strings.projects.empty.active);
    const dialog = await openDialog();

    typeTitle("Aprender carpintería");
    fireEvent.change(
      within(dialog).getByRole("textbox", { name: strings.projects.descriptionLabel }),
      { target: { value: "  Muebles simples  " } },
    );
    chooseSegment(PERSONAL);
    fireEvent.change(within(dialog).getByLabelText(strings.projects.targetDateLabel), {
      target: { value: "2027-03-15" },
    });
    fireEvent.click(within(dialog).getByRole("radio", { name: strings.projects.status.future }));
    fireEvent.click(createButton());

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(post).toHaveBeenCalledWith("/projects", {
      headers: { "Idempotency-Key": expect.any(String) as unknown },
      body: {
        title: "Aprender carpintería",
        segment_id: PERSONAL.id,
        status: "future",
        description: "Muebles simples",
        target_date: "2027-03-15",
      },
    });
    expect(announce).toHaveBeenCalledWith(strings.projects.created("Aprender carpintería"));
    expect(
      screen
        .getByRole("button", { name: strings.projects.tabs.future })
        .getAttribute("aria-pressed"),
    ).toBe("true");
    expect(await screen.findByText("Aprender carpintería")).toBeTruthy();
    expect(get).toHaveBeenCalledWith("/projects", {
      signal: expect.any(AbortSignal) as unknown,
      params: { query: { status: "future" } },
    });
  });

  it("crear desde Activos refresca la Bolsa ya cacheada, aunque sus datos no estén viejos", async () => {
    const byStatus: Record<string, Project[]> = { active: [], future: [] };
    mockGets(byStatus);
    const carpinteria = project(9, { title: "Aprender carpintería", status: "future" });
    post.mockImplementationOnce(() => {
      byStatus.future = [carpinteria];
      return Promise.resolve({ data: carpinteria, response: new Response(null, { status: 201 }) });
    });
    // staleTime infinito: sin invalidar ["projects"] entero, la Bolsa cacheada no se vuelve a pedir.
    renderProjects(Infinity);
    await screen.findByText(strings.projects.empty.active);
    fireEvent.click(screen.getByRole("button", { name: strings.projects.tabs.future }));
    await screen.findByText(strings.projects.empty.future);
    fireEvent.click(screen.getByRole("button", { name: strings.projects.tabs.active }));
    await screen.findByText(strings.projects.empty.active);
    const dialog = await openDialog();

    typeTitle("Aprender carpintería");
    chooseSegment(PERSONAL);
    fireEvent.click(within(dialog).getByRole("radio", { name: strings.projects.status.future }));
    fireEvent.click(createButton());

    expect(await screen.findByText("Aprender carpintería")).toBeTruthy();
  });

  it("un título en blanco no se puede enviar", async () => {
    mockGets({});
    renderProjects();
    await openDialog();
    chooseSegment(LABORAL);

    typeTitle("   ");

    expect(createButton()).toHaveProperty("disabled", true);
    fireEvent.submit(screen.getByRole("dialog").querySelector("form") as HTMLFormElement);
    expect(post).not.toHaveBeenCalled();
  });

  it("mientras se crea, Cancelar queda deshabilitado y Esc no cierra el diálogo", async () => {
    mockGets({});
    const finish = deferredPost();
    renderProjects();
    await openDialog();
    typeTitle("Armar el huerto");
    chooseSegment(LABORAL);

    fireEvent.click(createButton());

    await waitFor(() => {
      expect(cancelButton()).toHaveProperty("disabled", true);
    });
    const esc = new Event("cancel", { cancelable: true });
    fireEvent(screen.getByRole("dialog"), esc);
    expect(esc.defaultPrevented).toBe(true);
    expect(screen.getByRole("dialog")).toBeTruthy();

    finish();
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
  });

  it("un segundo envío con el alta en vuelo no manda otro POST", async () => {
    mockGets({});
    const finish = deferredPost();
    renderProjects();
    const form = (await openDialog()).querySelector("form") as HTMLFormElement;
    typeTitle("Armar el huerto");
    chooseSegment(LABORAL);

    fireEvent.submit(form);
    await waitFor(() => {
      expect(createButton()).toHaveProperty("disabled", true);
    });
    fireEvent.submit(form);

    expect(post).toHaveBeenCalledTimes(1);
    finish();
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
  });

  it("si el servidor responde 422, muestra su motivo y deja el diálogo abierto", async () => {
    mockGets({});
    post.mockResolvedValueOnce(
      fail(422, "validation-error", [
        { field: "title", message: "El título tiene que tener entre 1 y 200 caracteres." },
      ]),
    );
    renderProjects();
    await openDialog();

    typeTitle("Armar el huerto");
    chooseSegment(LABORAL);
    fireEvent.click(createButton());

    await waitFor(() => {
      expect(within(screen.getByRole("dialog")).getByRole("alert").textContent).toBe(
        strings.projects.errors.unprocessable(
          "El título tiene que tener entre 1 y 200 caracteres.",
        ),
      );
    });
    expect(screen.getByRole("textbox", { name: strings.projects.titleLabel })).toHaveProperty(
      "value",
      "Armar el huerto",
    );
    expect(announce).not.toHaveBeenCalled();
  });

  it("si el servidor responde 422 sin motivo, muestra el aviso de datos inválidos", async () => {
    mockGets({});
    post.mockResolvedValueOnce(fail(422, "validation-error"));
    renderProjects();
    await openDialog();

    typeTitle("Armar el huerto");
    chooseSegment(LABORAL);
    fireEvent.click(createButton());

    await waitFor(() => {
      expect(within(screen.getByRole("dialog")).getByRole("alert").textContent).toBe(
        strings.projects.errors.invalid,
      );
    });
  });

  it("si el segmento ya no existe (404), avisa, vuelve a pedir los segmentos y borra la elección", async () => {
    mockGets({});
    post.mockResolvedValueOnce(fail(404, "segment-not-found"));
    renderProjects();
    await openDialog();
    const segmentCalls = () => get.mock.calls.filter(([path]) => path === "/segments").length;
    const before = segmentCalls();

    typeTitle("Armar el huerto");
    chooseSegment(LABORAL);
    fireEvent.click(createButton());

    await waitFor(() => {
      expect(within(screen.getByRole("dialog")).getByRole("alert").textContent).toBe(
        strings.projects.errors.segmentGone,
      );
    });
    await waitFor(() => {
      expect(segmentCalls()).toBeGreaterThan(before);
    });
    // No se pasa a otro segmento en silencio: Crear exige elegir de nuevo.
    expect(screen.getByRole("combobox", { name: strings.projects.segmentLabel })).toHaveProperty(
      "value",
      "",
    );
    expect(createButton()).toHaveProperty("disabled", true);
  });

  it("tocar un campo después de un error borra el aviso", async () => {
    mockGets({});
    post.mockResolvedValueOnce(fail(404, "segment-not-found"));
    renderProjects();
    await openDialog();
    typeTitle("Armar el huerto");
    chooseSegment(LABORAL);
    fireEvent.click(createButton());
    await waitFor(() => {
      expect(within(screen.getByRole("dialog")).getByRole("alert").textContent).toBe(
        strings.projects.errors.segmentGone,
      );
    });

    chooseSegment(PERSONAL);

    expect(within(screen.getByRole("dialog")).getByRole("alert").textContent).toBe("");
  });

  it("si falla por otra razón, abre el diálogo de error y Reintentar vuelve a mandar el proyecto", async () => {
    mockGets({});
    post
      .mockResolvedValueOnce({
        error: undefined,
        response: new Response(null, { status: 500 }),
      })
      .mockResolvedValueOnce(ok(project(9, { title: "Armar el huerto" })));
    renderProjects();
    await openDialog();

    typeTitle("Armar el huerto");
    chooseSegment(LABORAL);
    fireEvent.click(createButton());

    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(strings.projects.errors.saveTitle)).toBeTruthy();
    expect(screen.getByRole("dialog")).toBeTruthy();

    fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(post).toHaveBeenCalledTimes(2);
    });
    expect(post.mock.calls[1]).toEqual(post.mock.calls[0]);
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
  });

  it("Cancelar cierra el diálogo sin enviar y devuelve el foco al botón", async () => {
    mockGets({});
    renderProjects();
    await openDialog();

    fireEvent.click(screen.getByRole("button", { name: strings.projects.cancel }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(post).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: strings.projects.newProject }),
    );
  });

  it("Esc cierra el diálogo", async () => {
    mockGets({});
    renderProjects();
    await openDialog();

    fireEvent(screen.getByRole("dialog"), new Event("cancel", { cancelable: true }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
  });
});

const CARPINTERIA = project(1, { title: "Aprender carpintería", status: "future" });
const COCINA = project(2, { title: "Aprender cocina", status: "future" });
const HUERTO = project(3, { title: "Armar el huerto", status: "future" });
const REORDER_PATH = "/projects/future-order";

/** Abre la Bolsa con esos proyectos, en ese orden. */
async function openBolsa(byStatus: Record<string, Project[]>) {
  mockGets(byStatus);
  renderProjects();
  fireEvent.click(screen.getByRole("button", { name: strings.projects.tabs.future }));
  await screen.findByText(CARPINTERIA.title);
}

function titles() {
  return screen.getAllByRole("listitem").map((row) => within(row).getByRole("link").textContent);
}

function futureCalls() {
  return get.mock.calls.filter(
    ([path, init]) =>
      path === "/projects" &&
      (init as { params: { query: { status: string } } }).params.query.status === "future",
  );
}

function saved() {
  return { data: undefined, response: new Response(null, { status: 204 }) };
}

function moveUp(title: string) {
  return screen.getByRole("button", { name: strings.projects.moveUpFor(title) });
}

function moveDown(title: string) {
  return screen.getByRole("button", { name: strings.projects.moveDownFor(title) });
}

function row(title: string) {
  return screen.getByText(title).closest("li") as HTMLLIElement;
}

/** Suelta una fila sobre otra, como lo haría pdnd: el puntero cae en la mitad de arriba o de abajo del destino. */
function dropRow(source: string, target: string, half: "top" | "bottom") {
  const sourceRow = row(source);
  const targetRow = row(target);
  // La última registración es la vigente: el efecto se vuelve a correr al terminar cada guardado.
  const drag = vi
    .mocked(draggable)
    .mock.calls.filter(([args]) => args.element === sourceRow)
    .at(-1)?.[0];
  const drop = vi
    .mocked(dropTargetForElements)
    .mock.calls.filter(([args]) => args.element === targetRow)
    .at(-1)?.[0];
  const data = drag?.getInitialData?.({} as never);
  if (!data || !drop?.onDrop) throw new Error(`sin registro de arrastre para "${source}"`);
  vi.spyOn(targetRow, "getBoundingClientRect").mockReturnValue({ top: 100, height: 40 } as DOMRect);
  const clientY = half === "top" ? 110 : 130;
  act(() => {
    // pdnd manda más campos; el handler solo lee source, self.element y la posición del puntero.
    drop.onDrop?.({
      source: { data },
      self: { element: targetRow },
      location: { current: { input: { clientY } } },
    } as never);
  });
}

describe("ProjectsPage: orden de la Bolsa", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    put.mockReset();
    vi.mocked(announce).mockReset();
    vi.mocked(draggable).mockClear();
    vi.mocked(dropTargetForElements).mockClear();
    pdnd.unregister.mockClear();
  });

  it("la Bolsa lista los proyectos en el orden del servidor", async () => {
    await openBolsa({ future: [HUERTO, CARPINTERIA, COCINA] });

    expect(titles()).toEqual([HUERTO.title, CARPINTERIA.title, COCINA.title]);
  });

  it("Subir pasa el proyecto un lugar arriba, manda el orden completo y lo anuncia", async () => {
    await openBolsa({ future: [CARPINTERIA, COCINA, HUERTO] });
    put.mockResolvedValueOnce(saved());

    fireEvent.click(moveUp(HUERTO.title));

    await waitFor(() => {
      expect(announce).toHaveBeenCalledWith(strings.projects.reordered(HUERTO.title, 2, 3));
    });
    expect(put).toHaveBeenCalledTimes(1);
    expect(put).toHaveBeenCalledWith(REORDER_PATH, {
      body: { ids: [CARPINTERIA.id, HUERTO.id, COCINA.id] },
    });
  });

  it("Bajar pasa el proyecto un lugar abajo y manda el orden completo", async () => {
    await openBolsa({ future: [CARPINTERIA, COCINA, HUERTO] });
    put.mockResolvedValueOnce(saved());

    fireEvent.click(moveDown(CARPINTERIA.title));

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith(REORDER_PATH, {
        body: { ids: [COCINA.id, CARPINTERIA.id, HUERTO.id] },
      });
    });
  });

  it("mover una fila abierta la deja abierta", async () => {
    const correr: Goal = { ...COMER, id: "c0000000-0000-4000-8000-000000000002", title: "Correr" };
    const linked = { ...HUERTO, area_ids: [SALUD.id], goal_ids: [COMER.id, correr.id] };
    mockGets({ future: [linked, COCINA] }, segmentsOk, null, [SALUD], [COMER, correr]);
    renderProjects(0, "/proyectos?vista=future");
    const more = await screen.findByRole("button", { name: /^Ver 1 objetivo más/ });
    put.mockResolvedValueOnce(saved());

    fireEvent.click(more);
    fireEvent.click(moveDown(HUERTO.title));

    await waitFor(() => {
      expect(announce).toHaveBeenCalled();
    });
    expect(screen.getByRole("button", { name: /^Ver menos/ }).getAttribute("aria-expanded")).toBe(
      "true",
    );
  });

  it("el primero no puede subir y el último no puede bajar", async () => {
    await openBolsa({ future: [CARPINTERIA, COCINA, HUERTO] });

    expect(moveUp(CARPINTERIA.title)).toHaveProperty("disabled", true);
    expect(moveDown(CARPINTERIA.title)).toHaveProperty("disabled", false);
    expect(moveUp(COCINA.title)).toHaveProperty("disabled", false);
    expect(moveDown(COCINA.title)).toHaveProperty("disabled", false);
    expect(moveUp(HUERTO.title)).toHaveProperty("disabled", false);
    expect(moveDown(HUERTO.title)).toHaveProperty("disabled", true);
  });

  it("la lista cambia antes de que responda el servidor y mientras tanto no deja mover otra vez", async () => {
    await openBolsa({ future: [CARPINTERIA, COCINA, HUERTO] });
    put.mockReturnValueOnce(new Promise<never>(() => undefined));

    fireEvent.click(moveDown(CARPINTERIA.title));

    await waitFor(() => {
      expect(titles()).toEqual([COCINA.title, CARPINTERIA.title, HUERTO.title]);
    });
    expect(moveUp(HUERTO.title)).toHaveProperty("disabled", true);
    expect(moveDown(COCINA.title)).toHaveProperty("disabled", true);
    // Las 3 filas se desregistran como asa y como destino.
    expect(pdnd.unregister).toHaveBeenCalledTimes(6);
    fireEvent.click(moveUp(HUERTO.title));
    expect(put).toHaveBeenCalledTimes(1);
  });

  it("al guardar, vuelve a pedir la Bolsa y muestra el orden del servidor", async () => {
    const byStatus = { future: [CARPINTERIA, COCINA, HUERTO] };
    await openBolsa(byStatus);
    put.mockImplementationOnce(() => {
      byStatus.future = [COCINA, CARPINTERIA, HUERTO];
      return Promise.resolve(saved());
    });

    fireEvent.click(moveDown(CARPINTERIA.title));

    await waitFor(() => {
      expect(futureCalls()).toHaveLength(2);
    });
    expect(titles()).toEqual([COCINA.title, CARPINTERIA.title, HUERTO.title]);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("tras mover, el foco va a la fila movida", async () => {
    await openBolsa({ future: [CARPINTERIA, COCINA, HUERTO] });
    put.mockResolvedValueOnce(saved());

    fireEvent.click(moveDown(CARPINTERIA.title));

    await waitFor(() => {
      expect(document.activeElement).toBe(row(CARPINTERIA.title));
    });
  });

  it("si falla, vuelve al orden anterior y avisa", async () => {
    mockGets({ future: [CARPINTERIA, COCINA, HUERTO] });
    const server = get.getMockImplementation() as (...args: unknown[]) => Promise<unknown>;
    let releaseRefetch = () => {};
    get.mockImplementation((path: string, init?: unknown) => {
      // La segunda lectura de la Bolsa (la de después del error) queda en espera hasta que el test la suelta.
      if (futureCalls().length === 2 && path === "/projects") {
        return new Promise((resolve) => {
          releaseRefetch = () => {
            resolve(server(path, init));
          };
        });
      }
      return server(path, init);
    });
    renderProjects();
    fireEvent.click(screen.getByRole("button", { name: strings.projects.tabs.future }));
    await screen.findByText(CARPINTERIA.title);
    put.mockResolvedValueOnce(fail(500, "internal-error"));

    fireEvent.click(moveDown(CARPINTERIA.title));

    // La lista vuelve al orden anterior sin esperar la lectura nueva.
    await waitFor(() => {
      expect(futureCalls()).toHaveLength(2);
    });
    expect(titles()).toEqual([CARPINTERIA.title, COCINA.title, HUERTO.title]);
    // El aviso sale con la lectura nueva todavía en espera: no depende de que termine.
    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(strings.projects.errors.reorderTitle)).toBeTruthy();
    expect(announce).not.toHaveBeenCalled();
    releaseRefetch();
  });

  it("al volver a la Bolsa, el aviso de un orden fallido ya no está", async () => {
    await openBolsa({ future: [CARPINTERIA, COCINA, HUERTO] });
    put.mockResolvedValueOnce(
      fail(422, "validation-error", [{ field: "ids", message: "La Bolsa cambió." }]),
    );
    fireEvent.click(moveDown(CARPINTERIA.title));
    await screen.findByRole("alert");

    fireEvent.click(screen.getByRole("button", { name: strings.projects.tabs.active }));
    fireEvent.click(screen.getByRole("button", { name: strings.projects.tabs.future }));

    await screen.findByText(CARPINTERIA.title);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("si el servidor responde 422, vuelve a pedir la Bolsa y avisa que cambió", async () => {
    const byStatus = { future: [CARPINTERIA, COCINA, HUERTO] };
    await openBolsa(byStatus);
    put.mockImplementationOnce(() => {
      // Otra pestaña sacó un proyecto de la Bolsa.
      byStatus.future = [COCINA, CARPINTERIA];
      return Promise.resolve(
        fail(422, "validation-error", [{ field: "ids", message: "La Bolsa cambió." }]),
      );
    });

    fireEvent.click(moveDown(CARPINTERIA.title));

    expect((await screen.findByRole("alert")).textContent).toBe(
      strings.projects.errors.reorderStale,
    );
    expect(titles()).toEqual([COCINA.title, CARPINTERIA.title]);
    expect(futureCalls()).toHaveLength(2);
  });

  it("soltar una fila en la mitad de abajo de otra la deja después", async () => {
    await openBolsa({ future: [CARPINTERIA, COCINA, HUERTO] });
    put.mockResolvedValueOnce(saved());

    dropRow(CARPINTERIA.title, COCINA.title, "bottom");

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith(REORDER_PATH, {
        body: { ids: [COCINA.id, CARPINTERIA.id, HUERTO.id] },
      });
    });
  });

  it("soltar una fila en la mitad de arriba de otra la deja antes", async () => {
    await openBolsa({ future: [CARPINTERIA, COCINA, HUERTO] });
    put.mockResolvedValueOnce(saved());

    dropRow(HUERTO.title, CARPINTERIA.title, "top");

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith(REORDER_PATH, {
        body: { ids: [HUERTO.id, CARPINTERIA.id, COCINA.id] },
      });
    });
  });

  it("soltar una fila donde ya está no pide ningún guardado", async () => {
    await openBolsa({ future: [CARPINTERIA, COCINA, HUERTO] });

    dropRow(COCINA.title, COCINA.title, "bottom");
    dropRow(CARPINTERIA.title, COCINA.title, "top");

    expect(put).not.toHaveBeenCalled();
  });

  it("Activos no tiene Subir, Bajar ni arrastre", async () => {
    mockGets({ active: [project(1, { title: "Armar el huerto" })] });
    renderProjects();

    await screen.findByText("Armar el huerto");

    expect(screen.queryByRole("button", { name: /^(Subir|Bajar)/ })).toBeNull();
    expect(draggable).not.toHaveBeenCalled();
    expect(dropTargetForElements).not.toHaveBeenCalled();
  });
});
