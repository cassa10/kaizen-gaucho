import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ContextsSection } from "./ContextsSection";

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
  is_system: true,
};
const TALLER = {
  id: "70000000-0000-4000-8000-000000000002",
  code: "custom_70000000-0000-4000-8000-000000000002",
  name: "Taller",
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
      <ContextsSection />
      {extra}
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
  screen.getByLabelText<HTMLInputElement>(strings.settings.contexts.rowLabel(name));
const rowOf = (name: string) => inputOf(name).closest("li") as HTMLElement;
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
    expect(screen.getByText("Roca")).toBeTruthy();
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

  it("renombra con PATCH por id con el nombre recortado, avisa y vuelve a pedir la lista", async () => {
    patch.mockResolvedValueOnce(ok({ ...TALLER, name: "Casa de mamá" }));
    renderSection();
    await screen.findByLabelText(strings.settings.contexts.rowLabel("Taller"));

    const row = rowOf("Taller");
    fireEvent.change(inputOf("Taller"), { target: { value: "  Casa de mamá  " } });
    fireEvent.click(within(row).getByRole("button", { name: strings.inbox.save }));

    await within(row).findByText(strings.settings.contexts.renamed);
    expect(patch).toHaveBeenCalledWith("/contexts/{id}", {
      params: { path: { id: TALLER.id } },
      body: { name: "Casa de mamá" },
    });
    await waitFor(() => {
      expect(contextCalls()).toBe(2);
    });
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

  it("si no puede cargar la lista, lo dice", async () => {
    get.mockReset();
    get.mockRejectedValue(new Error("red caída"));
    renderSection();

    expect(await screen.findByText(strings.settings.contexts.loadError)).toBeTruthy();
  });
});
