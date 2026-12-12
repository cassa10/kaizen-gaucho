import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { KANBAN_KEY, PROJECTS_KEY, SEGMENTS_KEY } from "../kanban/queries";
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
const DELEGAR = {
  id: "60000000-0000-4000-8000-000000000002",
  code: "delegate",
  name: "Delegar",
  is_system: true,
};

function action(n: number, overrides: Partial<NextAction> = {}): NextAction {
  return {
    id: `c0000000-0000-4000-8000-${String(n).padStart(12, "0")}`,
    title: `Acción ${String(n)}`,
    context_id: CONTEXT.id,
    segment_id: LABORAL.id,
    project_id: PROJECT_ID,
    done: false,
    is_reminder: false,
    someday: false,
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
    actions_someday: 0,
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

/** PATCH que el servidor rechaza con 409: cerrar con acciones abiertas sin confirmar (RN-31). */
function openActionsConflict(openActions: number) {
  return {
    error: { ...problem(409, "open-actions"), open_actions: openActions },
    response: new Response(null, { status: 409 }),
  };
}

function failure(status: number) {
  return { data: undefined, response: new Response(null, { status }) };
}

const okSegments = () => Promise.resolve(ok({ segments: [LABORAL] }));

/** Responde las lecturas: el proyecto (lo que devuelva project) y los segmentos. Contextos: siempre CONTEXT y DELEGAR. */
function serveReads(
  project: () => Promise<unknown>,
  segments: () => Promise<unknown> = okSegments,
) {
  get.mockImplementation((path: string) => {
    if (path === "/projects/{id}") return project();
    if (path === "/segments") return segments();
    if (path === "/contexts") return Promise.resolve(ok({ items: [CONTEXT, DELEGAR] }));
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

/**
 * Sin reintentos salvo que el test pida los de por defecto. Sin espera entre reintentos: el proyecto
 * reintenta con su propia regla (ver useProject), y esa espera no es lo que se prueba aquí.
 */
function renderDetail({ retries = false }: { retries?: boolean } = {}) {
  const queries = retries ? { retryDelay: 0 } : { retryDelay: 0, retry: false };
  const queryClient = new QueryClient({ defaultOptions: { queries } });
  const invalidate = vi.spyOn(queryClient, "invalidateQueries");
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
  return { queryClient, invalidate };
}

/** Renderiza y espera a que el proyecto esté cargado (el select de estado ya está en pantalla). */
async function loadDetail() {
  const rendered = renderDetail();
  await screen.findByRole("combobox", { name: strings.projects.statusLabel });
  return rendered;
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

  it("una acción Algún día/Tal vez no aparece en las pendientes", async () => {
    const someday = action(3, { title: "Aprender a injertar", someday: true });
    serve(detail({ actions: [PENDING, someday], actions_total: 2, actions_done: 0 }));
    await loadDetail();

    expect(screen.getByRole("checkbox", { name: PENDING.title })).toBeTruthy();
    expect(screen.queryByText(someday.title)).toBeNull();
  });

  it("con una sola acción, el progreso dice acción hecha", async () => {
    serve(detail({ actions: [DONE], actions_total: 1, actions_done: 1 }));
    await loadDetail();

    expect(screen.getByText("1 de 1 acción hecha")).toBeTruthy();
  });

  it("si el nombre del segmento no se resuelve, no muestra su id", async () => {
    serveReads(
      () => Promise.resolve(ok(detail())),
      () => Promise.resolve(failure(500)),
    );
    const { queryClient } = renderDetail();

    await screen.findByRole("heading", { level: 1, name: "Armar el huerto" });
    await waitFor(() => {
      expect(queryClient.getQueryState(SEGMENTS_KEY)?.status).toBe("error");
    });
    expect(screen.queryByText(/Segmento:/)).toBeNull();
  });

  it("marcar una pendiente manda POST /next-actions/{id}/done, vuelve a pedir el proyecto y refresca el tablero", async () => {
    serve(detail());
    post.mockResolvedValueOnce(ok(action(1, { done: true })));
    const { invalidate } = await loadDetail();

    fireEvent.click(screen.getByRole("checkbox", { name: PENDING.title }));

    await waitFor(() => {
      expect(post).toHaveBeenCalledWith("/next-actions/{id}/done", {
        params: { path: { id: PENDING.id } },
      });
    });
    await waitFor(() => {
      expect(detailReads()).toBeGreaterThan(1);
    });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: KANBAN_KEY });
  });

  describe("foco al completar", () => {
    const SECOND = action(3, { title: "Regar" });

    // El servidor pasa a hecha la acción que se marca: la fila cambia de sección como en producción.
    function serveCompleting(pending: NextAction[]) {
      let actions = [...pending, DONE];
      serveReads(() => Promise.resolve(ok(detail({ actions }))));
      post.mockImplementation((_path: string, init: unknown) => {
        const { id } = (init as { params: { path: { id: string } } }).params.path;
        actions = actions.map((a) => (a.id === id ? { ...a, done: true } : a));
        return Promise.resolve(ok(action(1, { done: true })));
      });
    }

    it("pasa a la siguiente pendiente", async () => {
      serveCompleting([PENDING, SECOND]);
      await loadDetail();

      fireEvent.click(screen.getByRole("checkbox", { name: PENDING.title }));

      await waitFor(() => {
        expect(document.activeElement).toBe(screen.getByRole("checkbox", { name: SECOND.title }));
      });
    });

    it("sin más pendientes, va al título de la sección", async () => {
      serveCompleting([PENDING]);
      await loadDetail();

      fireEvent.click(screen.getByRole("checkbox", { name: PENDING.title }));

      await waitFor(() => {
        expect(document.activeElement).toBe(
          screen.getByRole("heading", { name: strings.projectDetail.pending }),
        );
      });
    });
  });

  it("un doble clic en una pendiente manda un solo POST", async () => {
    serve(detail());
    post.mockReturnValueOnce(new Promise(() => undefined));
    await loadDetail();

    const checkbox = screen.getByRole("checkbox", { name: PENDING.title });
    fireEvent.click(checkbox);
    await waitFor(() => {
      expect(checkbox).toHaveProperty("disabled", true);
    });
    fireEvent.click(checkbox);
    // Un turno más: si el segundo clic mandara otro POST, ya estaría contado.
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(post).toHaveBeenCalledTimes(1);
  });

  it("si falla marcar una acción, avisa", async () => {
    serve(detail());
    post.mockResolvedValueOnce({
      error: problem(500, "internal-error"),
      response: new Response(null, { status: 500 }),
    });
    await loadDetail();

    fireEvent.click(screen.getByRole("checkbox", { name: PENDING.title }));

    expect(await screen.findByText(strings.projectDetail.completeError)).toBeTruthy();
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
    patch.mockResolvedValueOnce(openActionsConflict(2));
    const { invalidate } = await loadDetail();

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
    // Cerrar con acciones abiertas cambia el tablero: las acciones pasan a hechas.
    await waitFor(() => {
      expect(invalidate).toHaveBeenCalledWith({ queryKey: KANBAN_KEY });
    });
  });

  it("con 1 acción abierta, el diálogo lo dice en singular", async () => {
    serve(detail({ actions: [PENDING], actions_total: 1, actions_done: 0 }));
    patch.mockResolvedValueOnce(openActionsConflict(1));
    await loadDetail();

    chooseStatus("completed");

    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByText(
        "Este proyecto tiene 1 acción abierta. Si lo cerrás, pasa a hechas.",
      ),
    ).toBeTruthy();
  });

  it("Cancelar en el diálogo de cierre no cambia el estado", async () => {
    serve(detail());
    patch.mockResolvedValueOnce(openActionsConflict(2));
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

  it("con el cierre en vuelo, Esc no cierra el diálogo", async () => {
    serve(detail());
    patch.mockResolvedValueOnce(openActionsConflict(2));
    patch.mockReturnValueOnce(new Promise(() => undefined));
    await loadDetail();

    chooseStatus("completed");
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(
      within(dialog).getByRole("button", { name: strings.projectDetail.closeDialog.confirm }),
    );
    await waitFor(() => {
      expect(patch).toHaveBeenCalledTimes(2);
    });
    fireEvent(dialog, new Event("cancel", { cancelable: true }));

    expect(screen.queryByRole("dialog")).not.toBeNull();
  });

  it("si falla la confirmación del cierre, avisa y el estado no cambia", async () => {
    serve(detail());
    patch.mockResolvedValueOnce(openActionsConflict(2));
    patch.mockResolvedValueOnce({
      error: problem(500, "internal-error"),
      response: new Response(null, { status: 500 }),
    });
    await loadDetail();

    chooseStatus("completed");
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(
      within(dialog).getByRole("button", { name: strings.projectDetail.closeDialog.confirm }),
    );

    expect(await screen.findByText(strings.projectDetail.statusError)).toBeTruthy();
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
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
    // La mutación arranca fuera del ciclo de eventos: se espera un turno antes de afirmar.
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(post).not.toHaveBeenCalled();
  });

  it("con título y contexto, agregar acción manda POST con project_id, limpia el formulario, devuelve el foco al título y refresca el tablero", async () => {
    serve(detail());
    post.mockResolvedValueOnce(ok(action(3, { title: "Llamar al banco" })));
    const { invalidate } = await loadDetail();
    await openActionForm();

    fireEvent.change(actionTitleInput(), { target: { value: "  Llamar al banco  " } });
    fireEvent.change(actionContextSelect(), { target: { value: CONTEXT.id } });
    // Con teclado el foco está en Agregar: tras el alta debe volver al título, no quedar en el botón.
    actionSubmit().focus();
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
    expect(document.activeElement).toBe(actionTitleInput());
    await waitFor(() => {
      expect(invalidate).toHaveBeenCalledWith({ queryKey: KANBAN_KEY });
    });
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

  it("un 422 sin motivo muestra el aviso genérico", async () => {
    serve(detail());
    post.mockResolvedValueOnce({
      error: problem(422, "validation-error"),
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
        strings.projectDetail.errors.invalidAction,
      );
    });
  });

  it("Cancelar en el formulario lo cierra y devuelve el foco al botón de agregar", async () => {
    serve(detail());
    await loadDetail();
    await openActionForm();

    fireEvent.click(screen.getByRole("button", { name: strings.projects.cancel }));

    expect(
      screen.queryByRole("textbox", { name: strings.projectDetail.actionTitleLabel }),
    ).toBeNull();
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: strings.projectDetail.addAction }),
    );
  });

  describe("alta con Delegar (RN-37)", () => {
    const delegatedTo = () =>
      screen.getByLabelText<HTMLInputElement>(strings.delegation.delegatedToLabel);
    const followUp = () =>
      screen.getByLabelText<HTMLInputElement>(strings.delegation.followUpLabel);

    async function fillAction(contextId: string) {
      await openActionForm();
      fireEvent.change(actionTitleInput(), { target: { value: "Pedir presupuesto" } });
      fireEvent.change(actionContextSelect(), { target: { value: contextId } });
    }

    it("con Delegar pide persona y fecha, y Agregar exige las dos", async () => {
      serve(detail());
      await loadDetail();
      await fillAction(DELEGAR.id);
      expect(delegatedTo()).toHaveProperty("required", true);
      expect(followUp()).toHaveProperty("required", true);
      expect(actionSubmit()).toHaveProperty("disabled", true);

      fireEvent.change(delegatedTo(), { target: { value: "Ana" } });
      expect(actionSubmit()).toHaveProperty("disabled", true);

      fireEvent.change(followUp(), { target: { value: "2026-12-20" } });
      expect(actionSubmit()).toHaveProperty("disabled", false);
    });

    it("con Delegar manda delegated_to recortada y follow_up_date en el alta", async () => {
      serve(detail());
      post.mockResolvedValueOnce(ok(action(3, { title: "Pedir presupuesto" })));
      await loadDetail();
      await fillAction(DELEGAR.id);
      fireEvent.change(delegatedTo(), { target: { value: " Ana " } });
      fireEvent.change(followUp(), { target: { value: "2026-12-20" } });
      fireEvent.click(actionSubmit());

      await waitFor(() => {
        expect(post).toHaveBeenCalledWith("/next-actions", {
          body: {
            title: "Pedir presupuesto",
            context_id: DELEGAR.id,
            project_id: PROJECT_ID,
            delegated_to: "Ana",
            follow_up_date: "2026-12-20",
          },
        });
      });
    });

    it("con otro contexto no muestra los campos de Delegar ni los manda", async () => {
      serve(detail());
      post.mockResolvedValueOnce(ok(action(3, { title: "Pedir presupuesto" })));
      await loadDetail();
      await fillAction(DELEGAR.id);
      fireEvent.change(actionContextSelect(), { target: { value: CONTEXT.id } });
      expect(screen.queryByLabelText(strings.delegation.delegatedToLabel)).toBeNull();
      expect(screen.queryByLabelText(strings.delegation.followUpLabel)).toBeNull();
      fireEvent.click(actionSubmit());

      await waitFor(() => {
        expect(post).toHaveBeenCalledWith("/next-actions", {
          body: { title: "Pedir presupuesto", context_id: CONTEXT.id, project_id: PROJECT_ID },
        });
      });
      const [, init] = post.mock.calls[0] as unknown as [string, { body: object }];
      expect(init.body).not.toHaveProperty("delegated_to");
      expect(init.body).not.toHaveProperty("follow_up_date");
    });
  });

  it("un proyecto inexistente muestra el aviso y un link de vuelta a proyectos", async () => {
    serveReads(() => Promise.resolve(failure(404)));
    renderDetail();

    expect(await screen.findByText(strings.projectDetail.notFound)).toBeTruthy();
    const back = screen.getByRole("link", { name: strings.projectDetail.back });
    expect(back.getAttribute("href")).toBe("/proyectos");

    fireEvent.click(back);
    expect(await screen.findByText("listado de proyectos")).toBeTruthy();
  });

  it("un proyecto inexistente se pide una sola vez, aun con los reintentos por defecto", async () => {
    serveReads(() => Promise.resolve(failure(404)));
    renderDetail({ retries: true });

    expect(await screen.findByText(strings.projectDetail.notFound)).toBeTruthy();
    expect(detailReads()).toBe(1);
  });

  it("si falla la carga por otra razón, muestra el aviso genérico", async () => {
    serveReads(() => Promise.resolve(failure(500)));
    renderDetail();

    expect(await screen.findByText(strings.projectDetail.loadError)).toBeTruthy();
    expect(screen.queryByText(strings.projectDetail.notFound)).toBeNull();
  });

  it("si una recarga falla con el proyecto ya cargado, lo sigue mostrando sin aviso de carga", async () => {
    serve(detail());
    const { queryClient } = await loadDetail();

    serveReads(() => Promise.resolve(failure(500)));
    // Las observadoras de TanStack avisan en un turno posterior: se espera uno para ver el render.
    await act(async () => {
      await queryClient.refetchQueries({ queryKey: [...PROJECTS_KEY, "detail", PROJECT_ID] });
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    expect(queryClient.getQueryState([...PROJECTS_KEY, "detail", PROJECT_ID])?.status).toBe(
      "error",
    );
    expect(screen.getByRole("heading", { level: 1, name: "Armar el huerto" })).toBeTruthy();
    expect(screen.queryByText(strings.projectDetail.loadError)).toBeNull();
  });

  it("una lista cacheada bajo la clave de un estado no se toma por el detalle de ese id", async () => {
    // El id de la ruta ("active") coincide con un estado de la lista: las dos claves no pueden colisionar.
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retryDelay: 0, retry: false } },
    });
    queryClient.setQueryData(
      [...PROJECTS_KEY, "active"],
      [{ id: PROJECT_ID, title: "Listado de activos" }],
    );
    serveReads(() => Promise.resolve(ok(detail())));
    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={["/proyectos/active"]}>
          <Routes>
            <Route path="/proyectos/:id" element={<ProjectDetailPage />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByRole("heading", { level: 1, name: "Armar el huerto" })).toBeTruthy();
  });
});
