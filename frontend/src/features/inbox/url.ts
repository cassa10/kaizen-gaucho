import { urlError } from "../learning/fields";

const CLOSERS: Partial<Record<string, string>> = { ")": "(", "]": "[" };

/** El primer enlace http(s) del texto capturado, para completar «Enlace»; vacío si no hay uno válido. */
export function urlFromTitle(title: string): string {
  let url = /https?:\/\/[^\s<>"«»“”]+/i.exec(title)?.[0] ?? "";
  // La puntuación final es de la frase; un ) o ] se conserva solo si tiene su apertura dentro del enlace.
  for (;;) {
    const last = url.slice(-1);
    const open = CLOSERS[last];
    const unbalanced = open !== undefined && url.split(last).length > url.split(open).length;
    if (!unbalanced && !/^[.,;:!?'’…]$/.test(last)) break;
    url = url.slice(0, -1);
  }
  return urlError(url) === undefined ? url : "";
}
