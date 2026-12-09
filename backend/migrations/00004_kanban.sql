-- Kanban por contexto (E4). Forward-only: no lleva bloque Down.
-- +goose Up
-- Filtros del tablero por usuario. Igual que default_segment_id: se limpian si se borra el segmento o el proyecto.
ALTER TABLE user_settings
    ADD COLUMN kanban_segment_id uuid,
    ADD COLUMN kanban_project_id uuid,
    -- SET NULL solo sobre cada columna: user_id es NOT NULL (exige PostgreSQL 15 o superior).
    ADD FOREIGN KEY (kanban_segment_id, user_id) REFERENCES segments (id, user_id) ON DELETE SET NULL (kanban_segment_id),
    ADD FOREIGN KEY (kanban_project_id, user_id) REFERENCES projects (id, user_id) ON DELETE SET NULL (kanban_project_id);

-- Orden de contextos: se reutiliza contexts.sort_order. El contexto propio nuevo lleva un sort_order mayor que los predefinidos.
-- Nombre de contexto propio: entre 1 y 60 caracteres sin contar los espacios de los extremos. Los predefinidos no pasan por el CHECK.
ALTER TABLE contexts
    ADD CONSTRAINT contexts_custom_name_length CHECK (is_system OR char_length(btrim(name)) BETWEEN 1 AND 60);
