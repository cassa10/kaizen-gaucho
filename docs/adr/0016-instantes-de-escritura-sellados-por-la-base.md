# ADR-0016: Los instantes de escritura los sella la base con clock_timestamp() (Aceptado, 2026-12-12)

## Contexto

El adapter Postgres guardaba `created_at`, `updated_at`, `done_at` y `last_login_at` con dos fuentes que no son el instante real de la escritura:

- `now()` es el inicio de la transacción. Si la transacción espera un bloqueo (un `FOR UPDATE` o el conflicto de un upsert), el sello queda antes de la espera. Otra escritura que tomó la fila antes puede terminar con `updated_at` posterior al de esta.
- El reloj de la app se lee antes de abrir la transacción o antes del bloqueo. Con un reloj fijo en las pruebas, el sello caía antes de soltar el bloqueo: `updated_at` iba hacia atrás respecto de la escritura que lo tomó antes.

## Decisión

1. Los instantes que escribe el adapter Postgres los pone la base. Ni la app ni `now()` deciden el sello.
2. El sello se lee después de tomar el bloqueo de la fila, con `clock_timestamp()`, en la misma transacción. Un solo valor sella todas las columnas de la escritura (`done_at` y `updated_at`, `last_login_at` y `updated_at`, `revoked_at` y `updated_at`).
   - Con `SELECT ... FOR UPDATE` y luego `clockAfterLock` (`adapters/postgres/kanban.go`).
   - Con `INSERT ... ON CONFLICT DO UPDATE`: ese camino toma el bloqueo de la fila antes de evaluar el `SET`, así que `updated_at = clock_timestamp()` ahí queda después de la espera.
   - Lo usan `CompleteNextAction`, `RenameContext`, `RenameSegment`, `UpdateLastLogin`, `UpdateTimezone`, `Rotate`, `RevokeFamily`, `UpdateProjectStatus` (cierre) e inbox `Process` (filas nuevas tras el bloqueo del ítem). Un cierre bloquea sus acciones abiertas en orden de `id` antes de sellar; `RevokeFamily` bloquea sus filas igual.
3. Un `UPDATE` suelto con `clock_timestamp()` en el `SET` no alcanza: el `SET` se calcula antes de esperar el bloqueo. `TestSealBareUpdateStaysStale` (`timestamps_integration_test.go`) fija ese caso: el sello queda antes de soltar el bloqueo.
4. Los métodos no reciben el instante por parámetro. Se quitó `at` de `CompleteNextAction`, `UpdateLastLogin`, `Rotate` y `RevokeFamily`, en puertos, servicios y fakes.
5. Excepciones, que no son sello de escritura:
   - Instantes que el dominio fija y guarda como estado: `inbox` guarda `CreatedAt` y `ProcessedAt` del dominio (`processed_at` lo fija `Process(d, at)` antes del bloqueo del ítem: es estado de negocio, no sello). El `now` de identidad decide expiración y emisión de tokens.
   - INSERT de fila nueva con `DEFAULT now()` (usuarios, preferencias, contextos, segmentos, proyectos en `InsertProject`, `refresh_tokens` en `Insert`, y la fila del plan en `SavePlan` al crearlo). La fila nueva no tiene bloqueo propio, así que `now()` es el inicio de la sentencia. Sus FK toman `FOR KEY SHARE` sobre la fila padre: si esa fila está bloqueada, el INSERT espera y su `created_at` queda antes de la espera. Se acepta como riesgo conocido: esa fila nueva no se compara con el sello de la fila padre. Si un caso lo pide, subirlo a `clockAfterLock`. Los INSERT que van después de un bloqueo en su propia transacción (`Process`, `InsertNextAction`, `PostponeTargetDate`, `Rotate`) llevan el instante leído con `clockAfterLock`.
   - El `DEFAULT now()` de las migraciones aplicadas no se toca.

## Consecuencias

- Las pruebas de sello comparan contra la hora de la base (`dbNow`), no contra el reloj fake: `clock.Fake` ya no fija `done_at` ni `updated_at` en ningún test de adapter.
- `clock_timestamp()` sigue al reloj del sistema, no es monotónico: un salto de NTP hacia atrás puede dejar un sello menor que el anterior. Se acepta: el orden de las escrituras del mismo proyecto se sostiene con el bloqueo, y el reloj de la base es uno solo.
- El orden del historial de postergaciones lo fija RN-47: de la más vieja a la más nueva. Lo da `seq` (migración 00020), que la base asigna en el INSERT dentro del bloqueo del proyecto, no `created_at`: no depende del reloj ni de empates de sello.
- `UpdateLastLogin`, `UpdateTimezone`, `Rotate`, `RevokeFamily`, `RenameContext`, `RenameSegment`, `CompleteNextAction`, `Process` y el cierre de proyecto toman bloqueos de fila antes de escribir: escrituras concurrentes sobre la misma fila (o la misma familia o el mismo proyecto) se serializan en el commit.

## Descartados

- Pasar el instante desde la app (reloj inyectado): es el reloj de antes del bloqueo, y deja `updated_at` hacia atrás.
- `now()` en las escrituras: es el inicio de la transacción, anterior a la espera.
- `UPDATE` suelto con `clock_timestamp()` en el `SET`: el `SET` se evalúa antes de esperar el bloqueo (decisión 3).
- Trigger en la base que sella `updated_at`: cambia el esquema y oculta la escritura. No se usa.
