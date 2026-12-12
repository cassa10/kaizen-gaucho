import { useEffect, useId, type ReactNode } from "react";
import { strings } from "../../shared/lib/i18n";
import { useKanbanFilters, useProjects, useSaveKanbanFilters, useSegments } from "./queries";

/** Filtros del tablero: segmento, proyecto y Mostrar pausados (RN-46). Se guardan en el servidor: el tablero los usa al cargar. */
export function KanbanFilterBar() {
  const filters = useKanbanFilters();
  const segments = useSegments();
  const projects = useProjects();
  const save = useSaveKanbanFilters();
  // mutate es estable; save cambia en cada render y, como dependencia del efecto, lo haría repetir el PUT en bucle.
  const { mutate: saveFilters } = save;
  const current = filters.data;
  // Sin filtros leídos no hay valor que mostrar. Mientras se guarda, no se cambia otra vez.
  const disabled = current === undefined || save.isPending;
  const showPaused = current?.show_paused ?? false;
  // Con Mostrar pausados apagado, el filtro guardado de un proyecto En Pausa se limpia (RN-46).
  const savedProject = projects.data?.find((project) => project.id === current?.project_id);
  const clearPausedProject = !showPaused && savedProject?.status === "paused";
  // Tras guardar, project_id queda null: la condición ya no se cumple y el efecto no vuelve a disparar.
  useEffect(() => {
    if (clearPausedProject) {
      saveFilters({
        segment_id: current?.segment_id ?? null,
        project_id: null,
        show_paused: false,
      });
    }
  }, [clearPausedProject, current?.segment_id, saveFilters]);

  return (
    <div className="kanban-filters">
      <FilterSelect
        label={strings.kanban.filters.segment}
        value={current?.segment_id ?? ""}
        disabled={disabled}
        onChange={(value) => {
          save.mutate({
            segment_id: value || null,
            project_id: current?.project_id ?? null,
            show_paused: current?.show_paused ?? false,
          });
        }}
      >
        <option value="">{strings.kanban.filters.allSegments}</option>
        {segments.data?.map((segment) => (
          <option key={segment.id} value={segment.id}>
            {segment.name}
          </option>
        ))}
      </FilterSelect>
      <FilterSelect
        label={strings.kanban.filters.project}
        value={current?.project_id ?? ""}
        disabled={disabled}
        onChange={(value) => {
          save.mutate({
            segment_id: current?.segment_id ?? null,
            project_id: value || null,
            show_paused: current?.show_paused ?? false,
          });
        }}
      >
        <option value="">{strings.kanban.filters.allProjects}</option>
        {projects.data
          ?.filter((project) => showPaused || project.status !== "paused")
          .map((project) => (
            <option key={project.id} value={project.id}>
              {project.title}
            </option>
          ))}
      </FilterSelect>
      <div className="kanban-filter kanban-filter-toggle">
        {/* Interruptor y no casilla: se aplica y se guarda al tocarlo. */}
        <label>
          <input
            type="checkbox"
            role="switch"
            className="kanban-check"
            checked={current?.show_paused ?? false}
            disabled={disabled}
            onChange={(event) => {
              save.mutate({
                segment_id: current?.segment_id ?? null,
                project_id: current?.project_id ?? null,
                show_paused: event.target.checked,
              });
            }}
          />
          {strings.kanban.filters.showPaused}
        </label>
      </div>
      {save.isError && (
        <p role="alert" className="kanban-error">
          {strings.kanban.filters.saveError}
        </p>
      )}
    </div>
  );
}

interface FilterSelectProps {
  label: string;
  value: string;
  disabled: boolean;
  onChange: (value: string) => void;
  children: ReactNode;
}

// El label va separado del select: envolverlo haría que el nombre accesible incluya la opción elegida.
function FilterSelect({ label, value, disabled, onChange, children }: FilterSelectProps) {
  const id = useId();
  return (
    <div className="kanban-filter">
      <label htmlFor={id}>{label}</label>
      <select
        id={id}
        value={value}
        disabled={disabled}
        onChange={(event) => {
          onChange(event.target.value);
        }}
      >
        {children}
      </select>
    </div>
  );
}
