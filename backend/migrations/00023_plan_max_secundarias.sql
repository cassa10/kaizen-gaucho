-- Máximo de acciones secundarias del plan del día por usuario (issue #172). Forward-only: no lleva bloque Down.
-- +goose Up
-- Por defecto 5, de 0 a 25. Un usuario sin fila en user_settings lee el mismo 5 (settings.DefaultMaxSecondaries).
ALTER TABLE user_settings
    ADD COLUMN max_secondaries smallint NOT NULL DEFAULT 5 CHECK (max_secondaries BETWEEN 0 AND 25);

-- La posición de la Roca cuenta como una más: con 25 secundarias, la última queda en 25. El CHECK de la 00007 (0 a 2) se reemplaza.
ALTER TABLE daily_plan_items
    DROP CONSTRAINT daily_plan_items_position_check,
    ADD CONSTRAINT daily_plan_items_position_check CHECK (position BETWEEN 0 AND 25);
