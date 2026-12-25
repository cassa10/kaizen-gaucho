import type { Area } from "../planning/areaQueries";
import type { Goal } from "../planning/goalQueries";
import type { Project } from "./queries";

/** Las áreas del proyecto, en su orden, cada una con sus objetivos vinculados (RN-57). Lo que no está en las listas no aparece. */
export function areaLinks(
  project: Pick<Project, "area_ids" | "goal_ids">,
  areas: Area[] = [],
  goals: Goal[] = [],
): { area: Area; goals: Goal[] }[] {
  return project.area_ids.flatMap((areaId) => {
    const area = areas.find((item) => item.id === areaId);
    if (!area) return [];
    const linked = project.goal_ids.flatMap(
      (goalId) => goals.find((goal) => goal.id === goalId && goal.area_id === areaId) ?? [],
    );
    return [{ area, goals: linked }];
  });
}
