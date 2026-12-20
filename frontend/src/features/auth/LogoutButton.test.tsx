import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { getSession, setSession } from "../../state/session";
import { LogoutButton } from "./LogoutButton";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({ api: { POST: vi.fn() } }));

const post = vi.mocked(api.POST);

function renderLogout(queryClient: QueryClient) {
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={["/"]}>
        <ErrorDialogProvider>
          <Routes>
            <Route path="/login" element={<p>pantalla de acceso</p>} />
            <Route path="/" element={<LogoutButton />} />
          </Routes>
        </ErrorDialogProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("LogoutButton", () => {
  beforeEach(() => {
    post.mockReset();
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
  });

  it("cierra la sesión, limpia la caché y vuelve a /login", async () => {
    post.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    const queryClient = new QueryClient();
    queryClient.setQueryData(["me"], { display_name: "Usuaria de prueba" });
    renderLogout(queryClient);

    fireEvent.click(screen.getByRole("button", { name: strings.session.logout }));

    expect(await screen.findByText("pantalla de acceso")).toHaveProperty(
      "textContent",
      "pantalla de acceso",
    );
    expect(post).toHaveBeenCalledWith("/auth/logout", { body: {} });
    expect(getSession()).toEqual({ status: "anonymous" });
    expect(queryClient.getQueryData(["me"])).toBeUndefined();
  });

  it("al salir no queda en caché ningún dato del usuario anterior", async () => {
    post.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    const queryClient = new QueryClient();
    queryClient.setQueryData(["me"], { display_name: "Usuaria de prueba" });
    queryClient.setQueryData(["inbox-items"], { items: [], count: 0 });
    queryClient.setQueryData(["contexts"], []);
    renderLogout(queryClient);

    fireEvent.click(screen.getByRole("button", { name: strings.session.logout }));

    expect(await screen.findByText("pantalla de acceso")).toBeTruthy();
    expect(queryClient.getQueryData(["me"])).toBeUndefined();
    expect(queryClient.getQueryData(["inbox-items"])).toBeUndefined();
    expect(queryClient.getQueryData(["contexts"])).toBeUndefined();
  });

  it("si el logout falla por red, abre el diálogo de error, conserva la sesión y Reintentar cierra la sesión", async () => {
    post
      .mockRejectedValueOnce(new TypeError("Failed to fetch"))
      .mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
    const queryClient = new QueryClient();
    queryClient.setQueryData(["me"], { display_name: "Usuaria de prueba" });
    renderLogout(queryClient);

    fireEvent.click(screen.getByRole("button", { name: strings.session.logout }));

    const alert = await screen.findByRole("alertdialog");
    expect(within(alert).getByText(strings.session.logoutErrorTitle)).toBeTruthy();
    expect(screen.queryByText("pantalla de acceso")).toBeNull();
    expect(getSession()).toMatchObject({ status: "authenticated" });
    expect(queryClient.getQueryData(["me"])).toBeDefined();

    fireEvent.click(within(alert).getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByText("pantalla de acceso")).toHaveProperty(
      "textContent",
      "pantalla de acceso",
    );
    expect(getSession()).toEqual({ status: "anonymous" });
    expect(queryClient.getQueryData(["me"])).toBeUndefined();
  });

  it.each([
    [400, strings.session.logoutError],
    [429, strings.errors.rateLimited],
  ] as const)(
    "si tras un 500 el reintento devuelve %i, muestra el nuevo error",
    async (status, message) => {
      post
        .mockResolvedValueOnce({ error: undefined, response: new Response(null, { status: 500 }) })
        .mockResolvedValueOnce({ error: undefined, response: new Response(null, { status }) });
      renderLogout(new QueryClient());
      fireEvent.click(screen.getByRole("button", { name: strings.session.logout }));
      const dialog = await screen.findByRole("alertdialog");
      fireEvent.click(within(dialog).getByText(strings.errors.retry));
      expect(await screen.findByText(message)).toBeTruthy();
      expect(screen.queryByRole("alertdialog")).toBeNull();
      expect(getSession().status).toBe("authenticated");
    },
  );

  it("si el servidor responde 5xx, abre el diálogo de error y no cierra la sesión", async () => {
    post.mockResolvedValueOnce({
      error: {
        type: "https://kaicho.jocasforge.com.ar/problems/internal",
        title: "Internal Server Error",
        status: 500,
        code: "internal",
      },
      response: new Response(null, { status: 500 }),
    });
    renderLogout(new QueryClient());

    fireEvent.click(screen.getByRole("button", { name: strings.session.logout }));

    expect(
      within(await screen.findByRole("alertdialog")).getByText(strings.session.logoutErrorTitle),
    ).toBeTruthy();
    expect(screen.queryByText("pantalla de acceso")).toBeNull();
    expect(getSession().status).toBe("authenticated");
  });
});
