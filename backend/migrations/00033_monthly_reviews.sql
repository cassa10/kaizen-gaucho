-- +goose Up
-- Primer mes local que genera revisiones. Las cuentas ya configuradas arrancan en el mes de la migración.
ALTER TABLE user_settings ADD COLUMN monthly_review_since date;

UPDATE user_settings s
SET monthly_review_since = date_trunc('month', now() AT TIME ZONE u.timezone)::date
FROM users u
WHERE u.id = s.user_id AND s.monthly_review_kind IS NOT NULL;

CREATE TABLE monthly_reviews (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    month_start date NOT NULL CHECK (EXTRACT(DAY FROM month_start) = 1),
    steps_completed smallint NOT NULL CHECK (steps_completed BETWEEN 1 AND 5),
    PRIMARY KEY (user_id, month_start)
);
