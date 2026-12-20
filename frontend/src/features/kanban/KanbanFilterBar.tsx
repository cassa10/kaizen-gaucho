import { useEffect, useEffectEvent, useId, type ReactNode } from "react";
import { strings } from "../../shared/lib/i18n";
import { Notice } from "../../shared/ui/Notice";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { useKanbanFilters, useSaveKanbanFilters, useSegments, type KanbanFilters } from "./queries";
import { OPTIONAL } from "../../state/optionalQuery";

/** Filtros del tablero: segmento, proyecto y Mostrar pausados (RN-46). Se guardan en el servidor: el tablero los usa al cargar. */
export function KanbanFilterBar() {
  const filters = useKanbanFilters();
  const segments = useSegments(OPTIONAL);
  const cleanup = useSaveKanbanFilters();
  const save = useSaveKanbanFilters();
  const showError = useErrorDialog();
  const current = filters.data;
  // Sin filtros leídos no hay valor que mostrar. Mientras se guarda, no se cambia otra vez.
  const disabled = current === undefined || save.isPending || cleanup.isPending;
  const showPaused = current?.show_paused ?? false;
  // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
  function saveFilters(body: KanbanFilters) {
    const run = () => save.mutateAsync(body);
    run().catch((error: unknown) => {
      showError(error, { title: strings.kanban.filters.saveErrorTitle, retry: run });
    });
  }
  // La limpieza automática avisa en la barra. El próximo cambio incluye el filtro corregido.
  const clearProject = useEffectEvent(() => {
    if (current) cleanup.mutate(current);
  });
  useEffect(() => {
    if (filters.clearId) clearProject();
  }, [filters.clearId, current?.segment_id]);

  return (
    <div className="kanban-filters">
      <FilterSelect
        label={strings.kanban.filters.segment}
        value={current?.segment_id ?? ""}
        disabled={disabled}
        onChange={(value) => {
          saveFilters({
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
          saveFilters({
            segment_id: current?.segment_id ?? null,
            project_id: value || null,
            show_paused: current?.show_paused ?? false,
          });
        }}
      >
        <option value="">{strings.kanban.filters.allProjects}</option>
        {filters.projects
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
              saveFilters({
                segment_id: current?.segment_id ?? null,
                project_id: filters.pausedId ? null : (current?.project_id ?? null),
                show_paused: event.target.checked,
              });
            }}
          />
          {strings.kanban.filters.showPaused}
        </label>
      </div>
      {filters.clearId && cleanup.isError && (
        <Notice role="status">{strings.kanban.filters.clearError}</Notice>
      )}
      <ActionError
        error={save.error}
        text={() => strings.kanban.filters.saveError}
        className="kanban-error"
      />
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
