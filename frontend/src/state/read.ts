import { policy } from "../api/requestPolicy";

// TanStack comparte la señal entre los intentos de una carga. Otra carga de la
// misma clave recibe una señal nueva y por lo tanto su propio plazo.
const deadlines = new WeakMap<AbortSignal, number>();
const failureDeadlines = new WeakMap<Error, number>();

export function read<T>(load: (signal: AbortSignal) => Promise<T>) {
  return async ({ signal }: { signal: AbortSignal }) => {
    // Si la vista se desmonta en el mismo turno (StrictMode), no llegamos a enviar el GET.
    await Promise.resolve();
    signal.throwIfAborted();
    const deadline = deadlines.get(signal) ?? Date.now() + policy.timeoutMs;
    deadlines.set(signal, deadline);
    const remaining = deadline - Date.now();
    if (remaining <= 0) throw new DOMException("Tiempo de espera agotado", "TimeoutError");
    const attempt = AbortSignal.any([signal, AbortSignal.timeout(remaining)]);
    try {
      const result = await load(attempt);
      attempt.throwIfAborted();
      return result;
    } catch (error) {
      attempt.throwIfAborted();
      if (error instanceof Error) failureDeadlines.set(error, deadline);
      throw error;
    }
  };
}

// Al vencer una escritura, la actualización de la caché sigue en segundo plano.
// Esperarla en onSettled bloquearía el formulario otro plazo completo.
export function refreshAfterWrite(error: unknown, refresh: Promise<unknown>) {
  if (error instanceof DOMException && error.name === "TimeoutError") return;
  return refresh;
}

// La espera exponencial también consume el plazo. Al agotarlo no se lanza otro GET.
export function retryDelay(failureCount: number, error: Error) {
  const deadline = failureDeadlines.get(error);
  return Math.min(
    1000 * 2 ** failureCount,
    deadline === undefined ? Infinity : Math.max(0, deadline - Date.now()),
  );
}
