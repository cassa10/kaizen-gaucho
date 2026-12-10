-- Índice para el conteo de acciones por proyecto del listado (RN-32). Forward-only: no lleva bloque Down.
-- +goose Up
CREATE INDEX next_actions_user_project ON next_actions (user_id, project_id);
