-- Preferencias del usuario: Revisión semanal (RN-39) y enlace de NotebookLM (RN-40). Forward-only: no lleva bloque Down.
-- +goose Up
-- Día (0 domingo a 6 sábado) y hora local de la Revisión semanal. La hora va en la zona de users.timezone, así que no se guarda zona acá.
ALTER TABLE user_settings
    ADD COLUMN weekly_review_weekday smallint,
    ADD COLUMN weekly_review_time time,
    ADD COLUMN notebooklm_url text,
    ADD CONSTRAINT user_settings_weekly_review_range CHECK (weekly_review_weekday BETWEEN 0 AND 6),
    -- Día y hora van juntos o no van (RN-39).
    ADD CONSTRAINT user_settings_weekly_review_pair CHECK ((weekly_review_weekday IS NULL) = (weekly_review_time IS NULL)),
    -- Hora de minutos enteros y antes de 24:00: la API guarda HH:MM. Sin esto, '09:05:30' o '24:00:00' entrarían.
    ADD CONSTRAINT user_settings_weekly_review_time_format CHECK (EXTRACT(SECOND FROM weekly_review_time) = 0 AND weekly_review_time < time '24:00'),
    -- Largo en caracteres: el dominio valida la forma https (RN-40).
    ADD CONSTRAINT user_settings_notebooklm_url_length CHECK (char_length(notebooklm_url) <= 2048);
