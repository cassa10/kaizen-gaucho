import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryRouter, Link, Outlet, RouterProvider } from "react-router";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import { strings } from "../../shared/lib/i18n";
import { ReviewReturn } from "./ReviewReturn";

vi.mock("@atlaskit/pragmatic-drag-and-drop-live-region", () => ({ announce: vi.fn() }));

const ORIGIN = { step: "paused_reviewed", week: "2026-12-14" };

const backLink = () => screen.queryByRole("link", { name: strings.review.back });

/** Como el marco de la app: el botón vive fuera de las pantallas. */
function renderAt(entry: string | { pathname: string; key: string } = "/revision") {
  const router = createMemoryRouter(
    [
      {
        element: (
          <>
            <ReviewReturn />
            <Outlet />
          </>
        ),
        children: [
          {
            path: "/revision",
            element: (
              <Link to="/proyectos" state={{ reviewReturn: ORIGIN }}>
                Salir
              </Link>
            ),
          },
          {
            path: "/proyectos",
            element: (
              <>
                <Link to="/proyectos/1">Detalle</Link>
                <Link to="/proyectos" state={{ reviewReturn: null }}>
                  Menú
                </Link>
              </>
            ),
          },
          { path: "/proyectos/1", element: <Link to="/proyectos">Lista</Link> },
        ],
      },
    ],
    { initialEntries: [entry] },
  );
  render(<RouterProvider router={router} />);
  return router;
}

const follow = (name: string) => {
  fireEvent.click(screen.getByRole("link", { name }));
};
const goBack = (router: ReturnType<typeof renderAt>) => act(() => router.navigate(-1));
const dismiss = () => {
  fireEvent.click(screen.getByRole("button", { name: strings.review.dismissBack }));
};

describe("ReviewReturn", () => {
  beforeEach(() => {
    sessionStorage.clear();
  });
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("aparece al salir de la revisión, sigue en el detalle y devuelve el paso y la semana", () => {
    const router = renderAt();
    expect(backLink()).toBeNull();
    follow("Salir");
    follow("Detalle");
    follow("Lista");
    follow(strings.review.back);
    expect(router.state.location.pathname).toBe("/revision");
    expect(router.state.location.state).toEqual({ reviewReturn: ORIGIN });
    expect(backLink()).toBeNull();
  });

  it("no aparece si se entró por otro camino, ni después de usar el menú", () => {
    renderAt("/proyectos");
    follow("Detalle");
    expect(backLink()).toBeNull();
    cleanup();

    renderAt();
    follow("Salir");
    expect(backLink()).toBeTruthy();
    follow("Menú");
    expect(backLink()).toBeNull();
    follow("Detalle");
    expect(backLink()).toBeNull();
  });

  it("sigue al recargar un detalle", () => {
    const router = renderAt();
    follow("Salir");
    follow("Detalle");
    const { pathname, key } = router.state.location;
    cleanup();
    renderAt({ pathname, key });
    expect(backLink()).toBeTruthy();
  });

  it("la «x» lo saca de todo el recorrido, también con Atrás y al recargar, hasta volver a salir de la revisión", async () => {
    const router = renderAt();
    follow("Salir");
    follow("Detalle");
    dismiss();
    expect(backLink()).toBeNull();
    expect(document.activeElement?.className).toBe("review-return");
    expect(announce).toHaveBeenCalledWith(strings.review.backDismissed);

    await goBack(router);
    expect(backLink()).toBeNull();
    const { pathname, key } = router.state.location;
    await goBack(router);
    follow("Salir");
    expect(backLink()).toBeTruthy();
    cleanup();

    renderAt({ pathname, key });
    expect(backLink()).toBeNull();
  });

  it("sin almacenamiento disponible anda igual", () => {
    const blocked = () => {
      throw new DOMException("bloqueado", "SecurityError");
    };
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(blocked);
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(blocked);
    renderAt();
    follow("Salir");
    follow("Detalle");
    expect(backLink()).toBeTruthy();
    dismiss();
    expect(backLink()).toBeNull();
  });
});
