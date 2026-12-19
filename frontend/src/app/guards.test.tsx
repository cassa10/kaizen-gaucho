import { act, fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router";
import { refreshAccessToken } from "../api/client";
import { strings } from "../shared/lib/i18n";
import { setSession } from "../state/session";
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

  it.each(["/", "/login"])(
    "en %s, si la sesión no se cargó al arrancar, ofrece reintentar",
    (path) => {
      setSession({ status: "unavailable" });

      renderAt(path);

      expect(screen.queryByText("pantalla de acceso")).toBeNull();
      expect(screen.queryByText("zona privada")).toBeNull();
      expect(screen.getByRole("alert").textContent).toBe(strings.session.unavailable);
      fireEvent.click(screen.getByRole("button", { name: strings.session.retry }));
      expect(refresh).toHaveBeenCalledTimes(1);
    },
  );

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

  it("mientras se renueva la sesión muestra un estado neutro", async () => {
    renderAt("/");

    expect(await findStatusWith(strings.session.loading)).toBeTruthy();
    expect(screen.queryByText("zona privada")).toBeNull();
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
