-- Clave del plan diario por día local (ADR-0015). Forward-only: no lleva bloque Down.
-- plan_date deja de ser un instante (ADR-0014) y pasa a date: cada fila guarda el día local de su usuario, así que cambiar users.timezone no mueve la clave.
-- El UPDATE con JOIN llena la columna nueva porque ALTER ... USING no puede leer users. DROP COLUMN borra el UNIQUE (user_id, plan_date) de la 00007, así que se recrea al final.
-- Supone que cada plan_date es la medianoche local de su usuario, como guarda el app desde la 00012. Una base de desarrollo con planes de antes de la 00012 se regenera.
-- +goose Up
ALTER TABLE daily_plans ADD COLUMN plan_day date;

UPDATE daily_plans p
SET plan_day = (p.plan_date AT TIME ZONE u.timezone)::date
FROM users u
WHERE u.id = p.user_id;

ALTER TABLE daily_plans DROP COLUMN plan_date;
ALTER TABLE daily_plans RENAME COLUMN plan_day TO plan_date;
ALTER TABLE daily_plans ALTER COLUMN plan_date SET NOT NULL;
ALTER TABLE daily_plans ADD UNIQUE (user_id, plan_date);
