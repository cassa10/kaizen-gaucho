-- +goose Up
-- Recursos de referencia de la cuenta (RN-68). Los archivados siguen en la tabla con archived = true.
CREATE TABLE resources (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 60),
    description text NOT NULL DEFAULT '' CHECK (char_length(btrim(description)) <= 500),
    archived boolean NOT NULL DEFAULT false
);
CREATE INDEX resources_user_id_id ON resources (user_id, id);
