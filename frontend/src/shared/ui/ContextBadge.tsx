import type { CSSProperties } from "react";
import type { ContextColor } from "../lib/contextColors";

/** Píldora con el nombre del contexto en su color (RN-51). El color va en --ctx y tokens.css lo pinta. */
export function ContextBadge({ name, color }: { name: string; color: ContextColor }) {
  return (
    <span className="context-badge" style={{ "--ctx": `var(--ctx-${color})` } as CSSProperties}>
      {name}
    </span>
  );
}
