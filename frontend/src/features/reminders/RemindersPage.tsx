import { useRef, useState, type MouseEvent } from "react";
import { strings } from "../../shared/lib/i18n";
import { useMe } from "../auth/queries";
import { useCompleteNextAction } from "../projects/queries";
import { RescheduleDialog } from "./RescheduleDialog";
import { completeFailure, useReminders, type Reminder } from "./queries";
import "./RemindersPage.css";

// h23: la hora se ve en 24 h, igual que en los campos de hora.
function formatWhen(reminderAt: string, timeZone: string): string {
  return new Intl.DateTimeFormat("es-AR", {
    timeZone,
    dateStyle: "medium",
    timeStyle: "short",
    hourCycle: "h23",
  }).format(Date.parse(reminderAt));
}

/** Recordatorios abiertos, en el orden y con el vencimiento que manda el servidor (ADR-0011). */
export function RemindersPage() {
  const me = useMe();
  const reminders = useReminders();
  const complete = useCompleteNextAction();
  const [editing, setEditing] = useState<Reminder | null>(null);
  const openerRef = useRef<HTMLElement | null>(null);
  const timeZone = me.data?.timezone;
  // Sin la zona de la cuenta no se muestra ni se reprograma nada: no se usa la del navegador.
  const loading = reminders.isPending || me.isPending;
  const loadFailed = reminders.isError || me.isError;
  const completingId = complete.isPending ? complete.variables : null;

  function reschedule(event: MouseEvent<HTMLElement>, reminder: Reminder) {
    openerRef.current = event.currentTarget;
    setEditing(reminder);
  }

  return (
    <div className="reminders">
      <h1 className="reminders-title">{strings.reminders.title}</h1>
      {loading && !loadFailed && <p role="status">{strings.reminders.loading}</p>}
      {loadFailed && (
        <p role="alert" className="reminders-error">
          {strings.reminders.loadError}
        </p>
      )}
      {reminders.data && timeZone !== undefined && reminders.data.length === 0 && (
        <p className="reminders-empty">{strings.reminders.empty}</p>
      )}
      {reminders.data && timeZone !== undefined && reminders.data.length > 0 && (
        <ul className="reminders-list">
          {reminders.data.map((reminder) => (
            <li key={reminder.id} className="reminder-row">
              <div className="reminder-row-body">
                <p className="reminder-row-title">{reminder.title}</p>
                <div className="reminder-row-meta">
                  <time dateTime={reminder.reminder_at}>
                    {formatWhen(reminder.reminder_at, timeZone)}
                  </time>
                  <span>{strings.reminders.warnBefore(reminder.warn_before_hours)}</span>
                </div>
              </div>
              {reminder.due_status === "overdue" && (
                <span className="reminder-badge reminder-badge-overdue">
                  {strings.reminders.overdue}
                </span>
              )}
              {reminder.due_status === "upcoming" && (
                <span className="reminder-badge">{strings.reminders.upcoming}</span>
              )}
              <button
                type="button"
                className="reminder-button"
                aria-label={strings.reminders.rescheduleFor(reminder.title)}
                onClick={(event) => {
                  reschedule(event, reminder);
                }}
              >
                {strings.reminders.reschedule}
              </button>
              <button
                type="button"
                className="reminder-button"
                disabled={completingId === reminder.id}
                aria-label={strings.reminders.completeFor(reminder.title)}
                onClick={() => {
                  complete.mutate(reminder.id);
                }}
              >
                {strings.reminders.complete}
              </button>
            </li>
          ))}
        </ul>
      )}
      {complete.isError && (
        <p role="alert" className="reminders-error">
          {completeFailure(complete.error)}
        </p>
      )}
      {editing && timeZone !== undefined && (
        <RescheduleDialog
          key={editing.id}
          reminder={editing}
          timeZone={timeZone}
          returnFocusTo={openerRef}
          onClose={() => {
            setEditing(null);
          }}
        />
      )}
    </div>
  );
}
