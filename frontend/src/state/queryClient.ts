import { QueryClient } from "@tanstack/react-query";

// Una caché por pestaña. El cliente HTTP la limpia al perder la sesión: sin eso, el usuario siguiente la vería un instante.
export const queryClient = new QueryClient();
