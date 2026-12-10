import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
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
  const dialogRef = useRef<HTMLDialogElement>(null);
  const id = useId();
  const initial = wallClock(reminder.reminder_at, timeZone);
  const [date, setDate] = useState(initial.date);
  const [time, setTime] = useState(initial.time);
  const [warn, setWarn] = useState(String(reminder.warn_before_hours));
  const reschedule = useRescheduleReminder();
  const warnBeforeHours = parseWarnBeforeHours(warn);
  const incomplete = date === "" || time === "" || warnBeforeHours === null;
  const error = reschedule.isError ? rescheduleFailure(reschedule.error) : null;

  useEffect(() => {
    const dialog = dialogRef.current;
    const opener = returnFocusTo.current;
    dialog?.showModal();
    return () => {
      dialog?.close();
      opener?.focus();
    };
  }, [returnFocusTo]);

  function submit() {
    if (incomplete || reschedule.isPending) return;
    // Siempre los dos campos: el servidor exige el aviso aunque no cambie. Una fecha pasada se acepta (RN-36).
    // El input time trae solo HH:mm: si no se tocó fecha ni hora, se manda el instante original con sus segundos.
    const keepInstant = date === initial.date && time === initial.time;
    reschedule.mutate(
      {
        id: reminder.id,
        reminder: {
          reminder_at: keepInstant ? reminder.reminder_at : toRfc3339(date, time, timeZone),
          warn_before_hours: warnBeforeHours,
        },
      },
      { onSuccess: onClose },
    );
  }

  return (
    <dialog
      ref={dialogRef}
      className="reminder-dialog"
      aria-labelledby={`${id}-heading`}
      onCancel={(event) => {
        // Esc llega como cancel: el padre desmonta el diálogo, que cierra y devuelve el foco.
        // Con el pedido en vuelo no se cierra: el resultado se perdería de vista.
        event.preventDefault();
        if (!reschedule.isPending) onClose();
      }}
    >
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
        {/* Contenedor siempre montado: los lectores de pantalla anuncian el texto que se agrega. */}
        <p role="alert">{error ?? ""}</p>
        <div className="reminder-dialog-actions">
          <button
            type="submit"
            className="reminder-primary"
            disabled={incomplete || reschedule.isPending}
          >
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
      </form>
    </dialog>
  );
}
