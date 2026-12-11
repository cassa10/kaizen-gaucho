-- Fechas de calendario de date a timestamptz (ADR-0014). Forward-only: no lleva bloque Down.
-- Sin conversión de datos: no hay producción y la base de desarrollo se regenera. A partir de acá el app guarda el inicio del día en la zona del usuario.
-- +goose Up
ALTER TABLE next_actions
    ALTER COLUMN action_date TYPE timestamptz,
    ALTER COLUMN follow_up_date TYPE timestamptz;

ALTER TABLE projects
    ALTER COLUMN target_date TYPE timestamptz;

ALTER TABLE daily_plans
    ALTER COLUMN plan_date TYPE timestamptz;
