# ADR-0017: Prelock con FOR NO KEY UPDATE cuando la fila la referencia una FK (Aceptado, 2026-12-13)

## Contexto

Los métodos del adapter Postgres toman un prelock sobre la fila que van a escribir y leen el sello después con `clockAfterLock` (ADR-0016). Con `SELECT ... FOR UPDATE`, ese prelock choca con `FOR KEY SHARE`, que toman los INSERT de filas hijas cuando su FK apunta a la fila bloqueada. Así, un `RenameContext` en curso frenaba el alta de una acción en ese contexto, y un `UpdateLastLogin` frenaba el alta de un refresh token del usuario. Esperas innecesarias: el UPDATE de columnas que no son clave toma `FOR NO KEY UPDATE`, y ese lock no choca con `FOR KEY SHARE`.

## Decisión

1. Si el prelock solo antecede a un UPDATE de columnas que no son clave, y la fila la referencia una FK de otra tabla, el prelock toma `FOR NO KEY UPDATE`: el mismo lock que toma el UPDATE. Hoy son `RenameContext` (contexts), `RenameSegment` (segments), `UpdateLastLogin` y `UpdateTimezone` (users).
2. `FOR NO KEY UPDATE` sigue esperando a otros escritores de la fila (`FOR UPDATE`, `FOR SHARE`, otro `FOR NO KEY UPDATE`) y al `DELETE`, que toma `FOR UPDATE`. Solo deja pasar el `FOR KEY SHARE` de los INSERT hijos.
3. Los prelocks que no cumplen la regla siguen con `FOR UPDATE`. `CompleteNextAction`: `daily_plan_items` referencia las acciones, pero el guardado del plan ya las bloquea con `FOR UPDATE` antes de insertar. `Rotate` y `RevokeFamily`: las filas de `refresh_tokens` solo se referencian a sí mismas (`replaced_by_id`).

## Consecuencias

- `TestPrelockDoesNotBlockFKReferences` (`timestamps_integration_test.go`) toma `FOR KEY SHARE` sobre cada fila y afirma que el método completa antes de 2 s. Con `FOR UPDATE` en el método, falla por deadline.
- Si una tabla gana una FK nueva sobre una fila con prelock, hay que revisar el modo de ese prelock con esta regla.

## Descartados

- `FOR UPDATE` en todos los prelocks: el INSERT hijo espera al prelock, que es el problema de arriba.
- `FOR NO KEY UPDATE` en todos los prelocks: en los casos del punto 3 no gana nada y cambia un lock sin necesidad.

## Relación con ADR-0016

Este ADR reemplaza, en lo que toca al modo del prelock, el punto 2 de ADR-0016 ("Con `SELECT ... FOR UPDATE` y luego `clockAfterLock`"). Para los casos del punto 1 de la decisión, el prelock es `FOR NO KEY UPDATE`. Lo demás de ADR-0016 sigue vigente, y ADR-0016 no se edita.
