import { useEffect, type RefObject } from "react";

/** Tras un 422 o un 404 con campo inválido, el foco va al primer control marcado (el orden del formulario). */
export function useFocusInvalid(formRef: RefObject<HTMLFormElement | null>, error: Error | null) {
  useEffect(() => {
    if (error) formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [error, formRef]);
}
