-- Orden de la Bolsa de Proyectos (RN-44). Forward-only: no lleva bloque Down.
-- +goose Up
-- position solo vale mientras el proyecto está en future; salir de la Bolsa no lo borra. Un proyecto que entra a la Bolsa recibe el máximo del usuario + 1.
ALTER TABLE projects
    ADD COLUMN position integer;

-- Los proyectos que ya están en la Bolsa arrancan en el orden de siempre (título, sin distinguir mayúsculas, e id), numerado por usuario.
UPDATE projects p
SET position = f.pos
FROM (
    SELECT id, row_number() OVER (PARTITION BY user_id ORDER BY lower(title), id) AS pos
    FROM projects
    WHERE status = 'future'
) f
WHERE p.id = f.id;
