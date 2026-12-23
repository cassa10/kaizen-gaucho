import { useId, useState, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { TITLE_MAX } from "./NewProjectDialog";
import { projectEditFailure, useEditProject, type Project } from "./queries";

// Tras recortar los espacios, como el servidor (RN-67).
const DESCRIPTION_MAX = 5000;

interface EditProjectDialogProps {
  project: Project;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

/** Edición del título y la descripción de un proyecto. Los valores salen del proyecto una sola vez: un refresco de fondo no pisa lo escrito. Al cerrarse devuelve el foco al lápiz. */
export function EditProjectDialog({ project, returnFocusTo, onClose }: EditProjectDialogProps) {
  const id = useId();
  const [title, setTitle] = useState(project.title);
  const [description, setDescription] = useState(project.description ?? "");
  const edit = useEditProject(project.id);
  const showError = useErrorDialog();
  const pending = edit.isPending;
  const modal = useModalDialog({ returnFocusTo, onClose, pending });
  const trimmedTitle = title.trim();
  const trimmedDescription = description.trim();
  // El servidor cuenta runas: Array.from recorre code points, no unidades UTF-16 como .length.
  const titleTooLong = Array.from(trimmedTitle).length > TITLE_MAX;
  const descriptionTooLong = Array.from(trimmedDescription).length > DESCRIPTION_MAX;
  const blocked = trimmedTitle === "" || titleTooLong || descriptionTooLong || pending;
  const titleHintId = `${id}-title-hint`;
  const descriptionHintId = `${id}-description-hint`;

  function submit() {
    if (blocked) return;
    const body = {
      title: trimmedTitle,
      description: trimmedDescription === "" ? null : trimmedDescription,
    };
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
    const run = () => edit.mutateAsync(body).then(onClose);
    run().catch((error: unknown) => {
      showError(error, { title: strings.projectDetail.editErrorTitle, retry: run });
    });
  }

  return (
    <dialog {...modal} className="project-dialog" aria-labelledby={`${id}-heading`}>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <h2 id={`${id}-heading`} className="project-dialog-title">
          {strings.projectDetail.edit}
        </h2>
        <PendingFieldset pending={pending}>
          <div className="project-field">
            <label htmlFor={`${id}-title`}>{strings.projects.titleLabel}</label>
            <input
              id={`${id}-title`}
              type="text"
              autoComplete="off"
              required
              aria-invalid={titleTooLong}
              aria-describedby={titleTooLong ? titleHintId : undefined}
              value={title}
              onChange={(event) => {
                setTitle(event.target.value);
              }}
            />
            {titleTooLong && (
              <p id={titleHintId} className="project-hint">
                {strings.projects.titleTooLong}
              </p>
            )}
          </div>
          <div className="project-field">
            <label htmlFor={`${id}-description`}>{strings.projects.descriptionLabel}</label>
            <textarea
              id={`${id}-description`}
              rows={4}
              aria-invalid={descriptionTooLong}
              aria-describedby={descriptionTooLong ? descriptionHintId : undefined}
              value={description}
              onChange={(event) => {
                setDescription(event.target.value);
              }}
            />
            {descriptionTooLong && (
              <p id={descriptionHintId} className="project-hint">
                {strings.projectDetail.descriptionTooLong}
              </p>
            )}
          </div>
        </PendingFieldset>
        <ActionError error={edit.error} text={projectEditFailure} className="projects-error" />
        <div className="project-dialog-actions">
          <button type="submit" className="project-save" disabled={blocked}>
            {pending && <Spinner />}
            {pending ? strings.inbox.saving : strings.projectDetail.editSave}
          </button>
          <button type="button" className="project-cancel" disabled={pending} onClick={onClose}>
            {strings.projects.cancel}
          </button>
        </div>
        <SlowNotice pending={pending} />
      </form>
    </dialog>
  );
}
