// Vite lee el entorno de desarrollo. En la imagen compilada Caddy completa el HTML al servirlo.
export function requestPolicy(timeout: unknown, retries: unknown) {
  function integer(value: unknown, min: number, max: number, fallback: number) {
    if (typeof value !== "string" || !/^\d+$/.test(value)) return fallback;
    const n = Number(value);
    return n >= min && n <= max ? n : fallback;
  }
  return {
    timeoutMs: integer(timeout, 1000, 120_000, 15_000),
    readRetries: integer(retries, 0, 5, 2),
  };
}

const { timeout, retries } = document.documentElement.dataset;
export const policy = requestPolicy(
  import.meta.env.DEV ? import.meta.env.VITE_KAIZEN_REQUEST_TIMEOUT_MS : timeout,
  import.meta.env.DEV ? import.meta.env.VITE_KAIZEN_READ_RETRIES : retries,
);
