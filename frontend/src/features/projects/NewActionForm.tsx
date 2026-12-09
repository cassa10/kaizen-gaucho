import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { useContexts } from "../inbox/queries";
import { actionFailure, useCreateNextAction } from "./queries";

interface NewActionFormProps {
  projectId: string;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

/** Alta de una acción en el proyecto. Al cerrarse devuelve el foco al botón que lo abrió. */
export function NewActionForm({ projectId, returnFocusTo, onClose }: NewActionFormProps) {
  const id = useId();
  const [title, setTitle] = useState("");
  const [contextId, setContextId] = useState("");
  const titleRef = useRef<HTMLInputElement>(null);
  const contexts = useContexts();
  const create = useCreateNextAction();
  const trimmed = title.trim();
  const blocked = trimmed === "" || contextId === "" || create.isPending;
  const error = create.isError ? actionFailure(create.error) : null;

  useEffect(() => {
    const opener = returnFocusTo.current;
    return () => {
      opener?.focus();
    };
  }, [returnFocusTo]);

  // Tocar cualquier campo da por leído el error del intento anterior.
  function edited() {
    if (create.isError) create.reset();
  }

  function submit() {
    if (blocked) return;
    create.mutate(
      { title: trimmed, context_id: contextId, project_id: projectId },
      {
        // Queda listo para la acción siguiente: el foco vuelve al título, que es lo que se escribe.
        onSuccess: () => {
          setTitle("");
          setContextId("");
          titleRef.current?.focus();
        },
      },
    );
  }

  return (
    <form
      className="project-action-form"
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
    >
      <div className="project-field">
        <label htmlFor={`${id}-title`}>{strings.projectDetail.actionTitleLabel}</label>
        <input
          ref={titleRef}
          id={`${id}-title`}
          type="text"
          autoComplete="off"
          autoFocus
          required
          value={title}
          onChange={(event) => {
            setTitle(event.target.value);
            edited();
          }}
        />
        {/* Contenedor siempre montado: los lectores de pantalla anuncian el texto que se agrega. */}
        <p role="alert" className="project-action-error">
          {error ?? ""}
        </p>
      </div>
      <div className="project-field">
        <label htmlFor={`${id}-context`}>{strings.projectDetail.actionContextLabel}</label>
        <select
          id={`${id}-context`}
          required
          value={contextId}
          onChange={(event) => {
            setContextId(event.target.value);
            edited();
          }}
        >
          <option value="" disabled>
            {strings.inbox.contextPlaceholder}
          </option>
          {contexts.data?.map((context) => (
            <option key={context.id} value={context.id}>
              {context.name}
            </option>
          ))}
        </select>
        {contexts.isError && (
          <p role="alert" className="projects-error">
            {strings.inbox.errors.contexts}
          </p>
        )}
      </div>
      <div className="project-dialog-actions">
        <button type="submit" className="project-save" disabled={blocked}>
          {strings.projectDetail.actionSave}
        </button>
        <button
          type="button"
          className="project-cancel"
          disabled={create.isPending}
          onClick={onClose}
        >
          {strings.projects.cancel}
        </button>
      </div>
    </form>
  );
}
