import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryRouter, Outlet, RouterProvider } from "react-router";
import { HttpError } from "../features/inbox/queries";
import { strings } from "../shared/lib/i18n";
import { OPTIONAL } from "../state/optionalQuery";
import { throwOnLoadFailure } from "../state/queryClient";
import { ErrorView } from "./ErrorView";

let crash = true;
function Page() {
  if (crash) throw new Error("se rompió el render");
  return <p>la vista anda</p>;
}

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false, throwOnError: throwOnLoadFailure } },
});

/** Lee la lista de la caché como una pantalla: si trae datos rotos, el render se rompe. */
let serverList: () => unknown = () => ["uno"];
function ListPage() {
  const list = useQuery({
    queryKey: ["lista"],
    queryFn: () => Promise.resolve(serverList()),
  });
  if (list.isPending) return <p>cargando</p>;
  return (
    <ul>
      {(list.data as string[]).map((item) => (
        <li key={item}>{item}</li>
      ))}
    </ul>
  );
}

/** Una consulta del marco, que sigue montado y activa mientras la pantalla se cae. */
let shellCalls = 0;
/** El marco también puede leer la lista de la pantalla (como el conteo del Inbox): la consulta es la misma. */
let shellReadsList = false;
function ShellList() {
  useQuery({
    ...OPTIONAL,
    queryKey: ["lista"],
    queryFn: () => Promise.resolve(serverList()),
  });
  return null;
}
function Shell() {
  const shell = useQuery({
    ...OPTIONAL,
    queryKey: ["marco"],
    queryFn: () => {
      shellCalls += 1;
      return Promise.resolve(`conteo ${String(shellCalls)}`);
    },
  });
  return (
    <nav>
      marco de la app {shell.data}
      {shellReadsList && <ShellList />}
    </nav>
  );
}

function renderAt(path: string) {
  const router = createMemoryRouter(
    [
      {
        element: (
          <>
            <Shell />
            <Outlet />
          </>
        ),
        children: [
          {
            errorElement: <ErrorView />,
            children: [
              { path: "/", element: <p>inicio</p> },
              { path: "/rota", element: <Page /> },
              { path: "/lista", element: <ListPage /> },
            ],
          },
        ],
      },
    ],
    { initialEntries: [path] },
  );
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return router;
}

describe("ErrorView", () => {
  beforeEach(() => {
    crash = true;
    shellCalls = 0;
    shellReadsList = false;
    serverList = () => ["uno"];
    queryClient.clear();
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
    expect(screen.getByText(/marco de la app/)).toBeTruthy();
    expect(screen.queryByText("la vista anda")).toBeNull();
  });

  it("Reintentar vuelve a montar la vista sin recargar la página", async () => {
    renderAt("/rota");
    crash = false;

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByText("la vista anda")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("Reintentar con la vista todavía rota vuelve a mostrar el error", async () => {
    renderAt("/rota");
    await screen.findByText("conteo 1", { exact: false });

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(shellCalls).toBe(2);
    });
    expect(screen.getByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
  });

  it("Reintentar no vacía las consultas del marco: el menú conserva lo que muestra", async () => {
    renderAt("/rota");
    await screen.findByText("conteo 1", { exact: false });
    crash = false;

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    // Sin esperar nada: un reseteo total las vaciaría en este mismo turno.
    expect(queryClient.getQueryData(["marco"])).toBe("conteo 1");
    expect(screen.getByText("marco de la app conteo 1")).toBeTruthy();
    expect(await screen.findByText("la vista anda")).toBeTruthy();
    // Se vuelve a pedir, pero el dato nuevo reemplaza al viejo sin pasar por vacío.
    expect(await screen.findByText("marco de la app conteo 2")).toBeTruthy();
  });

  it("un 429 no es una falla de la pantalla: ErrorView muestra el aviso de esperar", async () => {
    serverList = () => {
      throw new HttpError(429);
    };
    renderAt("/lista");

    expect(await screen.findByText(strings.errors.rateLimited)).toBeTruthy();
    expect(screen.queryByText(strings.errors.view.body)).toBeNull();
    expect(screen.getByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
  });

  it("si los datos de la caché rompen el render, Reintentar los descarta y vuelve a pedirlos", async () => {
    // El servidor mandó algo que la pantalla no espera: el render se rompe con lo que quedó en caché.
    serverList = () => ({ count: 1 });
    renderAt("/lista");
    await screen.findByRole("heading", { name: strings.errors.view.title });
    serverList = () => ["uno"];

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByText("uno")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("si el dato roto lo comparte el marco, que sigue montado, Reintentar lo reemplaza igual", async () => {
    shellReadsList = true;
    serverList = () => ({ count: 1 });
    renderAt("/lista");
    await screen.findByRole("heading", { name: strings.errors.view.title });
    serverList = () => ["uno"];

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByText("uno")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("una carga que falló con un 5xx llega acá, y Reintentar la vuelve a pedir", async () => {
    let calls = 0;
    serverList = () => {
      calls += 1;
      if (calls === 1) throw new HttpError(503);
      return ["uno"];
    };
    renderAt("/lista");

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
    expect(screen.getByText(/marco de la app/)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByText("uno")).toBeTruthy();
    expect(calls).toBe(2);
  });

  it("Volver al inicio también descarta la caché rota", async () => {
    serverList = () => ({ count: 1 });
    const router = renderAt("/lista");
    await screen.findByRole("heading", { name: strings.errors.view.title });
    expect(queryClient.getQueryData(["lista"])).toBeDefined();

    fireEvent.click(screen.getByRole("link", { name: strings.errors.view.home }));

    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/");
    });
    expect(queryClient.getQueryData(["lista"])).toBeUndefined();
  });

  it("Volver al inicio lleva a la home", async () => {
    const router = renderAt("/rota");

    fireEvent.click(screen.getByRole("link", { name: strings.errors.view.home }));

    expect(await screen.findByText("inicio")).toBeTruthy();
    expect(router.state.location.pathname).toBe("/");
  });
});
