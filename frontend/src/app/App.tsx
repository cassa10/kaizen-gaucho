import { QueryClientProvider } from "@tanstack/react-query";
import { useEffect } from "react";
import { BrowserRouter } from "react-router";
import { refreshAccessToken } from "../api/client";
import { queryClient } from "../state/queryClient";
import { AppRoutes } from "./router";

export function App() {
  // El access token vive solo en memoria: al cargar la SPA se pide uno nuevo con la cookie de refresh.
  useEffect(() => {
    void refreshAccessToken();
  }, []);

  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <AppRoutes />
      </BrowserRouter>
    </QueryClientProvider>
  );
}
