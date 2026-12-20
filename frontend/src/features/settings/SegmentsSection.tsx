import { Icon } from "../../shared/ui/Icon";
import { SettingsGroup } from "./SettingsGroup";
import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import type { components } from "../../api/generated/schema";
import { classifyError } from "../../shared/lib/classifyError";
import { creation } from "../../api/creation";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ActionWarning } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { Skeleton } from "../../shared/ui/Skeleton";
import { HttpError } from "../inbox/queries";
import { useSegments } from "../kanban/queries";
import { useFocusInvalid } from "./useFocusInvalid";
import { useCreateSegment, useDeleteSegment, useRenameSegment } from "./queries";

type Segment = components["schemas"]["Segment"];

// Mismo criterio que el servidor: tras recortar, de 1 a 60 puntos de código.
const NAME_MAX = 60;

/** Array.from cuenta puntos de código, como el servidor, y no unidades UTF-16 como .length. */
export function isValidName(trimmed: string): boolean {
  const length = Array.from(trimmed).length;
  return length >= 1 && length <= NAME_MAX;
}

/** Texto de un fallo al guardar o borrar. Los 409 y el 404 tienen el suyo; un 422 de nombre trae su motivo; lo demás, el genérico. Un 5xx lo cuenta el diálogo y un 401 o un 429, el aviso amarillo. */
function failureText(error: unknown, generic: string): string {
  if (!error || classifyError(error).display !== "form") return "";
  if (error instanceof HttpError) {
    if (error.code === "segment-in-use") return strings.settings.segments.errors.inUse;
    if (error.code === "last-segment") return strings.settings.segments.errors.last;
    if (error.code === "segment-not-found") return strings.settings.segments.errors.gone;
    if (error.fields.name !== undefined) return error.fields.name;
  }
  return generic;
}

/** Segmentos del usuario: renombrar y borrar cada uno, y agregar uno al final (RN-41). */
export function SegmentsSection() {
  const segments = useSegments();
  const [deletions, setDeletions] = useState(0);
  const heading = useRef<HTMLHeadingElement>(null);
  // Tras borrar, el botón que abrió el diálogo sale del DOM: el foco va al título.
  useEffect(() => {
    if (deletions > 0) heading.current?.focus();
  }, [deletions]);
  return (
    <SettingsGroup
      title={strings.settings.segments.title}
      headingRef={heading}
      initiallyOpen={false}
    >
      {segments.isPending && <Skeleton label={strings.settings.segments.loading} rows={2} />}
      {segments.data && (
        <ul className="settings-list settings-segments">
          {segments.data.map((segment) => (
            <SegmentRow
              key={segment.id}
              segment={segment}
              onDeleted={() => {
                setDeletions((count) => count + 1);
              }}
            />
          ))}
        </ul>
      )}
      <details className="settings-create">
        <summary>
          <Icon name="plus" />
          {strings.settings.segments.create}
        </summary>
        <NewSegmentForm />
      </details>
    </SettingsGroup>
  );
}

interface SegmentRowProps {
  segment: Segment;
  onDeleted: () => void;
}

function SegmentRow({ segment, onDeleted }: SegmentRowProps) {
  const id = useId();
  const [name, setName] = useState(segment.name);
  const [deleting, setDeleting] = useState(false);
  const deleteButton = useRef<HTMLButtonElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const rename = useRenameSegment();
  const showError = useErrorDialog();
  useFocusInvalid(formRef, rename.error);
  const trimmed = name.trim();
  const valid = isValidName(trimmed);
  const hint = !valid && name !== "" ? strings.settings.segments.nameLength : "";
  const message = hint || failureText(rename.error, strings.settings.segments.errors.save);

  // mutateAsync y no mutate: el refetch de onSettled puede desmontar la fila antes de que corran onSuccess/onError. 404: aviso al lector de pantalla y foco al título.
  function submit() {
    const run = () =>
      rename.mutateAsync({ id: segment.id, name: trimmed }).catch((error: unknown) => {
        if (!(error instanceof HttpError && error.code === "segment-not-found")) throw error;
        announce(strings.settings.segments.errors.gone);
        onDeleted();
      });
    run().catch((error: unknown) => {
      showError(error, { title: strings.settings.segments.errors.saveTitle, retry: run });
    });
  }

  return (
    <li className="settings-segment">
      <details>
        <summary aria-label={strings.settings.segments.edit(segment.name)}>
          {segment.name}
          <Icon name="pencil" />
        </summary>
        <form
          ref={formRef}
          className="settings-segment-form"
          onSubmit={(event) => {
            event.preventDefault();
            if (valid && !rename.isPending) submit();
          }}
          onChange={() => {
            if (!rename.isPending) rename.reset();
          }}
        >
          <PendingFieldset pending={rename.isPending} hasLiveRegions>
            <div className="settings-field">
              <label htmlFor={`${id}-name`}>
                {strings.settings.segments.rowLabel(segment.name)}
              </label>
              <input
                id={`${id}-name`}
                type="text"
                autoComplete="off"
                value={name}
                aria-invalid={message !== ""}
                aria-describedby={`${id}-error`}
                onChange={(event) => {
                  setName(event.target.value);
                }}
              />
              <p id={`${id}-error`} role="alert" className="settings-error">
                {message}
              </p>
            </div>
          </PendingFieldset>
          <ActionWarning error={rename.error} />
          <div className="settings-segment-actions">
            <button
              type="submit"
              className="settings-primary"
              disabled={!valid || rename.isPending}
              aria-busy={rename.isPending}
            >
              {rename.isPending && <Spinner />}
              {rename.isPending ? strings.inbox.saving : strings.inbox.save}
            </button>
          </div>
          <SlowNotice pending={rename.isPending} />
          {/* Contenedor siempre montado: los lectores de pantalla anuncian el texto que se agrega. */}
          <p role="status">{rename.isSuccess ? strings.settings.segments.renamed : ""}</p>
        </form>
      </details>
      <button
        type="button"
        className="settings-remove"
        ref={deleteButton}
        aria-label={strings.settings.segments.deleteLabel(segment.name)}
        disabled={rename.isPending}
        onClick={() => {
          setDeleting(true);
        }}
      >
        <Icon name="plus" />
      </button>

      {deleting && (
        <DeleteSegmentDialog
          segment={segment}
          returnFocusTo={deleteButton}
          onDeleted={onDeleted}
          onClose={() => {
            setDeleting(false);
          }}
        />
      )}
    </li>
  );
}

interface DeleteSegmentDialogProps {
  segment: Segment;
  returnFocusTo: RefObject<HTMLElement | null>;
  onDeleted: () => void;
  onClose: () => void;
}

/** Confirmación de borrado. Si el servidor lo rechaza (en uso, el último o ajeno), el motivo queda a la vista en el diálogo. */
function DeleteSegmentDialog({
  segment,
  returnFocusTo,
  onDeleted,
  onClose,
}: DeleteSegmentDialogProps) {
  const id = useId();
  const remove = useDeleteSegment();
  const showError = useErrorDialog();
  const modal = useModalDialog({ returnFocusTo, onClose, pending: remove.isPending });
  const cancel = useRef<HTMLButtonElement>(null);
  // Después de abrirlo (el efecto de arriba va primero): el foco inicial es Cancelar, no lo destructivo.
  useEffect(() => {
    cancel.current?.focus();
  }, []);

  // mutateAsync y no mutate con onSuccess: el refetch de onSettled puede desmontar esta fila antes de que termine, y entonces el aviso y el foco no corren.
  function confirm() {
    const run = () =>
      remove.mutateAsync(segment.id).then(
        () => {
          announce(strings.settings.segments.deleted(segment.name));
          onDeleted();
          onClose();
        },
        (error: unknown) => {
          // 404: el segmento ya no existe y la lista lo saca. El aviso va al lector de pantalla y el foco al título; otros errores quedan en el diálogo o en el de error.
          if (!(error instanceof HttpError && error.code === "segment-not-found")) throw error;
          announce(strings.settings.segments.errors.gone);
          onDeleted();
          onClose();
        },
      );
    run().catch((error: unknown) => {
      showError(error, { title: strings.settings.segments.errors.deleteTitle, retry: run });
    });
  }

  return (
    <dialog
      {...modal}
      className="settings-dialog"
      aria-labelledby={`${id}-heading`}
      aria-describedby={`${id}-body`}
    >
      <h3 id={`${id}-heading`} className="settings-heading">
        {strings.settings.segments.deleteTitle(segment.name)}
      </h3>
      <p id={`${id}-body`}>{strings.settings.segments.deleteBody}</p>
      {/* Contenedor siempre montado: los lectores de pantalla anuncian el motivo que se agrega. */}
      <p role="alert" className="settings-error">
        {remove.isError ? failureText(remove.error, strings.settings.segments.errors.delete) : ""}
      </p>
      <ActionWarning error={remove.error} />
      <div className="settings-dialog-actions">
        <button
          type="button"
          className="settings-danger"
          disabled={remove.isPending}
          onClick={confirm}
        >
          {remove.isPending && <Spinner />}
          {remove.isPending ? strings.inbox.saving : strings.settings.segments.confirmDelete}
        </button>
        <button
          ref={cancel}
          type="button"
          className="settings-secondary"
          disabled={remove.isPending}
          onClick={onClose}
        >
          {strings.inbox.cancel}
        </button>
      </div>
    </dialog>
  );
}

/** Alta de un segmento: se agrega al final de la lista. */
function NewSegmentForm() {
  const id = useId();
  const [name, setName] = useState("");
  const formRef = useRef<HTMLFormElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const create = useCreateSegment();
  const showError = useErrorDialog();
  useFocusInvalid(formRef, create.error);
  const trimmed = name.trim();
  // El campo está bajo el fieldset que se deshabilita mientras se envía: el foco vuelve cuando la mutación terminó y el campo ya está habilitado.
  useEffect(() => {
    if (create.isSuccess) input.current?.focus();
  }, [create.isSuccess]);
  const valid = isValidName(trimmed);
  const hint = !valid && name !== "" ? strings.settings.segments.nameLength : "";
  const message = hint || failureText(create.error, strings.settings.segments.errors.save);

  return (
    <form
      ref={formRef}
      className="settings-segment-form"
      onSubmit={(event) => {
        event.preventDefault();
        if (valid && !create.isPending) {
          // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
          const request = creation({ name: trimmed });
          const run = () =>
            create.mutateAsync(request).then(() => {
              setName("");
            });
          run().catch((error: unknown) => {
            showError(error, { title: strings.settings.segments.errors.createTitle, retry: run });
          });
        }
      }}
      onChange={() => {
        if (create.isError) create.reset();
      }}
    >
      <PendingFieldset pending={create.isPending} hasLiveRegions>
        <div className="settings-field">
          <label htmlFor={`${id}-name`}>{strings.settings.segments.newLabel}</label>
          <input
            ref={input}
            id={`${id}-name`}
            type="text"
            autoComplete="off"
            value={name}
            aria-invalid={message !== ""}
            aria-describedby={`${id}-error`}
            onChange={(event) => {
              setName(event.target.value);
            }}
          />
          <p id={`${id}-error`} role="alert" className="settings-error">
            {message}
          </p>
        </div>
      </PendingFieldset>
      <ActionWarning error={create.error} />
      <p role="status">{create.isSuccess ? strings.settings.segments.created : ""}</p>
      <button
        type="submit"
        className="settings-primary"
        disabled={!valid || create.isPending}
        aria-busy={create.isPending}
      >
        {create.isPending && <Spinner />}
        {create.isPending ? strings.inbox.saving : strings.settings.segments.create}
      </button>
      <SlowNotice pending={create.isPending} />
    </form>
  );
}
