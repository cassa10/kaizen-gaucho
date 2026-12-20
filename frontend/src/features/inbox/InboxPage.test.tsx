import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { endSession, startSession } from "../../state/session";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { InboxPage } from "./InboxPage";
import { findStatusWith } from "../../test/status";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), POST: vi.fn() } }));

const get = vi.mocked(api.GET);
const post = vi.mocked(api.POST);

const HOUR = 3_600_000;
const callAccountant = {
  id: "11111111-1111-4111-8111-111111111111",
  title: "Llamar al contador",
  created_at: new Date(Date.now() - 2 * HOUR).toISOString(),
};
const buyCharger = {
  id: "22222222-2222-4222-8222-222222222222",
  title: "Comprar cargador",
  created_at: new Date(Date.now() - 25 * HOUR).toISOString(),
};

// Responde por ruta: el Inbox pide la lista y los contextos.
function mockGet(items: (typeof callAccountant)[]) {
  get.mockImplementation((path) => {
    if (path === "/inbox-items") {
      return Promise.resolve({ data: { items, count: items.length }, response: new Response() });
    }
    if (path === "/segments") {
      return Promise.resolve({ data: { segments: [] }, response: new Response() });
    }
    return Promise.resolve({ data: { items: [] }, response: new Response() });
  });
}

function renderInbox() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <InboxPage />
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
}

function captureField() {
  return screen.getByPlaceholderText(strings.inbox.capturePlaceholder);
}

describe("InboxPage: captura", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    mockGet([]);
  });

  it("deja Guardar deshabilitado con el campo vacío o solo con espacios", () => {
    renderInbox();
    const save = screen.getByRole("button", { name: strings.inbox.save });
    expect(save).toHaveProperty("disabled", true);

    fireEvent.change(captureField(), { target: { value: "   " } });
    expect(save).toHaveProperty("disabled", true);

    fireEvent.change(captureField(), { target: { value: "Llamar" } });
    expect(save).toHaveProperty("disabled", false);
  });

  it("descarta la captura fallida si ya entró otra cuenta", async () => {
    startSession("cuenta-a", 900);
    let fail!: (error: Error) => void;
    const pending = new Promise<never>((_, reject) => {
      fail = reject;
    });
    post.mockReturnValueOnce(pending);
    renderInbox();
    fireEvent.change(captureField(), { target: { value: "Texto de A" } });
    fireEvent.click(screen.getByRole("button", { name: strings.inbox.save }));
    await waitFor(() => {
      expect(post).toHaveBeenCalledTimes(1);
    });
    await act(async () => {
      endSession();
      startSession("cuenta-b", 900);
      fail(new TypeError("Sin red"));
      await pending.catch(() => undefined);
    });
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(captureField()).toHaveProperty("value", "");
    act(() => {
      endSession();
    });
  });

  it("el título admite hasta 200 caracteres", () => {
    renderInbox();
    expect(captureField()).toHaveProperty("maxLength", 200);
  });

  it("envía el título sin espacios, limpia el campo y devuelve el foco", async () => {
    post.mockResolvedValueOnce({
      data: { ...callAccountant, id: callAccountant.id },
      response: new Response(null, { status: 201 }),
    });
    renderInbox();

    fireEvent.change(captureField(), { target: { value: "  Llamar al contador  " } });
    fireEvent.click(screen.getByRole("button", { name: strings.inbox.save }));

    await waitFor(() => {
      expect(captureField()).toHaveProperty("value", "");
    });
    expect(post).toHaveBeenCalledWith("/inbox-items", {
      headers: { "Idempotency-Key": expect.any(String) as unknown },
      body: { title: "Llamar al contador" },
    });
    expect(document.activeElement).toBe(captureField());
  });

  it("si falla la red abre el diálogo, conserva el texto y Reintentar lo vuelve a mandar", async () => {
    post.mockRejectedValueOnce(new TypeError("Failed to fetch")).mockResolvedValueOnce({
      data: { ...callAccountant },
      response: new Response(null, { status: 201 }),
    });
    renderInbox();

    fireEvent.change(captureField(), { target: { value: "Llamar al contador" } });
    fireEvent.click(screen.getByRole("button", { name: strings.inbox.save }));

    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText(strings.inbox.errors.captureTitle)).toBeTruthy();
    expect(within(dialog).getByText(strings.errors.network)).toBeTruthy();
    expect(captureField()).toHaveProperty("value", "Llamar al contador");
    // La captura no muestra además un aviso en línea: el diálogo ya lo cuenta.
    expect(screen.queryByRole("alert")).toBeNull();

    fireEvent.click(within(dialog).getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(captureField()).toHaveProperty("value", "");
    });
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(post).toHaveBeenCalledTimes(2);
    expect(post.mock.calls[1]).toEqual(post.mock.calls[0]);
    expect(post).toHaveBeenLastCalledWith("/inbox-items", {
      headers: { "Idempotency-Key": expect.any(String) as unknown },
      body: { title: "Llamar al contador" },
    });
  });

  it("mientras guarda, el formulario queda bloqueado y el botón lo dice", async () => {
    let finish: (value: never) => void = () => undefined;
    post.mockReturnValueOnce(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    renderInbox();

    fireEvent.change(captureField(), { target: { value: "Llamar al contador" } });
    fireEvent.click(screen.getByRole("button", { name: strings.inbox.save }));

    await waitFor(() => {
      expect(captureField().matches(":disabled")).toBe(true);
    });
    expect(screen.getByRole("button", { name: strings.inbox.save })).toHaveProperty(
      "disabled",
      true,
    );
    expect(captureField().closest("fieldset")?.getAttribute("aria-busy")).toBe("true");

    finish({
      data: { ...callAccountant },
      response: new Response(null, { status: 201 }),
    } as never);
    await waitFor(() => {
      expect(captureField()).toHaveProperty("value", "");
    });
    expect(captureField().matches(":disabled")).toBe(false);
  });

  it("con un 5xx abre el diálogo del servidor y no limpia el campo", async () => {
    post.mockResolvedValueOnce({
      error: {
        type: "https://kaicho.jocasforge.com.ar/problems/internal",
        title: "Internal Server Error",
        status: 500,
        code: "internal",
      },
      response: new Response(null, { status: 500 }),
    });
    renderInbox();

    fireEvent.change(captureField(), { target: { value: "Llamar al contador" } });
    fireEvent.click(screen.getByRole("button", { name: strings.inbox.save }));

    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText(strings.errors.server)).toBeTruthy();
    expect(captureField()).toHaveProperty("value", "Llamar al contador");
  });

  it("con un 422 el motivo queda en rojo junto al campo, sin diálogo", async () => {
    post.mockResolvedValueOnce({
      error: {
        type: "https://kaicho.jocasforge.com.ar/problems/validation-error",
        title: "Unprocessable Entity",
        status: 422,
        code: "validation-error",
      },
      response: new Response(null, { status: 422 }),
    });
    renderInbox();

    fireEvent.change(captureField(), { target: { value: "Llamar al contador" } });
    fireEvent.click(screen.getByRole("button", { name: strings.inbox.save }));

    await waitFor(() => {
      expect(screen.getByRole("alert").textContent).toBe(strings.inbox.errors.invalid);
    });
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(captureField()).toHaveProperty("value", "Llamar al contador");
  });
});

describe("InboxPage: lista", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
  });

  it("sin pendientes muestra la frase vacía y ninguna fila", async () => {
    mockGet([]);
    renderInbox();

    expect(await screen.findByText(strings.inbox.count(0))).toHaveProperty(
      "textContent",
      "Nada pendiente por ahora.",
    );
    expect(screen.queryByRole("list")).toBeNull();
  });

  it("con un pendiente usa el singular", async () => {
    mockGet([callAccountant]);
    renderInbox();

    expect(await screen.findByText("1 pendiente")).toBeTruthy();
  });

  it("con varios muestra el conteo, la antigüedad y el orden del servidor", async () => {
    mockGet([callAccountant, buyCharger]);
    renderInbox();

    expect(await screen.findByText("2 pendientes")).toBeTruthy();
    const rows = within(screen.getByRole("list")).getAllByRole("listitem");
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveProperty("textContent", "Llamar al contador" + "Hace 2 h");
    expect(rows[1]).toHaveProperty("textContent", "Comprar cargador" + "Ayer");
  });

  it("mientras llega la lista muestra que está cargando", async () => {
    get.mockImplementation((path) =>
      path === "/inbox-items"
        ? new Promise<never>(() => undefined)
        : Promise.resolve({ data: { items: [], segments: [] }, response: new Response() }),
    );
    renderInbox();

    expect(await findStatusWith(strings.inbox.loading)).toBeTruthy();
    expect(screen.queryByRole("list")).toBeNull();
  });

  it("si la lista falla sin datos en caché, la vista cae en ErrorView y Reintentar la vuelve a pedir", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    let failing = true;
    get.mockImplementation((path) =>
      path === "/inbox-items"
        ? Promise.resolve(
            failing
              ? {
                  error: {
                    type: "https://kaicho.jocasforge.com.ar/problems/internal",
                    title: "Internal Server Error",
                    status: 500,
                    code: "internal",
                  },
                  response: new Response(null, { status: 500 }),
                }
              : { data: { items: [callAccountant], count: 1 }, response: new Response() },
          )
        : Promise.resolve({ data: { items: [], segments: [] }, response: new Response() }),
    );
    renderLoadFailure(<InboxPage />);

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
    expect(screen.queryByRole("list")).toBeNull();

    failing = false;
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByRole("button", { name: /Llamar al contador/ })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
  });

  it("elegir un ítem lo marca como seleccionado y abre su panel", async () => {
    mockGet([callAccountant]);
    renderInbox();

    const row = await screen.findByRole("button", { name: /Llamar al contador/ });
    expect(row.getAttribute("aria-pressed")).toBe("false");
    fireEvent.click(row);

    expect(row.getAttribute("aria-pressed")).toBe("true");
    const panel = screen.getByRole("region", { name: strings.inbox.decisionTitle });
    expect(within(panel).getByText("Llamar al contador")).toBeTruthy();
  });

  it("tras procesar con éxito, el panel vuelve a la invitación sin destino elegido", async () => {
    mockGet([callAccountant]);
    post.mockResolvedValueOnce({
      data: { id: callAccountant.id, outcome: "done_now", processed_at: callAccountant.created_at },
      response: new Response(null, { status: 200 }),
    });
    renderInbox();

    fireEvent.click(await screen.findByRole("button", { name: /Llamar al contador/ }));
    const panel = screen.getByRole("region", { name: strings.inbox.decisionTitle });
    fireEvent.click(within(panel).getByRole("button", { name: strings.inbox.outcomes.done_now }));
    fireEvent.click(within(panel).getByRole("button", { name: strings.inbox.saveDecision }));

    expect(await screen.findByText(strings.inbox.decisionEmpty)).toBeTruthy();
    expect(screen.queryByRole("button", { name: strings.inbox.outcomes.done_now })).toBeNull();
  });
});

describe("InboxPage: foco en móvil", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    mockGet([callAccountant]);
    vi.spyOn(window, "matchMedia").mockImplementation(
      (query: string) =>
        ({
          matches: false,
          media: query,
          addEventListener: () => undefined,
          removeEventListener: () => undefined,
        }) as unknown as MediaQueryList,
    );
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("al volver a la lista, el foco vuelve a la fila que la abrió", async () => {
    renderInbox();
    const row = await screen.findByRole("button", { name: /Llamar al contador/ });

    fireEvent.click(row);
    // El foco está dentro del panel: si la fila lo recupera, lo hizo la restauración y no el clic en la fila.
    const close = screen.getByRole("button", { name: strings.inbox.backToList });
    close.focus();
    expect(document.activeElement).toBe(close);
    fireEvent.click(close);

    expect(screen.queryByRole("region", { name: strings.inbox.decisionTitle })).toBeNull();
    expect(document.activeElement).toBe(row);
  });

  it("al volver con Esc, el foco vuelve a la fila que la abrió", async () => {
    renderInbox();
    const row = await screen.findByRole("button", { name: /Llamar al contador/ });

    fireEvent.click(row);
    const close = screen.getByRole("button", { name: strings.inbox.backToList });
    close.focus();
    expect(document.activeElement).toBe(close);
    fireEvent.keyDown(close, { key: "Escape" });

    expect(screen.queryByRole("region", { name: strings.inbox.decisionTitle })).toBeNull();
    expect(document.activeElement).toBe(row);
  });

  it("al procesar el ítem, la fila sale de la lista y el foco va al título de la lista", async () => {
    post.mockImplementationOnce(() => {
      // Al procesar, la lista se vuelve a pedir y el ítem ya no está.
      mockGet([]);
      return Promise.resolve({
        data: {
          id: callAccountant.id,
          outcome: "done_now" as const,
          processed_at: callAccountant.created_at,
        },
        response: new Response(null, { status: 200 }),
      });
    });
    renderInbox();

    fireEvent.click(await screen.findByRole("button", { name: /Llamar al contador/ }));
    const panel = screen.getByRole("region", { name: strings.inbox.decisionTitle });
    fireEvent.click(within(panel).getByRole("button", { name: strings.inbox.outcomes.done_now }));
    fireEvent.click(within(panel).getByRole("button", { name: strings.inbox.saveDecision }));

    const title = screen.getByRole("heading", { level: 1, name: strings.inbox.title });
    await waitFor(() => {
      expect(document.activeElement).toBe(title);
    });
    expect(screen.queryByRole("region", { name: strings.inbox.decisionTitle })).toBeNull();
    expect(screen.queryByRole("button", { name: /Llamar al contador/ })).toBeNull();
  });
});

describe("InboxPage: foco en escritorio", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    mockGet([callAccountant]);
  });

  it("al procesar el ítem, la fila sale de la lista y el foco va al título de la lista", async () => {
    post.mockImplementationOnce(() => {
      // Al procesar, la lista se vuelve a pedir y el ítem ya no está.
      mockGet([]);
      return Promise.resolve({
        data: {
          id: callAccountant.id,
          outcome: "done_now" as const,
          processed_at: callAccountant.created_at,
        },
        response: new Response(null, { status: 200 }),
      });
    });
    renderInbox();

    fireEvent.click(await screen.findByRole("button", { name: /Llamar al contador/ }));
    const panel = screen.getByRole("region", { name: strings.inbox.decisionTitle });
    fireEvent.click(within(panel).getByRole("button", { name: strings.inbox.outcomes.done_now }));
    const saveButton = within(panel).getByRole("button", { name: strings.inbox.saveDecision });
    // Con el clic, Guardar tiene el foco: al salir del DOM, el navegador lo devuelve al body.
    saveButton.focus();
    fireEvent.click(saveButton);

    const title = screen.getByRole("heading", { level: 1, name: strings.inbox.title });
    await waitFor(() => {
      expect(document.activeElement).toBe(title);
    });
    expect(screen.queryByRole("button", { name: /Llamar al contador/ })).toBeNull();
  });

  it("con Cerrar, el foco va al título de la lista", async () => {
    renderInbox();

    fireEvent.click(await screen.findByRole("button", { name: /Llamar al contador/ }));
    const close = screen.getByRole("button", { name: strings.inbox.close });
    close.focus();
    fireEvent.click(close);

    expect(document.activeElement).toBe(
      screen.getByRole("heading", { level: 1, name: strings.inbox.title }),
    );
  });
});
