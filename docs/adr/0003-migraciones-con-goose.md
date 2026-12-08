# ADR-0003: Migraciones con goose (Aceptado, 2026-12-07)

## Contexto

La base es PostgreSQL 19 compartido en el VPS, con un rol para la app (`kaizen_app`) y otro para migrar (`kaizen_migrator`). Las migraciones corren antes de reiniciar `api`: si fallan, el deploy se corta y sigue la versión anterior. Origen: ADR-003 del repo anterior.

## Decisión

1. goose v3 (`github.com/pressly/goose/v3`, v3.30.2) como librería dentro del binario `kaizen`.
2. SQL plano y numerado en `backend/migrations`, un archivo por cambio, embebido con `embed`. Un archivo aplicado no se edita.
3. Comando `kaizen migrate up` con `KAIZEN_MIGRATE_DATABASE_URL` (rol `kaizen_migrator`).
4. Forward-only: sin bloques Down. Un error se corrige con una migración nueva.
5. Expand y contract: cada migración es compatible con la versión anterior de la app.

## Consecuencias

- Un solo binario lleva el esquema, y el SQL plano lo revisa cualquiera que sepa SQL.
- Sin Down no hay vuelta atrás automática en la base. Un cambio incompatible pide dos deploys.
- Descartados: golang-migrate (sin ventaja para este caso) y Atlas (su flujo es el esquema declarativo).
