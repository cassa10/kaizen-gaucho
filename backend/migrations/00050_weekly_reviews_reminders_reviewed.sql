-- Paso «Recordatorios revisados» de la revisión semanal (RN-49). Forward-only: no lleva bloque Down.
-- +goose Up
-- Sin DEFAULT a propósito: NULL es una revisión guardada antes de que existiera el paso.
ALTER TABLE weekly_reviews ADD COLUMN reminders_reviewed boolean;
