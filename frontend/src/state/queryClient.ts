import { QueryClient } from "@tanstack/react-query";
import { classifyError } from "../shared/lib/classifyError";

/** Solo mira el dato en caché: pedir eso y no un Query completo deja que cada consulta (con su tipo de dato) la use como throwOnError. */
interface QueryWithData {
  state: { data: unknown };
}

/**
 * Una carga que falla sin datos en caché sube al errorElement (ErrorView): una pantalla nunca queda en blanco ni en un esqueleto eterno.
 * Salvedades: el 401 lo resuelve el flujo de sesión (renueva o manda a /login), y con datos en caché un refetch de fondo que falla deja la vista como está.
 * Va en los defaults y no por consulta: una pantalla nueva no se olvida de cubrirlo. Lo que no es la pantalla (el marco, etiquetas, pistas) lo evita con OPTIONAL (state/optionalQuery.ts).
 */
export function throwOnLoadFailure(error: Error, query: QueryWithData): boolean {
  return query.state.data === undefined && classifyError(error).kind !== "unauthorized";
}

/** Para las consultas cuyo 404 es parte de la pantalla (un proyecto que ya no existe, un plan sin guardar): ese error lo maneja la pantalla, el resto sube. */
export function throwUnlessNotFound(error: Error, query: QueryWithData): boolean {
  return classifyError(error).kind !== "not-found" && throwOnLoadFailure(error, query);
}

/** Solo lo que puede salir distinto al repetir (5xx, red, desconocido), hasta dos reintentos: un 4xx falla igual y repetirlo solo demora el aviso. */
export function retryLoad(failureCount: number, error: Error): boolean {
  return failureCount < 2 && classifyError(error).retryable;
}

// Una caché por pestaña. El cliente HTTP la limpia al perder la sesión: sin eso, el usuario siguiente la vería un instante.
// Las mutaciones corren aunque no haya red (por defecto TanStack las pausa): el pedido falla y el diálogo de error lo cuenta; pausada, la pantalla quedaba bloqueada en "Guardando…".
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: { throwOnError: throwOnLoadFailure, retry: retryLoad },
    mutations: { networkMode: "always" },
  },
});
