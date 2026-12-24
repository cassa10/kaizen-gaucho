import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router";
import { refreshAccessToken } from "../api/client";
import { strings } from "../shared/lib/i18n";
import { getSession, setSession } from "../state/session";
import { PublicOnly, RequireAuth } from "./guards";
import { findStatusWith } from "../test/status";

// El botón de reintento solo tiene que pedir un refresh: el cliente se mockea.
vi.mock("../api/client", () => ({ refreshAccessToken: vi.fn() }));

const refresh = vi.mocked(refreshAccessToken);

function renderAt(entry: string | { pathname: string; state: unknown }) {
  return render(
    <MemoryRouter initialEntries={[entry]}>
      <Routes>
        <Route element={<PublicOnly />}>
          <Route path="/login" element={<p>pantalla de acceso</p>} />
        </Route>
        <Route element={<RequireAuth />}>
          <Route path="/" element={<p>zona privada</p>} />
          <Route path="/tareas" element={<p>tareas</p>} />
        </Route>
      </Routes>
    </MemoryRouter>,
  );
}

describe("guards de sesión", () => {
  beforeEach(() => {
    refresh.mockClear();
    setSession({ status: "loading" });
  });

  it("en una ruta privada, si la sesión no se cargó al arrancar, muestra la pantalla de reintento", () => {
    setSession({ status: "unavailable" });

    renderAt("/");

    expect(screen.queryByText("zona privada")).toBeNull();
    expect(screen.getByRole("heading", { name: strings.session.unavailableTitle })).toBeTruthy();
    expect(screen.getByText(strings.session.unavailableBody)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: strings.session.retry }));
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("en /login, si la sesión no se cargó al arrancar, deja pasar al formulario (el aviso va ahí)", () => {
    setSession({ status: "unavailable" });

    renderAt("/login");

    expect(screen.getByText("pantalla de acceso")).toBeTruthy();
    expect(refresh).not.toHaveBeenCalled();
  });

  it("mientras reintenta, la pantalla no se desmonta y el botón dice Reintentando…", () => {
    setSession({ status: "unavailable" });
    refresh.mockReturnValueOnce(new Promise<boolean>(() => undefined));
    renderAt("/");
    const heading = screen.getByRole("heading", { name: strings.session.unavailableTitle });

    fireEvent.click(screen.getByRole("button", { name: strings.session.retry }));

    const retrying = screen.getByRole("button", { name: strings.errors.retrying });
    expect(retrying.getAttribute("aria-disabled")).toBe("true");
    expect(retrying.hasAttribute("disabled")).toBe(false);
    expect(screen.getByRole("heading", { name: strings.session.unavailableTitle })).toBe(heading);
    expect(getSession().status).toBe("unavailable");
  });

  it("mientras reintenta, el botón conserva el foco y un segundo clic no vuelve a pedir el refresh", () => {
    setSession({ status: "unavailable" });
    refresh.mockReturnValueOnce(new Promise<boolean>(() => undefined));
    renderAt("/");
    const retry = screen.getByRole("button", { name: strings.session.retry });
    retry.focus();

    fireEvent.click(retry);
    fireEvent.click(retry);

    expect(refresh).toHaveBeenCalledTimes(1);
    expect(document.activeElement).toBe(retry);
  });

  it("si el reintento vuelve a fallar, el foco queda en Reintentar", async () => {
    setSession({ status: "unavailable" });
    refresh.mockResolvedValueOnce(false);
    renderAt("/");
    const retry = screen.getByRole("button", { name: strings.session.retry });
    retry.focus();

    fireEvent.click(retry);
    await waitFor(() => {
      expect(retry.textContent).toBe(strings.session.retry);
    });

    expect(document.activeElement).toBe(retry);
  });

  it("si el reintento recupera la sesión, la ruta privada se muestra", async () => {
    setSession({ status: "unavailable" });
    refresh.mockImplementationOnce(() => {
      act(() => {
        setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
      });
      return Promise.resolve(true);
    });
    renderAt("/");

    fireEvent.click(screen.getByRole("button", { name: strings.session.retry }));

    expect(await screen.findByText("zona privada")).toBeTruthy();
  });

  it.each(["//evil.example/tareas", "/\\evil.example", "/\t/evil.example"])(
    "con sesión, no redirige a %j, que es otro origen",
    (from) => {
      setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });

      renderAt({ pathname: "/login", state: { from } });

      expect(screen.getByText("zona privada")).toBeTruthy();
    },
  );

  it("con sesión, un from que no parsea como URL cae en la home sin romper el render", () => {
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });

    renderAt({ pathname: "/login", state: { from: "//[" } });

    expect(screen.getByText("zona privada")).toBeTruthy();
  });

  it("con sesión, /login vuelve a la ruta interna que se había pedido", () => {
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });

    renderAt({ pathname: "/login", state: { from: "/tareas" } });

    expect(screen.getByText("tareas")).toBeTruthy();
  });

  it("sin sesión, una ruta privada manda a /login", () => {
    setSession({ status: "anonymous" });

    renderAt("/");

    expect(screen.getByText("pantalla de acceso")).toBeTruthy();
    expect(screen.queryByText("zona privada")).toBeNull();
  });

  it("mientras se renueva la sesión muestra la marca de arranque", async () => {
    const { container } = renderAt("/");

    expect(await findStatusWith(strings.session.loading)).toBeTruthy();
    expect(container.querySelector("main.boot .brand-mark")).not.toBeNull();
    expect(screen.queryByText("zona privada")).toBeNull();
  });

  it("en /login, mientras se renueva la sesión muestra la misma marca de arranque", async () => {
    const { container } = renderAt("/login");

    expect(await findStatusWith(strings.session.loading)).toBeTruthy();
    expect(container.querySelector("main.boot .brand-mark")).not.toBeNull();
    expect(screen.queryByText("pantalla de acceso")).toBeNull();
  });

  it("después de entrar vuelve a la ruta que se había pedido", () => {
    setSession({ status: "anonymous" });
    renderAt("/tareas");
    expect(screen.getByText("pantalla de acceso")).toBeTruthy();

    act(() => {
      setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
    });

    expect(screen.getByText("tareas")).toBeTruthy();
  });

  it("con sesión, /login manda a la home", () => {
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });

    renderAt("/login");

    expect(screen.getByText("zona privada")).toBeTruthy();
  });
});
