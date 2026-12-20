import { HttpError } from "../../features/inbox/queries";
import { strings } from "./i18n";

export type ErrorKind =
  | "validation"
  | "unauthorized"
  | "forbidden"
  | "not-found"
  | "conflict"
  | "rate-limited"
  | "server"
  | "timeout"
  | "network"
  | "unknown";

/** Cómo se muestra: "form" en el formulario (rojo, junto al campo y en el resumen), "warning" como aviso amarillo, "modal" en el diálogo rojo que bloquea. */
export type ErrorDisplay = "form" | "warning" | "modal";

export interface ErrorInfo {
  kind: ErrorKind;
  display: ErrorDisplay;
  /** Texto común. Una pantalla puede mostrar uno más específico; este es el piso. */
  message: string;
  /** Si el diálogo ofrece Reintentar: solo tiene sentido si repetir el pedido puede salir distinto. */
  retryable: boolean;
}

const VALIDATION: ErrorInfo = {
  kind: "validation",
  display: "form",
  message: strings.errors.validation,
  retryable: false,
};
// A esta altura el cliente ya intentó renovar la sesión: lo que sigue es volver a entrar (ver el aviso de /login).
const UNAUTHORIZED: ErrorInfo = {
  kind: "unauthorized",
  display: "warning",
  message: strings.session.expired,
  retryable: false,
};
const FORBIDDEN: ErrorInfo = {
  kind: "forbidden",
  display: "modal",
  message: strings.errors.forbidden,
  retryable: false,
};
const NOT_FOUND: ErrorInfo = {
  kind: "not-found",
  display: "form",
  message: strings.errors.notFound,
  retryable: false,
};
const CONFLICT: ErrorInfo = {
  kind: "conflict",
  display: "form",
  message: strings.errors.conflict,
  retryable: false,
};
const RATE_LIMITED: ErrorInfo = {
  kind: "rate-limited",
  display: "warning",
  message: strings.errors.rateLimited,
  retryable: false,
};
const SERVER: ErrorInfo = {
  kind: "server",
  display: "modal",
  message: strings.errors.server,
  retryable: true,
};
const NETWORK: ErrorInfo = {
  kind: "network",
  display: "modal",
  message: strings.errors.network,
  retryable: true,
};
const UNKNOWN: ErrorInfo = {
  kind: "unknown",
  display: "modal",
  message: strings.errors.unknown,
  retryable: true,
};

/** Único punto que decide qué se muestra ante un error de un pedido. Reusa HttpError (ver problemError). */
export function classifyError(error: unknown): ErrorInfo {
  if (error instanceof DOMException && error.name === "TimeoutError") {
    return { kind: "timeout", display: "modal", message: strings.errors.timeout, retryable: true };
  }
  if (error instanceof HttpError) return classifyStatus(error.status);
  // shortcut: fetch rechaza con TypeError cuando no hay respuesta; un TypeError de código propio se leería como red. Revisar si aparece un caso real.
  return error instanceof TypeError || !navigator.onLine ? NETWORK : UNKNOWN;
}

function classifyStatus(status: number): ErrorInfo {
  switch (status) {
    case 400:
    case 413:
    case 422:
      return VALIDATION;
    case 401:
      return UNAUTHORIZED;
    case 403:
      return FORBIDDEN;
    case 404:
      return NOT_FOUND;
    case 409:
      return CONFLICT;
    case 429:
      return RATE_LIMITED;
    default:
      return status >= 500 && status < 600 ? SERVER : UNKNOWN;
  }
}
