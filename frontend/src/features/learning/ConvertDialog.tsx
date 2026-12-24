import { useEffect, useRef, useState, type RefObject } from "react";
import { classifyError } from "../../shared/lib/classifyError";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { HttpError } from "../inbox/queries";
import { COMMENT_MAX, CommentField } from "./CommentField";
import { length, Rated, TitleRow } from "./fields";
import { useConvertReading } from "./noteQueries";
import type { Reading } from "./readingQueries";
import "./ResourcesPage.css";
import "./ReadingsPage.css";

const t = strings.notes;

export function ConvertDialog({
  reading,
  returnFocusTo,
  onClose,
  onConverted,
}: {
  reading: Reading;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
  onConverted: (title: string) => void;
}) {
  const [comment, setComment] = useState("");
  const input = useRef<HTMLTextAreaElement>(null);
  const convert = useConvertReading();
  const showError = useErrorDialog();
  const pending = convert.isPending;
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  // Sin esto el foco inicial cae en el enlace del resumen.
  useEffect(() => {
    input.current?.focus();
  }, []);
  const error = convert.error;
  const info = error ? classifyError(error) : undefined;
  const missing = error instanceof HttpError && error.status === 404;
  const blocked = pending || missing || length(comment) > COMMENT_MAX;

  return (
    <dialog
      {...dialog}
      aria-labelledby="note-convert-title"
      className="resource-dialog resource-editor"
    >
      <h2 id="note-convert-title">{t.convert}</h2>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (blocked) return;
          const run = () =>
            convert.mutateAsync({ id: reading.id, comment: comment.trim() }).then((note) => {
              onConverted(note.title);
            });
          run().catch((failure: unknown) => {
            showError(failure, { title: t.saveError, retry: run });
          });
        }}
      >
        <div className="note-summary">
          <TitleRow url={reading.url}>
            <strong>{reading.title}</strong>
          </TitleRow>
          {reading.author && <p className="reading-source">{reading.author}</p>}
          {reading.rating !== null && <Rated rating={reading.rating} />}
        </div>
        <p className="note-convert-text">{t.convertDetail}</p>
        <PendingFieldset pending={pending}>
          <CommentField ref={input} value={comment} onChange={setComment} />
        </PendingFieldset>
        {info?.display === "form" && (
          <p role="alert">
            {missing
              ? // También llega acá un reintento de una conversión que el servidor ya había hecho.
                t.convertMissing
              : error instanceof HttpError && error.reason
                ? error.reason
                : t.saveError}
          </p>
        )}
        {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
        <div className="resource-editor-actions">
          <button
            type="button"
            className="resource-button is-outline"
            disabled={pending}
            onClick={onClose}
          >
            {strings.learning.cancel}
          </button>
          <button type="submit" className="resource-button" disabled={blocked}>
            {pending && <Spinner />}
            {t.convert}
          </button>
        </div>
        <SlowNotice pending={pending} />
      </form>
    </dialog>
  );
}
