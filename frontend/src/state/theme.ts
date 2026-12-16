import { useSyncExternalStore } from "react";

export type Theme = "light" | "dark" | "system";
const KEY = "kaizen.theme";
let current: Theme = "system";
const listeners = new Set<() => void>();

function apply(theme: Theme) {
  current = theme;
  document.documentElement.dataset.theme = theme;
  listeners.forEach((listener) => {
    listener();
  });
}

export function initializeTheme() {
  let saved: string | null = null;
  try {
    saved = localStorage.getItem(KEY);
  } catch {
    // El almacenamiento puede estar bloqueado en el navegador.
  }
  apply(saved === "light" || saved === "dark" ? saved : "system");
}

export function setTheme(theme: Theme) {
  apply(theme);
  try {
    localStorage.setItem(KEY, theme);
  } catch {
    // La selección sigue vigente en esta pestaña.
  }
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function useTheme() {
  return useSyncExternalStore(subscribe, () => current);
}
