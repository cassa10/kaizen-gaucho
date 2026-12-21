-- +goose Up
CREATE TABLE habits (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 200),
    frequency text NOT NULL CHECK (frequency IN ('weekly', 'monthly')),
    goal_days integer NOT NULL CHECK (goal_days BETWEEN 1 AND CASE frequency WHEN 'weekly' THEN 7 ELSE 31 END)
);

CREATE INDEX habits_user_id_id ON habits (user_id, id);
