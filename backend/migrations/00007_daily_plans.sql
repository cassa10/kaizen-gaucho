-- Plan del día (RN-35, ADR-0011). Forward-only: no lleva bloque Down.
-- +goose Up
-- Blanco de la FK compuesta de daily_plan_items: next_actions solo tenía la PK por id, y la acción tiene que ser del mismo usuario que el plan (RN-19).
ALTER TABLE next_actions ADD UNIQUE (id, user_id);

-- Un plan por usuario y fecha local. Las seis casillas del ritual son columnas booleanas.
CREATE TABLE daily_plans (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    plan_date date NOT NULL,
    calendar boolean NOT NULL DEFAULT false,
    free_time boolean NOT NULL DEFAULT false,
    inbox boolean NOT NULL DEFAULT false,
    waiting boolean NOT NULL DEFAULT false,
    weekly_priorities boolean NOT NULL DEFAULT false,
    next_actions boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, plan_date),
    -- Blanco de la FK compuesta de daily_plan_items (RN-19).
    UNIQUE (id, user_id)
);

-- Acciones del plan: la Roca y hasta dos secundarias, en el orden de position (la Roca primero). Se van con el plan o con la acción.
CREATE TABLE daily_plan_items (
    plan_id uuid NOT NULL,
    user_id uuid NOT NULL,
    action_id uuid NOT NULL,
    role text NOT NULL CHECK (role IN ('rock', 'secondary')),
    position smallint NOT NULL,
    PRIMARY KEY (plan_id, action_id),
    FOREIGN KEY (plan_id, user_id) REFERENCES daily_plans (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (action_id, user_id) REFERENCES next_actions (id, user_id) ON DELETE CASCADE
);

-- Una sola Roca por plan.
CREATE UNIQUE INDEX daily_plan_items_one_rock ON daily_plan_items (plan_id) WHERE role = 'rock';
