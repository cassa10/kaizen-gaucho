import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { useSession } from "../../state/session";

export function Greeting() {
  const session = useSession();
  const me = useQuery({
    queryKey: ["me"],
    // Sin sesión no se pide nada: al salir, la caché se limpia y esta consulta no vuelve a correr.
    enabled: session.status === "authenticated",
    queryFn: async () => {
      const { data } = await api.GET("/me");
      if (!data) throw new Error("GET /me returned no data");
      return data;
    },
  });

  if (me.isPending) return <p role="status">{strings.home.loadingGreeting}</p>;
  if (me.isError) return <p role="status">{strings.home.greetingError}</p>;
  return <p>{strings.home.greeting(me.data.display_name)}</p>;
}
