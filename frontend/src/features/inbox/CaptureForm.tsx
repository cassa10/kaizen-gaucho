import { useRef, useState } from "react";
import { strings } from "../../shared/lib/i18n";
import { saveFailure, useCaptureInboxItem } from "./queries";

// El botón "+ Capturar" de la barra enfoca este campo por id: la barra no comparte estado con la página.
export const CAPTURE_INPUT_ID = "inbox-capture";

export function CaptureForm() {
  const [title, setTitle] = useState("");
  const [error, setError] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const capture = useCaptureInboxItem();
  const trimmed = title.trim();

  function submit() {
    if (trimmed === "" || capture.isPending) return;
    setError(null);
    capture.mutate(trimmed, {
      onSuccess: () => {
        setTitle("");
        inputRef.current?.focus();
      },
      onError: (failure) => {
        setError(saveFailure(failure));
      },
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
          {strings.inbox.save}
        </button>
      </form>
      {error && (
        <p role="alert" className="inbox-error">
          {error}
        </p>
      )}
    </>
  );
}
