-- Procesar un ítem como lectura o nota (RN-01). Forward-only: no lleva bloque Down.
-- +goose Up
ALTER TABLE inbox_items
    DROP CONSTRAINT inbox_items_outcome_check,
    ADD CONSTRAINT inbox_items_outcome_check CHECK (outcome IN ('done_now', 'next_action', 'project', 'reminder', 'reading', 'note', 'discarded'));
