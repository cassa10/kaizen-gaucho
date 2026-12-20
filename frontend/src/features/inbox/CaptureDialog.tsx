import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { classifyError } from "../../shared/lib/classifyError";
import { creation } from "../../api/creation";
import { strings } from "../../shared/lib/i18n";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { saveFailure, useCaptureInboxItem } from "./queries";
import "./CaptureDialog.css";

interface CaptureDialogProps {
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

/** Captura al Inbox desde cualquier pantalla. Al cerrarse devuelve el foco al botón que la abrió. */
export function CaptureDialog({ returnFocusTo, onClose }: CaptureDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const titleId = useId();
  const inputId = useId();
  const [title, setTitle] = useState("");
  const [added, setAdded] = useState(false);
  const capture = useCaptureInboxItem();
  const showError = useErrorDialog();
  const info = capture.isError ? classifyError(capture.error) : undefined;
  const trimmed = title.trim();

  useEffect(() => {
    const dialog = dialogRef.current;
    const opener = returnFocusTo.current;
    dialog?.showModal();
    return () => {
      dialog?.close();
      opener?.focus();
    };
  }, [returnFocusTo]);

  // El campo está bajo el fieldset que se deshabilita mientras se envía: el foco vuelve cuando la mutación terminó y el campo ya está habilitado.
  useEffect(() => {
    if (capture.isSuccess) inputRef.current?.focus();
  }, [capture.isSuccess]);

  function submit() {
    if (trimmed === "" || capture.isPending) return;
    setAdded(false);
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya cerrado la captura.
    const request = creation({ title: trimmed });
    const run = () =>
      capture.mutateAsync(request).then(() => {
        setTitle("");
        setAdded(true);
      });
    run().catch((error: unknown) => {
      showError(error, { title: strings.inbox.errors.captureTitle, retry: run });
    });
  }

  return (
    <dialog
      ref={dialogRef}
      className="capture-dialog"
      aria-labelledby={titleId}
      onCancel={(event) => {
        // Esc llega como cancel: el padre desmonta el diálogo, que cierra y devuelve el foco.
        event.preventDefault();
        onClose();
      }}
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <h2 id={titleId} className="capture-dialog-title">
          {strings.shell.captureDialogTitle}
        </h2>
        <label htmlFor={inputId} className="capture-dialog-label">
          {strings.shell.captureDialogLabel}
        </label>
        <PendingFieldset pending={capture.isPending}>
          <input
            id={inputId}
            ref={inputRef}
            type="text"
            className="capture-dialog-input"
            autoComplete="off"
            autoFocus
            maxLength={200}
            value={title}
            onChange={(event) => {
              setTitle(event.target.value);
              setAdded(false);
              if (capture.isError) capture.reset();
            }}
          />
        </PendingFieldset>
        {/* Contenedores siempre montados: los lectores de pantalla anuncian el texto que se agrega. */}
        <p role="status">{added ? strings.shell.captureDialogAdded : ""}</p>
        <p role="alert">{info?.display === "form" ? saveFailure(capture.error) : ""}</p>
        {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
        <div className="capture-dialog-actions">
          <button
            type="submit"
            className="capture-dialog-save"
            disabled={trimmed === "" || capture.isPending}
          >
            {capture.isPending && <Spinner />}
            {strings.shell.captureDialogSave}
          </button>
          <button type="button" className="capture-dialog-close" onClick={onClose}>
            {strings.shell.captureDialogClose}
          </button>
        </div>
        <SlowNotice pending={capture.isPending} />
      </form>
    </dialog>
  );
}
