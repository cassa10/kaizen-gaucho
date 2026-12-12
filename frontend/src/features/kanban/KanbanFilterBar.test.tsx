import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { KanbanFilterBar } from "./KanbanFilterBar";

// Se mockea el cliente y no fetch: igual que en KanbanPage.test.tsx.
vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), PUT: vi.fn() } }));

type Filters = components["schemas"]["KanbanFilters"];
type Project = components["schemas"]["Project"];

const get = vi.mocked(api.GET);
const put = vi.mocked(api.PUT);

const LABORAL = { id: "5a000000-0000-4000-8000-000000000001", name: "Laboral" };
const PERSONAL = { id: "5a000000-0000-4000-8000-000000000002", name: "Personal" };
const CONTRATO: Project = {
  id: "9a000000-0000-4000-8000-000000000001",
  segment_id: LABORAL.id,
  title: "Contrato nuevo",
  status: "active",
  description: null,
  target_date: null,
  actions_total: 0,
  actions_done: 0,
  actions_someday: 0,
};
const MUDANZA: Project = {
  id: "9a000000-0000-4000-8000-000000000002",
  segment_id: PERSONAL.id,
  title: "Mudanza",
  status: "active",
  description: null,
  target_date: null,
  actions_total: 0,
  actions_done: 0,
  actions_someday: 0,
};
const NONE: Filters = { segment_id: null, project_id: null, show_paused: false };

/** Filtros guardados y listas del usuario, cada una por su ruta. */
function mockLists(saved: Filters) {
  get.mockImplementation((path: string) => {
    if (path === "/kanban/filters") {
      return Promise.resolve({ data: saved, response: new Response() });
    }
    if (path === "/segments") {
      return Promise.resolve({ data: { segments: [LABORAL, PERSONAL] }, response: new Response() });
    }
    if (path === "/projects") {
      return Promise.resolve({ data: { projects: [CONTRATO, MUDANZA] }, response: new Response() });
    }
    throw new Error(`GET sin mock: ${path}`);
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

function renderBar() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <KanbanFilterBar />
    </QueryClientProvider>,
  );
}

function segmentSelect() {
  return screen.getByRole("combobox", { name: strings.kanban.filters.segment });
}

function projectSelect() {
  return screen.getByRole("combobox", { name: strings.kanban.filters.project });
}

function showPausedToggle() {
  return screen.getByRole("switch", { name: strings.kanban.filters.showPaused });
}

function optionTexts(select: HTMLElement) {
  return within(select)
    .getAllByRole("option")
    .map((option) => option.textContent);
}

// Los selects se habilitan cuando llegan los filtros guardados.
async function waitForFilters() {
  await waitFor(() => {
    expect(segmentSelect()).toHaveProperty("disabled", false);
  });
}

describe("KanbanFilterBar", () => {
  beforeEach(() => {
    get.mockReset();
    put.mockReset();
  });

  it("ofrece 'todos' y las listas del usuario, y muestra el filtro guardado", async () => {
    mockLists({ ...NONE, segment_id: PERSONAL.id });
    renderBar();
    await screen.findByRole("option", { name: MUDANZA.title });

    expect(optionTexts(segmentSelect())).toEqual([
      strings.kanban.filters.allSegments,
      LABORAL.name,
      PERSONAL.name,
    ]);
    expect(optionTexts(projectSelect())).toEqual([
      strings.kanban.filters.allProjects,
      CONTRATO.title,
      MUDANZA.title,
    ]);
    await waitFor(() => {
      expect(segmentSelect()).toHaveProperty("value", PERSONAL.id);
    });
    expect(projectSelect()).toHaveProperty("value", "");
  });

  it("elegir un segmento guarda el filtro y conserva el proyecto", async () => {
    mockLists({ ...NONE, project_id: MUDANZA.id });
    put.mockResolvedValueOnce({
      data: { ...NONE, segment_id: LABORAL.id, project_id: MUDANZA.id },
      response: new Response(),
    });
    renderBar();
    await screen.findByRole("option", { name: LABORAL.name });
    await waitForFilters();

    fireEvent.change(segmentSelect(), { target: { value: LABORAL.id } });

    await waitFor(() => {
      expect(segmentSelect()).toHaveProperty("value", LABORAL.id);
    });
    expect(put).toHaveBeenCalledWith("/kanban/filters", {
      body: { ...NONE, segment_id: LABORAL.id, project_id: MUDANZA.id },
    });
  });

  it("'Todos' guarda el filtro sin segmento", async () => {
    mockLists({ ...NONE, segment_id: LABORAL.id });
    put.mockResolvedValueOnce({ data: NONE, response: new Response() });
    renderBar();
    await waitFor(() => {
      expect(segmentSelect()).toHaveProperty("value", LABORAL.id);
    });

    fireEvent.change(segmentSelect(), { target: { value: "" } });

    await waitFor(() => {
      expect(segmentSelect()).toHaveProperty("value", "");
    });
    expect(put).toHaveBeenCalledWith("/kanban/filters", { body: NONE });
  });

  it("'Mostrar pausados' viene apagado y muestra el valor guardado", async () => {
    mockLists({ ...NONE, show_paused: true });
    renderBar();

    await waitFor(() => {
      expect(showPausedToggle()).toHaveProperty("checked", true);
    });
  });

  it("'Mostrar pausados' guarda el filtro y conserva el segmento y el proyecto", async () => {
    mockLists({ ...NONE, segment_id: LABORAL.id, project_id: MUDANZA.id });
    put.mockResolvedValueOnce({
      data: { segment_id: LABORAL.id, project_id: MUDANZA.id, show_paused: true },
      response: new Response(),
    });
    renderBar();
    await screen.findByRole("option", { name: LABORAL.name });
    await waitForFilters();
    expect(showPausedToggle()).toHaveProperty("checked", false);

    fireEvent.click(showPausedToggle());

    await waitFor(() => {
      expect(showPausedToggle()).toHaveProperty("checked", true);
    });
    expect(put).toHaveBeenCalledWith("/kanban/filters", {
      body: { segment_id: LABORAL.id, project_id: MUDANZA.id, show_paused: true },
    });
  });

  it("elegir un segmento conserva 'Mostrar pausados'", async () => {
    mockLists({ ...NONE, show_paused: true });
    put.mockResolvedValueOnce({
      data: { ...NONE, segment_id: LABORAL.id, show_paused: true },
      response: new Response(),
    });
    renderBar();
    await screen.findByRole("option", { name: LABORAL.name });
    await waitForFilters();

    fireEvent.change(segmentSelect(), { target: { value: LABORAL.id } });

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/kanban/filters", {
        body: { segment_id: LABORAL.id, project_id: null, show_paused: true },
      });
    });
  });

  it("si guardar falla avisa, y el filtro sigue como estaba", async () => {
    mockLists(NONE);
    put.mockResolvedValueOnce({
      error: problem("internal-error", 500),
      response: new Response(null, { status: 500 }),
    });
    renderBar();
    await screen.findByRole("option", { name: LABORAL.name });
    await waitForFilters();

    fireEvent.change(segmentSelect(), { target: { value: LABORAL.id } });

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.kanban.filters.saveError,
    );
    expect(segmentSelect()).toHaveProperty("value", "");
  });
});
