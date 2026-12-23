import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import { read } from "../../state/read";
import { useSession } from "../../state/session";
import { HttpError } from "../inbox/queries";
import type { OptionalQuery } from "../../state/optionalQuery";

/** Usuario autenticado. El saludo y el Inbox (zona horaria de la cuenta) comparten la clave ["me"]. El saludo del marco y quien solo formatea fechas la piden con OPTIONAL. */
export function useMe(options: OptionalQuery = {}) {
  const session = useSession();
  return useQuery({
    ...options,
    queryKey: ["me"],
    // La zona se invalida al guardarla en Configuración.
    staleTime: 30_000,
    // Sin sesión no se pide nada: al salir, la caché se limpia y esta consulta no vuelve a correr.
    enabled: session.status === "authenticated",
    queryFn: read(async (signal) => {
      const { data, response } = await api.GET("/me", { signal });
      if (!data) throw new HttpError(response.status);
      return data;
    }),
  });
}
