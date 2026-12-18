import { useEffect, useRef } from "react";
import { useLocation } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import "./PlanningPage.css";

export function PlanningPage() {
  const heading = useRef<HTMLHeadingElement>(null);
  const { key } = useLocation();
  const text = strings.planning;

  useEffect(() => {
    heading.current?.focus();
  }, [key]);

  return (
    <div className="planning">
      <h1 tabIndex={-1} ref={heading}>
        {strings.shell.planning}
      </h1>
      <section className="planning-vision">
        <h2>
          <Icon name="planning" />
          {text.vision}
        </h2>
        <p>{text.visionPrompt}</p>
      </section>
      <section>
        <h2>{text.areas}</h2>
        <p>{text.areasPrompt}</p>
      </section>
      <section>
        <h2>{text.goals}</h2>
        <p>{text.goalsPrompt}</p>
      </section>
      <section className="planning-monthly">
        <Icon name="today" />
        <div>
          <h2>{text.monthly}</h2>
          <p>{text.monthlyPrompt}</p>
        </div>
      </section>
    </div>
  );
}
