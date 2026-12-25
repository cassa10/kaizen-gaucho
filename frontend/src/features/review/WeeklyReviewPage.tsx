import { useEffect, useId, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { Link, NavigationType, useLocation, useNavigationType } from "react-router";
import { classifyError } from "../../shared/lib/classifyError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { SlowNotice, Spinner } from "../../shared/ui/Pending";
import { Skeleton } from "../../shared/ui/Skeleton";
import { strings } from "../../shared/lib/i18n";
import { useMe } from "../auth/queries";
import { HttpError, useInboxCount } from "../inbox/queries";
import { formatDay, wallClock } from "../inbox/time";
import { hasNextAction, useProjectsByStatus } from "../projects/queries";
import { useReminders } from "../reminders/queries";
import { useFocusInvalid } from "../settings/useFocusInvalid";
import { isWaitingDelegation, useToday, WAITING_ID } from "../today/queries";
import { useNotes, isUnfiled } from "../learning/noteQueries";
import { useDrafts, type Draft, type GoalDraft } from "./ReviewDrafts";
import type { ReviewReturnState } from "./ReviewReturn";
import {
  reviewFailure,
  usePutWeeklyReview,
  useWeeklyReviews,
  type WeekReview,
  type WeekReviewInput,
  type WeekReviewList,
} from "./queries";
import "./WeeklyReviewPage.css";
import { OPTIONAL } from "../../state/optionalQuery";

type Checklist = WeekReview["checklist"];
type Step = keyof Checklist;

const STEPS: Step[] = [
  "inbox_empty",
  "projects_next_action",
  "waiting_reviewed",
  "reminders_reviewed",
  "paused_reviewed",
  "notes_placed",
  "goals_reviewed",
];
const EMPTY_CHECKLIST: Checklist = {
  inbox_empty: false,
  projects_next_action: false,
  waiting_reviewed: false,
  reminders_reviewed: false,
  paused_reviewed: false,
  notes_placed: false,
  goals_reviewed: false,
};
/** Una revisión guardada antes de que existiera un paso lo trae en null: en solo lectura ese paso no se muestra ni cuenta. */
const stepsOf = (checklist: Checklist) => STEPS.filter((step) => checklist[step] !== null);
const MAX_GOALS = 3;
/** Ángulo de salida de cada papelito del festejo, en abanico hacia arriba. */
const CONFETTI = [-78, -66, -54, -42, -30, -18, -6, 6, 18, 30, 42, 54, 66, 78];

const copy = strings.review;

/** Revisión semanal (RN-48 a RN-50): se edita la semana actual y la próxima; las pasadas quedan de solo lectura. */
export function WeeklyReviewPage() {
  const reviews = useWeeklyReviews();

  return (
    <div className="review">
      <h1 className="review-title">{copy.title}</h1>
      {reviews.isPending && <Skeleton label={copy.loading} rows={4} />}
      {reviews.data && <ReviewWeeks list={reviews.data} />}
    </div>
  );
}

interface ReviewWeeksProps {
  list: WeekReviewList;
}

function ReviewWeeks({ list }: ReviewWeeksProps) {
  const id = useId();
  // Las semanas las manda el servidor, según la zona y el día de revisión de la cuenta: el cliente no las calcula.
  const { current_week_start: current, next_week_start: next } = list;
  // La semana que se mira se queda aunque la actual avance (pestaña abierta de una semana a otra): pasa a solo lectura.
  const { selected, select, drafts } = useDrafts();
  const returned = (useLocation().state as ReviewReturnState | null)?.reviewReturn;
  const [weekStart, setWeekStart] = useState(() => {
    // Con «Volver a Revisión semanal» sigue la semana elegida, tenga o no borrador; tras recargar solo queda la del botón.
    const week = returned ? (selected ?? returned.week) : drafts[next] && selected;
    return week === next ? next : current;
  });
  const sectionRef = useRef<HTMLElement>(null);
  const navigation = useNavigationType();
  // Al volver, el foco va al enlace del paso del que se salió. Recargar o usar Atrás no lo mueve.
  const focusStep = navigation === NavigationType.Pop ? undefined : returned?.step;
  useEffect(() => {
    if (focusStep)
      sectionRef.current?.querySelector<HTMLElement>(`[data-step="${focusStep}"]`)?.focus();
  }, [focusStep]);

  function chooseWeek(week: string) {
    select(week);
    setWeekStart(week);
  }
  // Pasadas son las anteriores a la actual: tras cambiar el día de la revisión puede haber guardadas posteriores a la próxima, que no son historial. AAAA-MM-DD se ordena como texto.
  const past = list.reviews.filter((r) => r.week_start < current);
  const saved = list.reviews.find((r) => r.week_start === weekStart);

  return (
    <>
      <h2 id={`${id}-week`} className="review-heading">
        {copy.forWeek(formatDay(weekStart))}
      </h2>
      <div role="group" aria-label={copy.week} className="review-weeks">
        <button
          type="button"
          className="review-button review-week"
          aria-pressed={weekStart === current}
          onClick={() => {
            chooseWeek(current);
          }}
        >
          {copy.thisWeek}
        </button>
        <button
          type="button"
          className="review-button review-week"
          aria-pressed={weekStart === next}
          onClick={() => {
            chooseWeek(next);
          }}
        >
          {copy.nextWeek}
        </button>
      </div>
      <div className="review-banner" aria-hidden="true" />
      <section ref={sectionRef} aria-labelledby={`${id}-week`}>
        {/* La clave reinicia los avisos al cambiar de semana. Las sugerencias quedan afuera para que alternar no las vuelva a pedir. */}
        {weekStart === current || weekStart === next ? (
          <WithStepHints nextWeekStart={next}>
            {(hints) => (
              <ReviewEditor
                key={weekStart}
                weekStart={weekStart}
                editable
                hints={hints}
                saved={saved}
              />
            )}
          </WithStepHints>
        ) : (
          <ReviewEditor
            key={weekStart}
            weekStart={weekStart}
            editable={false}
            hints={{}}
            saved={saved}
          />
        )}
      </section>
      <section aria-label={copy.history.title}>
        <details className="review-history">
          <summary className="review-subtitle">
            <span>{copy.history.title}</span>
            <Icon name="next" />
          </summary>
          {past.length === 0 && <p className="review-hint">{copy.history.empty}</p>}
          {past.length > 0 && (
            <ul className="review-list">
              {past.map((review) => {
                const steps = stepsOf(review.checklist);
                return (
                  <li key={review.week_start} className="review-past">
                    <details>
                      <summary>
                        <time dateTime={review.week_start}>{formatDay(review.week_start)}</time>
                        <span className="review-hint">
                          {" · "}
                          {copy.history.stepsDone(
                            steps.filter((step) => review.checklist[step]).length,
                            steps.length,
                          )}
                        </span>
                        <Icon name="next" />
                      </summary>
                      <ul className="review-list">
                        {steps.map((step) => (
                          <li key={step}>
                            <span aria-hidden="true">{review.checklist[step] ? "☑" : "☐"}</span>{" "}
                            {copy.checklist[step]}{" "}
                            <span className="review-hint">
                              ({review.checklist[step] ? copy.done : copy.pending})
                            </span>
                          </li>
                        ))}
                      </ul>
                      <strong>{copy.goals.legend}</strong>
                      {review.goals.length === 0 ? (
                        <p className="review-hint">{copy.history.noGoals}</p>
                      ) : (
                        <ul className="review-list">
                          {review.goals.map((goal, index) => (
                            <li key={index}>{copy.history.goal(goal.title, goal.progress)}</li>
                          ))}
                        </ul>
                      )}
                    </details>
                  </li>
                );
              })}
            </ul>
          )}
        </details>
      </section>
    </>
  );
}

interface StepHint {
  to: string;
  link: string;
  /** Sin dato (todavía cargando o la consulta falló), el paso queda solo con su enlace: son pistas, no la pantalla. */
  count: string | undefined;
}

type StepHints = Partial<Record<Step, StepHint>>;

interface WithStepHintsProps {
  nextWeekStart: string;
  children: (hints: StepHints) => ReactNode;
}

/** Qué hay por revisar en cada paso y adónde ir a hacerlo. Los datos son los de cada pantalla. goals_reviewed no lleva: las metas se editan acá mismo. Es un componente para que solo una semana editable se suscriba a esos datos. */
function WithStepHints({ nextWeekStart, children }: WithStepHintsProps) {
  const inbox = useInboxCount(OPTIONAL);
  const active = useProjectsByStatus("active", OPTIONAL);
  const paused = useProjectsByStatus("paused", OPTIONAL);
  const today = useToday(OPTIONAL);
  const reminders = useReminders(OPTIONAL);
  const timeZone = useMe(OPTIONAL).data?.timezone;
  const notes = useNotes(OPTIONAL);
  return children({
    inbox_empty: {
      to: "/",
      link: copy.links.inbox,
      count: inbox.data && copy.counts.inbox(inbox.data.count),
    },
    projects_next_action: {
      to: "/proyectos?filtro=no_next_action",
      link: copy.links.projects,
      count:
        active.data && copy.counts.projects(active.data.filter((p) => !hasNextAction(p)).length),
    },
    waiting_reviewed: {
      to: `/hoy#${WAITING_ID}`,
      link: copy.links.waiting,
      count:
        today.data && copy.counts.waiting(today.data.waiting.filter(isWaitingDelegation).length),
    },
    reminders_reviewed: {
      to: "/recordatorios",
      link: copy.links.reminders,
      // Hasta el fin de la semana en curso, en la zona de la cuenta: así entran también los vencidos.
      count:
        reminders.data &&
        timeZone &&
        copy.counts.reminders(
          reminders.data.filter((r) => wallClock(r.reminder_at, timeZone).date < nextWeekStart)
            .length,
        ),
    },
    paused_reviewed: {
      to: "/proyectos?vista=paused",
      link: copy.links.paused,
      count: paused.data && copy.counts.paused(paused.data.length),
    },
    notes_placed: {
      to: "/aprendizaje/notas?filtro=unfiled",
      link: copy.links.notes,
      count: notes.data && copy.counts.notes(notes.data.notes.filter(isUnfiled).length),
    },
  });
}

// Lo que el cliente ya sabe que el servidor va a rechazar (RN-50): título vacío al recortar, avance que no es entero de 0 a 100.
const titleInvalid = (goal: GoalDraft) => goal.title.trim() === "";
function progressInvalid({ progress }: GoalDraft) {
  const value = Number(progress);
  return progress.trim() === "" || !Number.isInteger(value) || value < 0 || value > 100;
}

interface ReviewEditorProps {
  weekStart: string;
  editable: boolean;
  hints: StepHints;
  /** Sin revisión guardada para esa semana, el formulario arranca vacío. */
  saved: WeekReview | undefined;
}

function ReviewEditor({ weekStart, editable, hints, saved }: ReviewEditorProps) {
  const id = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const save = usePutWeeklyReview(weekStart);
  const showError = useErrorDialog();
  const { select, drafts, setDrafts } = useDrafts();
  const draft = editable ? drafts[weekStart] : undefined;
  const checklist = draft?.checklist ?? saved?.checklist ?? EMPTY_CHECKLIST;
  const steps = editable ? STEPS : stepsOf(checklist);
  const stepsDone = steps.filter((step) => checklist[step]).length;
  // Se prende solo al tildar el último paso: abrir una revisión ya completa no festeja.
  const [celebrating, setCelebrating] = useState(false);
  const goals =
    draft?.goals ??
    (saved?.goals ?? []).map((goal) => ({
      title: goal.title,
      progress: String(goal.progress),
    }));

  function edit(change: Partial<Draft>) {
    if (save.isError || save.isSuccess) save.reset();
    setDrafts((previous) => ({
      ...previous,
      [weekStart]: { checklist, goals, ...change },
    }));
  }

  useFocusInvalid(formRef, save.error);
  const info = save.error ? classifyError(save.error) : undefined;
  const fields: Partial<Record<string, string>> =
    save.error instanceof HttpError ? save.error.fields : {};
  // El servidor no dice cuál meta falla: el mensaje es de todas, pero solo se marcan las que el borrador ya delata, para que el foco vaya a la mala y no a la primera.
  const goalsError = [fields.goals, fields["goals.title"], fields["goals.progress"]]
    .filter((message) => message !== undefined)
    .join(" ");

  function changeGoal(index: number, change: Partial<GoalDraft>) {
    edit({ goals: goals.map((goal, i) => (i === index ? { ...goal, ...change } : goal)) });
  }

  function submit() {
    if (save.isPending) return;
    const body: WeekReviewInput = {
      // Una revisión anterior a estos pasos los trae en null y el PUT pide un booleano.
      checklist: {
        ...checklist,
        reminders_reviewed: checklist.reminders_reviewed ?? false,
        notes_placed: checklist.notes_placed ?? false,
      },
      goals: goals.map((goal) => ({ title: goal.title, progress: Number(goal.progress) })),
    };
    // La respuesta puede llegar en otra pantalla o después de una edición nueva. Si falla, el borrador queda disponible para reintentar.
    const run = () =>
      save.mutateAsync(body).then(() => {
        setCelebrating(false);
        if (!draft) return;
        setDrafts((previous) => {
          if (previous[weekStart] !== draft) return previous;
          return { ...previous, [weekStart]: undefined };
        });
      });
    run().catch((error: unknown) => {
      showError(error, { title: copy.errors.saveTitle, retry: run });
    });
  }

  function renderSteps(hints: StepHints) {
    return steps.map((step) => {
      const hint = hints[step];
      return (
        <div key={step} className="review-step">
          <label className="review-check">
            <input
              type="checkbox"
              aria-label={copy.checklist[step]}
              aria-describedby={hint?.count !== undefined ? `${id}-${step}` : undefined}
              checked={checklist[step] === true}
              disabled={!editable}
              onChange={(event) => {
                const next = { ...checklist, [step]: event.target.checked };
                edit({ checklist: next });
                setCelebrating(steps.every((s) => next[s]));
              }}
            />
            <span>
              {copy.checklist[step]}{" "}
              {hint?.count !== undefined && (
                <span className="review-hint">
                  (<span id={`${id}-${step}`}>{hint.count}</span>)
                </span>
              )}
            </span>
          </label>
          {hint && (
            <Link
              to={hint.to}
              state={{ reviewReturn: { step, week: weekStart } } satisfies ReviewReturnState}
              data-step={step}
              // La semana elegida puede ser de una visita anterior: se vuelve a la que se está mirando.
              onClick={() => {
                select(weekStart);
              }}
              className="review-link"
              aria-label={hint.link}
              title={hint.link}
            >
              <Icon name="arrow" />
            </Link>
          )}
        </div>
      );
    });
  }

  return (
    <form
      ref={formRef}
      className="review-form"
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
    >
      {!editable && <p className="review-hint">{copy.readOnly}</p>}
      {/* disabled sin aria-busy: la cuenta de pasos de este grupo es una región en vivo. */}
      <fieldset className="review-group" disabled={save.isPending}>
        <legend>
          <span className="review-subtitle">
            <span>{copy.checklist.legend}</span>
            <span className="review-count" aria-live="polite">
              {stepsDone} / {steps.length}
            </span>
          </span>
        </legend>
        <progress max={steps.length} value={stepsDone} aria-hidden="true" />
        {renderSteps(hints)}
        <div role="status">
          {celebrating && (
            <p className="review-celebration">
              <Icon name="check" />
              {copy.completed}
              {CONFETTI.map((angle) => (
                <i
                  key={angle}
                  aria-hidden="true"
                  style={{ "--angle": `${String(angle)}deg` } as CSSProperties}
                />
              ))}
            </p>
          )}
        </div>
      </fieldset>
      <fieldset
        className="review-group"
        aria-describedby={`${id}-goals-error`}
        disabled={save.isPending}
        aria-busy={save.isPending}
      >
        <legend>
          <span className="review-subtitle">
            <span>{copy.goals.legend}</span>
          </span>
        </legend>
        {goals.length === 0 && <p className="review-hint">{copy.goals.empty}</p>}
        {goals.map((goal, index) => (
          <div key={index} className="review-goal">
            <div className="review-fields">
              <input
                type="text"
                className="review-goal-title"
                aria-label={copy.goals.titleFor(index + 1)}
                placeholder={copy.goals.titleFor(index + 1)}
                value={goal.title}
                required
                disabled={!editable}
                aria-invalid={fields["goals.title"] !== undefined && titleInvalid(goal)}
                aria-describedby={`${id}-goals-error`}
                onChange={(event) => {
                  changeGoal(index, { title: event.target.value });
                }}
              />
              <input
                type="number"
                className="review-goal-progress"
                aria-label={copy.goals.progressFor(index + 1)}
                inputMode="numeric"
                min={0}
                max={100}
                step={1}
                required
                value={goal.progress}
                disabled={!editable}
                aria-invalid={fields["goals.progress"] !== undefined && progressInvalid(goal)}
                aria-describedby={`${id}-goals-error`}
                onChange={(event) => {
                  changeGoal(index, { progress: event.target.value });
                }}
              />
              <span aria-hidden="true">%</span>
            </div>
            <progress max={100} value={Number(goal.progress) || 0} aria-hidden="true" />
            {editable && (
              <button
                type="button"
                className="review-remove"
                title={copy.goals.removeFor(index + 1)}
                aria-label={copy.goals.removeFor(index + 1)}
                onClick={() => {
                  edit({ goals: goals.filter((_, i) => i !== index) });
                }}
              >
                <Icon name="plus" />
              </button>
            )}
          </div>
        ))}
        {/* Contenedor siempre montado: los campos lo referencian con aria-describedby. Lo anuncia el role="alert" de abajo, este párrafo no. */}
        <p id={`${id}-goals-error`} className="review-error">
          {goalsError}
        </p>
      </fieldset>
      {editable && (
        <>
          <p role="alert" className="review-error">
            {info?.display === "form" ? reviewFailure(save.error) : ""}
          </p>
          {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
          <p role="status">{save.isSuccess && !draft ? copy.saved : ""}</p>
          <div className="review-actions">
            {goals.length < MAX_GOALS && (
              <button
                type="button"
                className="review-button"
                onClick={() => {
                  edit({ goals: [...goals, { title: "", progress: "0" }] });
                }}
              >
                <Icon name="plus" />
                {copy.goals.add}
              </button>
            )}
            <button type="submit" className="review-primary" disabled={save.isPending}>
              <Icon name="check" />
              {save.isPending && <Spinner />}
              {save.isPending ? strings.inbox.saving : copy.save}
            </button>
          </div>
          <SlowNotice pending={save.isPending} />
        </>
      )}
    </form>
  );
}
