import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { ProjectDetailPage } from "./ProjectDetailPage";
import type { ProjectStatus } from "./queries";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), POST: vi.fn(), PATCH: vi.fn() } }));

// openapi-fetch tipa cada llamada por ruta: la forma de la llamada se tipa a mano, como en ProjectsPage.test.tsx.
type Call = (path: string, init?: unknown) => Promise<unknown>;
const get = vi.mocked(api.GET) as unknown as Mock<Call>;
const post = vi.mocked(api.POST) as unknown as Mock<Call>;
const patch = vi.mocked(api.PATCH) as unknown as Mock<Call>;

type ProjectDetail = components["schemas"]["ProjectDetail"];
type NextAction = components["schemas"]["NextAction"];

const PROJECT_ID = "b0000000-0000-4000-8000-000000000001";
const LABORAL = { id: "50000000-0000-4000-8000-000000000001", name: "Laboral" };
const CONTEXT = {
  id: "60000000-0000-4000-8000-000000000001",
  code: "computer",
  name: "Compu",
  is_system: false,
};

function action(n: number, overrides: Partial<NextAction> = {}): NextAction {
  return {
    id: `c0000000-0000-4000-8000-${String(n).padStart(12, "0")}`,
    title: `Acción ${String(n)}`,
    context_id: CONTEXT.id,
    segment_id: LABORAL.id,
    project_id: PROJECT_ID,
    done: false,
    ...overrides,
  };
}

const PENDING = action(1, { title: "Comprar semillas" });
const DONE = action(2, { title: "Armar la cama", done: true });

function detail(overrides: Partial<ProjectDetail> = {}): ProjectDetail {
  return {
    id: PROJECT_ID,
    segment_id: LABORAL.id,
    title: "Armar el huerto",
    status: "active",
    description: null,
    target_date: null,
    actions_total: 2,
    actions_done: 1,
    actions: [PENDING, DONE],
    ...overrides,
  };
}

function ok(data: unknown) {
  // El mock no tipa el cuerpo de cada ruta: el tipo real lo fija el cliente generado.
  return { data: data as never, response: new Response() };
}

function problem(status: number, code: string) {
  return {
    type: `https://kaicho.jocasforge.com.ar/problems/${code}`,
    title: "Error",
    status,
    code,
  };
}

/** Responde las lecturas: el proyecto (lo que devuelva project) y los segmentos y contextos. */
function serveReads(project: () => Promise<unknown>) {
  get.mockImplementation((path: string) => {
    if (path === "/projects/{id}") return project();
    if (path === "/segments") return Promise.resolve(ok({ segments: [LABORAL] }));
    if (path === "/contexts") return Promise.resolve(ok({ items: [CONTEXT] }));
    throw new Error(`GET sin mock: ${path}`);
  });
}

/** Un servidor mínimo: el GET devuelve el proyecto guardado y el PATCH cambia su estado. */
function serve(project: ProjectDetail) {
  let stored = project;
  serveReads(() => Promise.resolve(ok(stored)));
  patch.mockImplementation((_path: string, init: unknown) => {
    const { body } = init as { body: { status: ProjectStatus } };
    stored = { ...stored, status: body.status };
    return Promise.resolve(ok(stored));
  });
}

function renderDetail() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[`/proyectos/${PROJECT_ID}`]}>
        <Routes>
          <Route path="/proyectos" element={<p>listado de proyectos</p>} />
          <Route path="/proyectos/:id" element={<ProjectDetailPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

/** Renderiza y espera a que el proyecto esté cargado (el select de estado ya está en pantalla). */
async function loadDetail() {
  renderDetail();
  await screen.findByRole("combobox", { name: strings.projects.statusLabel });
}

function statusSelect() {
  return screen.getByRole("combobox", { name: strings.projects.statusLabel });
}

function chooseStatus(status: ProjectStatus) {
  fireEvent.change(statusSelect(), { target: { value: status } });
}

function detailReads() {
  return get.mock.calls.filter(([path]) => path === "/projects/{id}").length;
}

async function openActionForm() {
  fireEvent.click(screen.getByRole("button", { name: strings.projectDetail.addAction }));
  await screen.findByRole("option", { name: CONTEXT.name });
}

function actionTitleInput() {
  return screen.getByRole("textbox", { name: strings.projectDetail.actionTitleLabel });
}

function actionContextSelect() {
  return screen.getByRole("combobox", { name: strings.projectDetail.actionContextLabel });
}

function actionSubmit() {
  return screen.getByRole("button", { name: strings.projectDetail.actionSave });
}

/** Argumentos esperados de PATCH /projects/{id}: el id va en el path, el cuerpo lleva el estado y el cierre. */
function expectPatch(body: { status: ProjectStatus; close_open_actions: boolean }) {
  return {
    params: { path: { id: PROJECT_ID } },
    body,
  };
}

describe("ProjectDetailPage: detalle y acciones", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    patch.mockReset();
  });

  it("muestra título, progreso, segmento y las dos secciones de acciones", async () => {
    serve(detail());
    renderDetail();

    expect(await screen.findByRole("heading", { level: 1, name: "Armar el huerto" })).toBeTruthy();
    expect(screen.getByText("1 de 2 acciones hechas")).toBeTruthy();
    expect(await screen.findByText("Segmento: Laboral")).toBeTruthy();
    expect(screen.getByRole("heading", { name: strings.projectDetail.pending })).toBeTruthy();
    expect(screen.getByRole("heading", { name: strings.projectDetail.done })).toBeTruthy();
    expect(screen.getByRole("checkbox", { name: PENDING.title })).toBeTruthy();
    expect(screen.getByRole("checkbox", { name: DONE.title })).toBeTruthy();
  });

  it("marcar una pendiente manda POST /next-actions/{id}/done y vuelve a pedir el proyecto", async () => {
    serve(detail());
    post.mockResolvedValueOnce(ok(action(1, { done: true })));
    await loadDetail();

    fireEvent.click(screen.getByRole("checkbox", { name: PENDING.title }));

    await waitFor(() => {
      expect(post).toHaveBeenCalledWith("/next-actions/{id}/done", {
        params: { path: { id: PENDING.id } },
      });
    });
    await waitFor(() => {
      expect(detailReads()).toBeGreaterThan(1);
    });
  });

  it("una acción hecha tiene el checkbox marcado y deshabilitado", async () => {
    serve(detail());
    await loadDetail();

    const done = screen.getByRole("checkbox", { name: DONE.title });
    expect(done).toHaveProperty("checked", true);
    expect(done).toHaveProperty("disabled", true);
  });

  it("pasar a Bolsa manda PATCH con close_open_actions en false y no abre diálogo", async () => {
    serve(detail());
    await loadDetail();

    chooseStatus("future");

    await waitFor(() => {
      expect(patch).toHaveBeenCalledWith(
        "/projects/{id}",
        expectPatch({ status: "future", close_open_actions: false }),
      );
    });
    await waitFor(() => {
      expect(statusSelect()).toHaveProperty("value", "future");
    });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("pasar a Completado sin acciones abiertas manda PATCH con false y no abre diálogo", async () => {
    serve(detail({ actions: [DONE], actions_total: 1, actions_done: 1 }));
    await loadDetail();

    chooseStatus("completed");

    await waitFor(() => {
      expect(patch).toHaveBeenCalledWith(
        "/projects/{id}",
        expectPatch({ status: "completed", close_open_actions: false }),
      );
    });
    await waitFor(() => {
      expect(statusSelect()).toHaveProperty("value", "completed");
    });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("pasar a Completado con 2 acciones abiertas abre el diálogo y Cerrar proyecto manda PATCH con true", async () => {
    serve(detail());
    patch.mockResolvedValueOnce({
      error: { ...problem(409, "open-actions"), open_actions: 2 },
      response: new Response(null, { status: 409 }),
    });
    await loadDetail();

    chooseStatus("completed");

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/2 acciones abiertas/)).toBeTruthy();
    fireEvent.click(
      within(dialog).getByRole("button", { name: strings.projectDetail.closeDialog.confirm }),
    );

    await waitFor(() => {
      expect(patch).toHaveBeenLastCalledWith(
        "/projects/{id}",
        expectPatch({ status: "completed", close_open_actions: true }),
      );
    });
    expect(patch.mock.calls[0]).toEqual([
      "/projects/{id}",
      expectPatch({ status: "completed", close_open_actions: false }),
    ]);
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(statusSelect()).toHaveProperty("value", "completed");
  });

  it("Cancelar en el diálogo de cierre no cambia el estado", async () => {
    serve(detail());
    patch.mockResolvedValueOnce({
      error: { ...problem(409, "open-actions"), open_actions: 2 },
      response: new Response(null, { status: 409 }),
    });
    await loadDetail();

    chooseStatus("completed");
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: strings.projects.cancel }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(patch).toHaveBeenCalledTimes(1);
    expect(statusSelect()).toHaveProperty("value", "active");
  });

  it("reabrir un proyecto completado manda PATCH con false y no abre diálogo", async () => {
    serve(detail({ status: "completed", actions: [DONE], actions_total: 1, actions_done: 1 }));
    await loadDetail();

    chooseStatus("active");

    await waitFor(() => {
      expect(patch).toHaveBeenCalledWith(
        "/projects/{id}",
        expectPatch({ status: "active", close_open_actions: false }),
      );
    });
    await waitFor(() => {
      expect(statusSelect()).toHaveProperty("value", "active");
    });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("si falla el cambio de estado avisa, sin diálogo y sin cambiar el estado", async () => {
    serve(detail());
    patch.mockResolvedValueOnce({
      error: problem(500, "internal-error"),
      response: new Response(null, { status: 500 }),
    });
    await loadDetail();

    chooseStatus("future");

    expect(await screen.findByText(strings.projectDetail.statusError)).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(statusSelect()).toHaveProperty("value", "active");
  });

  it("con el título vacío, agregar acción no llama a la API", async () => {
    serve(detail());
    await loadDetail();
    await openActionForm();

    fireEvent.change(actionTitleInput(), { target: { value: "   " } });
    fireEvent.change(actionContextSelect(), { target: { value: CONTEXT.id } });
    expect(actionSubmit()).toHaveProperty("disabled", true);
    fireEvent.submit(actionTitleInput().closest("form") as HTMLFormElement);

    expect(post).not.toHaveBeenCalled();
  });

  it("con título y contexto, agregar acción manda POST con project_id y limpia el formulario", async () => {
    serve(detail());
    post.mockResolvedValueOnce(ok(action(3, { title: "Llamar al banco" })));
    await loadDetail();
    await openActionForm();

    fireEvent.change(actionTitleInput(), { target: { value: "  Llamar al banco  " } });
    fireEvent.change(actionContextSelect(), { target: { value: CONTEXT.id } });
    fireEvent.click(actionSubmit());

    await waitFor(() => {
      expect(post).toHaveBeenCalledWith("/next-actions", {
        body: { title: "Llamar al banco", context_id: CONTEXT.id, project_id: PROJECT_ID },
      });
    });
    await waitFor(() => {
      expect(actionTitleInput()).toHaveProperty("value", "");
    });
    expect(actionContextSelect()).toHaveProperty("value", "");
  });

  it("si el servidor responde 422 al agregar, muestra el motivo junto al campo", async () => {
    serve(detail());
    post.mockResolvedValueOnce({
      error: {
        ...problem(422, "validation-error"),
        errors: [{ field: "title", message: "El título es demasiado largo." }],
      },
      response: new Response(null, { status: 422 }),
    });
    await loadDetail();
    await openActionForm();

    fireEvent.change(actionTitleInput(), { target: { value: "Una acción" } });
    fireEvent.change(actionContextSelect(), { target: { value: CONTEXT.id } });
    fireEvent.click(actionSubmit());

    const form = actionTitleInput().closest("form") as HTMLFormElement;
    await waitFor(() => {
      expect(within(form).getByRole("alert").textContent).toBe(
        strings.projectDetail.errors.unprocessable("El título es demasiado largo."),
      );
    });
  });

  it("un proyecto inexistente muestra el aviso y un link de vuelta a proyectos", async () => {
    serveReads(() =>
      Promise.resolve({ data: undefined, response: new Response(null, { status: 404 }) }),
    );
    renderDetail();

    expect(await screen.findByText(strings.projectDetail.notFound)).toBeTruthy();
    const back = screen.getByRole("link", { name: strings.projectDetail.back });
    expect(back.getAttribute("href")).toBe("/proyectos");

    fireEvent.click(back);
    expect(await screen.findByText("listado de proyectos")).toBeTruthy();
  });

  it("si falla la carga por otra razón, muestra el aviso genérico", async () => {
    serveReads(() =>
      Promise.resolve({ data: undefined, response: new Response(null, { status: 500 }) }),
    );
    renderDetail();

    expect(await screen.findByText(strings.projectDetail.loadError)).toBeTruthy();
    expect(screen.queryByText(strings.projectDetail.notFound)).toBeNull();
  });
});
