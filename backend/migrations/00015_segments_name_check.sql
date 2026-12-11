-- Nombre de segmento: la misma regla que un contexto propio (entre 1 y 60 caracteres sin contar los espacios de los extremos). Forward-only: no lleva bloque Down.
-- +goose Up
ALTER TABLE segments
    ADD CONSTRAINT segments_name_length CHECK (char_length(btrim(name)) BETWEEN 1 AND 60);
