import { useId, useState, type RefObject } from "react";
import { classifyError } from "../../shared/lib/classifyError";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { HttpError } from "../inbox/queries";
import type { Note } from "../learning/noteQueries";
import { usePlaceLists } from "../learning/PlaceDialog";
import { OpenActionsError, useUpdateProjectStatus, type ProjectStatus } from "./queries";

const t = strings.projectDetail.closeDialog;
const GROUPS = ["area", "resource"] as const;

interface CloseProjectDialogProps {
  projectId: string;
  status: ProjectStatus;
  openActions: number;
  notes: Note[];
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

/** Cierre de un proyecto con acciones abiertas o notas (RN-31, RN-72). Al cerrarse devuelve el foco al select de estado. */
export function CloseProjectDialog({
  projectId,
  status,
  openActions: initialOpenActions,
  notes,
  returnFocusTo,
  onClose,
}: CloseProjectDialogProps) {
  const id = useId();
  const save = useUpdateProjectStatus(projectId);
  const showError = useErrorDialog();
  const pending = save.isPending;
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  const lists = usePlaceLists();
  const [openActions, setOpenActions] = useState(initialOpenActions);
  // Por id de nota: "archive", "area:<id>" o "resource:<id>"; sin entrada, decidir después.
  const [choices, setChoices] = useState<Record<string, string>>({});

  const offered = new Set([
    "archive",
    ...GROUPS.flatMap((type) => lists[type].options.map((option) => `${type}:${option.id}`)),
  ]);
  // Un área o recurso que ya no se ofrece cuenta como sin decidir.
  const choiceFor = (noteId: string) => (offered.has(choices[noteId]) ? choices[noteId] : "");

  const error = save.error instanceof OpenActionsError ? null : save.error;
  const info = error ? classifyError(error) : undefined;

  function confirm() {
    const moves = notes.flatMap((note) => {
      const [type, placeId] = choiceFor(note.id).split(":");
      if (!type) return [];
      const place = { type: type as "area" | "resource" | "archive" };
      return [{ id: note.id, place: placeId ? { ...place, id: placeId } : place }];
    });
    const input = {
      status,
      close_open_actions: openActions > 0,
      ...(moves.length > 0 && { notes: moves }),
    };
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
    const run = () =>
      save.mutateAsync(input).then(onClose, (failure: unknown) => {
        // El 409 no es un fallo: actualiza el conteo y vuelve a preguntar.
        if (!(failure instanceof OpenActionsError)) throw failure;
        setOpenActions(failure.openActions);
      });
    run().catch((failure: unknown) => {
      showError(failure, { title: strings.projectDetail.statusErrorTitle, retry: run });
    });
  }

  return (
    <dialog {...dialog} className="project-dialog" aria-labelledby={`${id}-heading`}>
      <h2 id={`${id}-heading`} className="project-dialog-title">
        {t.title}
      </h2>
      {/* Región fija: un 409 cambia el conteo con el diálogo abierto y tiene que anunciarse. */}
      <div role="status">{openActions > 0 && <p>{t.question(openActions)}</p>}</div>
      {notes.length > 0 && (
        <PendingFieldset pending={pending}>
          <div className="project-close-notes">
            <p id={`${id}-notes`}>{t.notesQuestion(notes.length)}</p>
            {GROUPS.map(
              (type) =>
                lists[type].queries.some(
                  (query) => !query.isPending && query.data === undefined,
                ) && (
                  <p key={type} role="alert">
                    {strings.notes.place.loadError[type]}
                  </p>
                ),
            )}
            <button
              type="button"
              className="project-cancel"
              onClick={() => {
                setChoices(Object.fromEntries(notes.map((note) => [note.id, "archive"])));
              }}
            >
              {t.archiveAll}
            </button>
            <ul aria-labelledby={`${id}-notes`}>
              {notes.map((note) => (
                <li key={note.id} className="project-field">
                  <label htmlFor={`${id}-${note.id}`}>{note.title}</label>
                  <select
                    id={`${id}-${note.id}`}
                    value={choiceFor(note.id)}
                    onChange={(event) => {
                      setChoices({ ...choices, [note.id]: event.target.value });
                    }}
                  >
                    <option value="">{t.later}</option>
                    <option value="archive">{strings.notes.place.names.archive}</option>
                    {GROUPS.map(
                      (type) =>
                        lists[type].options.length > 0 && (
                          <optgroup key={type} label={strings.notes.filters[type]}>
                            {lists[type].options.map((option) => (
                              <option key={option.id} value={`${type}:${option.id}`}>
                                {option.name}
                              </option>
                            ))}
                          </optgroup>
                        ),
                    )}
                  </select>
                </li>
              ))}
            </ul>
            <p className="project-close-hint">{t.laterHint}</p>
          </div>
        </PendingFieldset>
      )}
      {info?.display === "form" && (
        <p role="alert" className="projects-error">
          {error instanceof HttpError && error.reason
            ? error.reason
            : strings.projectDetail.statusError}
        </p>
      )}
      {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
      <div className="project-dialog-actions">
        <button
          type="button"
          className="project-save"
          disabled={pending}
          aria-busy={pending}
          onClick={confirm}
        >
          {pending && <Spinner />}
          {t.confirm}
        </button>
        <button type="button" className="project-cancel" disabled={pending} onClick={onClose}>
          {strings.projects.cancel}
        </button>
      </div>
      <SlowNotice pending={pending} />
    </dialog>
  );
}
