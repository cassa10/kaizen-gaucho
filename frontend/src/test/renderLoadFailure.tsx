import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import type { ReactElement } from "react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { ErrorView } from "../app/ErrorView";
import { ErrorDialogProvider } from "../shared/ui/ErrorDialog";
import { throwOnLoadFailure } from "../state/queryClient";

/** Monta una pantalla como la app: con la regla de carga de queryClient y ErrorView de errorElement. React y el router escriben en consola el error que atrapan: quien llama lo silencia. */
export function renderLoadFailure(
  screen: ReactElement,
  { path = "/", url = path }: { path?: string; url?: string } = {},
) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, retryDelay: 0, throwOnError: throwOnLoadFailure } },
  });
  const router = createMemoryRouter([{ path, element: screen, errorElement: <ErrorView /> }], {
    initialEntries: [url],
  });
  render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <RouterProvider router={router} />
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  return queryClient;
}
