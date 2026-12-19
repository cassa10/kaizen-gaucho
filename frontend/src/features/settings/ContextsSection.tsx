import { SettingsGroup } from "./SettingsGroup";
import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import type { components } from "../../api/generated/schema";
import { Icon } from "../../shared/ui/Icon";
import { ContextColorPicker } from "../../shared/ui/ContextColorPicker";
import type { ContextColor } from "../../shared/lib/contextColors";
import { classifyError } from "../../shared/lib/classifyError";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ActionWarning } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { Skeleton } from "../../shared/ui/Skeleton";
import { HttpError, useContexts } from "../inbox/queries";
import { isValidName } from "./SegmentsSection";
import { useFocusInvalid } from "./useFocusInvalid";
import { useDeleteContext, useUpdateContext } from "./queries";

type Context = components["schemas"]["Context"];

/** Texto de un fallo al guardar o borrar. Los 409 y el 404 tienen el suyo; un 422 de nombre o de color trae su motivo; lo demás, el genérico. Un 5xx lo cuenta el diálogo y un 401 o un 429, el aviso amarillo. */
function failureText(error: unknown, generic: string): string {
  if (!error || classifyError(error).display !== "form") return "";
  if (error instanceof HttpError) {
    if (error.code === "context-in-use") return strings.settings.contexts.errors.inUse;
    if (error.code === "context-system") return strings.settings.contexts.errors.system;
    if (error.code === "context-not-found") return strings.settings.contexts.errors.gone;
    if (error.fields.name !== undefined) return error.fields.name;
    if (error.fields.color !== undefined) return error.fields.color;
  }
  return generic;
}

/** Contextos del usuario. Los predefinidos solo cambian de color; los propios se renombran y se borran si ninguna acción los usa (RN-42, RN-51). */
export function ContextsSection() {
  const contexts = useContexts();
  const [deletions, setDeletions] = useState(0);
  const heading = useRef<HTMLHeadingElement>(null);
  // Tras borrar, el botón que abrió el diálogo sale del DOM: el foco va al título.
  useEffect(() => {
    if (deletions > 0) heading.current?.focus();
  }, [deletions]);
  return (
    <SettingsGroup title={strings.settings.contexts.title} headingRef={heading} initiallyOpen>
      {contexts.isPending && <Skeleton label={strings.settings.contexts.loading} rows={3} />}
      {contexts.data && (
        <>
          <p className="settings-help">{strings.settings.contexts.systemNote}</p>
          <ul className="settings-list">
            {contexts.data.map((context, index) => (
              <ContextRow
                key={context.id}
                context={context}
                initiallyOpen={index === 0}
                onDeleted={() => {
                  setDeletions((count) => count + 1);
                }}
              />
            ))}
          </ul>
        </>
      )}
    </SettingsGroup>
  );
}

interface ContextRowProps {
  context: Context;
  initiallyOpen: boolean;
  onDeleted: () => void;
}

/** Fila de un contexto. El predefinido solo cambia de color; el propio cambia nombre y color en el mismo formulario. */
function ContextRow({ context, initiallyOpen, onDeleted }: ContextRowProps) {
  const id = useId();
  const [name, setName] = useState(context.name);
  const [color, setColor] = useState<ContextColor>(context.color);
  // Lo último guardado (o lo que trajo la lista al montar). El borrador se compara con esto y no con la lista: un renombre de otro dispositivo que llegue en un refetch no se pisa.
  const [saved, setSaved] = useState({ name: context.name, color: context.color });
  const [deleting, setDeleting] = useState(false);
  const deleteButton = useRef<HTMLButtonElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const update = useUpdateContext();
  const showError = useErrorDialog();
  useFocusInvalid(formRef, update.error);
  const trimmed = name.trim();
  // Un predefinido no manda nombre: no hay nada que validar.
  const valid = context.is_system || isValidName(trimmed);
  // Solo viaja lo que el usuario cambió respecto de lo guardado: el nombre de la lista puede ser un renombre de otro dispositivo.
  const renamed = !context.is_system && trimmed !== saved.name;
  const recolored = color !== saved.color;
  const changed = renamed || recolored;
  const hint = !valid && name !== "" ? strings.settings.contexts.nameLength : "";
  // Solo un error del nombre marca el campo (y lleva el foco): un 422 de color o un 409 quedan en el aviso.
  const nameInvalid =
    hint !== "" || (update.error instanceof HttpError && update.error.fields.name !== undefined);
  const message = hint || failureText(update.error, strings.settings.contexts.errors.save);

  // mutateAsync y no mutate: el refetch de onSettled puede desmontar la fila antes de que corran onSuccess/onError. 404: aviso al lector de pantalla y foco al título.
  function submit() {
    const run = () =>
      update
        .mutateAsync({
          id: context.id,
          ...(renamed ? { name: trimmed } : {}),
          ...(recolored ? { color } : {}),
        })
        .then(
          (updated) => {
            setSaved({ name: updated.name, color: updated.color });
          },
          (error: unknown) => {
            if (!(error instanceof HttpError && error.code === "context-not-found")) throw error;
            announce(strings.settings.contexts.errors.gone);
            onDeleted();
          },
        );
    run().catch((error: unknown) => {
      showError(error, { title: strings.settings.contexts.errors.saveTitle, retry: run });
    });
  }

  return (
    <li>
      <details className="settings-context" open={initiallyOpen}>
        <summary>
          <span className="settings-context-name">
            <span
              className="settings-dot"
              style={{ backgroundColor: `var(--ctx-${context.color})` }}
            />
            {context.name}
            {context.is_system && <Icon name="lock" />}
          </span>
          {!context.is_system && <Icon name="pencil" />}
          <Icon name="next" />
        </summary>
        <form
          ref={formRef}
          className="settings-segment-form"
          onSubmit={(event) => {
            event.preventDefault();
            if (valid && changed && !update.isPending) submit();
          }}
          onChange={() => {
            if (!update.isPending) update.reset();
          }}
        >
          <PendingFieldset pending={update.isPending}>
            {!context.is_system && (
              <div className="settings-field">
                <label htmlFor={`${id}-name`}>
                  {strings.settings.contexts.rowLabel(context.name)}
                </label>
                <input
                  id={`${id}-name`}
                  type="text"
                  autoComplete="off"
                  value={name}
                  aria-invalid={nameInvalid}
                  aria-describedby={nameInvalid ? `${id}-error` : undefined}
                  onChange={(event) => {
                    setName(event.target.value);
                  }}
                />
              </div>
            )}
            <ContextColorPicker
              name={context.name}
              color={color}
              onChange={setColor}
              preview={false}
            />
            <span className="settings-help">{strings.contextColors[color]}</span>
          </PendingFieldset>
          <p id={`${id}-error`} role="alert" className="settings-error">
            {message}
          </p>
          <ActionWarning error={update.error} />
          <div className="settings-segment-actions">
            <button
              type="submit"
              className="settings-primary"
              disabled={!valid || !changed || update.isPending}
            >
              {update.isPending && <Spinner />}
              {update.isPending ? strings.inbox.saving : strings.inbox.save}
            </button>
            {!context.is_system && (
              <button
                type="button"
                className="settings-secondary"
                ref={deleteButton}
                aria-label={strings.settings.contexts.deleteLabel(context.name)}
                disabled={update.isPending}
                onClick={() => {
                  setDeleting(true);
                }}
              >
                {strings.settings.contexts.delete}
              </button>
            )}
          </div>
          {/* Contenedor siempre montado: los lectores de pantalla anuncian el texto que se agrega. */}
          <p role="status">{update.isSuccess ? strings.settings.contexts.saved : ""}</p>
          <SlowNotice pending={update.isPending} />
        </form>
      </details>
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
      remove.mutateAsync(context.id).then(
        () => {
          announce(strings.settings.contexts.deleted(context.name));
          onDeleted();
          onClose();
        },
        (error: unknown) => {
          // 404: el contexto ya no existe y la lista lo saca. El aviso va al lector de pantalla y el foco al título; otros errores quedan en el diálogo o en el de error.
          if (!(error instanceof HttpError && error.code === "context-not-found")) throw error;
          announce(strings.settings.contexts.errors.gone);
          onDeleted();
          onClose();
        },
      );
    run().catch((error: unknown) => {
      showError(error, { title: strings.settings.contexts.errors.deleteTitle, retry: run });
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
        {strings.settings.contexts.deleteTitle(context.name)}
      </h3>
      <p id={`${id}-body`}>{strings.settings.contexts.deleteBody}</p>
      {/* Contenedor siempre montado: los lectores de pantalla anuncian el motivo que se agrega. */}
      <p role="alert" className="settings-error">
        {remove.isError ? failureText(remove.error, strings.settings.contexts.errors.delete) : ""}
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
