-- Revisión mensual opcional del usuario (RN-58, issue #206). Forward-only: no lleva bloque Down.
-- +goose Up
-- Es independiente de la semanal. kind es day (un día fijo del mes), last_weekday (la última vez que cae un día de la semana) o last_day (el último día del mes). La hora va en la zona de users.timezone, así que no se guarda zona acá.
ALTER TABLE user_settings
    ADD COLUMN monthly_review_kind text,
    ADD COLUMN monthly_review_day smallint,
    ADD COLUMN monthly_review_weekday smallint,
    ADD COLUMN monthly_review_time time,
    -- Del 1 al 28 para que el día exista en todos los meses.
    ADD CONSTRAINT user_settings_monthly_review_day_range CHECK (monthly_review_day BETWEEN 1 AND 28),
    -- Igual que el día de la semana de la semanal: 0 domingo a 6 sábado.
    ADD CONSTRAINT user_settings_monthly_review_weekday_range CHECK (monthly_review_weekday BETWEEN 0 AND 6),
    -- Todo null, o un tipo con exactamente sus campos y la hora (RN-58). Un tipo desconocido cae en el ELSE. Cada rama da true o false, nunca null: un null pasaría el CHECK.
    ADD CONSTRAINT user_settings_monthly_review_shape CHECK (
        (monthly_review_kind IS NULL AND monthly_review_day IS NULL AND monthly_review_weekday IS NULL AND monthly_review_time IS NULL)
        OR (monthly_review_kind IS NOT NULL AND monthly_review_time IS NOT NULL AND CASE monthly_review_kind
            WHEN 'day' THEN monthly_review_day IS NOT NULL AND monthly_review_weekday IS NULL
            WHEN 'last_weekday' THEN monthly_review_day IS NULL AND monthly_review_weekday IS NOT NULL
            WHEN 'last_day' THEN monthly_review_day IS NULL AND monthly_review_weekday IS NULL
            ELSE false
        END)
    ),
    -- Hora de minutos enteros y antes de 24:00: la API guarda HH:MM, como en la semanal.
    ADD CONSTRAINT user_settings_monthly_review_time_format CHECK (EXTRACT(SECOND FROM monthly_review_time) = 0 AND monthly_review_time < time '24:00');
