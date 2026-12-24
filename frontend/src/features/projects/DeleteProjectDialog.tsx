import { useEffect, useRef, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { SlowNotice, Spinner } from "../../shared/ui/Pending";
import { OPTIONAL } from "../../state/optionalQuery";
import { useNotes } from "../learning/noteQueries";
import { useDeleteProject, type Project } from "./queries";

interface DeleteProjectDialogProps {
  project: Project;
  returnFocusTo: RefObject<HTMLElement | null>;
  onDeleted: () => void;
  onClose: () => void;
}

/** Confirmación para eliminar un proyecto. Cancelar no hace nada; con el proyecto borrado, onDeleted lleva al listado. Cancelar tiene el foco inicial. */
export function DeleteProjectDialog({
  project,
  returnFocusTo,
  onDeleted,
  onClose,
}: DeleteProjectDialogProps) {
  const remove = useDeleteProject(project.id);
  const showError = useErrorDialog();
  const notes =
    useNotes(OPTIONAL).data?.notes.filter(
      (note) => note.place.type === "project" && note.place.id === project.id,
    ).length ?? 0;
  const pending = remove.isPending;
  const modal = useModalDialog({ returnFocusTo, onClose, pending });
  const cancel = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    cancel.current?.focus();
  }, []);

  function confirm() {
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
    const run = () => remove.mutateAsync().then(onDeleted);
    run().catch((error: unknown) => {
      showError(error, { title: strings.projectDetail.removeErrorTitle, retry: run });
    });
  }

  return (
    <dialog
      {...modal}
      className="project-dialog"
      aria-labelledby="project-delete-title"
      aria-describedby="project-delete-description"
    >
      <h2 id="project-delete-title" className="project-dialog-title">
        {strings.projectDetail.removeTitle(project.title)}
      </h2>
      <p id="project-delete-description" className="project-delete-text">
        {strings.projectDetail.removeConsequence}
        {notes > 0 && ` ${strings.notes.kept(notes)}`}
      </p>
      <ActionError
        error={remove.error}
        text={() => strings.projectDetail.removeError}
        className="projects-error"
      />
      <div className="project-dialog-actions">
        <button
          ref={cancel}
          type="button"
          className="project-cancel"
          disabled={pending}
          onClick={onClose}
        >
          {strings.projects.cancel}
        </button>
        <button
          type="button"
          className="project-save destructive"
          aria-busy={pending}
          disabled={pending}
          onClick={confirm}
        >
          {pending && <Spinner />}
          {pending ? strings.projectDetail.removing : strings.projectDetail.removeConfirm}
        </button>
      </div>
      <SlowNotice pending={pending} />
    </dialog>
  );
}
