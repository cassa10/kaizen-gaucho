-- Color de contexto (RN-51): una clave de la paleta cerrada de siete, no un hex. Forward-only: no lleva bloque Down.
-- +goose Up
-- Los contextos propios que ya existen quedan en stone. Los predefinidos toman el color de su código (inbox.DefaultContexts).
ALTER TABLE contexts
    ADD COLUMN color text NOT NULL DEFAULT 'stone' CHECK (color IN ('red', 'green', 'yellow', 'celeste', 'violet', 'leather', 'stone'));

-- Los siete códigos van en el CASE: uno que faltara dejaría color NULL y la migración fallaría por NOT NULL.
UPDATE contexts SET color = CASE code
    WHEN 'rock' THEN 'red'
    WHEN 'under_10_min' THEN 'green'
    WHEN 'out_of_home' THEN 'yellow'
    WHEN 'delegate' THEN 'violet'
    WHEN 'computer' THEN 'celeste'
    WHEN 'read_review' THEN 'leather'
    WHEN 'someday_maybe' THEN 'stone'
END
WHERE is_system;
