-- La prioridad de las Acciones Siguientes no se usa en ningún lado. Forward-only: no lleva bloque Down.
-- Contract: la app anterior no la lee ni la escribe (el INSERT usa el default).
-- +goose Up
ALTER TABLE next_actions DROP COLUMN priority;
