import type { components } from "../../api/generated/schema";

export type ContextColor = components["schemas"]["ContextColor"];

/** Paleta de contextos en el orden del selector (RN-51). Las claves son las de la API; los nombres van en strings.contextColors. */
export const CONTEXT_COLORS: readonly ContextColor[] = [
  "red",
  "green",
  "yellow",
  "celeste",
  "violet",
  "leather",
  "stone",
];
