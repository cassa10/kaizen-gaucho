import { useState, type RefObject } from "react";
import { creationHeaders } from "../../api/creation";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { classifyError } from "../../shared/lib/classifyError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { HttpError } from "../inbox/queries";
import { useSaveResource, type Resource } from "./resourceQueries";
import "./ResourcesPage.css";

const t = strings.learning;

/** Alta si no hay recurso; edición si lo hay. Un error de formulario se muestra acá y los datos tipeados se conservan. */
export function ResourceEditor({
  resource,
  returnFocusTo,
  onClose,
}: {
  resource?: Resource;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}) {
  const [name, setName] = useState(resource?.name ?? "");
  const [description, setDescription] = useState(resource?.description ?? "");
  const save = useSaveResource();
  const showError = useErrorDialog();
  const pending = save.isPending;
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  // Los límites cuentan puntos de código tras recortar espacios, como en el servidor.
  const nameTooLong = Array.from(name.trim()).length > 60;
  const descriptionTooLong = Array.from(description.trim()).length > 500;
  const error = save.error;
  const info = error ? classifyError(error) : undefined;
  const missing = error instanceof HttpError && error.status === 404;
  const blocked =
    pending || missing || nameTooLong || descriptionTooLong || name.trim().length === 0;

  return (
    <dialog
      {...dialog}
      aria-labelledby="resource-editor-title"
      className="resource-dialog resource-editor"
    >
      <h2 id="resource-editor-title">{resource ? t.editTitle : t.newTitle}</h2>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (blocked) return;
          // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
          const headers = resource ? undefined : creationHeaders();
          const run = () =>
            save
              .mutateAsync({
                id: resource?.id,
                headers,
                body: { name: name.trim(), description: description.trim() },
              })
              .then(onClose);
          run().catch((failure: unknown) => {
            showError(failure, { title: t.saveError, retry: run });
          });
        }}
      >
        <PendingFieldset pending={pending}>
          <label className="resource-field">
            {t.name}
            <input
              required
              value={name}
              aria-invalid={nameTooLong}
              aria-describedby={nameTooLong ? "resource-name-error" : undefined}
              onChange={(event) => {
                setName(event.target.value);
              }}
            />
          </label>
          {nameTooLong && (
            <p id="resource-name-error" role="alert">
              {t.nameError}
            </p>
          )}
          <label className="resource-field">
            {t.description}
            <textarea
              value={description}
              aria-invalid={descriptionTooLong}
              aria-describedby={descriptionTooLong ? "resource-description-error" : undefined}
              onChange={(event) => {
                setDescription(event.target.value);
              }}
            />
          </label>
          {descriptionTooLong && (
            <p id="resource-description-error" role="alert">
              {t.descriptionError}
            </p>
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
        <div className="resource-editor-actions">
          <button
            type="button"
            className="resource-button is-outline"
            disabled={pending}
            onClick={onClose}
          >
            {t.cancel}
          </button>
          <button type="submit" className="resource-button" disabled={blocked}>
            {pending && <Spinner />}
            {resource ? t.save : t.create}
          </button>
        </div>
        <SlowNotice pending={pending} />
      </form>
    </dialog>
  );
}
