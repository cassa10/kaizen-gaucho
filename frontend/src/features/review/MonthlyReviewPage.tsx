import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { SlowNotice, Spinner } from "../../shared/ui/Pending";
import { Skeleton } from "../../shared/ui/Skeleton";
import { OPTIONAL } from "../../state/optionalQuery";
import { useAnnualVision } from "../planning/queries";
import {
  MONTHLY_REVIEW_STEPS,
  type MonthlyReviewProgress,
  useAdvanceMonthlyReview,
  useMonthlyReviews,
} from "./monthlyQueries";
import "./WeeklyReviewPage.css";
import "./MonthlyReviewPage.css";

const t = strings.monthlyReview;
const monthFormat = new Intl.DateTimeFormat("es-AR", {
  month: "long",
  year: "numeric",
  timeZone: "UTC",
});
const destinations = [
  [
    { to: "/proyectos", label: strings.shell.projects },
    { to: "/planificacion/objetivos", label: strings.planning.goals },
  ],
  [{ to: "/planificacion/areas", label: strings.planning.areas }],
  [{ to: "/kanban", label: strings.shell.kanban }],
  [{ to: "/kanban", label: strings.shell.kanban }],
];

function formatMonth(month: string) {
  return monthFormat.format(new Date(month));
}

export function MonthlyReviewPage() {
  const { data, isPending } = useMonthlyReviews();
  const [selected, select] = useState("");
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    heading.current?.focus();
  }, []);

  const pending = data?.reviews.filter((review) => review.steps_completed < MONTHLY_REVIEW_STEPS);
  const review =
    data?.reviews.find((entry) => entry.month_start === selected) ??
    pending?.[0] ??
    data?.reviews.find((entry) => entry.month_start === data.current_month);

  return (
    <div className="review monthly-review">
      <Link className="areas-back" to="/planificacion">
        <Icon name="next" />
        {strings.shell.planning}
      </Link>
      <h1 tabIndex={-1} ref={heading} className="review-title">
        {strings.planning.monthly}
      </h1>
      {isPending && <Skeleton label={t.loading} rows={4} />}
      {data && !review && (
        <p>
          {data.configured ? t.notDue : t.notConfigured}{" "}
          <Link to="/configuracion">{strings.shell.settings}</Link>
        </p>
      )}
      {review && (
        <>
          {pending?.some((entry) => entry.month_start !== review.month_start) && (
            <label className="monthly-period">
              {t.period}
              <select
                value={review.month_start}
                onChange={(e) => {
                  select(e.target.value);
                }}
              >
                {[review, ...pending.filter((entry) => entry !== review)]
                  .sort((a, b) => a.month_start.localeCompare(b.month_start))
                  .map((entry) => (
                    <option key={entry.month_start} value={entry.month_start}>
                      {formatMonth(entry.month_start)}
                    </option>
                  ))}
              </select>
            </label>
          )}
          <ReviewSteps key={review.month_start} review={review} keepSelected={select} />
        </>
      )}
    </div>
  );
}

function ReviewSteps({
  review,
  keepSelected,
}: {
  review: MonthlyReviewProgress;
  keepSelected: (month: string) => void;
}) {
  const { month_start: month, steps_completed: done } = review;
  const save = useAdvanceMonthlyReview(month);
  const showError = useErrorDialog();
  const progress = useRef<HTMLParagraphElement>(null);
  const complete = done === MONTHLY_REVIEW_STEPS;

  function advance() {
    if (save.isPending || complete) return;
    keepSelected(month);
    const run = async (signal?: AbortSignal) => {
      await save.mutateAsync({ steps: done + 1, signal });
      progress.current?.focus();
    };
    run().catch((error: unknown) => {
      showError(error, { title: t.saveErrorTitle, retry: run });
    });
  }

  return (
    <section className="review-form" aria-label={formatMonth(month)}>
      <header className="monthly-progress">
        <h2 className="review-subtitle">{formatMonth(month)}</h2>
        <p role="status" ref={progress} tabIndex={-1}>
          {complete ? t.complete : t.progress(done)}
        </p>
      </header>
      <ol className="monthly-steps">
        {t.steps.map((step, index) => (
          <li key={step.title} aria-current={index === done ? "step" : undefined}>
            <h3>
              {index < done && <Icon name="check" />}
              {step.title}
            </h3>
            {index === done && (
              <div className="monthly-guide">
                <p>{step.hint}</p>
                {index === MONTHLY_REVIEW_STEPS - 1 ? (
                  <VisionStatus />
                ) : (
                  <div className="review-actions">
                    {destinations[index]?.map(({ to, label }) => (
                      <Link key={to} to={to} className="review-button">
                        {label}
                      </Link>
                    ))}
                  </div>
                )}
              </div>
            )}
          </li>
        ))}
      </ol>
      {!complete && (
        <>
          <div className="review-actions">
            <button
              type="button"
              className="review-primary"
              onClick={advance}
              disabled={save.isPending}
              aria-busy={save.isPending}
            >
              {save.isPending && <Spinner />}
              {save.isPending ? t.saving : done === MONTHLY_REVIEW_STEPS - 1 ? t.finish : t.next}
            </button>
          </div>
          <SlowNotice pending={save.isPending} />
          <ActionError error={save.error} text={() => t.saveError} />
        </>
      )}
    </section>
  );
}

function VisionStatus() {
  const { data, isPending, isError } = useAnnualVision(OPTIONAL);
  const to = "/planificacion/vision-anual";

  if (data?.renewal_due) {
    return (
      <Notice role="status">
        <span>
          {strings.planning.renewalDue} <Link to={to}>{strings.planning.renew}</Link>
        </span>
      </Notice>
    );
  }
  return (
    <div className="monthly-guide">
      {isPending && <p>{strings.planning.loading}</p>}
      {isError && !data && <p>{t.visionUnavailable}</p>}
      {data && <p>{data.text ? t.visionCurrent : t.visionEmpty}</p>}
      <div>
        <Link to={to} className="review-button">
          {strings.planning.vision}
        </Link>
      </div>
    </div>
  );
}
