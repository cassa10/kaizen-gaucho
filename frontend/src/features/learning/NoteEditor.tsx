import { useRef, useState, type RefObject } from "react";
import { creationHeaders } from "../../api/creation";
import { classifyError } from "../../shared/lib/classifyError";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { HttpError } from "../inbox/queries";
import { COMMENT_MAX, CommentField } from "./CommentField";
import { DeleteDialog } from "./DeleteDialog";
import { keepFocus, length, urlError } from "./fields";
import { useRemoveNote, useSaveNote, type Note } from "./noteQueries";
import "./ResourcesPage.css";
import "./ReadingsPage.css";

const t = strings.notes;
const fields = strings.readings;

/** Alta si no hay nota; edición si la hay. Un error de formulario se muestra acá y los datos tipeados se conservan. */
export function NoteEditor({
  note,
  returnFocusTo,
  onClose,
  onDelete,
}: {
  note?: Note;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
  onDelete?: () => void;
}) {
  const [title, setTitle] = useState(note?.title ?? "");
  const [url, setUrl] = useState(note?.url ?? "");
  const [urlTouched, setUrlTouched] = useState(false);
  const [author, setAuthor] = useState(note?.author ?? "");
  const [comment, setComment] = useState(note?.comment ?? "");
  const urlInput = useRef<HTMLInputElement>(null);
  const save = useSaveNote();
  const showError = useErrorDialog();
  const pending = save.isPending;
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  const titleTooLong = length(title) > 200;
  const authorTooLong = length(author) > 100;
  const invalidUrl = urlError(url);
  const shownUrlError = urlTouched ? invalidUrl : undefined;
  const error = save.error;
  const info = error ? classifyError(error) : undefined;
  const missing = error instanceof HttpError && error.status === 404;
  const blocked =
    pending ||
    missing ||
    titleTooLong ||
    authorTooLong ||
    length(comment) > COMMENT_MAX ||
    length(title) === 0;

  return (
    <dialog
      {...dialog}
      aria-labelledby="note-editor-title"
      className="resource-dialog resource-editor"
    >
      <h2 id="note-editor-title">{note ? t.editTitle : t.newTitle}</h2>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (blocked) return;
          if (invalidUrl) {
            setUrlTouched(true);
            urlInput.current?.focus();
            return;
          }
          const body = {
            title: title.trim(),
            url: url.trim(),
            author: author.trim(),
            comment: comment.trim(),
          };
          const input = note ? { id: note.id, body } : { body, headers: creationHeaders() };
          // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
          const run = () => save.mutateAsync(input).then(onClose);
          run().catch((failure: unknown) => {
            showError(failure, { title: t.saveError, retry: run });
          });
        }}
      >
        <PendingFieldset pending={pending}>
          <label className="resource-field">
            {fields.title}
            <input
              required
              value={title}
              aria-invalid={titleTooLong}
              aria-describedby={titleTooLong ? "note-title-error" : undefined}
              onChange={(event) => {
                setTitle(event.target.value);
              }}
            />
          </label>
          {titleTooLong && (
            <p id="note-title-error" role="alert">
              {fields.titleError}
            </p>
          )}
          {/* type="text": con type="url" el globo nativo taparía nuestro mensaje. */}
          <label className="resource-field">
            {fields.url}
            <input
              ref={urlInput}
              type="text"
              inputMode="url"
              autoComplete="off"
              value={url}
              aria-invalid={shownUrlError !== undefined}
              aria-describedby={shownUrlError ? "note-url-error" : undefined}
              onChange={(event) => {
                setUrl(event.target.value);
              }}
              onBlur={() => {
                setUrlTouched(true);
              }}
            />
          </label>
          {shownUrlError && (
            <p id="note-url-error" role="alert">
              {shownUrlError}
            </p>
          )}
          <label className="resource-field">
            {t.author}
            <input
              value={author}
              aria-invalid={authorTooLong}
              aria-describedby={authorTooLong ? "note-author-error" : undefined}
              onChange={(event) => {
                setAuthor(event.target.value);
              }}
            />
          </label>
          {authorTooLong && (
            <p id="note-author-error" role="alert">
              {t.authorError}
            </p>
          )}
          <CommentField value={comment} onChange={setComment} />
        </PendingFieldset>
        {!note && <p className="note-hint">{t.unfiledHint}</p>}
        {info?.display === "form" && (
          <p role="alert">
            {missing
              ? t.missing
              : error instanceof HttpError && error.reason
                ? error.reason
                : t.saveError}
          </p>
        )}
        {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
        <div className="resource-editor-actions" onMouseDown={keepFocus}>
          {onDelete && (
            <button type="button" className="reading-delete" disabled={pending} onClick={onDelete}>
              {fields.openRemove}
            </button>
          )}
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
            {note ? strings.learning.save : t.create}
          </button>
        </div>
        <SlowNotice pending={pending} />
      </form>
    </dialog>
  );
}

export function NoteDeleteDialog({
  note,
  returnFocusTo,
  onClose,
}: {
  note: Note;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}) {
  return (
    <DeleteDialog
      id={note.id}
      title={note.title}
      texts={t}
      remove={useRemoveNote()}
      returnFocusTo={returnFocusTo}
      onClose={onClose}
    />
  );
}
