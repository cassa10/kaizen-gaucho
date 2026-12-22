import { useId, useState, type RefObject, type SyntheticEvent } from "react";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import {
  DelegationFields,
  isDelegationComplete,
  type Delegation,
} from "../delegation/DelegationFields";
import { toRfc3339, wallClock, zoneOffset } from "../inbox/time";
import { parseWarnBeforeHours } from "../reminders/warn";
import {
  editFailure,
  isEditConflict,
  useEditNextAction,
  type EditNextActionRequest,
} from "./queries";
import "./EditActionDialog.css";

/** Lo que el panel edita: una acción, una delegada o un recordatorio, con los instantes que devuelve la API. */
export type EditTarget = { id: string; title: string; description?: string; updatedAt: string } & (
  | { kind: "action"; actionDate?: string | null }
  | { kind: "delegated"; delegatedTo?: string; followUpDate?: string }
  | { kind: "reminder"; reminderAt: string; warnBeforeHours: number }
);

interface EditActionDialogProps {
  target: EditTarget;
  // La zona de la cuenta: las fechas se muestran y se mandan en su día, no en el del navegador.
  timeZone: string;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

interface Form {
  title: string;
  description: string;
  // Día de la acción o del recordatorio, en el día de la cuenta (AAAA-MM-DD). Vacío: sin fecha.
  date: string;
  time: string;
  warn: string;
  delegation: Delegation;
}

/** Día de la cuenta de un instante opcional: vacío si no hay instante. */
function dayOf(instant: string | null | undefined, timeZone: string): string {
  return instant ? wallClock(instant, timeZone).date : "";
}

/** Valores de partida, sacados de target una sola vez: un refetch del tablero no pisa lo escrito. */
function initialForm(target: EditTarget, timeZone: string): Form {
  const form: Form = {
    title: target.title,
    description: target.description ?? "",
    date: "",
    time: "",
    warn: "",
    delegation: { delegatedTo: "", followUpDate: "" },
  };
  if (target.kind === "action") return { ...form, date: dayOf(target.actionDate, timeZone) };
  if (target.kind === "delegated") {
    return {
      ...form,
      delegation: {
        delegatedTo: target.delegatedTo ?? "",
        followUpDate: dayOf(target.followUpDate, timeZone),
      },
    };
  }
  const when = wallClock(target.reminderAt, timeZone);
  return { ...form, date: when.date, time: when.time, warn: String(target.warnBeforeHours) };
}

/** Cuerpo del PUT: la acción manda action_date (null si no hay fecha); la delegada, persona y seguimiento; el recordatorio, instante y aviso. */
function bodyOf(target: EditTarget, form: Form, timeZone: string): EditNextActionRequest {
  const base = { title: form.title, description: form.description, updated_at: target.updatedAt };
  if (target.kind === "action") return { ...base, action_date: form.date || null };
  if (target.kind === "delegated") {
    return {
      ...base,
      delegated_to: form.delegation.delegatedTo.trim(),
      follow_up_date: form.delegation.followUpDate,
    };
  }
  // Sin tocar fecha ni hora va el instante original con sus segundos: el input time trae solo HH:mm.
  const original = wallClock(target.reminderAt, timeZone);
  const keepInstant = form.date === original.date && form.time === original.time;
  return {
    ...base,
    reminder_at: keepInstant ? target.reminderAt : toRfc3339(form.date, form.time, timeZone),
    // Con el formulario completo (ver incomplete) el aviso ya es un número de 0 a 720.
    warn_before_hours: Number(form.warn),
  };
}

/** Una fecha u hora a medio escribir da value "" y se leería como vacía: el navegador la marca con badInput. */
function hasIncompleteDate(element: HTMLFormElement): boolean {
  return Array.from(
    element.querySelectorAll<HTMLInputElement>('input[type="date"], input[type="time"]'),
  ).some((input) => input.validity.badInput);
}

/** Panel lateral para editar una acción, una delegada o un recordatorio. Al cerrarse devuelve el foco al botón que lo abrió. */
export function EditActionDialog({
  target,
  timeZone,
  returnFocusTo,
  onClose,
}: EditActionDialogProps) {
  const id = useId();
  const [form, setForm] = useState(() => initialForm(target, timeZone));
  const [dateIncomplete, setDateIncomplete] = useState(false);
  const edit = useEditNextAction();
  const showError = useErrorDialog();
  const pending = edit.isPending;
  const changed = isEditConflict(edit.error);
  const modal = useModalDialog({ returnFocusTo, onClose, pending });
  const warnBeforeHours = parseWarnBeforeHours(form.warn);
  const incomplete =
    form.title.trim() === "" ||
    (target.kind === "delegated" && !isDelegationComplete(form.delegation)) ||
    (target.kind === "reminder" &&
      (form.date === "" || form.time === "" || warnBeforeHours === null));

  // Mientras la fecha o la hora queden a medio escribir, el aviso sigue a la vista.
  const syncDateWarning = (event: SyntheticEvent<HTMLFormElement>) => {
    setDateIncomplete(hasIncompleteDate(event.currentTarget));
  };

  function submit(element: HTMLFormElement) {
    if (pending || changed) return;
    if (hasIncompleteDate(element)) {
      setDateIncomplete(true);
      return;
    }
    if (incomplete) return;
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
    const run = () =>
      edit.mutateAsync({ id: target.id, body: bodyOf(target, form, timeZone) }).then(onClose);
    run().catch((error: unknown) => {
      showError(error, { title: strings.actions.edit.errors.title, retry: run });
    });
  }

  return (
    <dialog {...modal} className="action-edit-drawer" aria-labelledby={`${id}-heading`}>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          submit(event.currentTarget);
        }}
        onInput={syncDateWarning}
        onChange={syncDateWarning}
      >
        <h2 id={`${id}-heading`}>
          {target.kind === "reminder"
            ? strings.actions.edit.reminderTitle
            : strings.actions.edit.taskTitle}
        </h2>
        <PendingFieldset pending={pending}>
          <div className="action-edit-field">
            <label htmlFor={`${id}-title`}>{strings.actions.edit.titleLabel}</label>
            <input
              id={`${id}-title`}
              type="text"
              required
              maxLength={200}
              value={form.title}
              onChange={(event) => {
                setForm({ ...form, title: event.target.value });
              }}
            />
          </div>
          <div className="action-edit-field">
            <label htmlFor={`${id}-description`}>{strings.actions.edit.descriptionLabel}</label>
            <textarea
              id={`${id}-description`}
              rows={4}
              maxLength={5000}
              value={form.description}
              onChange={(event) => {
                setForm({ ...form, description: event.target.value });
              }}
            />
          </div>
          {target.kind !== "delegated" && (
            <div className="action-edit-field">
              <label htmlFor={`${id}-date`}>{strings.actions.edit.dateLabel}</label>
              <input
                id={`${id}-date`}
                type="date"
                required={target.kind === "reminder"}
                value={form.date}
                onChange={(event) => {
                  setForm({ ...form, date: event.target.value });
                }}
              />
            </div>
          )}
          {target.kind === "delegated" && (
            <DelegationFields
              value={form.delegation}
              onChange={(delegation) => {
                setForm({ ...form, delegation });
              }}
            />
          )}
          {target.kind === "reminder" && (
            <>
              <div className="action-edit-field">
                <label htmlFor={`${id}-time`}>{strings.inbox.timeLabel}</label>
                <input
                  id={`${id}-time`}
                  type="time"
                  required
                  value={form.time}
                  onChange={(event) => {
                    setForm({ ...form, time: event.target.value });
                  }}
                />
              </div>
              <p className="action-edit-hint">
                {strings.inbox.timezoneHint(
                  timeZone,
                  form.date && form.time ? zoneOffset(timeZone, form.date, form.time) : undefined,
                )}
              </p>
              <div className="action-edit-field">
                <label htmlFor={`${id}-warn`}>{strings.reminders.warnLabel}</label>
                <input
                  id={`${id}-warn`}
                  type="number"
                  min={0}
                  max={720}
                  step={1}
                  required
                  aria-describedby={`${id}-warn-hint`}
                  value={form.warn}
                  onChange={(event) => {
                    setForm({ ...form, warn: event.target.value });
                  }}
                />
                <p id={`${id}-warn-hint`} className="action-edit-hint">
                  {strings.reminders.warnHint}
                </p>
              </div>
            </>
          )}
        </PendingFieldset>
        {dateIncomplete && (
          <p role="alert" className="action-edit-error">
            {target.kind === "reminder"
              ? strings.actions.edit.errors.incompleteReminder
              : strings.actions.edit.errors.incomplete}
          </p>
        )}
        <ActionError error={edit.error} text={editFailure} className="action-edit-error" />
        <div className="action-edit-actions">
          <button
            type="submit"
            className="action-edit-primary"
            disabled={incomplete || pending || changed}
          >
            {pending && <Spinner />}
            {pending ? strings.inbox.saving : strings.actions.edit.save}
          </button>
          <button
            type="button"
            className="action-edit-secondary"
            disabled={pending}
            onClick={onClose}
          >
            {strings.actions.edit.cancel}
          </button>
        </div>
        <SlowNotice pending={pending} />
      </form>
    </dialog>
  );
}
