# ADR-0014: Fechas en UTC con la zona del usuario (Aceptado, 2026-12-11)

## Contexto

La decisión 2 de [ADR-0011](0011-fecha-local-y-vencimientos.md) define las fechas de calendario (`projects.target_date`, `next_actions.action_date`, `next_actions.follow_up_date`, `daily_plans.plan_date`) como `date`. En Go se manejan como `time.Time` a medianoche UTC. La convención vigente (#23) es que los valores de fecha de calendario usan solo `time.DateOnly` y nunca `.In(loc)`, con tests en #64. "Hoy" sí se calcula con `.In(loc)` (ADR-0011, decisión 1).

`users.timezone` es `NOT NULL` con valor por defecto `America/Argentina/Buenos_Aires` (`00002_identity.sql`). Hoy ningún endpoint la modifica: todos los usuarios tienen la zona por defecto hasta que exista la configuración del usuario (#66).

Se quiere que las fechas tengan en cuenta la zona horaria del usuario (#65). ADR-0011 está aceptado y no se edita, así que este ADR reemplaza su decisión 2 y la consecuencia que se deriva de ella ("Un cambio de zona horaria del usuario se refleja en la siguiente lectura, sin migrar datos"). Las decisiones 1, 3 y 4 de ADR-0011 siguen vigentes.

## Decisión

1. Toda fecha se guarda como `timestamptz` (UTC). `reminder_at` ya lo es.
2. Entrada: el frontend manda una fecha de solo día como `YYYY-MM-DD`. El backend (`app`) la convierte al inicio de ese día en la zona del usuario y guarda ese instante en UTC. No se usa la zona del navegador ni se guarda la zona con que se cargó.
3. El inicio del día es el instante más temprano cuya fecha local es ese día. Si el horario de verano saltea las 00:00, es la primera hora que existe; si las 00:00 se repiten, es la primera de las dos.
4. La zona es `users.timezone`. Una zona vacía o que no carga es error y no se reemplaza por UTC, como hoy en `userLocation` (`backend/internal/app/kanban/service.go`).
5. Salida: la API devuelve las fechas en RFC 3339 en UTC. El frontend las formatea con la zona del usuario (de `GET /me`), no con la del navegador. La excepción es `TodayView.date`: es el día local que calcula el backend, un texto de calendario `AAAA-MM-DD`, no un instante guardado.
6. El backend calcula "hoy" y los vencimientos con la misma zona (ADR-0011, decisiones 1 y 3), así la API y el frontend muestran el mismo día.

## Consecuencias

- La migración `00012` cambia las cuatro columnas a `timestamptz` sin convertir datos, porque no hay producción y la base de desarrollo se regenera.
- El cambio cruza todas las capas: domain/app, lecturas y queries de Postgres que comparan con "hoy", `openapi.yaml` y `schema.d.ts`, y el formateo y la entrada de fechas del frontend.
- RN-34 y RN-37 de [reglas de negocio](../reglas-de-negocio.md) describen `action_date` y `follow_up_date` como fecha de calendario `AAAA-MM-DD`. Se actualizan en el mismo cambio que implementa este ADR.
- La conversión y la regla del inicio del día quedan en `app` o `domain`, con tests al 100 % (`backend/scripts/check-coverage.sh`). Los tests cubren una medianoche salteada, una medianoche repetida y bordes de medianoche, y verifican que el instante guardado vuelve a formatearse como el mismo día.
- Riesgo aceptado: si el usuario cambia de zona, una fecha de solo día puede mostrarse un día antes o después. Ejemplo: `15/12 00:00 -03` visto en `-08` es `14/12 19:00`. Mientras no exista #66, ese cambio no puede ocurrir.
- Riesgo abierto antes de #66: la clave del plan diario (`daily_plans.plan_date`) es el instante de la medianoche local al guardarlo. Si cambia `users.timezone`, leer o hacer upsert del mismo día local puede no encontrar la fila o crear un segundo plan para ese día, y rompe RN-35 (un plan por fecha local). #66 tiene que decidir la clave: texto con la fecha local, o recalcular la clave al cambiar la zona.
- Descartado: seguir con `date`, porque no tiene en cuenta la zona del usuario al cargar la fecha.
- Descartado: guardar también la zona de carga junto a cada fecha, porque suma una columna por fecha y lógica extra para un caso poco frecuente (cambio de zona).
- Descartado: que el frontend convierta la entrada con la zona del navegador, porque puede no coincidir con la zona del usuario y deja la lógica fuera de la cobertura del backend.
