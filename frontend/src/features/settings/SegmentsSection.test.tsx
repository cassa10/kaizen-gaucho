import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { SegmentsSection } from "./SegmentsSection";
import { findStatusWith } from "../../test/status";

// Se mockea el cliente y no fetch, como en SettingsPage.test.tsx.
vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PATCH: vi.fn(), DELETE: vi.fn() },
}));
// El anuncio pasa por una región viva que jsdom no muestra: se verifica la llamada.
vi.mock("@atlaskit/pragmatic-drag-and-drop-live-region", () => ({ announce: vi.fn() }));

const get = vi.mocked(api.GET) as unknown as Mock<(path: string) => Promise<unknown>>;
const post = vi.mocked(api.POST);
const patch = vi.mocked(api.PATCH);
const del = vi.mocked(api.DELETE);

const TRABAJO = { id: "60000000-0000-4000-8000-000000000001", name: "Trabajo" };
const PERSONAL = { id: "60000000-0000-4000-8000-000000000002", name: "Personal" };
const LABORAL = { id: "60000000-0000-4000-8000-000000000003", name: "Laboral" };

function ok(data: unknown) {
  return { data: data as never, response: new Response() };
}

/** Respuesta de error con el code del servidor (RFC 9457) y los campos inválidos, si los hay. */
function problem(status: number, code: string, errors?: { field: string; message: string }[]) {
  return {
    error: {
      type: `https://kaicho.jocasforge.com.ar/problems/${code}`,
      title: "Problem",
      status,
      code,
      ...(errors ? { errors } : {}),
    },
    response: new Response(null, { status }),
  };
}

/** Los segmentos que devuelve GET /segments: cambian cuando el test lo pide. */
let segments: { id: string; name: string }[];

function renderSection(extra?: ReactNode) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <SegmentsSection />
        {extra}
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
}

/** Otra consulta activa, como las de la página real: su refetch espera a que el test la suelte. */
let otraConsulta: Promise<null> | undefined;
function OtraConsulta() {
  useQuery({ queryKey: ["otra-consulta"], queryFn: () => otraConsulta ?? Promise.resolve(null) });
  return null;
}

const inputOf = (name: string) =>
  screen.getByLabelText<HTMLInputElement>(strings.settings.segments.rowLabel(name));
const rowOf = (name: string) => inputOf(name).closest("li") as HTMLElement;
const createForm = () =>
  screen.getByLabelText(strings.settings.segments.newLabel).closest("form") as HTMLElement;
const dialogOf = (name: string) =>
  screen.getByRole("dialog", { name: strings.settings.segments.deleteTitle(name) });
const deleteButtonOf = (name: string) =>
  screen.getByRole("button", { name: strings.settings.segments.deleteLabel(name) });

describe("SegmentsSection", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    patch.mockReset();
    del.mockReset();
    vi.mocked(announce).mockReset();
    segments = [TRABAJO, PERSONAL];
    get.mockImplementation((path) => {
      if (path === "/segments") return Promise.resolve(ok({ segments }));
      throw new Error(`GET inesperado: ${path}`);
    });
  });

  it("lista los segmentos del usuario en su orden", async () => {
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Trabajo"));

    expect(inputOf("Trabajo").value).toBe("Trabajo");
    expect(inputOf("Personal").value).toBe("Personal");
  });

  it("crea un segmento con el nombre recortado, avisa y vuelve a pedir la lista", async () => {
    post.mockImplementationOnce(() => {
      segments = [TRABAJO, PERSONAL, LABORAL];
      return Promise.resolve(ok(LABORAL)) as never;
    });
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Trabajo"));

    fireEvent.change(screen.getByLabelText(strings.settings.segments.newLabel), {
      target: { value: "  Laboral  " },
    });
    fireEvent.click(
      within(createForm()).getByRole("button", { name: strings.settings.segments.create }),
    );

    await screen.findByText(strings.settings.segments.created);
    expect(post).toHaveBeenCalledWith("/segments", {
      headers: { "Idempotency-Key": expect.any(String) as unknown },
      body: { name: "Laboral" },
    });
    await screen.findByLabelText(strings.settings.segments.rowLabel("Laboral"));
    expect(get.mock.calls.filter(([p]) => p === "/segments")).toHaveLength(2);
    // Tras crear, el foco vuelve al campo para seguir cargando.
    expect(document.activeElement).toBe(screen.getByLabelText(strings.settings.segments.newLabel));
  });

  it("con 422 de nombre repetido, el motivo va al campo del alta", async () => {
    post.mockResolvedValueOnce(
      problem(422, "validation-error", [
        { field: "name", message: "Ya tenés un segmento con ese nombre." },
      ]),
    );
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Trabajo"));

    const input = screen.getByLabelText<HTMLInputElement>(strings.settings.segments.newLabel);
    fireEvent.change(input, { target: { value: "Personal" } });
    fireEvent.click(
      within(createForm()).getByRole("button", { name: strings.settings.segments.create }),
    );

    const alert = await within(createForm()).findByText("Ya tenés un segmento con ese nombre.");
    expect(alert.getAttribute("role")).toBe("alert");
    expect(alert.closest("[aria-busy]")).toBeNull();
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(input);
  });

  it("no crea con un nombre vacío y lo dice", async () => {
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Trabajo"));

    fireEvent.change(screen.getByLabelText(strings.settings.segments.newLabel), {
      target: { value: "   " },
    });

    const submit = within(createForm()).getByRole<HTMLButtonElement>("button", {
      name: strings.settings.segments.create,
    });
    expect(submit.disabled).toBe(true);
    expect(within(createForm()).getByRole("alert").textContent).toBe(
      strings.settings.segments.nameLength,
    );
    expect(post).not.toHaveBeenCalled();
  });

  it("renombra con PATCH por id, avisa y no marca el otro segmento", async () => {
    patch.mockResolvedValueOnce(ok({ id: TRABAJO.id, name: "Oficina" }));
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Trabajo"));

    const row = rowOf("Trabajo");
    fireEvent.change(inputOf("Trabajo"), { target: { value: "Oficina" } });
    fireEvent.click(within(row).getByRole("button", { name: strings.inbox.save }));

    await within(row).findByText(strings.settings.segments.renamed);
    expect(patch).toHaveBeenCalledWith("/segments/{id}", {
      params: { path: { id: TRABAJO.id } },
      body: { name: "Oficina" },
    });
    expect(within(rowOf("Personal")).queryByText(strings.settings.segments.renamed)).toBeNull();
  });

  it("borrar pide confirmación con el nombre; cancelar no borra", async () => {
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Personal"));

    fireEvent.click(deleteButtonOf("Personal"));
    fireEvent.click(
      within(dialogOf("Personal")).getByRole("button", { name: strings.inbox.cancel }),
    );

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(del).not.toHaveBeenCalled();
  });

  it("confirmar el borrado llama a DELETE por id, cierra el diálogo, quita el segmento, avisa y pasa el foco al título", async () => {
    del.mockImplementationOnce(() => {
      segments = [TRABAJO];
      return Promise.resolve({ response: new Response(null, { status: 204 }) }) as never;
    });
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Personal"));

    fireEvent.click(deleteButtonOf("Personal"));
    fireEvent.click(
      within(dialogOf("Personal")).getByRole("button", {
        name: strings.settings.segments.confirmDelete,
      }),
    );

    await waitFor(() => {
      expect(screen.queryByLabelText(strings.settings.segments.rowLabel("Personal"))).toBeNull();
    });
    expect(del).toHaveBeenCalledWith("/segments/{id}", {
      params: { path: { id: PERSONAL.id } },
    });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(announce).toHaveBeenCalledWith(strings.settings.segments.deleted("Personal"));
    expect(document.activeElement).toBe(
      screen.getByRole("heading", { name: strings.settings.segments.title }),
    );
  });

  it("un timeout libera el borrador aunque otra consulta tarde en actualizarse", async () => {
    patch.mockRejectedValueOnce(new DOMException("", "TimeoutError"));
    renderSection(<OtraConsulta />);
    await screen.findByLabelText(strings.settings.segments.rowLabel("Trabajo"));
    otraConsulta = new Promise<null>(() => undefined);
    try {
      const input = inputOf("Trabajo");
      fireEvent.change(input, { target: { value: "Oficina" } });
      fireEvent.click(within(rowOf("Trabajo")).getByRole("button", { name: strings.inbox.save }));
      const dialog = await screen.findByRole("alertdialog");
      expect(
        within(dialog).getByRole("heading", { name: strings.errors.timeoutTitle }),
      ).toBeTruthy();
      expect(dialog.textContent).toContain(strings.errors.timeout);
      fireEvent.click(within(dialog).getByRole("button", { name: strings.errors.close }));
      expect(input.value).toBe("Oficina");
      expect(input.matches(":disabled")).toBe(false);
      expect(patch).toHaveBeenCalledTimes(1);
    } finally {
      otraConsulta = undefined;
    }
  });

  it("con 422 de nombre al renombrar, el motivo va a su campo y el foco vuelve ahí", async () => {
    patch.mockResolvedValueOnce(
      problem(422, "validation-error", [
        { field: "name", message: "Ya tenés un segmento con ese nombre." },
      ]),
    );
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Trabajo"));

    const input = inputOf("Trabajo");
    fireEvent.change(input, { target: { value: "Personal" } });
    fireEvent.click(within(rowOf("Trabajo")).getByRole("button", { name: strings.inbox.save }));

    await within(rowOf("Trabajo")).findByText("Ya tenés un segmento con ese nombre.");
    expect(within(rowOf("Trabajo")).getByRole("alert").closest("[aria-busy]")).toBeNull();
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(input);
  });

  it("con 404 al renombrar, aunque la fila se desmonte antes de que termine el PATCH, el aviso va al lector de pantalla y el foco al título", async () => {
    // El servidor ya no lo tiene: la lista que se vuelve a pedir no lo trae.
    // El refetch de onSettled espera a la otra consulta, así que la fila sale antes de que el PATCH termine.
    let liberar!: (value: null) => void;
    patch.mockImplementationOnce(() => {
      segments = [PERSONAL];
      return Promise.resolve(problem(404, "segment-not-found")) as never;
    });
    renderSection(<OtraConsulta />);
    await screen.findByLabelText(strings.settings.segments.rowLabel("Trabajo"));

    otraConsulta = new Promise<null>((resolve) => {
      liberar = resolve;
    });
    fireEvent.change(inputOf("Trabajo"), { target: { value: "Oficina" } });
    fireEvent.click(within(rowOf("Trabajo")).getByRole("button", { name: strings.inbox.save }));

    await waitFor(() => {
      expect(screen.queryByLabelText(strings.settings.segments.rowLabel("Trabajo"))).toBeNull();
    });
    expect(announce).not.toHaveBeenCalled();
    liberar(null);

    await waitFor(() => {
      expect(document.activeElement).toBe(
        screen.getByRole("heading", { name: strings.settings.segments.title }),
      );
    });
    expect(announce).toHaveBeenCalledWith(strings.settings.segments.errors.gone);
  });

  it("al abrir el diálogo de borrado, el foco va a Cancelar", async () => {
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Personal"));

    fireEvent.click(deleteButtonOf("Personal"));

    expect(document.activeElement).toBe(
      within(dialogOf("Personal")).getByRole("button", { name: strings.inbox.cancel }),
    );
  });

  it("con 404 al borrar, la lista ya no trae el segmento: el aviso va al lector de pantalla y el foco al título", async () => {
    // El servidor ya no lo tiene: la lista que se vuelve a pedir no lo trae, como en el flujo real.
    del.mockImplementationOnce(() => {
      segments = [TRABAJO];
      return Promise.resolve(problem(404, "segment-not-found"));
    });
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Personal"));

    fireEvent.click(deleteButtonOf("Personal"));
    fireEvent.click(
      within(dialogOf("Personal")).getByRole("button", {
        name: strings.settings.segments.confirmDelete,
      }),
    );

    await waitFor(() => {
      expect(screen.queryByLabelText(strings.settings.segments.rowLabel("Personal"))).toBeNull();
    });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(announce).toHaveBeenCalledWith(strings.settings.segments.errors.gone);
    expect(document.activeElement).toBe(
      screen.getByRole("heading", { name: strings.settings.segments.title }),
    );
  });

  it.each([
    ["en uso", "segment-in-use", strings.settings.segments.errors.inUse],
    ["el último", "last-segment", strings.settings.segments.errors.last],
  ])("con 409 %s, el motivo queda en el diálogo y el segmento sigue", async (_, code, message) => {
    del.mockResolvedValueOnce(problem(409, code));
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Personal"));

    fireEvent.click(deleteButtonOf("Personal"));
    const dialog = dialogOf("Personal");
    fireEvent.click(
      within(dialog).getByRole("button", { name: strings.settings.segments.confirmDelete }),
    );

    await within(dialog).findByText(message);
    expect(dialogOf("Personal")).toBe(dialog);
    expect(inputOf("Personal").value).toBe("Personal");
  });

  it("mientras llega la lista muestra el esqueleto", async () => {
    get.mockImplementation(() => new Promise<never>(() => undefined));
    renderSection();

    expect(await findStatusWith(strings.settings.segments.loading)).toBeTruthy();
  });

  it("si no puede cargar la lista cae en ErrorView, y Reintentar la vuelve a pedir", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    get.mockRejectedValueOnce(new Error("red caída"));
    renderLoadFailure(<SegmentsSection />);

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(
      await screen.findByLabelText(strings.settings.segments.rowLabel("Trabajo")),
    ).toBeTruthy();
  });

  it("si falla renombrar con un 5xx abre el diálogo de error y Reintentar manda el mismo PATCH", async () => {
    patch
      .mockResolvedValueOnce(problem(500, "internal-error"))
      .mockResolvedValueOnce(ok({ ...TRABAJO, name: "Otro" }));
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Trabajo"));

    fireEvent.change(inputOf("Trabajo"), { target: { value: "Otro" } });
    fireEvent.click(within(rowOf("Trabajo")).getByRole("button", { name: strings.inbox.save }));

    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(strings.settings.segments.errors.saveTitle)).toBeTruthy();
    expect(inputOf("Trabajo").value).toBe("Otro");

    fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(patch).toHaveBeenCalledTimes(2);
    });
    expect(patch.mock.calls[1]).toEqual(patch.mock.calls[0]);
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
  });

  it("si falla borrar con un 5xx abre el diálogo de error, deja abierta la confirmación y Reintentar borra", async () => {
    del.mockResolvedValueOnce(problem(500, "internal-error")).mockImplementationOnce(() => {
      segments = [TRABAJO];
      return Promise.resolve({
        data: undefined,
        response: new Response(null, { status: 204 }),
      });
    });
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Personal"));

    fireEvent.click(deleteButtonOf("Personal"));
    const dialog = dialogOf("Personal");
    fireEvent.click(
      within(dialog).getByRole("button", { name: strings.settings.segments.confirmDelete }),
    );

    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(strings.settings.segments.errors.deleteTitle)).toBeTruthy();
    expect(dialog.isConnected).toBe(true);

    fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(screen.queryByLabelText(strings.settings.segments.rowLabel("Personal"))).toBeNull();
    });
    expect(del).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("si falla crear con un 5xx abre el diálogo de error y Reintentar manda el mismo nombre", async () => {
    post.mockResolvedValueOnce(problem(500, "internal-error")).mockResolvedValueOnce(ok(LABORAL));
    renderSection();
    await screen.findByLabelText(strings.settings.segments.rowLabel("Trabajo"));

    fireEvent.change(screen.getByLabelText(strings.settings.segments.newLabel), {
      target: { value: "Laboral" },
    });
    fireEvent.click(
      within(createForm()).getByRole("button", { name: strings.settings.segments.create }),
    );

    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(strings.settings.segments.errors.createTitle)).toBeTruthy();

    fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(post).toHaveBeenCalledTimes(2);
    });
    expect(post.mock.calls[1]).toEqual(post.mock.calls[0]);
  });
});
