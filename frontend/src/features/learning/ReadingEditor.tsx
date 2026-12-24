import { useRef, useState, type MouseEvent, type RefObject } from "react";
import { creationHeaders } from "../../api/creation";
import { classifyError } from "../../shared/lib/classifyError";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { HttpError } from "../inbox/queries";
import { useSaveReading, type Reading, type ReadingStatus } from "./readingQueries";
import "./ResourcesPage.css";
import "./ReadingsPage.css";

const t = strings.readings;
const statuses: ReadingStatus[] = ["unread", "reading", "read"];
const ratings = [1, 2, 3, 4, 5];

// Los límites cuentan puntos de código tras recortar espacios, como en el servidor.
const length = (value: string) => Array.from(value.trim()).length;

function urlError(value: string) {
  const url = value.trim();
  if (url === "") return undefined;
  if (length(url) > 2048) return t.urlTooLong;
  // El servidor rechaza un % suelto fuera de la consulta; new URL lo acepta.
  if (/%(?![0-9a-f]{2})/i.test(url.replace(/\?[^#]*/, ""))) return t.urlPercent;
  // new URL acepta "https:foo" y "http:///foo"; el servidor no.
  return /^https?:\/\/[^/\\?#]/i.test(url) && URL.canParse(url) ? undefined : t.urlError;
}

/** Sin esto, el blur del enlace muestra su error, corre lo que está debajo y el clic se pierde. */
function keepFocus(event: MouseEvent) {
  event.preventDefault();
}

/** Alta si no hay lectura; edición si la hay. Un error de formulario se muestra acá y los datos tipeados se conservan. */
export function ReadingEditor({
  reading,
  returnFocusTo,
  onClose,
  onDelete,
}: {
  reading?: Reading;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
  onDelete?: () => void;
}) {
  const [title, setTitle] = useState(reading?.title ?? "");
  const [url, setUrl] = useState(reading?.url ?? "");
  const [urlTouched, setUrlTouched] = useState(false);
  const [author, setAuthor] = useState(reading?.author ?? "");
  const [status, setStatus] = useState<ReadingStatus>(reading?.status ?? "unread");
  const [rating, setRating] = useState(reading?.rating ?? null);
  const firstStar = useRef<HTMLInputElement>(null);
  const urlInput = useRef<HTMLInputElement>(null);
  const save = useSaveReading();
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
  const blocked = pending || missing || titleTooLong || authorTooLong || length(title) === 0;

  return (
    <dialog
      {...dialog}
      aria-labelledby="reading-editor-title"
      className="resource-dialog resource-editor"
    >
      <h2 id="reading-editor-title">{reading ? t.editTitle : t.newTitle}</h2>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (blocked) return;
          if (invalidUrl) {
            setUrlTouched(true);
            urlInput.current?.focus();
            return;
          }
          const body = { title: title.trim(), url: url.trim(), author: author.trim() };
          const input = reading
            ? { id: reading.id, body: { ...body, status, rating } }
            : { body, headers: creationHeaders() };
          // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
          const run = () => save.mutateAsync(input).then(onClose);
          run().catch((failure: unknown) => {
            showError(failure, { title: t.saveError, retry: run });
          });
        }}
      >
        <PendingFieldset pending={pending}>
          <label className="resource-field">
            {t.title}
            <input
              required
              value={title}
              aria-invalid={titleTooLong}
              aria-describedby={titleTooLong ? "reading-title-error" : undefined}
              onChange={(event) => {
                setTitle(event.target.value);
              }}
            />
          </label>
          {titleTooLong && (
            <p id="reading-title-error" role="alert">
              {t.titleError}
            </p>
          )}
          {/* type="text": con type="url" el globo nativo taparía nuestro mensaje. */}
          <label className="resource-field">
            {t.url}
            <input
              ref={urlInput}
              type="text"
              inputMode="url"
              autoComplete="off"
              value={url}
              aria-invalid={shownUrlError !== undefined}
              aria-describedby={shownUrlError ? "reading-url-error" : undefined}
              onChange={(event) => {
                setUrl(event.target.value);
              }}
              onBlur={() => {
                setUrlTouched(true);
              }}
            />
          </label>
          {shownUrlError && (
            <p id="reading-url-error" role="alert">
              {shownUrlError}
            </p>
          )}
          <label className="resource-field">
            {t.author}
            <input
              value={author}
              aria-invalid={authorTooLong}
              aria-describedby={authorTooLong ? "reading-author-error" : undefined}
              onChange={(event) => {
                setAuthor(event.target.value);
              }}
            />
          </label>
          {authorTooLong && (
            <p id="reading-author-error" role="alert">
              {t.authorError}
            </p>
          )}
          {reading && (
            <div onMouseDown={keepFocus}>
              <fieldset className="reading-choice">
                <legend>{t.status}</legend>
                <div className="reading-segmented">
                  {statuses.map((value) => (
                    <label key={value}>
                      <input
                        type="radio"
                        name="reading-status"
                        checked={status === value}
                        onChange={() => {
                          setStatus(value);
                        }}
                      />
                      {t.statuses[value]}
                    </label>
                  ))}
                </div>
              </fieldset>
              <fieldset className="reading-choice">
                <legend>{t.ratingLabel}</legend>
                <div className="reading-stars">
                  {ratings.map((value) => (
                    <label
                      key={value}
                      className={rating !== null && value <= rating ? "is-filled" : undefined}
                    >
                      <input
                        ref={value === 1 ? firstStar : undefined}
                        type="radio"
                        name="reading-rating"
                        aria-label={t.rating(value)}
                        checked={rating === value}
                        onChange={() => {
                          setRating(value);
                        }}
                      />
                      <Icon name="star" />
                    </label>
                  ))}
                </div>
                <div className="reading-rating-text">
                  <span>{rating === null ? t.noRating : t.rating(rating)}</span>
                  {rating !== null && (
                    <button
                      type="button"
                      onClick={() => {
                        setRating(null);
                        // El botón desaparece: el foco va a la primera estrella.
                        firstStar.current?.focus();
                      }}
                    >
                      {t.clearRating}
                    </button>
                  )}
                </div>
              </fieldset>
            </div>
          )}
        </PendingFieldset>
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
              {t.openRemove}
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
            {reading ? strings.learning.save : t.create}
          </button>
        </div>
        <SlowNotice pending={pending} />
      </form>
    </dialog>
  );
}
