import type { CSSProperties } from "react";
import { strings } from "../../shared/lib/i18n";
import type { Area } from "../planning/areaQueries";

/** Marca de un área: punto de su color, emoji, nombre y ★ si es prioritaria. */
export function AreaMark({ area }: { area: Area }) {
  return (
    <span className="project-area-mark">
      <span
        className="project-area-dot"
        style={{ "--area-color": `var(--ctx-${area.color})` } as CSSProperties}
        aria-hidden="true"
      />
      {area.emoji && (
        <span className="project-area-emoji" aria-hidden="true">
          {area.emoji}
        </span>
      )}
      <span>{area.name}</span>
      {area.priority && (
        <span className="project-area-star" role="img" aria-label={strings.goals.priority}>
          ★
        </span>
      )}
    </span>
  );
}
