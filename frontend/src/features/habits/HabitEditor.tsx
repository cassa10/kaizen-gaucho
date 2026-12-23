import { useEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { creation, type Creation } from "../../api/creation";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { getSessionId } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { useCreateHabit, useUpdateHabit, type HabitInput, type TrackedHabit } from "./queries";

const t = strings.habits;
const frequencies = ["weekly", "monthly"] as const;

function nextPeriod(today: string, frequency: HabitInput["frequency"]) {
  const date = new Date(today);
  if (frequency === "weekly") {
    const daysSinceMonday = (date.getUTCDay() + 6) % 7;
    date.setUTCDate(date.getUTCDate() + 7 - daysSinceMonday);
  } else {
    date.setUTCMonth(date.getUTCMonth() + 1, 1);
  }
  return date;
}

function DesktopEditor({
  title,
  pending,
  onClose,
  returnFocusTo,
  children,
}: {
  title: string;
  pending: boolean;
  onClose: () => void;
  returnFocusTo: RefObject<HTMLElement | null>;
  children: ReactNode;
}) {
  const dialog = useModalDialog({ onClose, pending, returnFocusTo });
  return (
    <dialog {...dialog} className="habit-drawer" aria-labelledby="habit-drawer-title">
      <h2 id="habit-drawer-title">{title}</h2>
      {children}
      <button
        type="button"
        className="habit-dismiss"
        aria-label={t.close}
        disabled={pending}
        onClick={onClose}
      >
        <Icon name="close" />
      </button>
    </dialog>
  );
}

export function HabitEditor({
  editing,
  desktop,
  focusGoal,
  onClose,
  onSaved,
  returnFocusTo,
}: Pick<FormProps, "editing" | "onClose" | "onSaved"> & {
  desktop: boolean;
  focusGoal: boolean;
  returnFocusTo: RefObject<HTMLElement | null>;
}) {
  const create = useCreateHabit();
  const update = useUpdateHabit(editing?.habit.id);
  const pending = editing ? update.isPending : create.isPending;
  const title = editing ? t.editTitle : t.add;
  const heading = useRef<HTMLHeadingElement>(null);
  const goal = useRef<HTMLInputElement>(null);
  useEffect(() => {
    // Corre después de que el diálogo se abrió: showModal lleva el foco al primer control.
    if (focusGoal) goal.current?.focus();
    else if (!desktop) heading.current?.focus();
  }, [desktop, focusGoal]);
  const form = (
    <HabitForm
      create={create}
      update={update}
      editing={editing}
      goalRef={goal}
      onClose={onClose}
      onSaved={onSaved}
    />
  );
  if (desktop) {
    return (
      <DesktopEditor
        title={title}
        pending={pending}
        onClose={onClose}
        returnFocusTo={returnFocusTo}
      >
        {form}
      </DesktopEditor>
    );
  }
  return (
    <section className="habits-page">
      <button type="button" className="habit-back" disabled={pending} onClick={onClose}>
        <Icon name="next" />
        {editing?.habit.name ?? t.title}
      </button>
      <h1 ref={heading} tabIndex={-1}>
        {title}
      </h1>
      {form}
    </section>
  );
}

type FormProps = {
  create: ReturnType<typeof useCreateHabit>;
  update: ReturnType<typeof useUpdateHabit>;
  editing?: { habit: TrackedHabit; date: string };
  goalRef: RefObject<HTMLInputElement | null>;
  onClose: () => void;
  onSaved: () => void;
};

function HabitForm({ create, update, editing, goalRef, onClose, onSaved }: FormProps) {
  const habit = editing?.habit;
  const initial = habit?.next_goal ?? habit;
  const [name, setName] = useState(habit?.name ?? "");
  const [frequency, setFrequency] = useState<HabitInput["frequency"]>(
    initial?.frequency ?? "weekly",
  );
  const [goal, setGoal] = useState(initial ? String(initial.goal_days) : "");
  const [weight, setWeight] = useState(String(habit?.weight ?? ""));
  const [emoji, setEmoji] = useState(habit?.emoji ?? "");
  const [reminderTime, setReminderTime] = useState(habit?.reminder_time ?? "");
  // Una hora a medio escribir da value "" y se leería como sin hora: el navegador la marca con badInput.
  const [timeIncomplete, setTimeIncomplete] = useState(false);
  const save = habit ? update : create;
  const saveError = habit ? t.editError : t.saveError;
  const [submitted, setSubmitted] = useState(false);
  const pending = save.isPending;
  const showError = useErrorDialog();
  const attempt = useRef<Creation<HabitInput> | null>(null);
  const mounted = useRef<HTMLFormElement>(null);
  const max = frequency === "weekly" ? 7 : 31;
  const days = Number(goal);
  const invalidGoal = !Number.isInteger(days) || days < 1 || days > max;
  const invalidName = !name.trim() || Array.from(name).length > 200;
  // El peso es opcional: vacío significa sin peso (null). Un texto a medio escribir ("-", "1e") es inválido, no sin peso.
  const weightText = weight.trim();
  const weightValue = weightText === "" ? null : Number(weightText);
  const invalidWeight =
    weightValue !== null && (!/^\d+$/.test(weightText) || weightValue < 1 || weightValue > 100);
  const fields = save.error instanceof HttpError ? save.error.fields : {};
  const nameError = fields.name ?? (submitted && invalidName ? t.nameError : undefined);
  const goalError = fields.goal_days ?? (submitted && invalidGoal ? t.goalError(max) : undefined);
  const weightError = fields.weight ?? (submitted && invalidWeight ? t.weightError : undefined);
  // El emoji lo valida el servidor (RN-65): acá solo se recortan los espacios. Vacío significa sin emoji (null).
  const emojiText = emoji.trim();
  const emojiError = fields.emoji;
  const reminderError = fields.reminder_time ?? (timeIncomplete ? t.reminderError : undefined);

  function resetError() {
    attempt.current = null;
    save.reset();
  }

  return (
    <form
      ref={mounted}
      className="habit-form"
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        if (pending) return;
        setSubmitted(true);
        const time = event.currentTarget.querySelector<HTMLInputElement>("#habit-reminder-time");
        const badTime = !!time?.validity.badInput;
        setTimeIncomplete(badTime);
        if (invalidName || invalidGoal || invalidWeight || badTime) {
          event.currentTarget
            .querySelector<HTMLInputElement>(
              invalidName
                ? "#habit-name"
                : invalidGoal
                  ? "#habit-goal"
                  : invalidWeight
                    ? "#habit-weight"
                    : "#habit-reminder-time",
            )
            ?.focus();
          return;
        }

        const body = {
          name,
          frequency,
          goal_days: days,
          weight: weightValue,
          emoji: emojiText || null,
          reminder_time: reminderTime || null,
        };
        const sessionId = getSessionId();
        const run = async () => {
          if (habit) {
            await update.mutateAsync({ body, sessionId });
          } else {
            attempt.current ??= creation(body);
            await create.mutateAsync({ ...attempt.current, sessionId });
          }
          if (mounted.current && sessionId === getSessionId()) onSaved();
        };
        void run().catch((failure: unknown) => {
          if (sessionId === getSessionId()) showError(failure, { title: saveError, retry: run });
        });
      }}
    >
      <PendingFieldset pending={pending} hasLiveRegions>
        <label htmlFor="habit-name">{t.name}</label>
        <input
          id="habit-name"
          required
          value={name}
          aria-invalid={!!nameError}
          aria-describedby={nameError ? "habit-name-error" : undefined}
          onChange={(event) => {
            setName(event.target.value);
            resetError();
          }}
        />
        {nameError && (
          <p id="habit-name-error" role="alert">
            {nameError}
          </p>
        )}
        <label htmlFor="habit-emoji">{t.emoji}</label>
        <input
          id="habit-emoji"
          value={emoji}
          aria-invalid={!!emojiError}
          aria-describedby={emojiError ? "habit-emoji-error" : undefined}
          onChange={(event) => {
            setEmoji(event.target.value);
            resetError();
          }}
        />
        {emojiError && (
          <p id="habit-emoji-error" role="alert">
            {emojiError}
          </p>
        )}
        <fieldset
          className="habit-frequency"
          aria-invalid={!!fields.frequency}
          aria-describedby={fields.frequency ? "habit-frequency-error" : undefined}
        >
          <legend>{t.frequency}</legend>
          <div>
            {frequencies.map((value) => (
              <label key={value}>
                <input
                  type="radio"
                  name="habit-frequency"
                  className="visually-hidden"
                  checked={frequency === value}
                  onChange={() => {
                    setFrequency(value);
                    resetError();
                  }}
                />
                {t.frequencies[value]}
              </label>
            ))}
          </div>
        </fieldset>
        {fields.frequency && (
          <p id="habit-frequency-error" role="alert">
            {fields.frequency}
          </p>
        )}
        <label htmlFor="habit-goal">{t.goal}</label>
        <div className="habit-goal">
          <input
            ref={goalRef}
            type="number"
            id="habit-goal"
            min={1}
            max={max}
            step={1}
            required
            value={goal}
            aria-invalid={!!goalError}
            aria-describedby={goalError ? "habit-goal-unit habit-goal-error" : "habit-goal-unit"}
            onChange={(event) => {
              setGoal(event.target.value);
              resetError();
            }}
          />
          <span id="habit-goal-unit">{t.goalUnits(frequency)}</span>
        </div>
        {goalError && (
          <p id="habit-goal-error" role="alert">
            {goalError}
          </p>
        )}
        {editing &&
          !invalidGoal &&
          (frequency !== editing.habit.frequency || days !== editing.habit.goal_days ? (
            <Notice role="status">
              <span>
                {t.goalStarts(days, frequency, nextPeriod(editing.date, frequency))}
                <small>{t.goalHistory}</small>
              </span>
            </Notice>
          ) : editing.habit.next_goal ? (
            <Notice role="status">{t.cancelNextGoal}</Notice>
          ) : null)}
        <label htmlFor="habit-weight">{t.weight}</label>
        <div className="habit-goal">
          <input
            id="habit-weight"
            type="text"
            inputMode="numeric"
            value={weight}
            aria-invalid={!!weightError}
            aria-describedby={
              weightError ? "habit-weight-hint habit-weight-error" : "habit-weight-hint"
            }
            onChange={(event) => {
              setWeight(event.target.value);
              resetError();
            }}
          />
          <span id="habit-weight-hint">{t.weightHint}</span>
        </div>
        {weightError && (
          <p id="habit-weight-error" role="alert">
            {weightError}
          </p>
        )}
        <label htmlFor="habit-reminder-time">{t.reminderTime}</label>
        <input
          id="habit-reminder-time"
          type="time"
          value={reminderTime}
          aria-invalid={!!reminderError}
          aria-describedby={
            reminderError ? "habit-reminder-hint habit-reminder-error" : "habit-reminder-hint"
          }
          onChange={(event) => {
            setReminderTime(event.target.value);
            setTimeIncomplete(false);
            resetError();
          }}
        />
        <p id="habit-reminder-hint">{t.reminderHint}</p>
        {reminderError && (
          <p id="habit-reminder-error" role="alert">
            {reminderError}
          </p>
        )}
      </PendingFieldset>
      {!nameError &&
        !fields.frequency &&
        !goalError &&
        !weightError &&
        !emojiError &&
        !reminderError && <ActionError error={save.error} text={() => saveError} />}
      <div className="habit-actions">
        <button type="button" className="habit-button" disabled={pending} onClick={onClose}>
          {t.cancel}
        </button>
        <button
          type="submit"
          className="habit-button primary"
          disabled={pending}
          aria-busy={pending}
        >
          {pending && <Spinner />}
          {pending ? t.saving : habit ? t.saveChanges : t.create}
        </button>
      </div>
      <SlowNotice pending={pending} />
    </form>
  );
}
