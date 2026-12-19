import { useId, useState, type RefObject } from "react";
import { classifyError } from "../../shared/lib/classifyError";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { toRfc3339, wallClock, zoneOffset } from "../inbox/time";
import { rescheduleFailure, useRescheduleReminder, type Reminder } from "./queries";
import { parseWarnBeforeHours } from "./warn";

interface RescheduleDialogProps {
  // Un recordatorio de la lista o un ítem de En Espera de kind reminder: solo los campos que usa.
  reminder: Pick<Reminder, "id" | "title" | "reminder_at" | "warn_before_hours">;
  timeZone: string;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

/** Reprograma un recordatorio con fecha, hora y aviso precargados. Al cerrarse devuelve el foco al botón que lo abrió. */
export function RescheduleDialog({
  reminder,
  timeZone,
  returnFocusTo,
  onClose,
}: RescheduleDialogProps) {
  const id = useId();
  const initial = wallClock(reminder.reminder_at, timeZone);
  const [date, setDate] = useState(initial.date);
  const [time, setTime] = useState(initial.time);
  const [warn, setWarn] = useState(String(reminder.warn_before_hours));
  const reschedule = useRescheduleReminder();
  const showError = useErrorDialog();
  const modal = useModalDialog({ returnFocusTo, onClose, pending: reschedule.isPending });
  const warnBeforeHours = parseWarnBeforeHours(warn);
  const incomplete = date === "" || time === "" || warnBeforeHours === null;
  const info = reschedule.isError ? classifyError(reschedule.error) : undefined;

  function submit() {
    if (incomplete || reschedule.isPending) return;
    // Siempre los dos campos: el servidor exige el aviso aunque no cambie. Una fecha pasada se acepta (RN-36).
    // El input time trae solo HH:mm: si no se tocó fecha ni hora, se manda el instante original con sus segundos.
    const keepInstant = date === initial.date && time === initial.time;
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
    const run = () =>
      reschedule
        .mutateAsync({
          id: reminder.id,
          reminder: {
            reminder_at: keepInstant ? reminder.reminder_at : toRfc3339(date, time, timeZone),
            warn_before_hours: warnBeforeHours,
          },
        })
        .then(onClose);
    run().catch((error: unknown) => {
      showError(error, { title: strings.reminders.errors.rescheduleTitle, retry: run });
    });
  }

  return (
    <dialog {...modal} className="reminder-dialog" aria-labelledby={`${id}-heading`}>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <h2 id={`${id}-heading`} className="reminder-dialog-title">
          {strings.reminders.dialogTitle}
        </h2>
        <p className="reminder-dialog-item">{reminder.title}</p>
        <PendingFieldset pending={reschedule.isPending}>
          <div className="reminder-field">
            <label htmlFor={`${id}-date`}>{strings.inbox.dateLabel}</label>
            <input
              id={`${id}-date`}
              type="date"
              required
              value={date}
              onChange={(event) => {
                setDate(event.target.value);
              }}
            />
          </div>
          <div className="reminder-field">
            <label htmlFor={`${id}-time`}>{strings.inbox.timeLabel}</label>
            <input
              id={`${id}-time`}
              type="time"
              required
              value={time}
              onChange={(event) => {
                setTime(event.target.value);
              }}
            />
          </div>
          <p className="reminder-hint">
            {strings.inbox.timezoneHint(
              timeZone,
              date && time ? zoneOffset(timeZone, date, time) : undefined,
            )}
          </p>
          <div className="reminder-field">
            <label htmlFor={`${id}-warn`}>{strings.reminders.warnLabel}</label>
            <input
              id={`${id}-warn`}
              type="number"
              min={0}
              max={720}
              step={1}
              required
              aria-describedby={`${id}-warn-hint`}
              value={warn}
              onChange={(event) => {
                setWarn(event.target.value);
              }}
            />
            <p id={`${id}-warn-hint`} className="reminder-hint">
              {strings.reminders.warnHint}
            </p>
          </div>
        </PendingFieldset>
        {/* Contenedor siempre montado: los lectores de pantalla anuncian el texto que se agrega. */}
        <p role="alert">{info?.display === "form" ? rescheduleFailure(reschedule.error) : ""}</p>
        {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
        <div className="reminder-dialog-actions">
          <button
            type="submit"
            className="reminder-primary"
            disabled={incomplete || reschedule.isPending}
          >
            {reschedule.isPending && <Spinner />}
            {reschedule.isPending ? strings.inbox.saving : strings.inbox.save}
          </button>
          <button
            type="button"
            className="reminder-button"
            disabled={reschedule.isPending}
            onClick={onClose}
          >
            {strings.inbox.cancel}
          </button>
        </div>
        <SlowNotice pending={reschedule.isPending} />
      </form>
    </dialog>
  );
}
