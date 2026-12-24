-- +goose Up
-- Tabla compartida por las lecturas (RN-69) y, desde #313, las notas: convertir una lectura en nota es actualizar la fila, no copiarla.
CREATE TABLE saved_items (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title text NOT NULL CHECK (char_length(btrim(title)) BETWEEN 1 AND 200),
    url text NOT NULL DEFAULT '' CHECK ((url = '' OR url ~* '^https?://') AND char_length(url) <= 2048),
    author text NOT NULL DEFAULT '' CHECK (char_length(btrim(author)) <= 100),
    status text NOT NULL DEFAULT 'unread' CHECK (status IN ('unread', 'reading', 'read')),
    rating smallint CHECK (rating BETWEEN 1 AND 5)
);
CREATE INDEX saved_items_user_id_id ON saved_items (user_id, id);
