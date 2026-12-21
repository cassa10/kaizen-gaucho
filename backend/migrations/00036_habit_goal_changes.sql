-- +goose Up
-- El objetivo original queda en habits. Cada cambio rige desde una fecha civil.
CREATE TABLE habit_goal_changes (
    habit_id uuid NOT NULL REFERENCES habits (id) ON DELETE CASCADE,
    starts_on date NOT NULL,
    frequency text NOT NULL CHECK (frequency IN ('weekly', 'monthly')),
    goal_days integer NOT NULL CHECK (goal_days BETWEEN 1 AND CASE frequency WHEN 'weekly' THEN 7 ELSE 31 END),
    PRIMARY KEY (habit_id, starts_on)
);
