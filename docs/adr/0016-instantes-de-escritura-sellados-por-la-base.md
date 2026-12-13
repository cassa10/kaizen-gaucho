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
3. Un `UPDATE` suelto con `clock_timestamp()` en el `SET` no alcanza: el `SET` se calcula antes de esperar el bloqueo. `timestamps_integration_test.go` lo comprueba: con ese patrón el sello quedó antes de soltar el bloqueo.
4. Los métodos no reciben el instante por parámetro. Se quitó `at` de `CompleteNextAction`, `UpdateLastLogin`, `Rotate` y `RevokeFamily`, en puertos, servicios y fakes.
5. Excepciones, que no son sello de escritura:
   - Instantes que el dominio fija y guarda como estado: `inbox` guarda `CreatedAt` y `ProcessedAt` del dominio. El `now` de identidad decide expiración y emisión de tokens.
   - INSERT sin bloqueo previo (usuarios, preferencias, contextos, segmentos, `refresh_tokens` en `Insert`): `DEFAULT now()` es el instante de la sentencia, y esa sentencia no espera nada. `Rotate` sí inserta con `refreshInsertAt`, con el instante leído después de su bloqueo.
   - El `DEFAULT now()` de las migraciones aplicadas no se toca.

## Consecuencias

- Las pruebas de sello comparan contra la hora de la base (`dbNow`), no contra el reloj fake: `clock.Fake` ya no fija `done_at` ni `updated_at` en ningún test de adapter.
- `clock_timestamp()` sigue al reloj del sistema, no es monotónico: un salto de NTP hacia atrás puede dejar un sello menor que el anterior. Se acepta: el orden de las escrituras del mismo proyecto se sostiene con el bloqueo, y el reloj de la base es uno solo.
- Las postergaciones se listan por `ORDER BY created_at, id`. No hay columna `seq`: el orden de igual `created_at` lo desempata el `id`.
- `UpdateLastLogin`, `UpdateTimezone`, `Rotate` y `RevokeFamily` toman un bloqueo de fila antes de escribir: dos escrituras concurrentes del mismo usuario o de la misma familia se serializan en el commit.

## Descartados

- Pasar el instante desde la app (reloj inyectado): es el reloj de antes del bloqueo, y deja `updated_at` hacia atrás.
- `now()` en las escrituras: es el inicio de la transacción, anterior a la espera.
- `UPDATE` suelto con `clock_timestamp()` en el `SET`: el `SET` se evalúa antes de esperar el bloqueo (decisión 3).
- Trigger en la base que sella `updated_at`: cambia el esquema y oculta la escritura. No se usa.
