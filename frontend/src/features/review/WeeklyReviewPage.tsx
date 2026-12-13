import { useId, useRef, useState } from "react";
import { Link } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { HttpError, useInboxItems } from "../inbox/queries";
import { formatDay } from "../inbox/time";
import { hasNextAction, useProjectsByStatus } from "../projects/queries";
import { useFocusInvalid } from "../settings/useFocusInvalid";
import { useToday } from "../today/queries";
import {
  reviewFailure,
  usePutWeeklyReview,
  useWeeklyReviews,
  type WeekReview,
  type WeekReviewInput,
  type WeekReviewList,
} from "./queries";
import "./WeeklyReviewPage.css";

type Checklist = WeekReview["checklist"];
type Step = keyof Checklist;

const STEPS: Step[] = [
  "inbox_empty",
  "projects_next_action",
  "waiting_reviewed",
  "paused_reviewed",
  "goals_reviewed",
];
const EMPTY_CHECKLIST: Checklist = {
  inbox_empty: false,
  projects_next_action: false,
  waiting_reviewed: false,
  paused_reviewed: false,
  goals_reviewed: false,
};
const MAX_GOALS = 3;

const copy = strings.review;

/** Revisión semanal (RN-48 a RN-50): se edita la semana actual y la próxima; las pasadas quedan de solo lectura. */
export function WeeklyReviewPage() {
  const reviews = useWeeklyReviews();

  return (
    <div className="review">
      <h1 className="review-title">{copy.title}</h1>
      {reviews.isPending && <p role="status">{copy.loading}</p>}
      {reviews.isError && (
        <p role="alert" className="review-error">
          {copy.loadError}
        </p>
      )}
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
  const [weekStart, setWeekStart] = useState(current);
  // Pasadas son las anteriores a la actual: tras cambiar el día de la revisión puede haber guardadas posteriores a la próxima, que no son historial. AAAA-MM-DD se ordena como texto.
  const past = list.reviews.filter((r) => r.week_start < current);

  return (
    <>
      <div role="group" aria-label={copy.week} className="review-weeks">
        <button
          type="button"
          className="review-button review-week"
          aria-pressed={weekStart === current}
          onClick={() => {
            setWeekStart(current);
          }}
        >
          {copy.thisWeek}
        </button>
        <button
          type="button"
          className="review-button review-week"
          aria-pressed={weekStart === next}
          onClick={() => {
            setWeekStart(next);
          }}
        >
          {copy.nextWeek}
        </button>
      </div>
      <section aria-labelledby={`${id}-week`} className="review-section">
        <h2 id={`${id}-week`} className="review-heading">
          {copy.forWeek(formatDay(weekStart))}
        </h2>
        {/* La clave reinicia el formulario y el aviso al cambiar de semana. */}
        <ReviewEditor
          key={weekStart}
          weekStart={weekStart}
          editable={weekStart === current || weekStart === next}
          saved={list.reviews.find((r) => r.week_start === weekStart)}
        />
      </section>
      <section aria-labelledby={`${id}-history`} className="review-section">
        <h2 id={`${id}-history`} className="review-heading">
          {copy.history.title}
        </h2>
        {past.length === 0 && <p className="review-hint">{copy.history.empty}</p>}
        {past.length > 0 && (
          <ul className="review-list">
            {past.map((review) => (
              <li key={review.week_start} className="review-past">
                <p>
                  <time dateTime={review.week_start}>{formatDay(review.week_start)}</time>
                  <span className="review-hint">
                    {" · "}
                    {copy.history.stepsDone(
                      STEPS.filter((step) => review.checklist[step]).length,
                      STEPS.length,
                    )}
                  </span>
                </p>
                {review.goals.length === 0 ? (
                  <p className="review-hint">{copy.history.noGoals}</p>
                ) : (
                  <ul className="review-list">
                    {review.goals.map((goal, index) => (
                      <li key={index}>{copy.history.goal(goal.title, goal.progress)}</li>
                    ))}
                  </ul>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  );
}

interface StepHint {
  to: string;
  link: string;
  /** Sin dato todavía (cargando o con error), el paso queda solo con su enlace. */
  count: string | undefined;
}

/** Qué hay por revisar en cada paso y adónde ir a hacerlo. Los datos son los de cada pantalla. goals_reviewed no lleva: las metas se editan acá mismo. */
function useStepHints(): Partial<Record<Step, StepHint>> {
  const inbox = useInboxItems();
  const active = useProjectsByStatus("active");
  const paused = useProjectsByStatus("paused");
  const today = useToday();
  return {
    inbox_empty: {
      to: "/",
      link: copy.links.inbox,
      count: inbox.data && copy.counts.inbox(inbox.data.count),
    },
    projects_next_action: {
      to: "/proyectos",
      link: copy.links.projects,
      count:
        active.data && copy.counts.projects(active.data.filter((p) => !hasNextAction(p)).length),
    },
    waiting_reviewed: {
      to: "/hoy",
      link: copy.links.waiting,
      count: today.data && copy.counts.waiting(today.data.waiting.length),
    },
    paused_reviewed: {
      to: "/proyectos",
      link: copy.links.paused,
      count: paused.data && copy.counts.paused(paused.data.length),
    },
  };
}

// El avance se edita como texto: un campo vacío no se vuelve 0 en silencio.
interface GoalDraft {
  title: string;
  progress: string;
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
  /** Sin revisión guardada para esa semana, el formulario arranca vacío. */
  saved: WeekReview | undefined;
}

function ReviewEditor({ weekStart, editable, saved }: ReviewEditorProps) {
  const id = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const save = usePutWeeklyReview(weekStart);
  const hints = useStepHints();
  const [checklist, setChecklist] = useState<Checklist>(saved?.checklist ?? EMPTY_CHECKLIST);
  const [goals, setGoals] = useState<GoalDraft[]>(
    (saved?.goals ?? []).map((goal) => ({ title: goal.title, progress: String(goal.progress) })),
  );
  useFocusInvalid(formRef, save.error);
  const fields: Partial<Record<string, string>> =
    save.error instanceof HttpError ? save.error.fields : {};
  // El servidor no dice cuál meta falla: el mensaje es de todas, pero solo se marcan las que el borrador ya delata, para que el foco vaya a la mala y no a la primera.
  const goalsError = [fields.goals, fields["goals.title"], fields["goals.progress"]]
    .filter((message) => message !== undefined)
    .join(" ");

  function changeGoal(index: number, change: Partial<GoalDraft>) {
    setGoals(goals.map((goal, i) => (i === index ? { ...goal, ...change } : goal)));
  }

  function submit() {
    if (save.isPending) return;
    const body: WeekReviewInput = {
      checklist,
      goals: goals.map((goal) => ({ title: goal.title, progress: Number(goal.progress) })),
    };
    save.mutate(body);
  }

  return (
    <form
      ref={formRef}
      className="review-form"
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
      onChange={() => {
        if (save.isError) save.reset();
      }}
    >
      {!editable && <p className="review-hint">{copy.readOnly}</p>}
      <fieldset className="review-group">
        <legend className="review-subtitle">{copy.checklist.legend}</legend>
        {STEPS.map((step) => {
          const hint = editable ? hints[step] : undefined;
          return (
            <div key={step} className="review-step">
              <label className="review-check">
                <input
                  type="checkbox"
                  checked={checklist[step]}
                  disabled={!editable}
                  onChange={(event) => {
                    setChecklist({ ...checklist, [step]: event.target.checked });
                  }}
                />
                {copy.checklist[step]}
              </label>
              {hint?.count !== undefined && <span className="review-hint">{hint.count}</span>}
              {hint && (
                <Link to={hint.to} className="review-link">
                  {hint.link}
                </Link>
              )}
            </div>
          );
        })}
      </fieldset>
      <fieldset className="review-group" aria-describedby={`${id}-goals-error`}>
        <legend className="review-subtitle">{copy.goals.legend}</legend>
        {goals.length === 0 && <p className="review-hint">{copy.goals.empty}</p>}
        {goals.map((goal, index) => (
          <div key={index} className="review-goal">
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
            {editable && (
              <button
                type="button"
                className="review-button"
                aria-label={copy.goals.removeFor(index + 1)}
                onClick={() => {
                  setGoals(goals.filter((_, i) => i !== index));
                }}
              >
                {copy.goals.remove}
              </button>
            )}
          </div>
        ))}
        {editable && goals.length < MAX_GOALS && (
          <button
            type="button"
            className="review-button"
            onClick={() => {
              setGoals([...goals, { title: "", progress: "0" }]);
            }}
          >
            {copy.goals.add}
          </button>
        )}
        {/* Contenedor siempre montado: los campos lo referencian con aria-describedby. Lo anuncia el role="alert" de abajo, este párrafo no. */}
        <p id={`${id}-goals-error`} className="review-error">
          {goalsError}
        </p>
      </fieldset>
      {editable && (
        <>
          <p role="alert" className="review-error">
            {save.isError ? reviewFailure(save.error) : ""}
          </p>
          <p role="status">{save.isSuccess ? copy.saved : ""}</p>
          <button type="submit" className="review-primary" disabled={save.isPending}>
            {save.isPending ? strings.inbox.saving : strings.inbox.save}
          </button>
        </>
      )}
    </form>
  );
}
