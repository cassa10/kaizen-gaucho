import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import { useSession } from "../../state/session";

/** Usuario autenticado. El saludo y el Inbox (zona horaria de la cuenta) comparten la clave ["me"]. */
export function useMe() {
  const session = useSession();
  return useQuery({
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
