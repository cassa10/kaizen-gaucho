import type { OptionalQuery } from "../../state/optionalQuery";
import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import { useSession } from "../../state/session";

/** Usuario autenticado. El saludo y el Inbox (zona horaria de la cuenta) comparten la clave ["me"]. El saludo del marco y quien solo formatea fechas la piden con OPTIONAL. */
export function useMe(options: OptionalQuery = {}) {
  const session = useSession();
  return useQuery({
    ...options,
    queryKey: ["me"],
    // Sin sesión no se pide nada: al salir, la caché se limpia y esta consulta no vuelve a correr.
    enabled: session.status === "authenticated",
    queryFn: async () => {
      const { data } = await api.GET("/me");
      if (!data) throw new Error("GET /me returned no data");
      return data;
    },
  });
}
