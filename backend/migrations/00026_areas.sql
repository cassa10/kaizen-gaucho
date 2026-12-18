-- +goose Up
CREATE TABLE areas (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 60),
    color text NOT NULL CHECK (color IN ('red','green','yellow','celeste','violet','leather','stone')),
    emoji text NOT NULL DEFAULT ''
);
CREATE INDEX areas_user_id_id ON areas (user_id, id);
