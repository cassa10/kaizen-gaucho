import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { HttpError, useContexts } from "../inbox/queries";
import { isValidName } from "./SegmentsSection";
import { useFocusInvalid } from "./useFocusInvalid";
import { useDeleteContext, useRenameContext } from "./queries";

type Context = components["schemas"]["Context"];

/** Texto de un fallo al renombrar o borrar. Los 409 y el 404 tienen el suyo; un 422 de nombre trae su motivo; lo demás, el genérico. */
function failureText(error: unknown, generic: string): string {
  if (!error) return "";
  if (error instanceof HttpError) {
    if (error.code === "context-in-use") return strings.settings.contexts.errors.inUse;
    if (error.code === "context-system") return strings.settings.contexts.errors.system;
    if (error.code === "context-not-found") return strings.settings.contexts.errors.gone;
    if (error.fields.name !== undefined) return error.fields.name;
  }
  return generic;
}

/** Contextos del usuario. Los predefinidos se listan sin acciones; los propios se renombran y se borran si ninguna acción los usa (RN-42). */
export function ContextsSection() {
  const id = useId();
  const contexts = useContexts();
  const [deletions, setDeletions] = useState(0);
  const heading = useRef<HTMLHeadingElement>(null);
  // Tras borrar, el botón que abrió el diálogo sale del DOM: el foco va al título.
  useEffect(() => {
    if (deletions > 0) heading.current?.focus();
  }, [deletions]);
  return (
    <section className="settings-section" aria-labelledby={`${id}-heading`}>
      <h2 id={`${id}-heading`} className="settings-heading" ref={heading} tabIndex={-1}>
        {strings.settings.contexts.title}
      </h2>
      {contexts.isPending && <p role="status">{strings.settings.contexts.loading}</p>}
      {contexts.isError && (
        <p role="alert" className="settings-error">
          {strings.settings.contexts.loadError}
        </p>
      )}
      {contexts.data && (
        <>
          <p>{strings.settings.contexts.systemNote}</p>
          <ul className="settings-list">
            {contexts.data.map((context) =>
              context.is_system ? (
                <li key={context.id}>{context.name}</li>
              ) : (
                <CustomContextRow
                  key={context.id}
                  context={context}
                  onDeleted={() => {
                    setDeletions((count) => count + 1);
                  }}
                />
              ),
            )}
          </ul>
        </>
      )}
    </section>
  );
}

interface CustomContextRowProps {
  context: Context;
  onDeleted: () => void;
}

function CustomContextRow({ context, onDeleted }: CustomContextRowProps) {
  const id = useId();
  const [name, setName] = useState(context.name);
  const [deleting, setDeleting] = useState(false);
  const deleteButton = useRef<HTMLButtonElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const rename = useRenameContext();
  useFocusInvalid(formRef, rename.error);
  const trimmed = name.trim();
  const valid = isValidName(trimmed);
  const hint = !valid && name !== "" ? strings.settings.contexts.nameLength : "";
  const message = hint || failureText(rename.error, strings.settings.contexts.errors.save);

  // mutateAsync y no mutate: el refetch de onSettled puede desmontar la fila antes de que corran onSuccess/onError. 404: aviso al lector de pantalla y foco al título.
  async function submit() {
    try {
      await rename.mutateAsync({ id: context.id, name: trimmed });
    } catch (error) {
      if (error instanceof HttpError && error.code === "context-not-found") {
        announce(strings.settings.contexts.errors.gone);
        onDeleted();
      }
    }
  }

  return (
    <li>
      <form
        ref={formRef}
        className="settings-segment-form"
        onSubmit={(event) => {
          event.preventDefault();
          if (valid && !rename.isPending) void submit();
        }}
        onChange={() => {
          if (rename.isError) rename.reset();
        }}
      >
        <div className="settings-field">
          <label htmlFor={`${id}-name`}>{strings.settings.contexts.rowLabel(context.name)}</label>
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
        <div className="settings-segment-actions">
          <button type="submit" className="settings-primary" disabled={!valid || rename.isPending}>
            {rename.isPending ? strings.inbox.saving : strings.inbox.save}
          </button>
          <button
            type="button"
            className="settings-secondary"
            ref={deleteButton}
            aria-label={strings.settings.contexts.deleteLabel(context.name)}
            disabled={rename.isPending}
            onClick={() => {
              setDeleting(true);
            }}
          >
            {strings.settings.contexts.delete}
          </button>
        </div>
        {/* Contenedor siempre montado: los lectores de pantalla anuncian el texto que se agrega. */}
        <p role="status">{rename.isSuccess ? strings.settings.contexts.renamed : ""}</p>
      </form>
      {deleting && (
        <DeleteContextDialog
          context={context}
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

interface DeleteContextDialogProps {
  context: Context;
  returnFocusTo: RefObject<HTMLElement | null>;
  onDeleted: () => void;
  onClose: () => void;
}

/** Confirmación de borrado. Si el servidor lo rechaza (en uso o ajeno), el motivo queda a la vista en el diálogo. */
function DeleteContextDialog({
  context,
  returnFocusTo,
  onDeleted,
  onClose,
}: DeleteContextDialogProps) {
  const id = useId();
  const remove = useDeleteContext();
  const modal = useModalDialog({ returnFocusTo, onClose, pending: remove.isPending });
  const cancel = useRef<HTMLButtonElement>(null);
  // Después de abrirlo (el efecto de arriba va primero): el foco inicial es Cancelar, no lo destructivo.
  useEffect(() => {
    cancel.current?.focus();
  }, []);

  // mutateAsync y no mutate con onSuccess: el refetch de onSettled puede desmontar esta fila antes de que termine, y entonces el aviso y el foco no corren.
  async function confirm() {
    try {
      await remove.mutateAsync(context.id);
    } catch (error) {
      // 404: el contexto ya no existe y la lista lo saca. El aviso va al lector de pantalla y el foco al título; otros errores quedan en el diálogo.
      if (error instanceof HttpError && error.code === "context-not-found") {
        announce(strings.settings.contexts.errors.gone);
        onDeleted();
        onClose();
      }
      return;
    }
    announce(strings.settings.contexts.deleted(context.name));
    onDeleted();
    onClose();
  }

  return (
    <dialog
      {...modal}
      className="settings-dialog"
      aria-labelledby={`${id}-heading`}
      aria-describedby={`${id}-body`}
    >
      <h3 id={`${id}-heading`} className="settings-heading">
        {strings.settings.contexts.deleteTitle(context.name)}
      </h3>
      <p id={`${id}-body`}>{strings.settings.contexts.deleteBody}</p>
      {/* Contenedor siempre montado: los lectores de pantalla anuncian el motivo que se agrega. */}
      <p role="alert" className="settings-error">
        {remove.isError ? failureText(remove.error, strings.settings.contexts.errors.delete) : ""}
      </p>
      <div className="settings-dialog-actions">
        <button
          type="button"
          className="settings-danger"
          disabled={remove.isPending}
          onClick={() => {
            void confirm();
          }}
        >
          {remove.isPending ? strings.inbox.saving : strings.settings.contexts.confirmDelete}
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
