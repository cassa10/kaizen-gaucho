import { useEffect, useRef } from "react";
import { Link, useLocation } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import { OPTIONAL } from "../../state/optionalQuery";
import { MONTHLY_REVIEW_STEPS, useMonthlyReviews } from "../review/monthlyQueries";
import { useAnnualVision } from "./queries";
import "./PlanningPage.css";

export function PlanningPage() {
  const heading = useRef<HTMLHeadingElement>(null);
  const { key } = useLocation();
  const text = strings.planning;
  // La visión es un adelanto de la tarjeta: si falla, la tarjeta pide escribirla y la pantalla sigue.
  const { data } = useAnnualVision(OPTIONAL);

  const monthly = useMonthlyReviews(OPTIONAL);
  const pending =
    monthly.data?.reviews.filter((review) => review.steps_completed < MONTHLY_REVIEW_STEPS)
      .length ?? 0;

  useEffect(() => {
    heading.current?.focus();
  }, [key]);

  return (
    <div className="planning">
      <h1 tabIndex={-1} ref={heading}>
        {strings.shell.planning}
      </h1>
      <Link to="/planificacion/vision-anual" className="planning-vision" aria-label={text.vision}>
        <h2>
          <Icon name="planning" />
          {text.vision}
        </h2>
        <p>{data?.text || text.visionPrompt}</p>
      </Link>
      <Link to="/planificacion/areas" className="planning-areas" aria-label={text.areas}>
        <h2>
          {text.areas}
          <Icon name="next" />
        </h2>
        <p>{text.areasPrompt}</p>
      </Link>
      <Link to="/planificacion/objetivos" className="planning-areas" aria-label={text.goals}>
        <h2>
          {text.goals}
          <Icon name="next" />
        </h2>
        <p>{text.goalsPrompt}</p>
      </Link>
      <Link to="/planificacion/revision-mensual" className="planning-monthly">
        <Icon name="today" />
        <div>
          <h2>{text.monthly}</h2>
          <p>{pending > 0 ? strings.monthlyReview.pending(pending) : text.monthlyPrompt}</p>
        </div>
      </Link>
    </div>
  );
}
