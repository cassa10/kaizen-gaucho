import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryRouter, Outlet, RouterProvider } from "react-router";
import { strings } from "../shared/lib/i18n";
import { ErrorView } from "./ErrorView";

let crash = true;
function Page() {
  if (crash) throw new Error("se rompió el render");
  return <p>la vista anda</p>;
}

function renderAt(path: string) {
  const router = createMemoryRouter(
    [
      {
        element: (
          <>
            <nav>marco de la app</nav>
            <Outlet />
          </>
        ),
        children: [
          {
            errorElement: <ErrorView />,
            children: [
              { path: "/", element: <p>inicio</p> },
              { path: "/rota", element: <Page /> },
            ],
          },
        ],
      },
    ],
    { initialEntries: [path] },
  );
  render(<RouterProvider router={router} />);
  return router;
}

describe("ErrorView", () => {
  beforeEach(() => {
    crash = true;
    // React y el router escriben en consola el error que atrapan: se silencia para no ensuciar la salida.
    vi.spyOn(console, "error").mockImplementation(() => undefined);
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("si la vista se rompe al renderizar muestra el error y deja el marco de la app", () => {
    renderAt("/rota");

    expect(screen.getByRole("alert")).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1, name: strings.errors.view.title })).toBeTruthy();
    expect(screen.getByText(strings.errors.view.body)).toBeTruthy();
    expect(screen.getByText("marco de la app")).toBeTruthy();
    expect(screen.queryByText("la vista anda")).toBeNull();
  });

  it("Reintentar vuelve a montar la vista sin recargar la página", () => {
    renderAt("/rota");
    crash = false;

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(screen.getByText("la vista anda")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("Reintentar con la vista todavía rota vuelve a mostrar el error", () => {
    renderAt("/rota");

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(screen.getByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
  });

  it("Volver al inicio lleva a la home", () => {
    const router = renderAt("/rota");

    fireEvent.click(screen.getByRole("link", { name: strings.errors.view.home }));

    expect(router.state.location.pathname).toBe("/");
    expect(screen.getByText("inicio")).toBeTruthy();
  });
});
