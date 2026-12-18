-- +goose Up
-- La FK compuesta de goals (area_id, user_id) exige esta clave: un objetivo no puede apuntar a un área de otra cuenta.
ALTER TABLE areas ADD CONSTRAINT areas_id_user_id UNIQUE (id, user_id);
CREATE TABLE goals (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    area_id uuid NOT NULL,
    title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200) CHECK (btrim(title) <> ''),
    horizon text NOT NULL CHECK (horizon IN ('quarter', 'medium_term', 'long_term')),
    quarter smallint CHECK (quarter BETWEEN 1 AND 4),
    year smallint CHECK (year BETWEEN 2000 AND 2100),
    -- Solo los trimestrales llevan trimestre y año, y los dos juntos (RN-56).
    CHECK ((horizon = 'quarter') = (quarter IS NOT NULL AND year IS NOT NULL)),
    CHECK (horizon = 'quarter' OR (quarter IS NULL AND year IS NULL)),
    -- Eliminar un área elimina sus objetivos: no quedan huérfanos.
    FOREIGN KEY (area_id, user_id) REFERENCES areas (id, user_id) ON DELETE CASCADE
);
CREATE INDEX goals_user_id_area_id ON goals (user_id, area_id);
