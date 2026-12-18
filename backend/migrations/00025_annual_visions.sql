-- +goose Up
CREATE TABLE annual_visions (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    year integer NOT NULL,
    body text NOT NULL CHECK (btrim(body) <> ''),
    updated_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, year)
);
