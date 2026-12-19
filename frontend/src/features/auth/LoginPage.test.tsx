import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { getSession, setSession, startSession } from "../../state/session";
import { LoginPage } from "./LoginPage";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({ api: { POST: vi.fn() } }));
// startSession se espía (sigue andando igual) para saber en qué orden se llamó respecto de queryClient.clear.
vi.mock("../../state/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../state/session")>();
  return { ...actual, startSession: vi.fn(actual.startSession) };
});

const post = vi.mocked(api.POST);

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
    setSession({ status: "anonymous" });
    queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={queryClient}>
        <LoginPage />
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
    expect(screen.getByRole("status").textContent).toBe(strings.session.expired);
    expect(screen.getByRole("status").className).toBe("notice");

    act(() => {
      setSession({ status: "anonymous" });
    });
    expect(screen.queryByText(strings.session.expired)).toBeNull();
  });

  it("sin conexión muestra el aviso de reintento", async () => {
    post.mockRejectedValueOnce(new TypeError("Failed to fetch"));

    fillAndSubmit("usuario@example.com", "contraseña-de-prueba-1");

    await screen.findByText(strings.login.errors.unavailable);
    expect(screen.getByRole("alert")).toHaveProperty(
      "textContent",
      strings.login.errors.unavailable,
    );
    // Sin servicio es una advertencia amarilla: no dice que los datos estén mal.
    expect(screen.getByRole("alert").className).toBe("notice");
    expect(screen.getByLabelText(strings.login.emailLabel).getAttribute("aria-invalid")).toBe(
      "false",
    );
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
});
