import { useEffect, useRef, useState } from "react";
import { creation } from "../../api/creation";
import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { saveFailure, useCaptureInboxItem } from "./queries";

// El botón "+ Capturar" de la barra enfoca este campo por id: la barra no comparte estado con la página.
export const CAPTURE_INPUT_ID = "inbox-capture";

export function CaptureForm() {
  const [title, setTitle] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);
  const capture = useCaptureInboxItem();
  const showError = useErrorDialog();
  const trimmed = title.trim();

  // El campo está bajo el fieldset que se deshabilita mientras se envía: el foco vuelve cuando la mutación terminó y el campo ya está habilitado.
  useEffect(() => {
    if (capture.isSuccess) inputRef.current?.focus();
  }, [capture.isSuccess]);

  // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya se haya ido de la pantalla.
  function submit() {
    if (trimmed === "" || capture.isPending) return;
    const request = creation({ title: trimmed });
    const run = () =>
      capture.mutateAsync(request).then(() => {
        setTitle("");
      });
    run().catch((error: unknown) => {
      showError(error, { title: strings.inbox.errors.captureTitle, retry: run });
    });
  }

  return (
    <>
      <form
        className="capture"
        aria-label={strings.inbox.captureForm}
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <PendingFieldset pending={capture.isPending}>
          <input
            id={CAPTURE_INPUT_ID}
            ref={inputRef}
            type="text"
            className="capture-input"
            aria-label={strings.inbox.capturePlaceholder}
            placeholder={strings.inbox.capturePlaceholder}
            autoComplete="off"
            maxLength={200}
            value={title}
            onChange={(event) => {
              setTitle(event.target.value);
            }}
            onAnimationEnd={(event) => {
              event.currentTarget.classList.remove("is-pulsing");
            }}
          />
          <button
            type="submit"
            className="capture-button"
            disabled={trimmed === "" || capture.isPending}
          >
            {capture.isPending && <Spinner />}
            {strings.inbox.save}
          </button>
        </PendingFieldset>
      </form>
      <SlowNotice pending={capture.isPending} />
      <ActionError error={capture.error} text={saveFailure} className="inbox-error" />
    </>
  );
}
