import { QueryClient } from "@tanstack/react-query";

// Una caché por pestaña. El cliente HTTP la limpia al perder la sesión: sin eso, el usuario siguiente la vería un instante.
// Las mutaciones corren aunque no haya red (por defecto TanStack las pausa): el pedido falla y el diálogo de error lo cuenta; pausada, la pantalla quedaba bloqueada en "Guardando…".
export const queryClient = new QueryClient({
  defaultOptions: { mutations: { networkMode: "always" } },
});
