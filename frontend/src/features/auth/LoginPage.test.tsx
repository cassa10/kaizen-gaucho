import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { api, refreshAccessToken } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { statusWith } from "../../test/status";
import { getSession, setSession, startSession } from "../../state/session";
import { LoginPage } from "./LoginPage";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({ api: { POST: vi.fn() }, refreshAccessToken: vi.fn() }));
// startSession se espía (sigue andando igual) para saber en qué orden se llamó respecto de queryClient.clear.
vi.mock("../../state/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../state/session")>();
  return { ...actual, startSession: vi.fn(actual.startSession) };
});

const post = vi.mocked(api.POST);
const refresh = vi.mocked(refreshAccessToken);

const problem = {
  type: "https://kaicho.jocasforge.com.ar/problems/invalid-credentials",
  title: "Unauthorized",
  status: 401,
  code: "invalid-credentials",
};

function fillAndSubmit(email: string, password: string): void {
  fireEvent.change(screen.getByLabelText(strings.login.emailLabel), { target: { value: email } });
  fireEvent.change(screen.getByLabelText(strings.login.passwordLabel), {
    target: { value: password },
  });
  fireEvent.click(screen.getByRole("button", { name: strings.login.submit }));
}

describe("LoginPage", () => {
  let queryClient: QueryClient;

  beforeEach(() => {
    post.mockReset();
    refresh.mockReset();
    setSession({ status: "anonymous" });
    queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={queryClient}>
        <ErrorDialogProvider>
          <LoginPage />
        </ErrorDialogProvider>
      </QueryClientProvider>,
    );
  });

  it("al entrar con otra cuenta, la caché de la sesión anterior no queda", async () => {
    const clear = vi.spyOn(queryClient, "clear");
    const start = vi.mocked(startSession);
    start.mockClear();
    queryClient.setQueryData(["me"], { display_name: "Usuaria anterior" });
    queryClient.setQueryData(["inbox-items"], { items: [], count: 0 });
    queryClient.setQueryData(["contexts"], []);
    post.mockResolvedValueOnce({
      data: { access_token: "token-2", token_type: "Bearer", expires_in: 900 },
      response: new Response(),
    });

    fillAndSubmit("otra@example.com", "contraseña-de-prueba-2");

    await vi.waitFor(() => {
      expect(getSession()).toMatchObject({ status: "authenticated", accessToken: "token-2" });
    });
    expect(queryClient.getQueryData(["me"])).toBeUndefined();
    expect(queryClient.getQueryData(["inbox-items"])).toBeUndefined();
    expect(queryClient.getQueryData(["contexts"])).toBeUndefined();
    // La caché se vacía antes de arrancar la sesión nueva: nunca conviven la sesión nueva y la caché vieja.
    expect(clear).toHaveBeenCalledTimes(1);
    expect(start).toHaveBeenCalledTimes(1);
    expect(clear.mock.invocationCallOrder[0]).toBeLessThan(start.mock.invocationCallOrder[0]);
  });

  it("envía email y contraseña y guarda la sesión al entrar", async () => {
    post.mockResolvedValueOnce({
      data: { access_token: "token-1", token_type: "Bearer", expires_in: 900 },
      response: new Response(),
    });

    fillAndSubmit("usuario@example.com", "contraseña-de-prueba-1");

    await vi.waitFor(() => {
      expect(getSession()).toMatchObject({ status: "authenticated", accessToken: "token-1" });
    });
    expect(post).toHaveBeenCalledWith("/auth/login", {
      body: { email: "usuario@example.com", password: "contraseña-de-prueba-1" },
    });
  });

  it("con credenciales incorrectas muestra el aviso calmo y deja reintentar", async () => {
    post.mockResolvedValueOnce({
      error: problem,
      response: new Response(null, { status: 401 }),
    });

    fillAndSubmit("usuario@example.com", "mal");

    await screen.findByText(strings.login.errors.invalid);
    expect(screen.getByRole("alert")).toHaveProperty("textContent", strings.login.errors.invalid);
    expect(getSession().status).toBe("anonymous");
    expect(screen.getByRole("button", { name: strings.login.submit })).toHaveProperty(
      "disabled",
      false,
    );
  });

  it("con demasiados intentos muestra el aviso de espera", async () => {
    post.mockResolvedValueOnce({
      error: { ...problem, status: 429, code: "rate-limited" },
      response: new Response(null, { status: 429, headers: { "Retry-After": "900" } }),
    });

    fillAndSubmit("usuario@example.com", "mal");

    await screen.findByText(strings.login.errors.rateLimited);
    expect(screen.getByRole("alert")).toHaveProperty(
      "textContent",
      strings.login.errors.rateLimited,
    );
  });

  it("demasiados intentos es una advertencia amarilla y no marca los campos; los datos incorrectos son un error rojo y sí", async () => {
    const emailField = () => screen.getByLabelText(strings.login.emailLabel);
    post.mockResolvedValueOnce({
      error: { ...problem, status: 429, code: "rate-limited" },
      response: new Response(null, { status: 429 }),
    });
    fillAndSubmit("usuario@example.com", "mal");
    await screen.findByText(strings.login.errors.rateLimited);
    expect(screen.getByRole("alert").className).toBe("notice");
    expect(emailField().getAttribute("aria-invalid")).toBe("false");

    post.mockResolvedValueOnce({ error: problem, response: new Response(null, { status: 401 }) });
    fillAndSubmit("usuario@example.com", "mal");
    await screen.findByText(strings.login.errors.invalid);
    expect(screen.getByRole("alert").className).toBe("login-error");
    expect(emailField().getAttribute("aria-invalid")).toBe("true");
  });

  it("si la sesión venció avisa en el login; si no hubo sesión o se cerró a mano, no", () => {
    expect(screen.queryByText(strings.session.expired)).toBeNull();

    act(() => {
      setSession({ status: "anonymous", expired: true });
    });
    expect(statusWith(strings.session.expired).className).toBe("notice");

    act(() => {
      setSession({ status: "anonymous" });
    });
    expect(screen.queryByText(strings.session.expired)).toBeNull();
  });

  it("sin conexión abre el diálogo de error con Reintentar, y los campos no se marcan", async () => {
    post.mockRejectedValueOnce(new TypeError("Failed to fetch"));

    fillAndSubmit("usuario@example.com", "contraseña-de-prueba-1");

    const dialog = await screen.findByRole("alertdialog", {
      name: strings.login.errors.unavailableTitle,
    });
    expect(within(dialog).getByText(strings.errors.network)).toBeTruthy();
    expect(within(dialog).getByRole("button", { name: strings.errors.retry })).toBeTruthy();
    // Sin servicio no dice que los datos estén mal.
    expect(screen.getByLabelText(strings.login.emailLabel).getAttribute("aria-invalid")).toBe(
      "false",
    );
    expect(screen.queryByText(strings.login.errors.invalid)).toBeNull();
  });

  it.each([500, 503])(
    "un %i abre el diálogo de error y Reintentar repite el mismo envío",
    async (status) => {
      post
        .mockResolvedValueOnce({ error: undefined, response: new Response(null, { status }) })
        .mockResolvedValueOnce({
          data: { access_token: "token-3", token_type: "Bearer", expires_in: 900 },
          response: new Response(),
        });
      fillAndSubmit("usuario@example.com", "contraseña-de-prueba-1");

      const dialog = await screen.findByRole("alertdialog");
      expect(within(dialog).getByText(strings.errors.server)).toBeTruthy();
      fireEvent.click(within(dialog).getByRole("button", { name: strings.errors.retry }));

      await vi.waitFor(() => {
        expect(getSession()).toMatchObject({ status: "authenticated", accessToken: "token-3" });
      });
      expect(post).toHaveBeenCalledTimes(2);
      expect(post).toHaveBeenNthCalledWith(2, "/auth/login", {
        body: { email: "usuario@example.com", password: "contraseña-de-prueba-1" },
        signal: expect.any(AbortSignal) as AbortSignal,
      });
      await waitFor(() => {
        expect(screen.queryByRole("alertdialog")).toBeNull();
      });
    },
  );

  it("si Reintentar vuelve a fallar con credenciales malas, el diálogo se va y la pantalla lo dice en rojo", async () => {
    post
      .mockResolvedValueOnce({ error: undefined, response: new Response(null, { status: 500 }) })
      .mockResolvedValueOnce({ error: problem, response: new Response(null, { status: 401 }) });
    fillAndSubmit("usuario@example.com", "mal");
    const dialog = await screen.findByRole("alertdialog");

    fireEvent.click(within(dialog).getByRole("button", { name: strings.errors.retry }));

    await screen.findByText(strings.login.errors.invalid);
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
    expect(screen.getByRole("alert").className).toBe("login-error");
  });

  it("si Reintentar vuelve a fallar con 429, el diálogo se va y la pantalla avisa en amarillo", async () => {
    post
      .mockResolvedValueOnce({ error: undefined, response: new Response(null, { status: 500 }) })
      .mockResolvedValueOnce({
        error: { ...problem, status: 429, code: "rate-limited" },
        response: new Response(null, { status: 429 }),
      });
    fillAndSubmit("usuario@example.com", "mal");
    const dialog = await screen.findByRole("alertdialog");

    fireEvent.click(within(dialog).getByRole("button", { name: strings.errors.retry }));

    await screen.findByText(strings.login.errors.rateLimited);
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
    expect(screen.getByRole("alert").className).toBe("notice");
  });

  it("un login tardío después del timeout no abre sesión ni limpia la caché", async () => {
    let resolve!: () => void;
    const late = new Promise<void>((done) => {
      resolve = done;
    });
    post.mockRejectedValueOnce(new TypeError("Sin red")).mockImplementationOnce(async () => {
      await late;
      return {
        data: { access_token: "tardío", token_type: "Bearer", expires_in: 900 },
        response: new Response(),
      };
    });
    const clear = vi.spyOn(queryClient, "clear");
    fillAndSubmit("usuario@example.com", "prueba");
    const dialog = await screen.findByRole("alertdialog");
    vi.useFakeTimers();
    try {
      fireEvent.click(within(dialog).getByText(strings.errors.retry));
      await act(async () => {
        await vi.advanceTimersByTimeAsync(20_000);
      });
      fireEvent.click(within(dialog).getByText(strings.errors.close));
      await act(async () => {
        resolve();
        await late;
      });
      expect(getSession().status).toBe("anonymous");
      expect(clear).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });

  it("un error desconocido también abre el diálogo", async () => {
    post.mockRejectedValueOnce(new RangeError("inesperado"));

    fillAndSubmit("usuario@example.com", "contraseña-de-prueba-1");

    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText(strings.errors.unknown)).toBeTruthy();
  });

  it("un 422 es de datos mal escritos: se queda en rojo en la pantalla, sin diálogo", async () => {
    post.mockResolvedValueOnce({
      error: { ...problem, status: 422, code: "validation-error" },
      response: new Response(null, { status: 422 }),
    });

    fillAndSubmit("usuario@example.com", "x");

    await screen.findByText(strings.login.errors.invalid);
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("deshabilita el botón mientras el login está en curso", () => {
    post.mockReturnValueOnce(new Promise<never>(() => undefined));

    fillAndSubmit("usuario@example.com", "contraseña-de-prueba-1");

    const button = screen.getByRole("button", { name: strings.login.submitting });
    expect(button).toHaveProperty("disabled", true);
  });

  it("no ofrece registro ni enlaces (CA-50)", () => {
    expect(screen.queryByRole("link")).toBeNull();
    expect(screen.queryByText(/registr|crear cuenta/i)).toBeNull();
  });

  it("permite ver y ocultar la contraseña sin enviarla ni perder el valor", () => {
    const password = screen.getByLabelText(strings.login.passwordLabel);
    fireEvent.change(password, { target: { value: "ejemplo" } });
    expect(password).toHaveProperty("type", "password");
    fireEvent.click(screen.getByRole("button", { name: strings.login.showPassword }));
    expect(password).toHaveProperty("type", "text");
    fireEvent.click(screen.getByRole("button", { name: strings.login.hidePassword }));
    expect(password).toHaveProperty("type", "password");
    expect(password).toHaveProperty("value", "ejemplo");
    expect(post).not.toHaveBeenCalled();
  });

  it("usa las etiquetas y los autocomplete de login", () => {
    expect(screen.getByLabelText(strings.login.emailLabel).getAttribute("autocomplete")).toBe(
      "username",
    );
    expect(screen.getByLabelText(strings.login.passwordLabel).getAttribute("autocomplete")).toBe(
      "current-password",
    );
  });

  it("si no hubo respuesta al arrancar, muestra el formulario con el aviso de conexión y Reintentar", () => {
    act(() => {
      setSession({ status: "unavailable" });
    });

    expect(
      screen.getByText(strings.session.unavailableLogin).closest('[role="alert"]'),
    ).toBeTruthy();
    expect(screen.getByRole("button", { name: strings.session.retry })).toBeTruthy();
    expect(screen.getByLabelText(strings.login.emailLabel)).toBeTruthy();
    expect(screen.getByLabelText(strings.login.passwordLabel)).toBeTruthy();
  });

  it("Reintentar muestra Reintentando… mientras corre y lo escrito se conserva", async () => {
    act(() => {
      setSession({ status: "unavailable" });
    });
    fireEvent.change(screen.getByLabelText(strings.login.emailLabel), {
      target: { value: "usuario@example.com" },
    });
    fireEvent.change(screen.getByLabelText(strings.login.passwordLabel), {
      target: { value: "contraseña-de-prueba-1" },
    });
    let finish!: (ok: boolean) => void;
    refresh.mockReturnValueOnce(
      new Promise<boolean>((resolve) => {
        finish = resolve;
      }),
    );

    fireEvent.click(screen.getByRole("button", { name: strings.session.retry }));

    const retrying = screen.getByRole("button", { name: strings.errors.retrying });
    expect(retrying.getAttribute("aria-disabled")).toBe("true");
    expect(retrying.hasAttribute("disabled")).toBe(false);
    act(() => {
      finish(false);
    });
    await waitFor(() => {
      expect(
        screen.getByRole("button", { name: strings.session.retry }).getAttribute("aria-disabled"),
      ).toBe("false");
    });
    expect(screen.getByLabelText(strings.login.emailLabel)).toHaveProperty(
      "value",
      "usuario@example.com",
    );
    expect(screen.getByLabelText(strings.login.passwordLabel)).toHaveProperty(
      "value",
      "contraseña-de-prueba-1",
    );
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("Reintentar conserva el foco mientras corre y un segundo clic no vuelve a pedir el refresh", async () => {
    act(() => {
      setSession({ status: "unavailable" });
    });
    let finish!: (ok: boolean) => void;
    refresh.mockReturnValueOnce(
      new Promise<boolean>((resolve) => {
        finish = resolve;
      }),
    );
    const retry = screen.getByRole("button", { name: strings.session.retry });
    retry.focus();

    fireEvent.click(retry);
    fireEvent.click(retry);

    expect(refresh).toHaveBeenCalledTimes(1);
    expect(retry.hasAttribute("disabled")).toBe(false);
    expect(retry.getAttribute("aria-disabled")).toBe("true");
    expect(document.activeElement).toBe(retry);
    act(() => {
      finish(false);
    });
    await waitFor(() => {
      expect(retry.getAttribute("aria-disabled")).toBe("false");
    });
    expect(document.activeElement).toBe(retry);
  });

  it("un 429 al entrar también quita el aviso de conexión: el servidor ya contestó", async () => {
    act(() => {
      setSession({ status: "unavailable" });
    });
    post.mockResolvedValueOnce({
      error: { ...problem, status: 429, code: "rate-limited" },
      response: new Response(null, { status: 429 }),
    });

    fillAndSubmit("usuario@example.com", "mal");

    await screen.findByText(strings.login.errors.rateLimited);
    expect(screen.queryByText(strings.session.unavailableLogin)).toBeNull();
  });

  it("un 401 al entrar quita el aviso de conexión: el servidor ya contestó", async () => {
    act(() => {
      setSession({ status: "unavailable" });
    });
    post.mockResolvedValueOnce({ error: problem, response: new Response(null, { status: 401 }) });

    fillAndSubmit("usuario@example.com", "mal");

    await screen.findByText(strings.login.errors.invalid);
    expect(screen.queryByText(strings.session.unavailableLogin)).toBeNull();
  });
});
