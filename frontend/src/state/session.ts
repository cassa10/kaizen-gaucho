import { useSyncExternalStore } from "react";

// Solo en memoria (ADR-0004 §8): nunca localStorage ni sessionStorage.
export type Session =
  | { status: "loading" }
  // Arranque sin respuesta válida (red, 5xx o 429): se ofrece reintentar, no se manda al login.
  | { status: "unavailable" }
  // expired: había sesión y el servidor la dio por vencida (401 al renovar). /login lo avisa; al arrancar o tras un logout no hay nada que avisar.
  | { status: "anonymous"; expired?: boolean }
  | { status: "authenticated"; accessToken: string; expiresAt: number };

let current: Session = { status: "loading" };
let generation = 0;
// La generación cambia también al renovar el token. Las acciones solo caducan al entrar o salir.
let sessionId = 0;

export function getSessionId(): number {
  return sessionId;
}

export function useSessionId(): number {
  return useSyncExternalStore(subscribe, getSessionId);
}

const listeners = new Set<() => void>();

export function getSession(): Session {
  return current;
}

export function setSession(next: Session): void {
  if ((current.status === "authenticated") !== (next.status === "authenticated")) sessionId += 1;
  current = next;
  listeners.forEach((listener) => {
    listener();
  });
}

export function startSession(
  accessToken: string,
  expiresIn: number,
  source: "login" | "refresh" = "login",
): void {
  if (current.status === "authenticated" && source === "login") sessionId += 1;
  // Invalida los refresh en vuelo: su respuesta es de la sesión anterior.
  generation += 1;
  setSession({ status: "authenticated", accessToken, expiresAt: Date.now() + expiresIn * 1000 });
}

export function getGeneration(): number {
  return generation;
}

/** Cierra la sesión de esta pestaña. Un refresh que arrancó antes no vuelve a autenticar. */
export function endSession(): void {
  generation += 1;
  setSession({ status: "anonymous" });
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function useSession(): Session {
  return useSyncExternalStore(subscribe, getSession);
}
