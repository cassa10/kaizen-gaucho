import { waitFor, within } from "@testing-library/react";

/**
 * El aviso en vivo (role="status") que dice ese texto, o null. Una pantalla suele tener varios: SlowNotice monta uno vacío y Skeleton, otro.
 * Se busca por rol y por texto a la vez: un texto suelto en un párrafo cualquiera no cuenta como aviso.
 */
export function queryStatusWith(text: string, scope: HTMLElement = document.body) {
  return (
    within(scope)
      .queryAllByRole("status")
      .find((element) => element.textContent === text) ?? null
  );
}

/** Como queryStatusWith, pero falla si no está. */
export function statusWith(text: string, scope: HTMLElement = document.body): HTMLElement {
  const found = queryStatusWith(text, scope);
  if (!found) throw new Error(`No hay un role="status" que diga "${text}"`);
  return found;
}

/** Como statusWith, esperando a que aparezca (el esqueleto sale un turno después de montar). */
export function findStatusWith(text: string, scope: HTMLElement = document.body) {
  return waitFor(() => statusWith(text, scope));
}
