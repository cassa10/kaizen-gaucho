-- +goose Up
-- Descripción en texto plano de la Acción Siguiente y del recordatorio (#270). Opcional: NULL si no tiene.
ALTER TABLE next_actions ADD COLUMN description text;
