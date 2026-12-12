-- Algún día/Tal vez (RN-45): una acción en espera de mejor momento sale de todo lo activo. Forward-only: no lleva bloque Down.
-- +goose Up
ALTER TABLE next_actions
    ADD COLUMN someday boolean NOT NULL DEFAULT false;
