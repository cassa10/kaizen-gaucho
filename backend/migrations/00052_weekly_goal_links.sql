-- Una meta semanal lleva acciones siguientes, áreas y objetivos vinculados (RN-50). Forward-only: no lleva bloque Down.
-- +goose Up
-- Blanco de las FK compuestas de abajo (RN-19).
ALTER TABLE weekly_goals ADD UNIQUE (id, user_id);

CREATE TABLE weekly_goal_actions (
    weekly_goal_id uuid NOT NULL,
    action_id      uuid NOT NULL,
    user_id        uuid NOT NULL,
    PRIMARY KEY (weekly_goal_id, action_id),
    FOREIGN KEY (weekly_goal_id, user_id) REFERENCES weekly_goals (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (action_id, user_id) REFERENCES next_actions (id, user_id) ON DELETE CASCADE
);
CREATE INDEX weekly_goal_actions_action_id ON weekly_goal_actions (action_id, user_id);

CREATE TABLE weekly_goal_areas (
    weekly_goal_id uuid NOT NULL,
    area_id        uuid NOT NULL,
    user_id        uuid NOT NULL,
    PRIMARY KEY (weekly_goal_id, area_id),
    FOREIGN KEY (weekly_goal_id, user_id) REFERENCES weekly_goals (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (area_id, user_id) REFERENCES areas (id, user_id) ON DELETE CASCADE
);
CREATE INDEX weekly_goal_areas_area_id ON weekly_goal_areas (area_id, user_id);

-- area_id es siempre el área del objetivo: las dos FK exigen que esa área también esté vinculada a la meta.
CREATE TABLE weekly_goal_goals (
    weekly_goal_id uuid NOT NULL,
    goal_id        uuid NOT NULL,
    area_id        uuid NOT NULL,
    user_id        uuid NOT NULL,
    PRIMARY KEY (weekly_goal_id, goal_id),
    FOREIGN KEY (weekly_goal_id, area_id) REFERENCES weekly_goal_areas (weekly_goal_id, area_id) ON DELETE CASCADE,
    -- Si el objetivo cambia de área, el vínculo lo sigue; el repositorio de objetivos quita antes los de metas sin el área nueva.
    FOREIGN KEY (goal_id, area_id, user_id) REFERENCES goals (id, area_id, user_id) ON DELETE CASCADE ON UPDATE CASCADE
);
CREATE INDEX weekly_goal_goals_goal_id ON weekly_goal_goals (goal_id, area_id, user_id);
