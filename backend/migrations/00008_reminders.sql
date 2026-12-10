-- Recordatorios con aviso previo (ADR-0011). Forward-only: no lleva bloque Down.
-- +goose Up
-- Horas de aviso antes de reminder_at: de 0 a 720 (30 días). Solo tiene sentido en los recordatorios.
ALTER TABLE next_actions
    ADD COLUMN warn_before_hours smallint NOT NULL DEFAULT 24 CHECK (warn_before_hours BETWEEN 0 AND 720);

-- Lista de recordatorios abiertos del usuario, por reminder_at.
CREATE INDEX next_actions_open_reminders ON next_actions (user_id, reminder_at) WHERE is_reminder AND NOT done;
