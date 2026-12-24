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
import { policy } from "../../api/requestPolicy";
import { useSessionId } from "../../state/session";
import { classifyError } from "../lib/classifyError";
import { strings } from "../lib/i18n";
import { useModalDialog } from "../lib/modal";
import { Icon } from "./Icon";
import { Spinner } from "./Pending";
import "./ErrorDialog.css";

interface ErrorDialogProps {
  title: string;
  message: string;
  /** Sin esto el diálogo solo ofrece Cerrar. */
  onRetry?: () => void;
  /** Con la acción repitiéndose el diálogo sigue abierto y bloqueado: un segundo toque no puede caer en lo que hay detrás. */
  retrying?: boolean;
  onClose: () => void;
  returnFocusTo: RefObject<HTMLElement | null>;
}

/** Error de una acción (guardar, borrar) por 5xx, red o error desconocido. Bloquea la app hasta cerrarlo. */
export function ErrorDialog({
  title,
  message,
  onRetry,
  retrying = false,
  onClose,
  returnFocusTo,
}: ErrorDialogProps) {
  const id = useId();
  const modal = useModalDialog({ returnFocusTo, onClose, pending: retrying });
  const primary = useRef<HTMLButtonElement>(null);
  // El botón se deshabilita al reintentar y pierde el foco: si el reintento falla y el diálogo vuelve a pedir una decisión, se lo devuelve.
  useEffect(() => {
    if (!retrying) primary.current?.focus();
  }, [retrying, message]);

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
      <span role="status" className="visually-hidden">
        {retrying ? strings.errors.retrying : ""}
      </span>
      <div className="error-dialog-actions">
        {onRetry && (
          <button
            ref={primary}
            type="button"
            className="error-dialog-primary"
            disabled={retrying}
            aria-busy={retrying}
            onClick={onRetry}
          >
            {retrying && <Spinner />}
            {retrying ? strings.errors.retrying : strings.errors.retry}
          </button>
        )}
        <button
          type="button"
          className="error-dialog-secondary"
          disabled={retrying}
          onClick={onClose}
        >
          {strings.errors.close}
        </button>
      </div>
    </dialog>
  );
}

type Retry = (signal: AbortSignal) => Promise<unknown>;

/** Las acciones que aceptan la señal también cancelan el pedido al vencer el plazo. */
function withTimeout(task: Retry): Promise<unknown> {
  const controller = new AbortController();
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      reject(new DOMException("Tiempo de espera agotado", "TimeoutError"));
      controller.abort();
    }, policy.timeoutMs);
    task(controller.signal)
      .then(resolve, reject)
      .finally(() => {
        clearTimeout(timer);
      });
  });
}

interface ShowErrorOptions {
  title: string;
  /**
   * Qué repetir si la persona elige Reintentar. El diálogo queda abierto hasta que la promesa termina:
   * si sale bien se cierra; si falla con un error de los que piden diálogo, muestra el nuevo; si no, lo muestra la pantalla.
   */
  retry: Retry;
}

/** Abre el diálogo si el error es de los que lo piden (classifyError). Devuelve si lo abrió: si no, lo muestra el llamador. */
type ShowError = (error: unknown, options: ShowErrorOptions) => boolean;

interface OpenDialog {
  /** Identifica al diálogo aunque su estado cambie (reintentando, mensaje nuevo): es la clave y lo que cada respuesta usa para encontrarlo. */
  id: number;
  title: string;
  timedOut: boolean;
  message: string;
  retry: Retry | undefined;
  retrying: boolean;
  returnFocusTo: RefObject<HTMLElement | null>;
}

const ErrorDialogContext = createContext<ShowError | null>(null);

/** Después de un Reintentar que salió bien el botón que abrió el diálogo puede haber cambiado (deshabilitado, desmontado): el foco no se pierde en el body, va al título de la pantalla. */
function returnFocus(target: RefObject<HTMLElement | null>) {
  // Si ya se abrió el siguiente diálogo, su botón tiene prioridad sobre el foco anterior.
  if (document.querySelector("dialog.error-dialog[open]")) return;
  const opener = target.current;
  if (opener?.isConnected && !opener.matches(":disabled")) {
    opener.focus();
    return;
  }
  const heading =
    document.querySelector<HTMLElement>('main h1[tabindex="-1"]') ??
    document.querySelector<HTMLElement>("h1, h2");
  if (!heading) return;
  if (!heading.hasAttribute("tabindex")) heading.tabIndex = -1;
  heading.focus();
}

/**
 * Un solo diálogo de error para toda la app. Las pantallas lo abren con useErrorDialog.
 * Si otra acción falla con uno abierto, su error espera en fila y se muestra al cerrarse el anterior: descartarlo dejaría una falla sin avisar.
 */
export function ErrorDialogProvider({ children }: { children: ReactNode }) {
  // Al cambiar de cuenta se descartan la cola, los borradores y los callbacks de la sesión anterior.
  return <SessionDialogs key={useSessionId()}>{children}</SessionDialogs>;
}

function SessionDialogs({ children }: { children: ReactNode }) {
  const [queue, setQueue] = useState<OpenDialog[]>([]);
  const nextId = useRef(0);
  // El botón que envía se deshabilita y pierde el foco antes de que llegue el error: se vuelve al último elemento enfocado, no al activo al fallar.
  const lastFocused = useRef<HTMLElement | null>(null);
  // Pedido de devolver el foco tras un Reintentar que salió bien. Va en la misma tanda que quita el diálogo: el efecto corre después de las limpiezas de ese commit (el panel que lo abrió devuelve su foco) y la última palabra es esta.
  const [focusReturn, setFocusReturn] = useState<{ target: RefObject<HTMLElement | null> } | null>(
    null,
  );
  useEffect(() => {
    if (!focusReturn) return;
    // Un turno después: el temporizador con que React Query avisa que su botón se habilitó se puso en cola antes, así que corre primero.
    const turn = setTimeout(() => {
      returnFocus(focusReturn.target);
    }, 0);
    return () => {
      clearTimeout(turn);
    };
  }, [focusReturn]);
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

  /** Cambia un diálogo por otro estado suyo (o lo saca con null) solo si sigue siendo ese: una respuesta tardía no pisa lo que la persona ya hizo. */
  const settle = useCallback((sent: OpenDialog, next: OpenDialog | null) => {
    setQueue((current) => current.flatMap((d) => (d !== sent ? [d] : next ? [next] : [])));
  }, []);

  const showError = useCallback<ShowError>((error, { title, retry }) => {
    const info = classifyError(error);
    if (info.display !== "modal") return false;
    nextId.current += 1;
    const added: OpenDialog = {
      id: nextId.current,
      title,
      timedOut: info.kind === "timeout",
      message: info.message,
      retry: info.retryable ? retry : undefined,
      retrying: false,
      returnFocusTo: { current: lastFocused.current },
    };
    setQueue((current) => [...current, added]);
    return true;
  }, []);

  function retry(dialog: OpenDialog) {
    const again = dialog.retry;
    if (!again || dialog.retrying) return;
    const sent: OpenDialog = { ...dialog, retrying: true };
    settle(dialog, sent);
    withTimeout(again).then(
      () => {
        settle(sent, null);
        setFocusReturn({ target: sent.returnFocusTo });
      },
      (error: unknown) => {
        const info = classifyError(error);
        // Un error de formulario o un aviso lo muestra la pantalla: el diálogo se va.
        settle(
          sent,
          info.display === "modal"
            ? {
                ...sent,
                timedOut: info.kind === "timeout",
                message: info.message,
                retry: info.retryable ? again : undefined,
                retrying: false,
              }
            : null,
        );
      },
    );
  }

  const open = queue.at(0);
  return (
    <ErrorDialogContext value={showError}>
      {children}
      {open && (
        <ErrorDialog
          key={open.id}
          title={open.timedOut ? strings.errors.timeoutTitle : open.title}
          message={open.message}
          onRetry={
            open.retry &&
            (() => {
              retry(open);
            })
          }
          retrying={open.retrying}
          returnFocusTo={open.returnFocusTo}
          onClose={() => {
            setQueue((current) => current.filter((d) => d.id !== open.id));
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
