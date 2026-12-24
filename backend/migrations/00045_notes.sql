-- +goose Up
-- Notas (RN-70): comparten saved_items con las lecturas. noted_at NULL es una lectura; con fecha, una nota.
ALTER TABLE saved_items
    ADD COLUMN comment text NOT NULL DEFAULT '' CHECK (char_length(comment) <= 500),
    ADD COLUMN noted_at timestamptz;
