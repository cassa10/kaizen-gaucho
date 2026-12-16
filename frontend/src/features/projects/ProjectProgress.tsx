import { strings } from "../../shared/lib/i18n";
import type { Project } from "./queries";

export function ProjectProgress({
  project,
  detail = false,
}: {
  project: Project;
  detail?: boolean;
}) {
  const { actions_done: done, actions_total: total } = project;
  // RN-32: sin acciones el progreso es cero. El redondeo no puede anticipar el 100 %.
  const rounded = total === 0 ? 0 : Math.round((done / total) * 100);
  const percent = done < total ? Math.min(rounded, 99) : rounded;
  return (
    <div className="project-progress">
      {detail && (
        <p>
          {strings.projectDetail.advance(percent)} ·{" "}
          <span>{strings.projectDetail.progress(done, total)}</span>
        </p>
      )}
      <progress
        max={100}
        value={percent}
        aria-label={project.title}
        aria-valuetext={strings.projects.progress(percent, total)}
      />
      {!detail && <span>{strings.projects.progress(percent, total)}</span>}
    </div>
  );
}
