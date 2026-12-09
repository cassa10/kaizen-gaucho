-- Para hoy se decide con action_date (ADR-0011). is_today nunca se leyó ni se escribió (00003). Forward-only: no lleva bloque Down.
-- +goose Up
ALTER TABLE next_actions DROP COLUMN is_today;
