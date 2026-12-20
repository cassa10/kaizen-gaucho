import { useQueryClient, type Query } from "@tanstack/react-query";
import { useCallback, useState, useSyncExternalStore } from "react";
import { classifyError, type ErrorKind } from "../shared/lib/classifyError";
import { strings } from "../shared/lib/i18n";
import { useOnline } from "../shared/lib/useOnline";
import { Notice } from "../shared/ui/Notice";
import { Spinner } from "../shared/ui/Pending";

// El servidor no contestó (sin red, demora o 5xx). Un 4xx o un 401 es una respuesta: no es una caída.
const NO_ANSWER: readonly ErrorKind[] = ["network", "timeout", "server"];

/** Una consulta que falló al actualizarse y sigue mostrando lo último que trajo. Sin datos en caché la falla sube al errorElement (queryClient.ts). */
function failedWithData(query: Query): boolean {
  return (
    query.state.status === "error" &&
    query.state.data !== undefined &&
    NO_ANSWER.includes(classifyError(query.state.error).kind)
  );
}

/**
 * Aviso amarillo cuando lo que se ve puede estar desactualizado: el navegador sin red (gana si coinciden) o el servidor sin contestar.
 * Al volver la red, TanStack Query vuelve a pedir lo que quedó pausado y lo que ya estaba viejo (refetchOnReconnect); el aviso del servidor se va cuando esas consultas traen datos otra vez.
 */
export function OfflineNotice() {
  const queryClient = useQueryClient();
  const online = useOnline();
  const cache = queryClient.getQueryCache();
  // Solo las activas: las de una pantalla que ya no se ve no se piden de nuevo, así que no podrían salir de este estado.
  const subscribe = useCallback((listener: () => void) => cache.subscribe(listener), [cache]);
  const serverDown = useSyncExternalStore(
    subscribe,
    () => cache.findAll({ type: "active", predicate: failedWithData }).length > 0,
  );
  const [retrying, setRetrying] = useState(false);

  // Solo consultas: refetchQueries no toca las mutaciones, nunca se repite una escritura desde acá.
  function retry() {
    // aria-disabled y no disabled: el botón conserva el foco mientras espera.
    if (retrying) return;
    setRetrying(true);
    void queryClient.refetchQueries({ type: "active" }).finally(() => {
      setRetrying(false);
    });
  }

  const message = !online ? strings.errors.offline : serverDown ? strings.errors.staleData : null;
  return (
    // aria-atomic="false": al cambiar el rótulo del botón se anuncia solo eso, no el aviso entero.
    <div role="status" aria-atomic="false" className="offline-notice">
      {message && (
        <Notice>
          <span>{message}</span>
          <button type="button" aria-disabled={retrying} aria-busy={retrying} onClick={retry}>
            {retrying && <Spinner />}
            {retrying ? strings.errors.retrying : strings.errors.retry}
          </button>
        </Notice>
      )}
    </div>
  );
}
