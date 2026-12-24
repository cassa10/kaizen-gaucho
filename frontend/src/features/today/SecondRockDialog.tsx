import { useEffect, useId, useRef, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";

interface SecondRockDialogProps {
  currentTitle: string;
  nextTitle: string;
  secondaryFull: boolean;
  returnFocusTo: RefObject<HTMLElement | null>;
  onReplace: () => void;
  onUseSecondary: () => void;
  onClose: () => void;
}

/** Se eligió una segunda Roca con una ya puesta: reemplaza, pasa a secundaria o se descarta. Al cerrarse devuelve el foco al botón que lo abrió. */
export function SecondRockDialog({
  currentTitle,
  nextTitle,
  secondaryFull,
  returnFocusTo,
  onReplace,
  onUseSecondary,
  onClose,
}: SecondRockDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const id = useId();
  const copy = strings.today.plan.secondRock;

  useEffect(() => {
    const dialog = dialogRef.current;
    const opener = returnFocusTo.current;
    dialog?.showModal();
    // El foco entra al modal en la opción que no cambia nada.
    cancelRef.current?.focus();
    return () => {
      dialog?.close();
      opener?.focus();
    };
  }, [returnFocusTo]);

  return (
    <dialog
      ref={dialogRef}
      className="plan-dialog"
      aria-labelledby={`${id}-heading`}
      onCancel={(event) => {
        // Esc llega como cancel: se cierra por el estado, no por el navegador.
        event.preventDefault();
        onClose();
      }}
    >
      <h2 id={`${id}-heading`} className="plan-dialog-title">
        {copy.title}
      </h2>
      <p>{copy.question(currentTitle, nextTitle)}</p>
      {secondaryFull && <p className="plan-hint">{copy.secondaryFull}</p>}
      <div className="plan-dialog-actions">
        <button ref={cancelRef} type="button" className="plan-button" onClick={onClose}>
          {copy.cancel}
        </button>
        <button
          type="button"
          className="plan-button"
          disabled={secondaryFull}
          onClick={onUseSecondary}
        >
          {copy.useSecondary}
        </button>
        <button type="button" className="plan-primary" onClick={onReplace}>
          {copy.replace}
        </button>
      </div>
    </dialog>
  );
}
