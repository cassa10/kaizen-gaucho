import {
  MutationObserver,
  onlineManager,
  QueryClient,
  QueryClientProvider,
  QueryObserver,
} from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { HttpError } from "../features/inbox/queries";
import { strings } from "../shared/lib/i18n";
import { OfflineNotice } from "./OfflineNotice";

const offlineText = strings.errors.offline + strings.errors.retry;
const staleText = strings.errors.staleData + strings.errors.retry;

function setOnline(online: boolean) {
  vi.spyOn(navigator, "onLine", "get").mockReturnValue(online);
  window.dispatchEvent(new Event(online ? "online" : "offline"));
}

const unwatch: Array<() => void> = [];

function renderNotice() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <OfflineNotice />
    </QueryClientProvider>,
  );
  return client;
}

// Los oyentes de la caché (OfflineNotice) corren en el acto, pero los de un QueryObserver salen con un setTimeout(0): se espera ese turno para que no quede nada pendiente fuera de act.
async function settle() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
}

/** Una consulta activa (como la de una pantalla abierta) que ya trajo datos. */
async function watchWithData(
  client: QueryClient,
  queryFn: () => Promise<string>,
  key = "pantalla",
) {
  const observer = new QueryObserver(client, { queryKey: [key], queryFn });
  unwatch.push(observer.subscribe(() => undefined));
  await waitFor(() => {
    expect(observer.getCurrentResult().data).toBe("datos");
  });
  return observer;
}

async function refetch(observer: { refetch: () => Promise<unknown> }) {
  await act(async () => {
    await observer.refetch();
  });
  await settle();
}

function datos() {
  return vi.fn<() => Promise<string>>().mockResolvedValue("datos");
}

describe("OfflineNotice", () => {
  afterEach(() => {
    unwatch.splice(0).forEach((stop) => {
      stop();
    });
    onlineManager.setOnline(true);
    vi.restoreAllMocks();
  });

  it("con red y sin fallas la región en vivo está montada y vacía", () => {
    renderNotice();

    expect(screen.getByRole("status").textContent).toBe("");
  });

  it("al perder la red muestra el aviso amarillo con Reintentar y al volver lo saca", () => {
    renderNotice();

    act(() => {
      setOnline(false);
    });
    const status = screen.getByRole("status");
    expect(status.textContent).toBe(offlineText);
    expect(status.querySelector(".notice")).not.toBeNull();
    expect(screen.getByRole("button", { name: strings.errors.retry })).not.toBeNull();

    act(() => {
      setOnline(true);
    });
    expect(screen.getByRole("status")).toBe(status);
    expect(status.textContent).toBe("");
  });

  it("si ya arranca sin red lo muestra", () => {
    vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);

    renderNotice();

    expect(screen.getByRole("status").textContent).toBe(offlineText);
  });

  it.each([
    ["un 500", new HttpError(500)],
    ["un 503", new HttpError(503)],
    ["la red caída", new TypeError("Failed to fetch")],
    ["una demora", new DOMException("timeout", "TimeoutError")],
  ])(
    "si el servidor no contesta (%s) y hay datos en caché, avisa que pueden estar viejos",
    async (_, error) => {
      const client = renderNotice();
      const queryFn = datos();
      const observer = await watchWithData(client, queryFn);

      queryFn.mockRejectedValueOnce(error);
      await refetch(observer);

      const status = screen.getByRole("status");
      expect(status.textContent).toBe(staleText);
      expect(status.querySelector(".notice")).not.toBeNull();
    },
  );

  it.each([
    ["un 400", new HttpError(400)],
    ["un 401", new HttpError(401)],
    ["un 403", new HttpError(403)],
    ["un 404", new HttpError(404)],
    ["un 422", new HttpError(422)],
    ["un 429", new HttpError(429)],
    ["un error desconocido", new RangeError("inesperado")],
  ])("%s con datos en caché no es una caída: sin aviso", async (_, error) => {
    const client = renderNotice();
    const queryFn = datos();
    const observer = await watchWithData(client, queryFn);

    queryFn.mockRejectedValueOnce(error);
    await refetch(observer);

    expect(observer.getCurrentResult().status).toBe("error");
    expect(screen.getByRole("status").textContent).toBe("");
  });

  it("sin datos en caché la falla no muestra el aviso: sube al errorElement", async () => {
    const client = renderNotice();
    const observer = new QueryObserver(client, {
      queryKey: ["pantalla"],
      queryFn: () => Promise.reject(new HttpError(500)),
    });
    unwatch.push(observer.subscribe(() => undefined));

    await waitFor(() => {
      expect(observer.getCurrentResult().status).toBe("error");
    });
    await settle();

    expect(observer.getCurrentResult().data).toBeUndefined();
    expect(screen.getByRole("status").textContent).toBe("");
  });

  it("una mutación que falla no muestra el aviso", async () => {
    const client = renderNotice();
    await watchWithData(client, datos());

    const mutation = new MutationObserver(client, {
      mutationFn: () => Promise.reject(new HttpError(500)),
    });
    await act(async () => {
      await mutation.mutate(undefined).catch(() => undefined);
    });
    await settle();

    expect(screen.getByRole("status").textContent).toBe("");
  });

  it("sin red gana el aviso de internet aunque el servidor también haya fallado", async () => {
    const client = renderNotice();
    const queryFn = datos();
    const observer = await watchWithData(client, queryFn);
    queryFn.mockRejectedValueOnce(new HttpError(500));
    await refetch(observer);
    expect(screen.getByRole("status").textContent).toBe(staleText);

    act(() => {
      setOnline(false);
    });
    expect(screen.getByRole("status").textContent).toBe(offlineText);

    // Al volver la red sigue el aviso del servidor hasta que las consultas traigan datos.
    act(() => {
      setOnline(true);
    });
    expect(screen.getByRole("status").textContent).toBe(staleText);
    await waitFor(() => {
      expect(screen.getByRole("status").textContent).toBe("");
    });
    await settle();
  });

  it("el aviso del servidor se va cuando la consulta vuelve a traer datos", async () => {
    const client = renderNotice();
    const queryFn = datos();
    const observer = await watchWithData(client, queryFn);
    queryFn.mockRejectedValueOnce(new HttpError(500));
    await refetch(observer);
    expect(screen.getByRole("status").textContent).toBe(staleText);

    await refetch(observer);

    expect(observer.getCurrentResult().status).toBe("success");
    expect(screen.getByRole("status").textContent).toBe("");
  });

  it("una consulta de una pantalla que ya no se ve no mantiene el aviso", async () => {
    const client = renderNotice();
    const queryFn = datos();
    const observer = await watchWithData(client, queryFn);
    queryFn.mockRejectedValueOnce(new HttpError(500));
    await refetch(observer);
    expect(screen.getByRole("status").textContent).toBe(staleText);

    unwatch.splice(0).forEach((stop) => {
      stop();
    });
    await settle();

    expect(screen.getByRole("status").textContent).toBe("");
  });

  it("Reintentar vuelve a pedir las consultas activas: espera bloqueado y, si el servidor sigue sin contestar, el aviso queda", async () => {
    const client = renderNotice();
    const queryFn = datos();
    const observer = await watchWithData(client, queryFn);
    queryFn.mockRejectedValueOnce(new HttpError(500));
    await refetch(observer);
    expect(queryFn).toHaveBeenCalledTimes(2);

    let fail: (error: Error) => void = () => undefined;
    queryFn.mockReturnValueOnce(
      new Promise<string>((_, reject) => {
        fail = reject;
      }),
    );
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    const busy = await screen.findByRole("button", { name: strings.errors.retrying });
    // aria-disabled y no disabled: sigue en el recorrido del teclado y conserva el foco.
    expect(busy.getAttribute("aria-disabled")).toBe("true");
    expect(busy.getAttribute("aria-busy")).toBe("true");
    expect(queryFn).toHaveBeenCalledTimes(3);
    // Un segundo toque mientras espera no pide de nuevo.
    fireEvent.click(busy);
    expect(queryFn).toHaveBeenCalledTimes(3);

    fail(new HttpError(503));
    await settle();

    const again = screen.getByRole("button", { name: strings.errors.retry });
    expect(again.getAttribute("aria-disabled")).toBe("false");
    expect(screen.getByRole("status").textContent).toBe(staleText);
  });

  it("Reintentar con el servidor de vuelta saca el aviso y pide solo las consultas activas", async () => {
    const client = renderNotice();
    const queryFn = datos();
    const observer = await watchWithData(client, queryFn);
    // Una pantalla que ya no se ve: sigue en caché pero sin observadores.
    const hiddenFn = datos();
    const hidden = await watchWithData(client, hiddenFn, "otra-pantalla");
    unwatch.pop()?.();
    expect(hidden.hasListeners()).toBe(false);
    queryFn.mockRejectedValueOnce(new HttpError(500));
    await refetch(observer);
    expect(screen.getByRole("status").textContent).toBe(staleText);

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));
    await waitFor(() => {
      expect(screen.getByRole("status").textContent).toBe("");
    });
    await settle();

    expect(queryFn).toHaveBeenCalledTimes(3);
    expect(hiddenFn).toHaveBeenCalledTimes(1);
  });

  it("Reintentar sin red no queda trabado y las consultas se piden solas al volver la red", async () => {
    const client = renderNotice();
    const queryFn = datos();
    await watchWithData(client, queryFn);
    act(() => {
      setOnline(false);
    });

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));
    await settle();
    // TanStack pausa los pedidos de lectura sin red: no sale ninguno hasta que vuelva, y refetchQueries no espera a los pausados.
    expect(queryFn).toHaveBeenCalledTimes(1);
    const retry = screen.getByRole("button", { name: strings.errors.retry });
    expect(retry.getAttribute("aria-disabled")).toBe("false");

    act(() => {
      setOnline(true);
    });
    await waitFor(() => {
      expect(queryFn).toHaveBeenCalledTimes(2);
    });
    await settle();

    expect(screen.getByRole("status").textContent).toBe("");
  });
});
