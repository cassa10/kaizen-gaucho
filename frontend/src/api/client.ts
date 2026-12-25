import createClient from "openapi-fetch";
import { policy } from "./requestPolicy";
import type { paths } from "./generated/schema";
import {
  getGeneration,
  getSession,
  getSessionId,
  setSession,
  startSession,
} from "../state/session";
import { queryClient } from "../state/queryClient";

const AUTH_PATH_PREFIX = "/api/v1/auth/";
// Renovar antes de vencer evita un 401 de ida y vuelta.
const REFRESH_MARGIN_MS = 30_000;
// Un refresh colgado no bloquea la app: vencido el plazo, la llamada falla y la sesión se conserva.
// Tiene que superar el WriteTimeout del servidor (15 s): abortar una rotación ya confirmada parece reuso y, pasada la ventana de 10 s, revoca la familia (ADR-0026).
const REFRESH_TIMEOUT_MS = 20_000;

// Absoluta: openapi-fetch arma un Request y Node no acepta URLs relativas (en tests). Mismo origen en el navegador.
export const api = createClient<paths>({
  baseUrl: `${globalThis.location.origin}/api/v1`,
  fetch: authFetch,
  credentials: "same-origin",
});

// La generación dice de qué sesión es el refresh: tras logout o login, uno en vuelo no sirve.
let inFlightRefresh: { generation: number; promise: Promise<boolean> } | null = null;

/** Un solo refresh en vuelo por pestaña y sesión. Entre pestañas, navigator.locks lo serializa. */
export function refreshAccessToken(): Promise<boolean> {
  const generation = getGeneration();
  if (inFlightRefresh?.generation === generation) return inFlightRefresh.promise;
  const promise = withRefreshLock(() => refreshOnce(generation))
    .catch(() => {
      // Un fallo inesperado no puede dejar la sesión en loading para siempre.
      if (getSession().status === "loading") setSession({ status: "unavailable" });
      return false;
    })
    .finally(() => {
      // Solo libera su propio refresh: uno de otra generación pudo tomar el lugar.
      if (inFlightRefresh?.generation === generation) inFlightRefresh = null;
    });
  inFlightRefresh = { generation, promise };
  return promise;
}

// async: un throw síncrono de navigator.locks también termina como rechazo.
async function withRefreshLock(task: () => Promise<boolean>): Promise<boolean> {
  // Sin navigator.locks (jsdom) corre sin lock entre pestañas.
  const locks = (navigator as Partial<Navigator>).locks;
  return locks ? locks.request("kaizen-refresh", task) : task();
}

async function refreshOnce(generation: number): Promise<boolean> {
  const result = await api
    .POST("/auth/refresh", { body: {}, signal: AbortSignal.timeout(REFRESH_TIMEOUT_MS) })
    .catch(() => null);
  // Hubo logout o login mientras esperábamos el lock o la respuesta: este resultado no toca la sesión.
  if (generation !== getGeneration()) return false;
  if (result?.data) {
    startSession(result.data.access_token, result.data.expires_in, "refresh");
    return true;
  }
  if (result?.response.status === 401) {
    // Con sesión abierta, un 401 al renovar significa que venció: /login lo avisa. Al arrancar no había sesión y no hay nada que avisar.
    const before = getSession();
    const expired =
      before.status === "authenticated" ||
      (before.status === "anonymous" && before.expired === true);
    setSession(expired ? { status: "anonymous", expired: true } : { status: "anonymous" });
    // La caché es del usuario que se fue: el siguiente que entre no debe verla.
    queryClient.clear();
  } else if (getSession().status === "loading") {
    // Solo un 401 cierra la sesión. Red, 5xx o 429 al arrancar: pantalla de reintento.
    setSession({ status: "unavailable" });
  }
  return false;
}

/** Agrega el Bearer, renueva si está por vencer y reintenta una vez ante un 401. */
export async function authFetch(request: Request): Promise<Response> {
  const path = new URL(request.url).pathname;
  // La rotación tiene su propio plazo y puede servir a más de un pedido.
  if (path === AUTH_PATH_PREFIX + "refresh") return fetch(request);
  const signal = AbortSignal.any([request.signal, AbortSignal.timeout(policy.timeoutMs)]);
  signal.throwIfAborted();
  const timed = new Request(request, { signal });
  // Una renovación compartida puede seguir en curso. Este pedido deja de esperarla
  // y no puede salir después del vencimiento, ni siquiera tras un 401.
  return new Promise<Response>((resolve, reject) => {
    const abort = () => {
      reject(
        signal.reason instanceof DOMException || signal.reason instanceof Error
          ? signal.reason
          : new DOMException("Cancelado", "AbortError"),
      );
    };
    signal.addEventListener("abort", abort, { once: true });
    send(timed, path)
      .then(resolve, reject)
      .finally(() => {
        signal.removeEventListener("abort", abort);
      });
  });
}

async function send(request: Request, path: string): Promise<Response> {
  if (path.startsWith(AUTH_PATH_PREFIX)) return fetch(request);

  const sessionId = getSessionId();
  const session = getSession();
  if (session.status === "authenticated" && session.expiresAt - Date.now() < REFRESH_MARGIN_MS) {
    await refreshAccessToken();
    if (sessionId !== getSessionId()) return new Response(null, { status: 401 });
  }

  request.signal.throwIfAborted();
  const retry = request.clone();
  const response = await fetch(withBearer(request));
  request.signal.throwIfAborted();
  if (response.status !== 401 || sessionId !== getSessionId()) return response;
  if (!(await refreshAccessToken()) || sessionId !== getSessionId()) return response;
  retry.signal.throwIfAborted();
  return fetch(withBearer(retry));
}

function withBearer(request: Request): Request {
  const session = getSession();
  if (session.status === "authenticated") {
    request.headers.set("Authorization", `Bearer ${session.accessToken}`);
  }
  return request;
}
