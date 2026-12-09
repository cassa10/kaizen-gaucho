-- Listado y alta de proyectos (RN-30). Forward-only: no lleva bloque Down.
-- +goose Up
-- Descripción (NULL si queda vacía) y fecha objetivo opcional, sin hora.
ALTER TABLE projects
    ADD COLUMN description text,
    ADD COLUMN target_date date;
