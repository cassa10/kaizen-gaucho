# ADR-0015: Clave del plan diario por día local (Aceptado, 2026-12-11)

## Contexto

[ADR-0014](0014-fechas-en-utc-con-zona-del-usuario.md) guarda toda fecha como `timestamptz`. Para `daily_plans.plan_date` eso es el inicio del día local en `users.timezone` al guardar (`00012_fechas_timestamptz.sql`). La lectura del plan y el upsert (`ON CONFLICT (user_id, plan_date)` en `backend/internal/adapters/postgres/dailyplan.go`) buscan por ese instante.

La configuración del usuario (#66) va a permitir cambiar `users.timezone`. Con otra zona, el mismo día local da otro instante: el plan de hoy no se encuentra y el upsert crea un segundo plan para ese día. Eso rompe RN-35 (un plan por fecha local). ADR-0014 deja este riesgo abierto y pide decidir la clave antes de #66. ADR-0014 está aceptado y no se edita: este ADR reemplaza su decisión 1 solo para `daily_plans.plan_date`.

## Decisión

1. `daily_plans.plan_date` es el día local del plan, de tipo `date`, no un instante. Las demás fechas siguen como `timestamptz` (ADR-0014).
2. La clave del plan es `(user_id, plan_date)` con el UNIQUE que ya existe. No depende de `users.timezone`.
3. El backend usa el día `AAAA-MM-DD` que llega en la URL como clave, sin convertirlo a instante. En Go el día del plan es un texto `AAAA-MM-DD` (`time.DateOnly`), no un `time.Time`. Postgres lo recibe con `$n::date`.
4. "Hoy" y "mañana" del usuario (regla de edición de RN-35) se siguen calculando con `users.timezone` (ADR-0011, decisión 1), y se comparan como días `AAAA-MM-DD`.
5. Una migración nueva, forward-only, pasa la columna a `date` y convierte cada fila con la zona de su usuario: `(plan_date AT TIME ZONE users.timezone)::date`.

## Consecuencias

- Cambiar `users.timezone` no toca ninguna fila del plan. RN-35 se cumple por el UNIQUE, sin lógica extra en la configuración del usuario.
- Después de cambiar de zona, "hoy" es el día local de la zona nueva. Si el cambio cruza la fecha (por ejemplo de `-03` a `+09`), el plan que se ve como "hoy" puede ser el que se armó como "mañana". Es lo esperado para un plan por día local.
- La migración no puede usar `ALTER COLUMN ... USING` con una subconsulta a `users`, así que agrega una columna, la llena con un `UPDATE` con JOIN, borra la vieja, renombra la nueva y recrea el UNIQUE.
- Cambian `domain/dailyplan` (tipo del día del plan), `app/dailyplan` (ya no calcula el inicio del día para la clave) y `adapters/postgres/dailyplan.go`, con sus tests. Un test de integración guarda un plan, cambia `users.timezone` y lee y guarda el mismo día: tiene que encontrar el mismo plan, con el mismo id.
- `DailyPlanView.date` pasa de instante RFC 3339 a fecha `AAAA-MM-DD` (`format: date`), igual que `TodayView.date`. Cambian `openapi.yaml`, el cliente generado y el uso de esa fecha en el frontend. La ruta ya usaba `AAAA-MM-DD`.
- Es una excepción a ADR-0014, decisión 1, acotada a esta columna. Se justifica igual que `TodayView.date`: el día del plan es una etiqueta de calendario, no un momento.

## Descartados

- Guardar el día como `text` con un CHECK de formato: es la misma semántica, pero la base no valida que la fecha exista (`2026-02-30`) y hay que mantener el CHECK a mano.
- Mantener `timestamptz` y recalcular la clave de todas las filas del usuario al cambiar la zona: acopla la configuración del usuario con el plan diario, obliga a hacerlo en la misma transacción que el `UPDATE` de `users.timezone`, y cualquier camino que cambie la zona sin recalcular rompe RN-35 sin aviso. Las medianoches salteadas o repetidas por horario de verano, en la zona vieja o en la nueva, suman casos y tests.
