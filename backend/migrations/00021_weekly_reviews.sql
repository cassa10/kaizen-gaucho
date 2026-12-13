-- Revisión semanal (RN-48 a RN-50): una por usuario y semana, con sus 5 pasos y hasta 3 metas. Forward-only: no lleva bloque Down.
-- Las semanas ya guardadas no se recalculan si el usuario cambia el día de la revisión: week_start es el dato, no se deriva de user_settings.
-- +goose Up
-- Una revisión por usuario y semana. week_start es la fecha local en que empieza la semana (ADR-0015); los 5 pasos son booleanos que el usuario tilda a mano.
CREATE TABLE weekly_reviews (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    week_start date NOT NULL,
    inbox_empty boolean NOT NULL DEFAULT false,
    projects_next_action boolean NOT NULL DEFAULT false,
    waiting_reviewed boolean NOT NULL DEFAULT false,
    paused_reviewed boolean NOT NULL DEFAULT false,
    goals_reviewed boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, week_start),
    -- Blanco de la FK compuesta de weekly_goals (RN-19).
    UNIQUE (id, user_id)
);

-- Metas de la semana: hasta 3, en el orden de position. Se van con la revisión. El UNIQUE (review_id, position) también cubre el borrado en cascada desde la revisión.
CREATE TABLE weekly_goals (
    id uuid PRIMARY KEY,
    review_id uuid NOT NULL,
    user_id uuid NOT NULL,
    position smallint NOT NULL CHECK (position BETWEEN 0 AND 2),
    title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200) CHECK (btrim(title) <> ''),
    progress smallint NOT NULL CHECK (progress BETWEEN 0 AND 100),
    UNIQUE (review_id, position),
    -- La meta tiene que ser del mismo usuario que su revisión (RN-19).
    FOREIGN KEY (review_id, user_id) REFERENCES weekly_reviews (id, user_id) ON DELETE CASCADE
);
