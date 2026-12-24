import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import { classifyError } from "../../shared/lib/classifyError";
import { creation } from "../../api/creation";
import { strings } from "../../shared/lib/i18n";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { Skeleton } from "../../shared/ui/Skeleton";
import { useSegments } from "../kanban/queries";
import { useSettings } from "../settings/queries";
import { isSegmentGone, projectFailure, useCreateProject } from "./queries";
import { OPTIONAL } from "../../state/optionalQuery";

type NewStatus = "active" | "future";
const STATUSES: NewStatus[] = ["active", "future"];
// Mismo criterio que el servidor: tras recortar, de 1 a 200 caracteres.
export const TITLE_MAX = 200;

interface NewProjectDialogProps {
  returnFocusTo: RefObject<HTMLElement | null>;
  onCreated: (status: NewStatus) => void;
  onClose: () => void;
}

/** Alta de un proyecto. Al cerrarse devuelve el foco al botón que la abrió. */
export function NewProjectDialog({ returnFocusTo, onCreated, onClose }: NewProjectDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const id = useId();
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  // null: todavía no se eligió, rige el segmento por defecto.
  const [chosenSegmentId, setChosenSegmentId] = useState<string | null>(null);
  const [targetDate, setTargetDate] = useState("");
  const [status, setStatus] = useState<NewStatus>("active");
  const segments = useSegments(OPTIONAL);
  const settings = useSettings(OPTIONAL);
  const showError = useErrorDialog();
  // El aviso y el cambio de pestaña van en el hook: corren aunque el diálogo ya no esté.
  const create = useCreateProject((body) => {
    announce(strings.projects.created(body.title));
    onCreated(body.status ?? "active");
  });
  const trimmed = title.trim();
  // El servidor cuenta runas: Array.from recorre code points, no unidades UTF-16 como .length.
  const tooLong = Array.from(trimmed).length > TITLE_MAX;
  // Sin elección rige el segmento por defecto. Si el segmento ya no está, queda vacío: no se pasa a otro en silencio.
  const picked = chosenSegmentId ?? settings.data?.default_segment_id ?? "";
  const segmentId = segments.data?.some((segment) => segment.id === picked) ? picked : "";
  const blocked = trimmed === "" || tooLong || segmentId === "" || create.isPending;
  const info = create.isError ? classifyError(create.error) : undefined;
  const titleHintId = `${id}-title-hint`;

  useEffect(() => {
    const dialog = dialogRef.current;
    const opener = returnFocusTo.current;
    dialog?.showModal();
    return () => {
      dialog?.close();
      opener?.focus();
    };
  }, [returnFocusTo]);

  // Tocar cualquier campo da por leído el error del intento anterior.
  function edited() {
    if (create.isError) create.reset();
  }

  function submit() {
    if (blocked) return;
    const trimmedDescription = description.trim();
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
    const request = creation({
      title: trimmed,
      segment_id: segmentId,
      status,
      description: trimmedDescription === "" ? undefined : trimmedDescription,
      target_date: targetDate === "" ? undefined : targetDate,
    });
    const run = () =>
      create.mutateAsync(request).then(onClose, (failure: unknown) => {
        // El segmento ya no existe: se borra la elección para que Crear exija otro.
        if (isSegmentGone(failure)) setChosenSegmentId("");
        throw failure;
      });
    run().catch((error: unknown) => {
      showError(error, { title: strings.projects.errors.saveTitle, retry: run });
    });
  }

  return (
    <dialog
      ref={dialogRef}
      className="project-dialog"
      aria-labelledby={`${id}-heading`}
      onCancel={(event) => {
        // Esc llega como cancel: el padre desmonta el diálogo, que cierra y devuelve el foco.
        // Con el alta en vuelo no se cierra: el pedido sigue y el resultado se perdería de vista.
        event.preventDefault();
        if (!create.isPending) onClose();
      }}
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <h2 id={`${id}-heading`} className="project-dialog-title">
          {strings.projects.dialogTitle}
        </h2>
        <PendingFieldset pending={create.isPending}>
          <div className="project-field">
            <label htmlFor={`${id}-title`}>{strings.projects.titleLabel}</label>
            <input
              id={`${id}-title`}
              type="text"
              autoComplete="off"
              required
              aria-invalid={tooLong}
              aria-describedby={tooLong ? titleHintId : undefined}
              value={title}
              onChange={(event) => {
                setTitle(event.target.value);
                edited();
              }}
            />
            {tooLong && (
              <p id={titleHintId} className="project-hint">
                {strings.projects.titleTooLong}
              </p>
            )}
          </div>
          <div className="project-field">
            <label htmlFor={`${id}-description`}>{strings.projects.descriptionLabel}</label>
            <textarea
              id={`${id}-description`}
              rows={3}
              value={description}
              onChange={(event) => {
                setDescription(event.target.value);
                edited();
              }}
            />
          </div>
          <div className="project-field">
            <label htmlFor={`${id}-segment`}>{strings.projects.segmentLabel}</label>
            <select
              id={`${id}-segment`}
              required
              value={segmentId}
              onChange={(event) => {
                setChosenSegmentId(event.target.value);
                edited();
              }}
            >
              <option value="" disabled>
                {strings.projects.segmentPlaceholder}
              </option>
              {segments.data?.map((segment) => (
                <option key={segment.id} value={segment.id}>
                  {segment.name}
                </option>
              ))}
            </select>
            {segments.isPending && <Skeleton label={strings.projects.segmentsLoading} rows={1} />}
            {segments.isError && (
              <p role="alert" className="projects-error">
                {strings.inbox.errors.segments}
              </p>
            )}
          </div>
          <div className="project-field">
            <label htmlFor={`${id}-date`}>{strings.projects.targetDateLabel}</label>
            <input
              id={`${id}-date`}
              type="date"
              value={targetDate}
              onChange={(event) => {
                setTargetDate(event.target.value);
                edited();
              }}
            />
          </div>
          <fieldset className="project-field">
            <legend>{strings.projects.statusLabel}</legend>
            {STATUSES.map((value) => (
              <label key={value} className="project-choice">
                <input
                  type="radio"
                  name={`${id}-status`}
                  value={value}
                  checked={status === value}
                  onChange={() => {
                    setStatus(value);
                    edited();
                  }}
                />
                {strings.projects.status[value]}
              </label>
            ))}
          </fieldset>
        </PendingFieldset>
        {/* Contenedor siempre montado: los lectores de pantalla anuncian el texto que se agrega. */}
        <p role="alert">{info?.display === "form" ? projectFailure(create.error) : ""}</p>
        {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
        <div className="project-dialog-actions">
          <button type="submit" className="project-save" disabled={blocked}>
            {create.isPending && <Spinner />}
            {strings.projects.create}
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
        <SlowNotice pending={create.isPending} />
      </form>
    </dialog>
  );
}
