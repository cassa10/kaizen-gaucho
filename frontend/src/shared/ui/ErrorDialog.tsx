import {
  createContext,
  use,
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { classifyError } from "../lib/classifyError";
import { strings } from "../lib/i18n";
import { useModalDialog } from "../lib/modal";
import { Icon } from "./Icon";
import "./ErrorDialog.css";

interface ErrorDialogProps {
  title: string;
  message: string;
  /** Sin esto el diálogo solo ofrece Cerrar. */
  onRetry?: () => void;
  onClose: () => void;
  returnFocusTo: RefObject<HTMLElement | null>;
}

/** Error de una acción (guardar, borrar) por 5xx, red o error desconocido. Bloquea la app hasta cerrarlo. */
export function ErrorDialog({ title, message, onRetry, onClose, returnFocusTo }: ErrorDialogProps) {
  const id = useId();
  const modal = useModalDialog({ returnFocusTo, onClose, pending: false });

  return (
    <dialog
      {...modal}
      role="alertdialog"
      className="error-dialog"
      aria-labelledby={`${id}-title`}
      aria-describedby={`${id}-body`}
    >
      <div className="error-dialog-head">
        <Icon name="overdue" />
        <h2 id={`${id}-title`}>{title}</h2>
      </div>
      <p id={`${id}-body`}>{message}</p>
      <div className="error-dialog-actions">
        {onRetry && (
          <button
            type="button"
            className="error-dialog-primary"
            onClick={() => {
              onClose();
              onRetry();
            }}
          >
            {strings.errors.retry}
          </button>
        )}
        <button type="button" className="error-dialog-secondary" onClick={onClose}>
          {strings.errors.close}
        </button>
      </div>
    </dialog>
  );
}

interface ShowErrorOptions {
  title: string;
  /** Qué repetir si la persona elige Reintentar. */
  retry: () => void;
}

/** Abre el diálogo si el error es de los que lo piden (classifyError). Devuelve si lo abrió: si no, lo muestra el llamador. */
type ShowError = (error: unknown, options: ShowErrorOptions) => boolean;

interface OpenDialog {
  title: string;
  message: string;
  retry: (() => void) | undefined;
}

const ErrorDialogContext = createContext<ShowError | null>(null);

/** Un solo diálogo de error para toda la app. Las pantallas lo abren con useErrorDialog. */
export function ErrorDialogProvider({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState<OpenDialog | null>(null);
  const opener = useRef<HTMLElement | null>(null);
  // El botón que envía se deshabilita y pierde el foco antes de que llegue el error: se vuelve al último elemento enfocado, no al activo al fallar.
  const lastFocused = useRef<HTMLElement | null>(null);
  useEffect(() => {
    const remember = (event: FocusEvent) => {
      if (event.target instanceof HTMLElement && !event.target.closest(".error-dialog")) {
        lastFocused.current = event.target;
      }
    };
    document.addEventListener("focusin", remember);
    return () => {
      document.removeEventListener("focusin", remember);
    };
  }, []);

  const showError = useCallback<ShowError>((error, { title, retry }) => {
    const info = classifyError(error);
    if (info.display !== "modal") return false;
    opener.current = lastFocused.current;
    setOpen({ title, message: info.message, retry: info.retryable ? retry : undefined });
    return true;
  }, []);

  return (
    <ErrorDialogContext value={showError}>
      {children}
      {open && (
        <ErrorDialog
          title={open.title}
          message={open.message}
          onRetry={open.retry}
          returnFocusTo={opener}
          onClose={() => {
            setOpen(null);
          }}
        />
      )}
    </ErrorDialogContext>
  );
}

export function useErrorDialog(): ShowError {
  const showError = use(ErrorDialogContext);
  if (!showError) throw new Error("useErrorDialog necesita un ErrorDialogProvider");
  return showError;
}
