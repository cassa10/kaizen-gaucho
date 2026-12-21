import { useEffect, useRef, useState, type RefObject } from "react";
import { Link, useLocation, useMatch, useNavigate } from "react-router";
import { creation, type Creation } from "../../api/creation";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { useIsDesktop } from "../../shared/lib/useIsDesktop";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { Skeleton } from "../../shared/ui/Skeleton";
import { getSessionId } from "../../state/session";
import { HttpError } from "../inbox/queries";
import { useCreateHabit, useHabits, type HabitInput } from "./queries";
import { HabitCard } from "./HabitCard";
import { HabitDetail } from "./HabitDetail";
import "./HabitsPage.css";

const t = strings.habits;
const frequencies = ["weekly", "monthly"] as const;
const formatDate = new Intl.DateTimeFormat("es-AR", { dateStyle: "full", timeZone: "UTC" });

interface EditorProps {
  onClose: () => void;
}

function HabitForm({
  save,
  onClose,
  onSaved,
}: EditorProps & {
  save: ReturnType<typeof useCreateHabit>;
  onSaved: () => void;
}) {
  const [name, setName] = useState("");
  const [frequency, setFrequency] = useState<HabitInput["frequency"]>("weekly");
  const [goal, setGoal] = useState("");
  const [submitted, setSubmitted] = useState(false);
  const pending = save.isPending;
  const showError = useErrorDialog();
  const attempt = useRef<Creation<HabitInput> | null>(null);
  const mounted = useRef<HTMLFormElement>(null);
  const max = frequency === "weekly" ? 7 : 31;
  const days = Number(goal);
  const invalidGoal = !Number.isInteger(days) || days < 1 || days > max;
  const invalidName = !name.trim() || Array.from(name).length > 200;
  const fields = save.error instanceof HttpError ? save.error.fields : {};
  const nameError = fields.name ?? (submitted && invalidName ? t.nameError : undefined);
  const goalError = fields.goal_days ?? (submitted && invalidGoal ? t.goalError(max) : undefined);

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
        if (invalidName || invalidGoal) {
          event.currentTarget
            .querySelector<HTMLInputElement>(invalidName ? "#habit-name" : "#habit-goal")
            ?.focus();
          return;
        }

        const request = attempt.current ?? creation({ name, frequency, goal_days: days });
        attempt.current = request;
        const sessionId = getSessionId();
        const run = async () => {
          await save.mutateAsync({ ...request, sessionId });
          if (mounted.current && sessionId === getSessionId()) onSaved();
        };
        void run().catch((failure: unknown) => {
          if (sessionId === getSessionId()) showError(failure, { title: t.saveError, retry: run });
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
      </PendingFieldset>
      {!nameError && !fields.frequency && !goalError && (
        <ActionError error={save.error} text={() => t.saveError} />
      )}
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
          {pending ? t.saving : t.create}
        </button>
      </div>
      <SlowNotice pending={pending} />
    </form>
  );
}

function HabitDrawer({
  onClose,
  onSaved,
  returnFocusTo,
}: EditorProps & {
  onSaved: () => void;
  returnFocusTo: RefObject<HTMLElement | null>;
}) {
  const save = useCreateHabit();
  const pending = save.isPending;
  const dialog = useModalDialog({ onClose, pending, returnFocusTo });
  return (
    <dialog {...dialog} className="habit-drawer" aria-labelledby="habit-drawer-title">
      <h2 id="habit-drawer-title">{t.add}</h2>
      <HabitForm save={save} onClose={onClose} onSaved={onSaved} />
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

function MobileHabitEditor({ onClose, onSaved }: EditorProps & { onSaved: () => void }) {
  const save = useCreateHabit();
  const pending = save.isPending;
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  return (
    <section className="habits-page">
      <button type="button" className="habit-back" disabled={pending} onClick={onClose}>
        <Icon name="next" />
        {t.title}
      </button>
      <h1 ref={heading} tabIndex={-1}>
        {t.add}
      </h1>
      <HabitForm save={save} onClose={onClose} onSaved={onSaved} />
    </section>
  );
}

export function HabitsPage() {
  const list = useHabits();
  const navigate = useNavigate();
  const fromList = useLocation().state === "habits-list";
  const desktop = useIsDesktop();
  const editing = !!useMatch("/habitos/nuevo");
  const matchedId = useMatch("/habitos/:id")?.params.id;
  const detailId = editing ? undefined : matchedId;
  const mobileDetail = !!detailId && !desktop;
  const today = list.data;
  const selected = detailId
    ? today?.habits.find((habit) => habit.id === detailId)
    : desktop
      ? today?.habits[0]
      : undefined;
  const opener = useRef<HTMLButtonElement>(null);
  const [announcement, setAnnouncement] = useState("");
  const close = () => {
    if (fromList) void navigate(-1);
    else void navigate("/habitos", { replace: true });
  };

  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (!editing && !mobileDetail && (!opener.current?.isConnected || announcement)) {
      heading.current?.focus();
    }
  }, [editing, announcement, mobileDetail]);

  function saved() {
    setAnnouncement(t.saved);
    close();
  }

  if (editing && !desktop) {
    return <MobileHabitEditor onClose={close} onSaved={saved} />;
  }

  const detail = selected && today && (
    <HabitDetail key={selected.id} habit={selected} date={today.date} desktop={desktop} />
  );
  if (mobileDetail) {
    return (
      <section className="habits-page">
        <Link to="/habitos" className="habit-back">
          <Icon name="next" />
          {t.title}
        </Link>
        {list.isPending && <Skeleton label={t.loadingProgress} />}
        {list.isError && <p role="alert">{t.progressError}</p>}
        {today && (detail ?? <h1>{t.notFound}</h1>)}
      </section>
    );
  }

  const add = (
    <button
      type="button"
      className="habit-button primary"
      aria-haspopup={desktop ? "dialog" : undefined}
      onClick={(event) => {
        opener.current = event.currentTarget;
        setAnnouncement("");
        void navigate("/habitos/nuevo", { state: "habits-list" });
      }}
    >
      <Icon name="plus" />
      {today?.habits.length ? t.add : t.create}
    </button>
  );

  return (
    <section className="habits-page">
      <header className="habits-header">
        <h1 ref={heading} tabIndex={-1}>
          {t.title}
        </h1>
        {!!today?.habits.length && add}
        {today && (
          <time className="habits-date" dateTime={today.date}>
            {formatDate.format(new Date(today.date))}
          </time>
        )}
      </header>
      <p role="status" className="visually-hidden">
        {announcement}
      </p>
      {list.isPending && <Skeleton label={t.loading} />}
      {today &&
        (today.habits.length ? (
          <div className="habits-layout">
            <section aria-labelledby="habit-list-title">
              <h2 id="habit-list-title">{t.list}</h2>
              <ul className="habits-list" role="list">
                {today.habits.map((habit) => (
                  <HabitCard
                    key={habit.id}
                    habit={habit}
                    date={today.date}
                    selected={habit.id === selected?.id}
                  />
                ))}
              </ul>
            </section>
            {detail ?? (detailId && <p role="status">{t.notFound}</p>)}
          </div>
        ) : (
          <div className="habits-empty">
            <span className="habit-empty-icon">
              <Icon name="habits" />
            </span>
            <h2>{t.empty}</h2>
            <p>{t.emptyDetail}</p>
            {add}
          </div>
        ))}
      {editing && <HabitDrawer onClose={close} onSaved={saved} returnFocusTo={opener} />}
    </section>
  );
}
