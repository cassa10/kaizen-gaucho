import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { endSession, startSession } from "../../state/session";
import { KANBAN_KEY, PROJECTS_KEY, SEGMENTS_KEY } from "../kanban/queries";
import { ProjectDetailPage } from "./ProjectDetailPage";
import { ProjectsHeading } from "./ProjectsHeading";
import type { ProjectStatus } from "./queries";
import { findStatusWith } from "../../test/status";
import { throwOnLoadFailure } from "../../state/queryClient";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PATCH: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));

// openapi-fetch tipa cada llamada por ruta: la forma de la llamada se tipa a mano, como en ProjectsPage.test.tsx.
type Call = (path: string, init?: unknown) => Promise<unknown>;
const get = vi.mocked(api.GET) as unknown as Mock<Call>;
const post = vi.mocked(api.POST) as unknown as Mock<Call>;
const patch = vi.mocked(api.PATCH) as unknown as Mock<Call>;
const put = vi.mocked(api.PUT) as unknown as Mock<Call>;
const del = vi.mocked(api.DELETE) as unknown as Mock<Call>;

type ProjectDetail = components["schemas"]["ProjectDetail"];
type NextAction = components["schemas"]["NextAction"];

const ZONE = "America/Argentina/Buenos_Aires";
const PROJECT_ID = "b0000000-0000-4000-8000-000000000001";
const LABORAL = { id: "50000000-0000-4000-8000-000000000001", name: "Laboral" };
const CONTEXT = {
  id: "60000000-0000-4000-8000-000000000001",
  code: "computer",
  name: "Compu",
  color: "green",
  is_system: false,
};
const DELEGAR = {
  id: "60000000-0000-4000-8000-000000000002",
  code: "delegate",
  name: "Delegar",
  color: "violet",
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
    area_id: null,
    goal_id: null,
    title: "Armar el huerto",
    status: "active",
    description: null,
    target_date: null,
    actions_total: 2,
    actions_done: 1,
    actions_someday: 0,
    actions: [PENDING, DONE],
    postponements: [],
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

/** Responde las lecturas: el proyecto (lo que devuelva project) y los segmentos. Contextos: siempre CONTEXT y DELEGAR. /me solo se pide con la sesión iniciada. */
function serveReads(
  project: () => Promise<unknown>,
  segments: () => Promise<unknown> = okSegments,
) {
  get.mockImplementation((path: string) => {
    if (path === "/projects/{id}") return project();
    if (path === "/segments") return segments();
    if (path === "/contexts") return Promise.resolve(ok({ items: [CONTEXT, DELEGAR] }));
    if (path === "/me") return Promise.resolve(ok({ timezone: ZONE }));
    if (path === "/areas") return Promise.resolve(ok({ areas: [], emojis: [] }));
    if (path === "/goals") return Promise.resolve(ok({ goals: [] }));
    if (path === "/notes") return Promise.resolve(ok({ notes: [] }));
    if (path === "/projects") return Promise.resolve(ok({ projects: [] }));
    if (path === "/resources") return Promise.resolve(ok({ resources: [] }));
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
  const queries = retries
    ? { retryDelay: 0, throwOnError: throwOnLoadFailure }
    : { retryDelay: 0, retry: false, throwOnError: throwOnLoadFailure };
  const queryClient = new QueryClient({ defaultOptions: { queries } });
  const invalidate = vi.spyOn(queryClient, "invalidateQueries");
  render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <MemoryRouter initialEntries={[`/proyectos/${PROJECT_ID}`]}>
          <Routes>
            <Route
              path="/proyectos"
              element={
                <>
                  <ProjectsHeading />
                  <p>listado de proyectos</p>
                </>
              }
            />
            <Route path="/proyectos/:id" element={<ProjectDetailPage />} />
          </Routes>
        </MemoryRouter>
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  return { queryClient, invalidate };
}

const DETAIL_ROUTE = { path: "/proyectos/:id", url: "/proyectos/" + PROJECT_ID };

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
    expect(screen.getByRole("progressbar").getAttribute("value")).toBe("50");
    const row = screen.getByText(PENDING.title).closest("li") as HTMLElement;
    expect((await within(row).findByText(CONTEXT.name)).style.getPropertyValue("--ctx")).toBe(
      "var(--ctx-green)",
    );
    expect(await screen.findByText("Laboral")).toBeTruthy();
    expect(screen.getByRole("heading", { name: strings.projectDetail.pending })).toBeTruthy();
    fireEvent.click(screen.getByText("Hechas (1)"));
    expect(screen.getByRole("checkbox", { name: PENDING.title })).toBeTruthy();
    expect(screen.getByRole("checkbox", { name: DONE.title })).toBeTruthy();
  });

  it("despliega información sin completar la acción", async () => {
    serve(detail());
    await loadDetail();
    const info = screen.getByLabelText(strings.projectDetail.info(PENDING.title));
    fireEvent.click(info);
    expect(info.closest("details")?.open).toBe(true);
    expect(screen.getByText("Segmento: Laboral")).toBeTruthy();
    expect(post).not.toHaveBeenCalled();
  });

  it.each([
    ["completed", strings.projectDetail.complete],
    ["archived", strings.projectDetail.archive],
  ])("cierra como %s desde el botón", async (status, label) => {
    serve(detail({ actions: [], actions_done: 0, actions_total: 0 }));
    await loadDetail();
    fireEvent.click(screen.getByRole("button", { name: strings.projectDetail.closeDialog.title }));
    fireEvent.click(screen.getByRole("button", { name: label }));
    await waitFor(() => {
      expect(patch).toHaveBeenCalledWith(
        "/projects/{id}",
        expectPatch({ status: status as ProjectStatus, close_open_actions: false }),
      );
    });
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

  it("muestra Contribuye a entre el encabezado y el avance", async () => {
    serve(detail());
    await loadDetail();

    const section = screen.getByRole("heading", { name: strings.projectLink.title });
    const header = screen.getByRole("heading", { name: "Armar el huerto", level: 1 });
    const progress = screen.getByRole("progressbar");
    expect(header.compareDocumentPosition(section) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(
      section.compareDocumentPosition(progress) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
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

    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText(strings.projectDetail.completeErrorTitle)).toBeTruthy();
  });

  it("una acción hecha tiene el checkbox marcado y deshabilitado", async () => {
    serve(detail());
    await loadDetail();

    fireEvent.click(screen.getByText("Hechas (1)"));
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

    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(strings.projectDetail.statusErrorTitle)).toBeTruthy();
    expect(screen.queryByRole("dialog")).not.toBeNull();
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

  it("ofrece En Pausa y pasarlo manda PATCH con close_open_actions en false y no abre diálogo (RN-46)", async () => {
    serve(detail());
    await loadDetail();
    expect(
      within(statusSelect()).getByRole("option", { name: strings.projects.status.paused }),
    ).toBeTruthy();

    chooseStatus("paused");

    await waitFor(() => {
      expect(patch).toHaveBeenCalledWith(
        "/projects/{id}",
        expectPatch({ status: "paused", close_open_actions: false }),
      );
    });
    await waitFor(() => {
      expect(statusSelect()).toHaveProperty("value", "paused");
    });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("con un proyecto En Pausa, el selector no ofrece Activo y sí las otras cuatro (RN-46)", async () => {
    serve(detail({ status: "paused" }));
    await loadDetail();

    const options = within(statusSelect())
      .getAllByRole("option")
      .map((option) => option.textContent);
    expect(options).toEqual([
      strings.projects.status.paused,
      strings.projects.status.future,
      strings.projects.status.completed,
      strings.projects.status.archived,
    ]);
  });

  it("con un proyecto Activo, el selector lista Activo entre los cinco estados", async () => {
    serve(detail());
    await loadDetail();

    const options = within(statusSelect())
      .getAllByRole("option")
      .map((option) => option.textContent);
    expect(options).toContain(strings.projects.status.active);
    expect(options).toHaveLength(5);
  });

  it("agregar una acción a un proyecto En Pausa vuelve a pedirlo y lo muestra Activo (RN-46)", async () => {
    // El servidor lo reactiva al crear la acción: el detalle tiene que leer ese estado nuevo.
    let stored = detail({ status: "paused" });
    serveReads(() => Promise.resolve(ok(stored)));
    post.mockImplementation(() => {
      stored = { ...stored, status: "active" };
      return Promise.resolve(ok(action(3, { title: "Llamar al banco" })));
    });
    const { invalidate } = await loadDetail();
    expect(statusSelect()).toHaveProperty("value", "paused");
    await openActionForm();

    fireEvent.change(actionTitleInput(), { target: { value: "Llamar al banco" } });
    fireEvent.change(actionContextSelect(), { target: { value: CONTEXT.id } });
    fireEvent.click(actionSubmit());

    await waitFor(() => {
      expect(statusSelect()).toHaveProperty("value", "active");
    });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: PROJECTS_KEY });
  });

  it("si falla el cambio de estado abre el diálogo de error, sin el de cierre y sin cambiar el estado", async () => {
    serve(detail());
    patch.mockResolvedValueOnce({
      error: problem(500, "internal-error"),
      response: new Response(null, { status: 500 }),
    });
    await loadDetail();

    chooseStatus("future");

    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(strings.projectDetail.statusErrorTitle)).toBeTruthy();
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
        headers: { "Idempotency-Key": expect.any(String) as unknown },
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
      expect(within(form).getByRole("alert").closest("[aria-busy]")).toBeNull();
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
          headers: { "Idempotency-Key": expect.any(String) as unknown },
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
          headers: { "Idempotency-Key": expect.any(String) as unknown },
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

  it("si falla la carga por otra razón cae en ErrorView, y Reintentar vuelve a pedir el proyecto", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    let failing = true;
    serveReads(() => Promise.resolve(failing ? failure(500) : ok(detail())));
    renderLoadFailure(<ProjectDetailPage />, DETAIL_ROUTE);

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
    expect(screen.queryByText(strings.projectDetail.notFound)).toBeNull();

    failing = false;
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByRole("heading", { level: 1, name: "Armar el huerto" })).toBeTruthy();
  });

  it("mientras llega el proyecto muestra el esqueleto", async () => {
    serveReads(() => new Promise<never>(() => undefined));
    renderDetail();

    expect(await findStatusWith(strings.projectDetail.loading)).toBeTruthy();
  });

  it("si una recarga falla con el proyecto ya cargado, lo sigue mostrando sin aviso de carga", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    serveReads(() => Promise.resolve(ok(detail())));
    const queryClient = renderLoadFailure(<ProjectDetailPage />, DETAIL_ROUTE);
    await screen.findByRole("combobox", { name: strings.projects.statusLabel });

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
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
    expect(screen.queryByRole("alertdialog")).toBeNull();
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
        <ErrorDialogProvider>
          <MemoryRouter initialEntries={["/proyectos/active"]}>
            <Routes>
              <Route path="/proyectos/:id" element={<ProjectDetailPage />} />
            </Routes>
          </MemoryRouter>
        </ErrorDialogProvider>
      </QueryClientProvider>,
    );

    expect(await screen.findByRole("heading", { level: 1, name: "Armar el huerto" })).toBeTruthy();
  });
});

describe("ProjectDetailPage: postergar la fecha objetivo (RN-47)", () => {
  const copy = strings.projectDetail.postpone;
  // Fechas como las manda el servidor: inicio del día en Buenos Aires (UTC-3).
  const MARCH_15 = "2027-03-15T03:00:00Z";
  const APRIL_30 = "2027-04-30T03:00:00Z";
  const POSTPONE_PATH = "/projects/{id}/postponements";

  type Postponement = ProjectDetail["postponements"][number];

  function postponement(n: number, overrides: Partial<Postponement> = {}): Postponement {
    return {
      id: `d0000000-0000-4000-8000-${String(n).padStart(12, "0")}`,
      previous_date: MARCH_15,
      new_date: APRIL_30,
      reason: `Motivo ${String(n)}`,
      postponed_at: "2027-03-10T15:00:00Z",
      ...overrides,
    };
  }

  /** Un servidor mínimo: el POST guarda la postergación y cambia la fecha objetivo del proyecto. */
  function servePostponing(project: ProjectDetail) {
    let stored = project;
    serveReads(() => Promise.resolve(ok(stored)));
    post.mockImplementation((_path: string, init: unknown) => {
      const { body } = init as { body: { new_date: string; reason: string } };
      const entry = postponement(stored.postponements.length + 1, {
        previous_date: stored.target_date ?? MARCH_15,
        new_date: `${body.new_date}T03:00:00Z`,
        reason: body.reason,
      });
      stored = {
        ...stored,
        target_date: entry.new_date,
        postponements: [...stored.postponements, entry],
      };
      return Promise.resolve(ok(entry));
    });
  }

  function unprocessable(errors: { field: string; message: string }[]) {
    return {
      error: { ...problem(422, "validation-error"), errors },
      response: new Response(null, { status: 422 }),
    };
  }

  function openPostpone() {
    fireEvent.click(screen.getByText(copy.submit, { selector: "summary" }));
  }
  const newDateInput = () => screen.getByLabelText<HTMLInputElement>(copy.newDateLabel);
  const reasonInput = () => screen.getByLabelText<HTMLTextAreaElement>(copy.reasonLabel);
  const postponeSubmit = () => screen.getByRole("button", { name: copy.submit });
  const fieldOf = (input: HTMLElement) => input.closest(".project-field") as HTMLElement;

  function fillPostpone(date: string, reason: string) {
    openPostpone();
    fireEvent.change(newDateInput(), { target: { value: date } });
    fireEvent.change(reasonInput(), { target: { value: reason } });
  }

  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    patch.mockReset();
    startSession("test-token", 900);
  });

  afterEach(() => {
    endSession();
  });

  it("con fecha objetivo la muestra en la zona de la cuenta y ofrece el formulario", async () => {
    serve(detail({ target_date: MARCH_15 }));
    await loadDetail();

    expect(await screen.findByText("15 mar 2027")).toBeTruthy();
    openPostpone();
    expect(newDateInput().type).toBe("date");
    expect(newDateInput().required).toBe(true);
    expect(reasonInput().required).toBe(true);
  });

  it("sin fecha objetivo lo dice y no ofrece el formulario", async () => {
    serve(detail({ target_date: null }));
    await loadDetail();

    expect(screen.getByText(copy.noTargetDate)).toBeTruthy();
    expect(screen.queryByLabelText(copy.newDateLabel)).toBeNull();
    expect(screen.queryByRole("button", { name: copy.submit })).toBeNull();
  });

  it("postergar con motivo manda POST con la fecha y el motivo recortado, y muestra el historial", async () => {
    servePostponing(detail({ target_date: MARCH_15 }));
    const { invalidate } = await loadDetail();
    expect(screen.queryByText(copy.historyTitle)).toBeNull();

    fillPostpone("2027-04-30", "  Cambió la prioridad  ");
    fireEvent.click(postponeSubmit());

    await waitFor(() => {
      expect(post).toHaveBeenCalledWith(POSTPONE_PATH, {
        params: { path: { id: PROJECT_ID } },
        body: { new_date: "2027-04-30", reason: "Cambió la prioridad" },
      });
    });
    const history = (await screen.findByText(copy.historyTitle)).closest("section") as HTMLElement;
    fireEvent.click(within(history).getByText(copy.historyTitle));
    expect(within(history).getByText(copy.entry("15 mar 2027", "30 abr 2027"))).toBeTruthy();
    expect(within(history).getByText("Cambió la prioridad")).toBeTruthy();
    expect(within(history).getByText(copy.postponedOn("10 mar 2027"))).toBeTruthy();
    expect(screen.getByText("30 abr 2027")).toBeTruthy();
    expect(screen.getByText(copy.saved)).toBeTruthy();
    expect(newDateInput().value).toBe("");
    expect(reasonInput().value).toBe("");
    expect(invalidate).toHaveBeenCalledWith({ queryKey: PROJECTS_KEY });
  });

  it("sin motivo o sin fecha nueva no se puede enviar y no llama a la API", async () => {
    serve(detail({ target_date: MARCH_15 }));
    await loadDetail();

    fillPostpone("2027-04-30", "   ");
    openPostpone();
    expect(postponeSubmit()).toHaveProperty("disabled", true);
    fireEvent.submit(reasonInput().closest("form") as HTMLFormElement);
    fillPostpone("", "Cambió la prioridad");
    expect(postponeSubmit()).toHaveProperty("disabled", true);
    fireEvent.submit(reasonInput().closest("form") as HTMLFormElement);
    // La mutación arranca fuera del ciclo de eventos: se espera un turno antes de afirmar.
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(post).not.toHaveBeenCalled();
  });

  it("un 422 muestra cada motivo junto a su campo", async () => {
    serve(detail({ target_date: MARCH_15 }));
    post.mockResolvedValueOnce(
      unprocessable([
        { field: "new_date", message: "La nueva fecha tiene que ser posterior a la actual." },
        { field: "reason", message: "El motivo supera los 500 caracteres." },
      ]),
    );
    await loadDetail();

    fillPostpone("2027-03-15", "Un motivo");
    fireEvent.click(postponeSubmit());

    const dateField = fieldOf(newDateInput());
    const reasonField = fieldOf(reasonInput());
    expect(
      await within(dateField).findByText("La nueva fecha tiene que ser posterior a la actual."),
    ).toBeTruthy();
    expect(within(reasonField).getByText("El motivo supera los 500 caracteres.")).toBeTruthy();
    expect(within(reasonField).getByRole("alert").closest("[aria-busy]")).toBeNull();
    expect(within(dateField).queryByText(/500 caracteres/)).toBeNull();
    expect(newDateInput().getAttribute("aria-invalid")).toBe("true");
    expect(reasonInput().getAttribute("aria-invalid")).toBe("true");
    expect(screen.queryByText(copy.error)).toBeNull();
  });

  it("un 422 de un solo campo no marca el otro, y tocar un campo borra el aviso", async () => {
    serve(detail({ target_date: MARCH_15 }));
    post.mockResolvedValueOnce(
      unprocessable([{ field: "reason", message: "El motivo tiene caracteres inválidos." }]),
    );
    await loadDetail();

    fillPostpone("2027-04-30", "Un motivo");
    fireEvent.click(postponeSubmit());

    expect(
      await within(fieldOf(reasonInput())).findByText("El motivo tiene caracteres inválidos."),
    ).toBeTruthy();
    expect(newDateInput().getAttribute("aria-invalid")).toBe("false");

    fireEvent.change(reasonInput(), { target: { value: "Otro motivo" } });

    expect(screen.queryByText("El motivo tiene caracteres inválidos.")).toBeNull();
    expect(reasonInput().getAttribute("aria-invalid")).toBe("false");
  });

  it("un 409 avisa que el proyecto no tiene fecha objetivo", async () => {
    serve(detail({ target_date: MARCH_15 }));
    post.mockResolvedValueOnce({
      error: problem(409, "no-target-date"),
      response: new Response(null, { status: 409 }),
    });
    await loadDetail();

    fillPostpone("2027-04-30", "Un motivo");
    fireEvent.click(postponeSubmit());

    expect(await screen.findByText("Este proyecto no tiene fecha objetivo.")).toBeTruthy();
  });

  it("si falla por otra razón, muestra el aviso genérico", async () => {
    serve(detail({ target_date: MARCH_15 }));
    post.mockResolvedValueOnce({
      error: problem(500, "internal-error"),
      response: new Response(null, { status: 500 }),
    });
    await loadDetail();

    fillPostpone("2027-04-30", "Un motivo");
    fireEvent.click(postponeSubmit());

    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(copy.errorTitle)).toBeTruthy();
  });

  it("el historial va de la postergación más vieja a la más nueva", async () => {
    serve(
      detail({
        target_date: APRIL_30,
        postponements: [
          postponement(1, { reason: "Primer motivo" }),
          postponement(2, { reason: "Segundo motivo" }),
        ],
      }),
    );
    await loadDetail();

    const history = (await screen.findByText(copy.historyTitle)).closest("section") as HTMLElement;
    fireEvent.click(within(history).getByText(copy.historyTitle));
    const reasons = within(history)
      .getAllByRole("listitem")
      .map((item) => within(item).getByText(/motivo/).textContent);
    expect(reasons).toEqual(["Primer motivo", "Segundo motivo"]);
  });

  it("con 2 postergaciones no avisa; la 3.ª hace aparecer el aviso amable", async () => {
    servePostponing(
      detail({
        target_date: APRIL_30,
        postponements: [postponement(1), postponement(2)],
      }),
    );
    await loadDetail();
    expect(screen.queryByText(/Ya postergaste/)).toBeNull();

    fillPostpone("2027-06-30", "Un motivo más");
    fireEvent.click(postponeSubmit());

    const notice = await screen.findByText(copy.notice(3));
    expect(notice.getAttribute("role")).toBe("status");
    expect(notice.className).toContain("projects-note");
    expect(notice.textContent).not.toMatch(/vencid/i);
  });

  it("con 3 postergaciones guardadas avisa al abrir el proyecto, con la cantidad que hay", async () => {
    serve(
      detail({
        target_date: APRIL_30,
        postponements: [postponement(1), postponement(2), postponement(3), postponement(4)],
      }),
    );
    await loadDetail();

    expect(await screen.findByText(copy.notice(4))).toBeTruthy();
  });
});

describe("ProjectDetailPage: editar el proyecto (RN-67)", () => {
  beforeEach(() => {
    get.mockReset();
    put.mockReset();
    patch.mockReset();
    del.mockReset();
  });

  /** Un servidor con GET y PUT: el PUT cambia lo que devuelve el GET, como en producción. */
  function serveEditing(project: ProjectDetail) {
    let stored = project;
    serveReads(() => Promise.resolve(ok(stored)));
    put.mockImplementation((_path: string, init: unknown) => {
      const { body } = init as { body: { title: string; description: string | null } };
      stored = { ...stored, title: body.title, description: body.description };
      return Promise.resolve(ok(stored));
    });
  }

  function editButton() {
    return screen.getByRole("button", { name: strings.projectDetail.edit });
  }

  async function openEdit() {
    fireEvent.click(editButton());
    return screen.findByRole("dialog");
  }

  function titleInput(dialog: HTMLElement) {
    return within(dialog).getByRole("textbox", { name: strings.projects.titleLabel });
  }

  function descriptionInput(dialog: HTMLElement) {
    return within(dialog).getByRole("textbox", { name: strings.projects.descriptionLabel });
  }

  function saveButton(dialog: HTMLElement) {
    return within(dialog).getByRole("button", { name: strings.projectDetail.editSave });
  }

  /** Argumentos esperados de PUT /projects/{id}: el id va en el path, el cuerpo lleva título y descripción. */
  function expectPut(body: { title: string; description: string | null }) {
    return { params: { path: { id: PROJECT_ID } }, body };
  }

  it("abre con el título y la descripción actuales", async () => {
    serveEditing(detail({ description: "Tierra fértil" }));
    await loadDetail();

    const dialog = await openEdit();

    expect(titleInput(dialog)).toHaveProperty("value", "Armar el huerto");
    expect(descriptionInput(dialog)).toHaveProperty("value", "Tierra fértil");
  });

  it("cambiar solo el título manda el título nuevo y la descripción actual", async () => {
    serveEditing(detail({ description: "Tierra fértil" }));
    await loadDetail();
    const dialog = await openEdit();

    fireEvent.change(titleInput(dialog), { target: { value: "  Huerto en el patio  " } });
    fireEvent.click(saveButton(dialog));

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith(
        "/projects/{id}",
        expectPut({ title: "Huerto en el patio", description: "Tierra fértil" }),
      );
    });
  });

  it("cambiar solo la descripción manda el título actual y la descripción nueva", async () => {
    serveEditing(detail({ description: "Tierra fértil" }));
    await loadDetail();
    const dialog = await openEdit();

    fireEvent.change(descriptionInput(dialog), { target: { value: "Compost y riego" } });
    fireEvent.click(saveButton(dialog));

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith(
        "/projects/{id}",
        expectPut({ title: "Armar el huerto", description: "Compost y riego" }),
      );
    });
    // El encabezado del detalle muestra la descripción guardada.
    expect(await screen.findByText("Compost y riego", { selector: "p" })).toBeTruthy();
  });

  it("vaciar la descripción manda null, no una cadena vacía", async () => {
    serveEditing(detail({ description: "Tierra fértil" }));
    await loadDetail();
    const dialog = await openEdit();

    fireEvent.change(descriptionInput(dialog), { target: { value: "   " } });
    fireEvent.click(saveButton(dialog));

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith(
        "/projects/{id}",
        expectPut({ title: "Armar el huerto", description: null }),
      );
    });
    await waitFor(() => {
      expect(screen.queryByText("Tierra fértil")).toBeNull();
    });
  });

  it("con el título en blanco o de más de 200 caracteres no guarda y lo avisa", async () => {
    serveEditing(detail());
    await loadDetail();
    const dialog = await openEdit();

    fireEvent.change(titleInput(dialog), { target: { value: "   " } });
    expect(saveButton(dialog)).toHaveProperty("disabled", true);

    fireEvent.change(titleInput(dialog), { target: { value: "a".repeat(201) } });
    expect(within(dialog).getByText(strings.projects.titleTooLong)).toBeTruthy();
    expect(saveButton(dialog)).toHaveProperty("disabled", true);
    fireEvent.submit(titleInput(dialog).closest("form") as HTMLFormElement);
    // La mutación arranca fuera del ciclo de eventos: se espera un turno antes de afirmar.
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(put).not.toHaveBeenCalled();
  });

  it("cuenta el título en caracteres, no en unidades UTF-16", async () => {
    serveEditing(detail());
    await loadDetail();
    const dialog = await openEdit();

    // Cada emoji son dos unidades UTF-16: 200 emojis entran y 201 no.
    fireEvent.change(titleInput(dialog), { target: { value: "😀".repeat(200) } });
    expect(saveButton(dialog)).toHaveProperty("disabled", false);
    fireEvent.change(titleInput(dialog), { target: { value: "😀".repeat(201) } });
    expect(saveButton(dialog)).toHaveProperty("disabled", true);
  });

  it("con la descripción de más de 5000 caracteres (sin contar los espacios de los extremos) no guarda", async () => {
    serveEditing(detail());
    await loadDetail();
    const dialog = await openEdit();

    fireEvent.change(descriptionInput(dialog), { target: { value: `  ${"d".repeat(5001)}  ` } });
    expect(within(dialog).getByText(strings.projectDetail.descriptionTooLong)).toBeTruthy();
    expect(saveButton(dialog)).toHaveProperty("disabled", true);

    fireEvent.change(descriptionInput(dialog), { target: { value: `  ${"d".repeat(5000)}  ` } });
    expect(saveButton(dialog)).toHaveProperty("disabled", false);
  });

  it("un 422 muestra el motivo y conserva lo escrito", async () => {
    serveEditing(detail());
    put.mockResolvedValueOnce({
      error: {
        ...problem(422, "validation-error"),
        errors: [{ field: "title", message: "El título tiene un carácter no permitido." }],
      },
      response: new Response(null, { status: 422 }),
    });
    await loadDetail();
    const dialog = await openEdit();
    fireEvent.change(titleInput(dialog), { target: { value: "Título con NUL" } });
    fireEvent.change(descriptionInput(dialog), { target: { value: "Descripción escrita" } });
    fireEvent.click(saveButton(dialog));

    await waitFor(() => {
      expect(within(dialog).getByRole("alert").textContent).toBe(
        strings.projectDetail.editUnprocessable("El título tiene un carácter no permitido."),
      );
    });
    expect(titleInput(dialog)).toHaveProperty("value", "Título con NUL");
    expect(descriptionInput(dialog)).toHaveProperty("value", "Descripción escrita");
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("un 5xx abre el error con lo escrito, y Reintentar guarda y cierra el diálogo", async () => {
    serveEditing(detail());
    put.mockResolvedValueOnce({
      error: problem(500, "internal-error"),
      response: new Response(null, { status: 500 }),
    });
    await loadDetail();
    const dialog = await openEdit();
    fireEvent.change(titleInput(dialog), { target: { value: "Huerto nuevo" } });
    fireEvent.click(saveButton(dialog));

    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(strings.projectDetail.editErrorTitle)).toBeTruthy();
    expect(titleInput(dialog)).toHaveProperty("value", "Huerto nuevo");
    fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(put).toHaveBeenCalledTimes(2);
    expect(put).toHaveBeenLastCalledWith(
      "/projects/{id}",
      expectPut({ title: "Huerto nuevo", description: null }),
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Huerto nuevo" })).toBeTruthy();
  });

  it("si el proyecto ya no existe, avisa y no deja reintentar sobre datos viejos", async () => {
    let gone = false;
    const missing = {
      error: problem(404, "project-not-found"),
      response: new Response(null, { status: 404 }),
    };
    serveReads(() => Promise.resolve(gone ? missing : ok(detail())));
    put.mockImplementation(() => {
      gone = true;
      return Promise.resolve(missing);
    });
    await loadDetail();
    const dialog = await openEdit();
    fireEvent.change(titleInput(dialog), { target: { value: "Huerto nuevo" } });
    fireEvent.click(saveButton(dialog));

    expect(await screen.findByText(strings.projectDetail.notFound)).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByRole("button", { name: strings.projectDetail.edit })).toBeNull();
  });

  it("Cancelar descarta lo escrito y devuelve el foco al lápiz", async () => {
    serveEditing(detail());
    await loadDetail();
    const dialog = await openEdit();
    fireEvent.change(titleInput(dialog), { target: { value: "Se descarta" } });

    fireEvent.click(within(dialog).getByRole("button", { name: strings.projects.cancel }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(document.activeElement).toBe(editButton());
    expect(put).not.toHaveBeenCalled();
    expect(titleInput(await openEdit())).toHaveProperty("value", "Armar el huerto");
  });

  it("Esc descarta lo escrito igual que Cancelar", async () => {
    serveEditing(detail());
    await loadDetail();
    const dialog = await openEdit();
    fireEvent.change(titleInput(dialog), { target: { value: "Se descarta" } });

    fireEvent(dialog, new Event("cancel", { cancelable: true }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(document.activeElement).toBe(editButton());
  });

  it("un refresco de fondo no pisa lo escrito", async () => {
    serveEditing(detail());
    const { queryClient } = await loadDetail();
    const dialog = await openEdit();
    fireEvent.change(titleInput(dialog), { target: { value: "Lo que escribo" } });

    serveReads(() => Promise.resolve(ok(detail({ title: "Cambiado en otra pestaña" }))));
    // Las observadoras de TanStack avisan en un turno posterior: se espera uno para ver el render.
    await act(async () => {
      await queryClient.invalidateQueries({ queryKey: [...PROJECTS_KEY, "detail", PROJECT_ID] });
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    expect(
      await screen.findByRole("heading", { level: 1, name: "Cambiado en otra pestaña" }),
    ).toBeTruthy();
    expect(titleInput(dialog)).toHaveProperty("value", "Lo que escribo");
  });

  it("se edita en cualquier estado", async () => {
    serveEditing(detail({ status: "archived" }));
    await loadDetail();

    expect(titleInput(await openEdit())).toHaveProperty("value", "Armar el huerto");
  });

  it("guardar refresca el detalle y los listados de proyectos", async () => {
    serveEditing(detail());
    const { invalidate } = await loadDetail();
    const dialog = await openEdit();
    fireEvent.change(titleInput(dialog), { target: { value: "Huerto nuevo" } });
    fireEvent.click(saveButton(dialog));

    expect(await screen.findByRole("heading", { level: 1, name: "Huerto nuevo" })).toBeTruthy();
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: PROJECTS_KEY });
  });
});

describe("ProjectDetailPage: eliminar el proyecto (RN-67)", () => {
  beforeEach(() => {
    get.mockReset();
    del.mockReset();
  });

  function removeButton() {
    return screen.getByRole("button", { name: strings.projectDetail.remove });
  }

  async function openRemove() {
    fireEvent.click(removeButton());
    return screen.findByRole("dialog");
  }

  function confirmRemove(dialog: HTMLElement) {
    fireEvent.click(
      within(dialog).getByRole("button", { name: strings.projectDetail.removeConfirm }),
    );
  }

  it("la confirmación nombra el proyecto y avisa que sus acciones quedan sin proyecto y se pierde el historial", async () => {
    serveReads(() => Promise.resolve(ok(detail())));
    await loadDetail();

    const dialog = await openRemove();

    expect(
      within(dialog).getByRole("heading", {
        name: strings.projectDetail.removeTitle("Armar el huerto"),
      }),
    ).toBeTruthy();
    expect(within(dialog).getByText(strings.projectDetail.removeConsequence)).toBeTruthy();
    expect(del).not.toHaveBeenCalled();
  });

  it("Cancelar no borra, cierra y devuelve el foco al tacho; el foco inicial es Cancelar", async () => {
    serveReads(() => Promise.resolve(ok(detail())));
    await loadDetail();
    const dialog = await openRemove();
    const cancel = within(dialog).getByRole("button", { name: strings.projects.cancel });
    expect(document.activeElement).toBe(cancel);

    fireEvent.click(cancel);

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(document.activeElement).toBe(removeButton());
    expect(del).not.toHaveBeenCalled();
    expect(screen.getByRole("heading", { level: 1, name: "Armar el huerto" })).toBeTruthy();
  });

  it("eliminar manda DELETE, lleva a la lista con el foco en su título y no vuelve a pedir el proyecto", async () => {
    serveReads(() => Promise.resolve(ok(detail())));
    del.mockResolvedValueOnce({ error: undefined, response: new Response(null, { status: 204 }) });
    const { queryClient } = await loadDetail();
    const reads = detailReads();
    confirmRemove(await openRemove());

    expect(await screen.findByText("listado de proyectos")).toBeTruthy();
    const listTitle = screen.getByRole("heading", { level: 1, name: strings.shell.projects });
    await waitFor(() => {
      expect(document.activeElement).toBe(listTitle);
    });
    expect(del).toHaveBeenCalledWith("/projects/{id}", {
      params: { path: { id: PROJECT_ID } },
    });
    expect(screen.queryByRole("heading", { name: "Armar el huerto" })).toBeNull();
    expect(screen.queryByText(strings.projectDetail.notFound)).toBeNull();
    expect(detailReads()).toBe(reads);
    expect(queryClient.getQueryState([...PROJECTS_KEY, "detail", PROJECT_ID])).toBeUndefined();
  });

  it("un 404 cuenta como borrado: va a la lista igual, sin aviso", async () => {
    serveReads(() => Promise.resolve(ok(detail())));
    del.mockResolvedValueOnce({
      error: problem(404, "project-not-found"),
      response: new Response(null, { status: 404 }),
    });
    await loadDetail();
    confirmRemove(await openRemove());

    expect(await screen.findByText("listado de proyectos")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("un 5xx muestra el error y Reintentar vuelve a borrar", async () => {
    serveReads(() => Promise.resolve(ok(detail())));
    del.mockResolvedValueOnce({
      error: problem(500, "internal-error"),
      response: new Response(null, { status: 500 }),
    });
    del.mockResolvedValueOnce({ error: undefined, response: new Response(null, { status: 204 }) });
    await loadDetail();
    confirmRemove(await openRemove());

    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(strings.projectDetail.removeErrorTitle)).toBeTruthy();
    fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByText("listado de proyectos")).toBeTruthy();
    expect(del).toHaveBeenCalledTimes(2);
  });
});

describe("ProjectDetailPage: notas", () => {
  beforeEach(() => {
    get.mockReset();
  });

  const note = (id: string, title: string, type: "project" | "archive") => ({
    id,
    title,
    url: "",
    author: "INTA",
    comment: "",
    rating: null,
    place: { type, id: PROJECT_ID, name: "Armar el huerto" },
    pending: false,
  });

  function serveNotes(notes: () => Promise<unknown>) {
    serveReads(() => Promise.resolve(ok(detail())));
    const reads = get.getMockImplementation();
    get.mockImplementation((path: string, init?: unknown) =>
      path === "/notes" ? notes() : (reads as Call)(path, init),
    );
  }

  it("lista las notas sin archivar del proyecto con Cambiar lugar", async () => {
    serveNotes(() =>
      Promise.resolve(
        ok({ notes: [note("1", "Riego", "project"), note("2", "Vieja", "archive")] }),
      ),
    );
    await loadDetail();

    expect(
      await screen.findByRole("heading", { level: 2, name: strings.notes.heading(1) }),
    ).toBeTruthy();
    expect(screen.getByText("Riego")).toBeTruthy();
    // Sin comentario también se abre, y lo dice.
    const empty = screen.getByText(strings.notes.noComment);
    expect(empty.hidden).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Riego" }));
    expect(empty.hidden).toBe(false);
    expect(screen.getByText("INTA")).toBeTruthy();
    expect(screen.queryByText("Vieja")).toBeNull();
    expect(
      screen.getByRole("button", { name: strings.notes.place.changeFor("Riego") }),
    ).toBeTruthy();
  });

  it("si las notas fallan, el proyecto se ve igual y sin la sección", async () => {
    serveNotes(() => Promise.resolve(failure(500)));
    await loadDetail();

    await waitFor(() => {
      expect(get.mock.calls.some(([path]) => path === "/notes")).toBe(true);
    });
    expect(screen.getByRole("heading", { level: 1, name: "Armar el huerto" })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: /^Notas/ })).toBeNull();
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });
});

describe("ProjectDetailPage: cierre con notas (RN-72)", () => {
  beforeEach(() => {
    get.mockReset();
    patch.mockReset();
  });

  const t = strings.projectDetail.closeDialog;
  const note = (id: string, title: string) => ({
    id,
    title,
    url: "",
    author: "",
    comment: "",
    rating: null,
    place: { type: "project", id: PROJECT_ID, name: "Armar el huerto" },
    pending: false,
  });
  const NOTES = [note("n1", "Riego"), note("n2", "Suelo")];
  const NO_OPEN = { actions: [DONE], actions_total: 1, actions_done: 1 };

  async function openClose(overrides: Partial<ProjectDetail> = NO_OPEN, notes = NOTES) {
    serve(detail(overrides));
    const reads = get.getMockImplementation() as Call;
    get.mockImplementation((path: string, init?: unknown) => {
      if (path === "/notes") return Promise.resolve(ok({ notes }));
      if (path === "/areas")
        return Promise.resolve(ok({ areas: [{ id: "a1", name: "Casa", emoji: "" }], emojis: [] }));
      if (path === "/resources")
        return Promise.resolve(
          ok({
            resources: [
              { id: "r1", name: "Huerta", archived: false },
              { id: "r2", name: "Viejo", archived: true },
            ],
          }),
        );
      return reads(path, init);
    });
    await loadDetail();
    await screen.findByRole("heading", { level: 2, name: strings.notes.heading(notes.length) });
    chooseStatus("completed");
    return screen.findByRole("dialog");
  }

  const row = (dialog: HTMLElement, title: string) =>
    within(dialog).getByRole<HTMLSelectElement>("combobox", { name: title });
  const choose = (dialog: HTMLElement, title: string, value: string) => {
    fireEvent.change(row(dialog, title), { target: { value } });
  };
  const confirm = (dialog: HTMLElement) => {
    fireEvent.click(within(dialog).getByRole("button", { name: t.confirm }));
  };
  const sent = (call: number) => (patch.mock.calls[call][1] as { body: unknown }).body;
  const closed = () =>
    waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

  it("con notas y sin acciones abre el diálogo sin mandar nada; decidir después no manda notas", async () => {
    const dialog = await openClose();
    expect(within(dialog).getByText(t.notesQuestion(2))).toBeTruthy();
    expect(within(dialog).queryByText(/acciones? abiertas?/)).toBeNull();
    expect(row(dialog, "Riego").value).toBe("");
    expect(patch).not.toHaveBeenCalled();
    confirm(dialog);
    await closed();
    expect(patch).toHaveBeenCalledTimes(1);
    expect(sent(0)).toEqual({ status: "completed", close_open_actions: false });
    expect(document.activeElement).toBe(statusSelect());
  });

  it("con una sola nota pregunta en singular", async () => {
    const dialog = await openClose(NO_OPEN, [NOTES[0]]);
    expect(within(dialog).getByText("¿Qué hacemos con su nota?")).toBeTruthy();
  });

  it("Archivar todas manda cada nota al archivo", async () => {
    const dialog = await openClose();
    fireEvent.click(within(dialog).getByRole("button", { name: t.archiveAll }));
    confirm(dialog);
    await closed();
    expect(sent(0)).toEqual({
      status: "completed",
      close_open_actions: false,
      notes: [
        { id: "n1", place: { type: "archive" } },
        { id: "n2", place: { type: "archive" } },
      ],
    });
  });

  it("manda acciones, un área y un recurso en un solo PATCH; no ofrece recursos archivados", async () => {
    // Algún día también cuenta como abierta.
    const dialog = await openClose({ actions: [PENDING, action(3, { someday: true }), DONE] });
    expect(within(dialog).getByText(t.question(2))).toBeTruthy();
    await within(dialog).findAllByRole("option", { name: "Huerta" });
    await within(dialog).findAllByRole("option", { name: "Casa" });
    expect(within(dialog).queryByRole("option", { name: "Viejo" })).toBeNull();
    choose(dialog, "Riego", "area:a1");
    choose(dialog, "Suelo", "resource:r1");
    confirm(dialog);
    await closed();
    expect(patch).toHaveBeenCalledTimes(1);
    expect(sent(0)).toEqual({
      status: "completed",
      close_open_actions: true,
      notes: [
        { id: "n1", place: { type: "area", id: "a1" } },
        { id: "n2", place: { type: "resource", id: "r1" } },
      ],
    });
  });

  it("un 409 actualiza el conteo y conserva las elecciones", async () => {
    const dialog = await openClose();
    patch.mockResolvedValueOnce(openActionsConflict(3));
    choose(dialog, "Riego", "archive");
    confirm(dialog);
    expect(await within(dialog).findByText(t.question(3))).toBeTruthy();
    expect(row(dialog, "Riego").value).toBe("archive");
    await waitFor(() => {
      expect(within(dialog).getByRole("button", { name: t.confirm })).toHaveProperty(
        "disabled",
        false,
      );
    });
    confirm(dialog);
    await closed();
    expect(sent(1)).toEqual({
      status: "completed",
      close_open_actions: true,
      notes: [{ id: "n1", place: { type: "archive" } }],
    });
  });

  it("un 422 muestra el motivo, conserva las elecciones y vuelve a pedir áreas y recursos", async () => {
    const dialog = await openClose();
    const asked = (path: string) => get.mock.calls.filter((call) => call[0] === path).length;
    const before = [asked("/areas"), asked("/resources")];
    patch.mockResolvedValueOnce({
      error: {
        ...problem(422, "validation-error"),
        errors: [{ field: "notes", message: "Esa nota no es de este proyecto." }],
      },
      response: new Response(null, { status: 422 }),
    });
    choose(dialog, "Riego", "archive");
    confirm(dialog);
    expect((await within(dialog).findByRole("alert")).textContent).toBe(
      "Esa nota no es de este proyecto.",
    );
    expect(row(dialog, "Riego").value).toBe("archive");
    expect(statusSelect()).toHaveProperty("value", "active");
    expect([asked("/areas"), asked("/resources")]).toEqual(before.map((n) => n + 1));
  });
});
