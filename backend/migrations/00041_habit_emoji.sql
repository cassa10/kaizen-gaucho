-- +goose Up
-- Emoji opcional del hábito (#278). NULL si no tiene emoji; el dominio lo valida contra el catálogo de ámbitos (RN-65).
ALTER TABLE habits
    ADD COLUMN emoji text,
    ADD CONSTRAINT habits_emoji_length CHECK (char_length(emoji) BETWEEN 1 AND 16);
