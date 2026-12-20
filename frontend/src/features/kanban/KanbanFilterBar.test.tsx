import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { KanbanFilterBar } from "./KanbanFilterBar";
import { throwOnLoadFailure } from "../../state/queryClient";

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
  area_id: null,
  goal_id: null,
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
  area_id: null,
  goal_id: null,
  title: "Mudanza",
  status: "active",
  description: null,
  target_date: null,
  actions_total: 0,
  actions_done: 0,
  actions_someday: 0,
};
const PAUSADO: Project = {
  id: "9a000000-0000-4000-8000-000000000003",
  segment_id: LABORAL.id,
  area_id: null,
  goal_id: null,
  title: "Viaje",
  status: "paused",
  description: null,
  target_date: null,
  actions_total: 0,
  actions_done: 0,
  actions_someday: 0,
};
const NONE: Filters = { segment_id: null, project_id: null, show_paused: false };

/** Filtros guardados y listas del usuario, cada una por su ruta. */
function mockLists(saved: Filters, projects: Project[] = [CONTRATO, MUDANZA]) {
  get.mockImplementation((path: string) => {
    if (path === "/kanban/filters") {
      return Promise.resolve({ data: saved, response: new Response() });
    }
    if (path === "/segments") {
      return Promise.resolve({ data: { segments: [LABORAL, PERSONAL] }, response: new Response() });
    }
    if (path === "/projects") {
      return Promise.resolve({ data: { projects }, response: new Response() });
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
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, throwOnError: throwOnLoadFailure } },
  });
  render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <KanbanFilterBar />
      </ErrorDialogProvider>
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

  it("si guardar falla abre el diálogo, el filtro sigue como estaba y Reintentar manda el mismo filtro", async () => {
    mockLists(NONE);
    put
      .mockResolvedValueOnce({
        error: problem("internal-error", 500),
        response: new Response(null, { status: 500 }),
      })
      .mockResolvedValueOnce({
        data: { segment_id: LABORAL.id, project_id: null, show_paused: false },
        response: new Response(),
      });
    renderBar();
    await screen.findByRole("option", { name: LABORAL.name });
    await waitForFilters();

    fireEvent.change(segmentSelect(), { target: { value: LABORAL.id } });

    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText(strings.kanban.filters.saveErrorTitle)).toBeTruthy();
    expect(segmentSelect()).toHaveProperty("value", "");

    fireEvent.click(within(dialog).getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(put).toHaveBeenCalledTimes(2);
    });
    expect(put.mock.calls[1]).toEqual(put.mock.calls[0]);
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
  });

  it("con 'Mostrar pausados' apagado no lista los proyectos En Pausa", async () => {
    mockLists(NONE, [CONTRATO, PAUSADO]);
    renderBar();
    await screen.findByRole("option", { name: CONTRATO.title });

    expect(optionTexts(projectSelect())).toEqual([
      strings.kanban.filters.allProjects,
      CONTRATO.title,
    ]);
  });

  it("con 'Mostrar pausados' encendido lista los proyectos En Pausa", async () => {
    mockLists({ ...NONE, show_paused: true }, [CONTRATO, PAUSADO]);
    renderBar();
    await screen.findByRole("option", { name: PAUSADO.title });

    expect(optionTexts(projectSelect())).toEqual([
      strings.kanban.filters.allProjects,
      CONTRATO.title,
      PAUSADO.title,
    ]);
  });

  it("un proyecto En Pausa guardado, con 'Mostrar pausados' apagado, se limpia con una sola mutación", async () => {
    // La mutación queda pendiente a propósito: con el deshabilitado se ve que guardar terminó.
    let saved: (value: unknown) => void = () => undefined;
    put.mockReturnValueOnce(
      new Promise((resolve) => {
        saved = resolve;
      }),
    );
    mockLists({ ...NONE, segment_id: LABORAL.id, project_id: PAUSADO.id }, [CONTRATO, PAUSADO]);
    renderBar();

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/kanban/filters", {
        body: { ...NONE, segment_id: LABORAL.id },
      });
    });
    await waitFor(() => {
      expect(segmentSelect()).toHaveProperty("disabled", true);
    });
    saved({ data: { ...NONE, segment_id: LABORAL.id }, response: new Response() });
    await waitFor(() => {
      expect(segmentSelect()).toHaveProperty("disabled", false);
    });
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(put).toHaveBeenCalledTimes(1);
  });

  it("apagar 'Mostrar pausados' con un proyecto En Pausa elegido lo limpia en un solo envío", async () => {
    mockLists({ ...NONE, project_id: PAUSADO.id, show_paused: true }, [CONTRATO, PAUSADO]);
    put.mockResolvedValueOnce({ data: NONE, response: new Response() });
    renderBar();
    await waitFor(() => {
      expect(showPausedToggle()).toHaveProperty("checked", true);
    });

    fireEvent.click(showPausedToggle());

    await waitFor(() => {
      expect(showPausedToggle()).toHaveProperty("checked", false);
    });
    expect(put).toHaveBeenCalledTimes(1);
    expect(put).toHaveBeenCalledWith("/kanban/filters", { body: NONE });
  });

  it("con 'Mostrar pausados' encendido, un proyecto En Pausa guardado no se limpia", async () => {
    mockLists({ ...NONE, project_id: PAUSADO.id, show_paused: true }, [CONTRATO, PAUSADO]);
    renderBar();

    await waitFor(() => {
      expect(projectSelect()).toHaveProperty("value", PAUSADO.id);
    });
    expect(put).not.toHaveBeenCalled();
  });

  it.each(["500", "red"])(
    "si falla la limpieza (%s), avisa en la barra y el próximo cambio guarda sin el proyecto",
    async (failure) => {
      mockLists({ ...NONE, project_id: PAUSADO.id }, [CONTRATO, PAUSADO]);
      if (failure === "red") put.mockRejectedValueOnce(new TypeError("Failed to fetch"));
      else
        put.mockResolvedValueOnce({
          error: problem("internal-error", 500),
          response: new Response(null, { status: 500 }),
        });
      const updated = { ...NONE, segment_id: LABORAL.id };
      put.mockResolvedValueOnce({ data: updated, response: new Response() });
      renderBar();

      const notice = await screen.findByRole("status");
      expect(notice.textContent).toContain(strings.kanban.filters.clearError);
      expect(screen.queryByRole("alertdialog")).toBeNull();
      expect(projectSelect()).toHaveProperty("value", "");
      expect(segmentSelect()).toHaveProperty("disabled", false);
      expect(put).toHaveBeenCalledTimes(1);
      fireEvent.change(segmentSelect(), { target: { value: LABORAL.id } });
      await waitFor(() => {
        expect(segmentSelect()).toHaveProperty("value", LABORAL.id);
      });
      expect(put).toHaveBeenCalledTimes(2);
      expect(put).toHaveBeenLastCalledWith("/kanban/filters", { body: updated });
      expect(screen.queryByText(strings.kanban.filters.clearError)).toBeNull();
    },
  );
});
