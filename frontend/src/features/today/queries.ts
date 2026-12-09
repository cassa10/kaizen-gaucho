import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { HttpError } from "../inbox/queries";
import { KANBAN_KEY } from "../kanban/queries";

const TODAY_KEY = ["today"];

/** Para hoy del usuario, con el vencimiento que calcula el servidor (ADR-0011). */
export function useToday() {
  return useQuery({
    queryKey: TODAY_KEY,
    queryFn: async () => {
      const { data, response } = await api.GET("/today");
      if (!data) throw new HttpError(response.status);
      return data;
    },
    // Un 404 no se reintenta: el aviso tiene que llegar sin esperar (como en useProject).
    retry: (failureCount, error) =>
      !(error instanceof HttpError && error.status === 404) && failureCount < 3,
  });
}

/** Marca o quita una acción de Para hoy. La usan el tablero y la pantalla Hoy. */
export function useSetToday() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, today }: { id: string; today: boolean }) => {
      // 204 no trae cuerpo: el éxito se ve por el status, no por data.
      const { error, response } = await api.PATCH("/next-actions/{id}", {
        params: { path: { id } },
        body: { today },
      });
      if (!response.ok) throw new HttpError(response.status, error?.type, error?.code);
    },
    // También tras un error: el tablero y Para hoy se vuelven a pedir para ver el estado real.
    onSettled: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: KANBAN_KEY }),
        queryClient.invalidateQueries({ queryKey: TODAY_KEY }),
      ]),
  });
}
