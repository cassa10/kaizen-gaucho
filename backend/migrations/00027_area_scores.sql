-- +goose Up
CREATE TABLE area_scores (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    area_id uuid NOT NULL REFERENCES areas (id) ON DELETE CASCADE,
    score smallint NOT NULL CHECK (score BETWEEN 1 AND 10),
    scored_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX area_scores_history ON area_scores (area_id, scored_at, id);
