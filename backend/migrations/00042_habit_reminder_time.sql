-- +goose Up
-- Hora de aviso opcional del hábito (#279). NULL si no tiene; hora local sin zona, se guarda y se muestra pero no se envía ningún aviso (RN-66).
-- Hora de minutos enteros y antes de 24:00: la API guarda HH:MM, como en las revisiones.
ALTER TABLE habits
    ADD COLUMN reminder_time time,
    ADD CONSTRAINT habits_reminder_time_format CHECK (EXTRACT(SECOND FROM reminder_time) = 0 AND reminder_time < time '24:00');
