import { QueryClientProvider } from "@tanstack/react-query";
import { useEffect } from "react";
import { createBrowserRouter } from "react-router";
import { RouterProvider } from "react-router/dom";
import { refreshAccessToken } from "../api/client";
import { queryClient } from "../state/queryClient";
import { appRoutes } from "./router";

// El errorElement solo existe con un data router (createBrowserRouter), no con <BrowserRouter><Routes>.
const router = createBrowserRouter(appRoutes);

export function App() {
  // El access token vive solo en memoria: al cargar la SPA se pide uno nuevo con la cookie de refresh.
  useEffect(() => {
    void refreshAccessToken();
  }, []);

  return (
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  );
}
