-- Orden del historial de postergaciones (RN-47): seq lo asigna la base en el INSERT, que corre dentro del FOR UPDATE del proyecto. Así el orden sigue al bloqueo y no al reloj de pared, que un salto de NTP hacia atrás puede desordenar. Forward-only: no lleva bloque Down.
-- Ambiente solo dev: las filas que ya existían se numeran en orden de created_at, id, que es el único orden que tienen. Si otro ambiente tuviera datos, revisar esa numeración antes de migrar.
-- +goose Up
ALTER TABLE project_postponements ADD COLUMN seq bigint;
UPDATE project_postponements p SET seq = o.n FROM (SELECT id, row_number() OVER (ORDER BY created_at, id) AS n FROM project_postponements) o WHERE p.id = o.id;
ALTER TABLE project_postponements ALTER COLUMN seq SET NOT NULL;
-- El relleno va con la columna común: GENERATED ALWAYS no admite escribir valores. La identidad se agrega después; su secuencia arranca en 1, así que se la mueve después del mayor de las filas que ya están.
ALTER TABLE project_postponements ALTER COLUMN seq ADD GENERATED ALWAYS AS IDENTITY;
SELECT setval(pg_get_serial_sequence('project_postponements', 'seq'), coalesce((SELECT max(seq) FROM project_postponements), 0) + 1, false);

-- El índice pasa a ordenar por seq: ninguna consulta usa created_at para este historial.
DROP INDEX project_postponements_project;
CREATE UNIQUE INDEX project_postponements_project ON project_postponements (user_id, project_id, seq);
