import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { ContextsSection } from "./ContextsSection";
import { findStatusWith } from "../../test/status";

// Se mockea el cliente y no fetch, como en SegmentsSection.test.tsx.
vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PATCH: vi.fn(), DELETE: vi.fn() },
}));
// El anuncio pasa por una región viva que jsdom no muestra: se verifica la llamada.
vi.mock("@atlaskit/pragmatic-drag-and-drop-live-region", () => ({ announce: vi.fn() }));

const get = vi.mocked(api.GET) as unknown as Mock<(path: string) => Promise<unknown>>;
const patch = vi.mocked(api.PATCH);
const del = vi.mocked(api.DELETE);

const ROCK = {
  id: "70000000-0000-4000-8000-000000000001",
  code: "rock",
  name: "Roca",
  color: "red",
  is_system: true,
};
const TALLER = {
  id: "70000000-0000-4000-8000-000000000002",
  code: "custom_70000000-0000-4000-8000-000000000002",
  name: "Taller",
  color: "green",
  is_system: false,
};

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

/** Los contextos que devuelve GET /contexts: cambian cuando el test lo pide. */
let contexts: (typeof ROCK | typeof TALLER)[];

function renderSection(extra?: ReactNode) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <ContextsSection />
        {extra}
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  return queryClient;
}

/** Otra consulta activa, como las de la página real: su refetch espera a que el test la suelte. */
let otraConsulta: Promise<null> | undefined;
function OtraConsulta() {
  useQuery({ queryKey: ["otra-consulta"], queryFn: () => otraConsulta ?? Promise.resolve(null) });
  return null;
}

const inputOf = (name: string) =>
  screen.getByLabelText<HTMLInputElement>(strings.settings.contexts.rowLabel(name));
const rowOf = (name: string) => inputOf(name).closest("li") as HTMLElement;
// El predefinido no tiene campo de nombre: su fila se ubica por el encabezado, que es lo primero con ese texto.
const systemRowOf = (name: string) => screen.getAllByText(name)[0].closest("li") as HTMLElement;
const dialogOf = (name: string) =>
  screen.getByRole("dialog", { name: strings.settings.contexts.deleteTitle(name) });
const deleteButtonOf = (name: string) =>
  screen.getByRole("button", { name: strings.settings.contexts.deleteLabel(name) });
const contextCalls = () => get.mock.calls.filter(([p]) => p === "/contexts").length;

describe("ContextsSection", () => {
  beforeEach(() => {
    get.mockReset();
    patch.mockReset();
    del.mockReset();
    vi.mocked(announce).mockReset();
    contexts = [ROCK, TALLER];
    get.mockImplementation((path) => {
      if (path === "/contexts") return Promise.resolve(ok({ items: contexts }));
      throw new Error(`GET inesperado: ${path}`);
    });
  });

  it("lista los predefinidos y los propios, con la nota de que los predefinidos no cambian", async () => {
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    expect(screen.getByText(strings.settings.contexts.systemNote)).toBeTruthy();
    const first = systemRowOf("Roca");
    expect(first.querySelector("details")?.open).toBe(true);
    expect(first.querySelector<HTMLElement>(".settings-dot")?.style.backgroundColor).toBe(
      "var(--ctx-red)",
    );
    expect(rowOf("Taller").querySelector("details")?.open).toBe(false);
    expect(inputOf("Taller").value).toBe("Taller");
  });

  it("un predefinido no tiene campo de nombre ni botón de borrar", async () => {
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    expect(screen.queryByLabelText(strings.settings.contexts.rowLabel("Roca"))).toBeNull();
    expect(
      screen.queryByRole("button", { name: strings.settings.contexts.deleteLabel("Roca") }),
    ).toBeNull();
  });

  it("un predefinido cambia de color con PATCH que lleva solo el color", async () => {
    patch.mockResolvedValueOnce(ok({ ...ROCK, color: "celeste" }));
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    const row = systemRowOf("Roca");
    expect(within(row).queryByRole("textbox")).toBeNull();
    fireEvent.click(within(row).getByRole("radio", { name: "Celeste" }));
    fireEvent.click(within(row).getByRole("button", { name: strings.inbox.save }));

    await within(row).findByText(strings.settings.contexts.saved);
    expect(patch).toHaveBeenCalledWith("/contexts/{id}", {
      params: { path: { id: ROCK.id } },
      body: { color: "celeste" },
    });
  });

  it("un propio cambia nombre y color en el mismo formulario: PATCH con ambos, avisa y vuelve a pedir la lista", async () => {
    patch.mockResolvedValueOnce(ok({ ...TALLER, name: "Casa de mamá", color: "violet" }));
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    const row = rowOf("Taller");
    fireEvent.change(inputOf("Taller"), { target: { value: "  Casa de mamá  " } });
    fireEvent.click(within(row).getByRole("radio", { name: "Violeta" }));
    fireEvent.click(within(row).getByRole("button", { name: strings.inbox.save }));

    await within(row).findByText(strings.settings.contexts.saved);
    expect(patch).toHaveBeenCalledWith("/contexts/{id}", {
      params: { path: { id: TALLER.id } },
      body: { name: "Casa de mamá", color: "violet" },
    });
    await waitFor(() => {
      expect(contextCalls()).toBe(2);
    });
  });

  it("un propio que solo cambia de color manda solo el color: no vuelve a mandar el nombre", async () => {
    patch.mockResolvedValueOnce(ok({ ...TALLER, color: "violet" }));
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    fireEvent.click(within(rowOf("Taller")).getByRole("radio", { name: "Violeta" }));
    fireEvent.click(within(rowOf("Taller")).getByRole("button", { name: strings.inbox.save }));

    await within(rowOf("Taller")).findByText(strings.settings.contexts.saved);
    expect(patch.mock.lastCall?.[1]).toStrictEqual({
      params: { path: { id: TALLER.id } },
      body: { color: "violet" },
    });
  });

  it("un refetch con otro nombre (renombre de otro dispositivo) no se pisa: si solo cambió el color, el PATCH no lleva nombre", async () => {
    patch.mockResolvedValueOnce(ok({ ...TALLER, name: "Casa", color: "violet" }));
    const queryClient = renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    // Otro dispositivo renombra el contexto y esta pantalla vuelve a pedir la lista.
    contexts = [ROCK, { ...TALLER, name: "Casa" }];
    await act(async () => {
      await queryClient.invalidateQueries();
    });
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Casa"));

    fireEvent.click(within(rowOf("Casa")).getByRole("radio", { name: "Violeta" }));
    fireEvent.click(within(rowOf("Casa")).getByRole("button", { name: strings.inbox.save }));

    await within(rowOf("Casa")).findByText(strings.settings.contexts.saved);
    expect(patch.mock.lastCall?.[1]).toStrictEqual({
      params: { path: { id: TALLER.id } },
      body: { color: "violet" },
    });
  });

  it("sin cambios, Guardar está apagado, en el propio y en el predefinido", async () => {
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    expect(
      within(rowOf("Taller")).getByRole<HTMLButtonElement>("button", { name: strings.inbox.save })
        .disabled,
    ).toBe(true);
    expect(
      within(systemRowOf("Roca")).getByRole<HTMLButtonElement>("button", {
        name: strings.inbox.save,
      }).disabled,
    ).toBe(true);
  });

  it("cada fila nombra su grupo de color con el contexto, así no se repite 'Color'", async () => {
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    expect(within(systemRowOf("Roca")).getByRole("group", { name: "Color de Roca" })).toBeTruthy();
    expect(within(rowOf("Taller")).getByRole("group", { name: "Color de Taller" })).toBeTruthy();
  });

  it("la fila muestra el nombre guardado una sola vez: sin vista previa al escribir", async () => {
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    fireEvent.change(inputOf("Taller"), { target: { value: "Otro" } });

    expect(within(rowOf("Taller")).getAllByText("Taller")).toHaveLength(1);
    expect(screen.queryByText(strings.contextColors.preview)).toBeNull();
  });

  it("no renombra con un nombre vacío y lo dice", async () => {
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    fireEvent.change(inputOf("Taller"), { target: { value: "   " } });

    const submit = within(rowOf("Taller")).getByRole<HTMLButtonElement>("button", {
      name: strings.inbox.save,
    });
    expect(submit.disabled).toBe(true);
    expect(within(rowOf("Taller")).getByRole("alert").textContent).toBe(
      strings.settings.contexts.nameLength,
    );
    expect(patch).not.toHaveBeenCalled();
  });

  it("con 422 de color al guardar, el motivo queda en la fila", async () => {
    patch.mockResolvedValueOnce(
      problem(422, "validation-error", [
        { field: "color", message: "Elegí un color de la lista." },
      ]),
    );
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    fireEvent.click(within(rowOf("Taller")).getByRole("radio", { name: "Violeta" }));
    fireEvent.click(within(rowOf("Taller")).getByRole("button", { name: strings.inbox.save }));

    await within(rowOf("Taller")).findByText("Elegí un color de la lista.");
    // El error de color no marca el nombre ni lleva el foco allá.
    expect(inputOf("Taller").getAttribute("aria-invalid")).toBe("false");
    expect(document.activeElement).not.toBe(inputOf("Taller"));
  });

  it("con 422 de nombre al renombrar, el motivo va a su campo y el foco vuelve ahí", async () => {
    patch.mockResolvedValueOnce(
      problem(422, "validation-error", [{ field: "name", message: "Escribí otro nombre." }]),
    );
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    const input = inputOf("Taller");
    fireEvent.change(input, { target: { value: "Otro" } });
    fireEvent.click(within(rowOf("Taller")).getByRole("button", { name: strings.inbox.save }));

    await within(rowOf("Taller")).findByText("Escribí otro nombre.");
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(input);
  });

  it("con 404 al renombrar, aunque la fila se desmonte antes de que termine el PATCH, el aviso va al lector de pantalla y el foco al título", async () => {
    // El servidor ya no lo tiene: la lista que se vuelve a pedir no lo trae.
    // El refetch de onSettled espera a la otra consulta, así que la fila sale antes de que el PATCH termine.
    let liberar!: (value: null) => void;
    patch.mockImplementationOnce(() => {
      contexts = [ROCK];
      return Promise.resolve(problem(404, "context-not-found")) as never;
    });
    renderSection(<OtraConsulta />);
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    otraConsulta = new Promise<null>((resolve) => {
      liberar = resolve;
    });
    fireEvent.change(inputOf("Taller"), { target: { value: "Otro" } });
    fireEvent.click(within(rowOf("Taller")).getByRole("button", { name: strings.inbox.save }));

    await waitFor(() => {
      expect(screen.queryByLabelText(strings.settings.contexts.rowLabel("Taller"))).toBeNull();
    });
    expect(announce).not.toHaveBeenCalled();
    liberar(null);

    await waitFor(() => {
      expect(document.activeElement).toBe(
        screen.getByRole("heading", { name: strings.settings.contexts.title }),
      );
    });
    expect(announce).toHaveBeenCalledWith(strings.settings.contexts.errors.gone);
  });

  it("borrar pide confirmación con el nombre; cancelar no borra", async () => {
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    fireEvent.click(deleteButtonOf("Taller"));
    fireEvent.click(within(dialogOf("Taller")).getByRole("button", { name: strings.inbox.cancel }));

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(del).not.toHaveBeenCalled();
  });

  it("confirmar el borrado llama a DELETE por id, cierra el diálogo, quita el contexto, avisa y pasa el foco al título", async () => {
    del.mockImplementationOnce(() => {
      contexts = [ROCK];
      return Promise.resolve({ response: new Response(null, { status: 204 }) }) as never;
    });
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    fireEvent.click(deleteButtonOf("Taller"));
    fireEvent.click(
      within(dialogOf("Taller")).getByRole("button", {
        name: strings.settings.contexts.confirmDelete,
      }),
    );

    await waitFor(() => {
      expect(screen.queryByLabelText(strings.settings.contexts.rowLabel("Taller"))).toBeNull();
    });
    expect(del).toHaveBeenCalledWith("/contexts/{id}", {
      params: { path: { id: TALLER.id } },
    });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(announce).toHaveBeenCalledWith(strings.settings.contexts.deleted("Taller"));
    expect(document.activeElement).toBe(
      screen.getByRole("heading", { name: strings.settings.contexts.title }),
    );
  });

  it("al abrir el diálogo de borrado, el foco va a Cancelar", async () => {
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    fireEvent.click(deleteButtonOf("Taller"));

    expect(document.activeElement).toBe(
      within(dialogOf("Taller")).getByRole("button", { name: strings.inbox.cancel }),
    );
  });

  it.each([
    ["en uso", "context-in-use", strings.settings.contexts.errors.inUse],
    ["predefinido", "context-system", strings.settings.contexts.errors.system],
  ])("con 409 %s, el motivo queda en el diálogo y el contexto sigue", async (_, code, message) => {
    del.mockResolvedValueOnce(problem(409, code));
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    fireEvent.click(deleteButtonOf("Taller"));
    const dialog = dialogOf("Taller");
    fireEvent.click(
      within(dialog).getByRole("button", { name: strings.settings.contexts.confirmDelete }),
    );

    await within(dialog).findByText(message);
    expect(dialogOf("Taller")).toBe(dialog);
    expect(inputOf("Taller").value).toBe("Taller");
  });

  it("con 404 al borrar, la lista ya no trae el contexto: el aviso va al lector de pantalla y el foco al título", async () => {
    // El servidor ya no lo tiene: la lista que se vuelve a pedir no lo trae, como en el flujo real.
    del.mockImplementationOnce(() => {
      contexts = [ROCK];
      return Promise.resolve(problem(404, "context-not-found"));
    });
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    fireEvent.click(deleteButtonOf("Taller"));
    fireEvent.click(
      within(dialogOf("Taller")).getByRole("button", {
        name: strings.settings.contexts.confirmDelete,
      }),
    );

    await waitFor(() => {
      expect(screen.queryByLabelText(strings.settings.contexts.rowLabel("Taller"))).toBeNull();
    });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(announce).toHaveBeenCalledWith(strings.settings.contexts.errors.gone);
    expect(document.activeElement).toBe(
      screen.getByRole("heading", { name: strings.settings.contexts.title }),
    );
  });

  it("mientras llega la lista muestra el esqueleto", async () => {
    get.mockReset();
    get.mockImplementation(() => new Promise<never>(() => undefined));
    renderSection();

    expect(await findStatusWith(strings.settings.contexts.loading)).toBeTruthy();
  });

  it("si no puede cargar la lista cae en ErrorView, y Reintentar la vuelve a pedir", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    get.mockReset();
    get
      .mockRejectedValueOnce(new Error("red caída"))
      .mockResolvedValue(ok({ items: [ROCK, TALLER] }));
    renderLoadFailure(<ContextsSection />);

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"))).toBeTruthy();
  });

  it("si falla guardar con un 5xx abre el diálogo de error y Reintentar manda el mismo PATCH", async () => {
    patch
      .mockResolvedValueOnce(problem(500, "internal-error"))
      .mockResolvedValueOnce(ok({ ...TALLER, name: "Otro" }));
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    fireEvent.change(inputOf("Taller"), { target: { value: "Otro" } });
    fireEvent.click(within(rowOf("Taller")).getByRole("button", { name: strings.inbox.save }));

    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(strings.settings.contexts.errors.saveTitle)).toBeTruthy();
    expect(inputOf("Taller").value).toBe("Otro");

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
      contexts = [ROCK];
      return Promise.resolve({
        data: undefined,
        response: new Response(null, { status: 204 }),
      });
    });
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    fireEvent.click(deleteButtonOf("Taller"));
    const dialog = dialogOf("Taller");
    fireEvent.click(
      within(dialog).getByRole("button", { name: strings.settings.contexts.confirmDelete }),
    );

    const failed = await screen.findByRole("alertdialog");
    expect(within(failed).getByText(strings.settings.contexts.errors.deleteTitle)).toBeTruthy();
    expect(dialog.isConnected).toBe(true);

    fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(screen.queryByLabelText(strings.settings.contexts.rowLabel("Taller"))).toBeNull();
    });
    expect(del).toHaveBeenCalledTimes(2);
  });
});
