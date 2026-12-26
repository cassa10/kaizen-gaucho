import { createContext, useContext, useState, type ReactNode } from "react";
import type { WeekReview } from "./queries";

export type GoalAction = WeekReview["goals"][number]["actions"][number];

export interface GoalDraft {
  /** Clave de React estable: al quitar una meta, el estado de su tarjeta no pasa a otra. */
  key: string;
  /** Sin id es una meta nueva. */
  id?: string;
  title: string;
  /** Lo guardado; ya no se edita. */
  progress: number;
  actions: GoalAction[];
  area_ids: string[];
  goal_ids: string[];
}

export interface Draft {
  checklist: WeekReview["checklist"];
  goals: GoalDraft[];
}

function useDraftState() {
  const [selected, select] = useState<string>();
  const [drafts, setDrafts] = useState<Record<string, Draft | undefined>>({});
  return { selected, select, drafts, setDrafts };
}

const DraftContext = createContext<ReturnType<typeof useDraftState> | null>(null);

// Vive en las rutas privadas: se conserva entre pantallas y se desmonta al salir de la sesión.
export function ReviewDrafts({ children }: { children: ReactNode }) {
  const state = useDraftState();
  return <DraftContext value={state}>{children}</DraftContext>;
}

export function useDrafts() {
  const state = useContext(DraftContext);
  if (!state) throw new Error("Falta ReviewDrafts");
  return state;
}
