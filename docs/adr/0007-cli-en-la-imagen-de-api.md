# ADR-0007: CLI `kaizen` en la imagen de api (Aceptado, 2026-12-07)

## Contexto

ADR-0002 fija el binario `api` y la CLI `kaizen`. Las migraciones corren en un contenedor de un solo uso de la misma imagen (ADR-0003). Origen: ADR-022 del repo anterior.

## Decisión

1. La imagen de `api` trae dos binarios, `/app/api` y `/app/kaizen`, del mismo build y con la misma versión.
2. Las tareas admin corren en el contenedor de `api` con `--entrypoint /app/kaizen`, por ejemplo `admin create`. El servicio `api` no tiene `KAIZEN_MIGRATE_DATABASE_URL`, a propósito.
3. Las migraciones corren en el perfil `migrate` con `/app/kaizen migrate up`. Lo ejecuta `deploy.sh`.

## Consecuencias

- Una imagen, un build y un digest para la API y la CLI, sin desfase de versiones.
- La imagen pesa un poco más, y el contenedor de la CLI tiene el mismo entorno que `api`, incluido `KAIZEN_DATABASE_URL` (rol `kaizen_app`).
- Descartado: una imagen aparte para la CLI, que suma una imagen más para versionar sin ganancia clara.
