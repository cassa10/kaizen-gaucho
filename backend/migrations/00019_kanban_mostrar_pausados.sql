-- Filtro "Mostrar pausados" del Kanban (RN-46): por defecto el tablero oculta las acciones de proyectos En Pausa. Forward-only: no lleva bloque Down.
-- +goose Up
ALTER TABLE user_settings
    ADD COLUMN kanban_show_paused boolean NOT NULL DEFAULT false;
