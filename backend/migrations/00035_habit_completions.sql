-- +goose Up
CREATE TABLE habit_completions (
    habit_id uuid NOT NULL REFERENCES habits (id) ON DELETE CASCADE,
    completed_on date NOT NULL,
    PRIMARY KEY (habit_id, completed_on)
);
