-- +goose Up
-- Peso opcional del hábito para el cumplimiento del día (#277). NULL si no tiene peso: cuenta como 1.
ALTER TABLE habits
    ADD COLUMN weight integer,
    ADD CONSTRAINT habits_weight_range CHECK (weight BETWEEN 1 AND 100);
