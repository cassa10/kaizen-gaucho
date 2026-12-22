import { useEffect, useRef, useState, type MouseEvent } from "react";
import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Skeleton } from "../../shared/ui/Skeleton";
import { EditActionDialog, type EditTarget } from "../actions/EditActionDialog";
import { useMe } from "../auth/queries";
import { wallClock } from "../inbox/time";
import { useCompleteNextAction } from "../projects/queries";
import { RescheduleDialog } from "./RescheduleDialog";
import { completeFailure, useReminders, type Reminder } from "./queries";
import "./RemindersPage.css";

function ReminderTime({ instant, timeZone }: { instant: string; timeZone: string }) {
  const { date, time } = wallClock(instant, timeZone);
  const day = Number(date.slice(8));
  const month = new Intl.DateTimeFormat("es-AR", { timeZone, month: "short" });
  const ms = Date.parse(instant);
  return (
    <time className="reminder-time" dateTime={instant}>
      <span className="reminder-date">
        {day} {month.format(ms)} <span>{date.slice(0, 4)}</span>
      </span>
      <span>{time}</span>
    </time>
  );
}

/** Recordatorios abiertos, en el orden y con el vencimiento que manda el servidor (ADR-0011). */
export function RemindersPage() {
  const me = useMe();
  const reminders = useReminders();
  const complete = useCompleteNextAction();
  const showError = useErrorDialog();
  const [editing, setEditing] = useState<Reminder | null>(null);
  // El panel de edición guarda su objetivo acá, no en la fila: un refetch que saca el recordatorio no lo cierra.
  const [editTarget, setEditTarget] = useState<EditTarget | null>(null);
  const openerRef = useRef<HTMLElement | null>(null);
  const headingRef = useRef<HTMLHeadingElement>(null);
  // La fila ya desmontada no recibe el foco: al cerrar el panel, el foco va al encabezado.
  const rowGone = useRef(false);
  const timeZone = me.data?.timezone;
  // Sin la zona de la cuenta no se muestra ni se reprograma nada: no se usa la del navegador.
  const loading = reminders.isPending || me.isPending;
  const completingId = complete.isPending ? complete.variables : null;

  function completeReminder(id: string) {
    const run = () => complete.mutateAsync(id);
    run().catch((error: unknown) => {
      showError(error, { title: strings.reminders.errors.completeTitle, retry: run });
    });
  }

  function reschedule(event: MouseEvent<HTMLElement>, reminder: Reminder) {
    openerRef.current = event.currentTarget;
    setEditing(reminder);
  }

  function edit(event: MouseEvent<HTMLElement>, reminder: Reminder) {
    openerRef.current = event.currentTarget;
    setEditTarget({
      id: reminder.id,
      title: reminder.title,
      description: reminder.description,
      updatedAt: reminder.updated_at,
      kind: "reminder",
      reminderAt: reminder.reminder_at,
      warnBeforeHours: reminder.warn_before_hours,
    });
  }

  function closeEditing() {
    rowGone.current = !openerRef.current?.isConnected;
    setEditTarget(null);
  }

  useEffect(() => {
    if (editTarget !== null || !rowGone.current) return;
    rowGone.current = false;
    headingRef.current?.focus();
  }, [editTarget]);

  return (
    <div className="reminders">
      <header className="reminders-heading">
        <h1 ref={headingRef} tabIndex={-1}>
          {strings.reminders.title}
        </h1>
        {timeZone && (
          <p>{new Intl.DateTimeFormat("es-AR", { dateStyle: "full", timeZone }).format()}</p>
        )}
      </header>
      <div className="reminders-banner" aria-hidden="true">
        {strings.reminders.title}
      </div>
      {loading && <Skeleton label={strings.reminders.loading} rows={4} />}
      {reminders.data && timeZone !== undefined && reminders.data.length === 0 && (
        <p className="reminders-empty">{strings.reminders.empty}</p>
      )}
      {reminders.data && timeZone !== undefined && reminders.data.length > 0 && (
        <ul className="reminders-list">
          {reminders.data.map((reminder) => (
            <li key={reminder.id} className="reminder-row">
              <ReminderTime instant={reminder.reminder_at} timeZone={timeZone} />
              <div className="reminder-row-body">
                <p className="reminder-row-title">{reminder.title}</p>
                {reminder.due_status !== "none" && (
                  <span className={`reminder-badge reminder-badge-${reminder.due_status}`}>
                    <Icon name={reminder.due_status} />
                    {strings.reminders[reminder.due_status]}
                  </span>
                )}
                <span className="reminder-row-meta">
                  <Icon name={reminder.warn_before_hours === 0 ? "reminders" : "today"} />
                  {strings.reminders.warnBefore(reminder.warn_before_hours)}
                </span>
              </div>
              <div className="reminder-actions">
                <button
                  type="button"
                  className="reminder-button"
                  title={strings.actions.edit.open}
                  aria-label={strings.actions.edit.openFor(reminder.title)}
                  onClick={(event) => {
                    edit(event, reminder);
                  }}
                >
                  <Icon name="pencil" />
                </button>
                <button
                  type="button"
                  className="reminder-button"
                  title={strings.reminders.reschedule}
                  aria-label={strings.reminders.rescheduleFor(reminder.title)}
                  onClick={(event) => {
                    reschedule(event, reminder);
                  }}
                >
                  <Icon name="today" />
                </button>
                <button
                  type="button"
                  className="reminder-button reminder-complete"
                  title={strings.reminders.complete}
                  disabled={completingId === reminder.id}
                  aria-label={strings.reminders.completeFor(reminder.title)}
                  onClick={() => {
                    completeReminder(reminder.id);
                  }}
                >
                  <Icon name="check" />
                </button>
                <button
                  type="button"
                  className="reminder-button reminder-info"
                  aria-label={strings.reminders.helpFor(reminder.title)}
                  popoverTarget={`reminder-help-${reminder.id}`}
                >
                  <Icon name="info" />
                </button>
                <div id={`reminder-help-${reminder.id}`} popover="auto" className="reminder-help">
                  <p>
                    <Icon name="pencil" />
                    <span>
                      <strong>{strings.actions.edit.open}</strong> {strings.reminders.editHelp}
                    </span>
                  </p>
                  <p>
                    <Icon name="today" />
                    <span>
                      <strong>{strings.reminders.reschedule}</strong>{" "}
                      {strings.reminders.rescheduleHelp}
                    </span>
                  </p>
                  <p>
                    <Icon name="check" />
                    <span>
                      <strong>{strings.reminders.complete}</strong> {strings.reminders.completeHelp}
                    </span>
                  </p>
                </div>
              </div>
            </li>
          ))}
        </ul>
      )}
      <ActionError error={complete.error} text={completeFailure} className="reminders-error" />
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
      {editTarget && timeZone !== undefined && (
        <EditActionDialog
          target={editTarget}
          timeZone={timeZone}
          returnFocusTo={openerRef}
          onClose={closeEditing}
        />
      )}
    </div>
  );
}
