import { useEffect, useRef, type KeyboardEvent, type RefObject, type SyntheticEvent } from "react";

const FOCUSABLE =
  "a[href], button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled)";

/** showModal deja inerte el resto de la app, pero Tab sale del diálogo después del último control: se da la vuelta acá. */
export function keepTabInside(event: KeyboardEvent<HTMLElement>) {
  if (event.key !== "Tab") return;
  // Lo plegado sigue en el DOM pero no recibe foco.
  const controls = [...event.currentTarget.querySelectorAll<HTMLElement>(FOCUSABLE)].filter(
    (control) => !control.closest("[hidden]"),
  );
  if (controls.length === 0) return;
  const first = controls[0];
  const last = controls[controls.length - 1];
  const active = document.activeElement;
  // El foco puede estar antes del primer control, en el diálogo o en un título: hacia atrás también se da la vuelta.
  const atStart =
    active === first ||
    (active !== null && first.compareDocumentPosition(active) & Node.DOCUMENT_POSITION_PRECEDING);
  if (event.shiftKey && atStart) {
    event.preventDefault();
    last.focus();
  } else if (!event.shiftKey && active === last) {
    event.preventDefault();
    first.focus();
  }
}

interface ModalDialogOptions {
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
  /** Con un pedido en vuelo Esc no cierra: el resultado se perdería de vista. */
  pending: boolean;
}

/** Diálogo modal que el padre monta y desmonta: lo abre, atrapa Tab, trata Esc como cancelar y al cerrarse devuelve el foco al botón que lo abrió. */
export function useModalDialog({ returnFocusTo, onClose, pending }: ModalDialogOptions) {
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const dialog = ref.current;
    const opener = returnFocusTo.current;
    dialog?.showModal();
    return () => {
      dialog?.close();
      opener?.focus();
    };
  }, [returnFocusTo]);

  return {
    ref,
    onKeyDown: keepTabInside,
    // Esc llega como cancel: el padre desmonta el diálogo, que cierra y devuelve el foco.
    onCancel: (event: SyntheticEvent) => {
      // React lo hace burbujear: el Esc de un diálogo abierto desde este no es para este.
      if (event.target !== event.currentTarget) return;
      event.preventDefault();
      if (!pending) onClose();
    },
    // Un cierre nativo que no pasó por acá (otro código llamó a close()) deja al padre creyendo que sigue abierto. Con el diálogo ya abierto de nuevo (StrictMode cierra y reabre al montar) no es un cierre.
    onClose: (event: SyntheticEvent<HTMLDialogElement>) => {
      if (!event.currentTarget.open) onClose();
    },
  };
}
