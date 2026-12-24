# ADR-0025: CI escanea secretos por rango en PRs y e2e corre en paralelo (Aceptado, 2026-12-24)

## Contexto

El job `secrets` de `ci.yml` escanea el historial completo con gitleaks en cada PR. En 5 corridas recientes tardó entre 170 y 311 s, y el historial sigue creciendo. El job `e2e` (~150 s) tenía `needs: [changes, backend, frontend]`, así que esperaba a `backend` (~70-105 s) y `frontend` (~75-125 s) aunque no dependa de ellos.

## Decisión

1. Job `secrets`: en `pull_request` escanea solo los commits del PR (`--log-opts="$BASE..$HEAD"`). En `push` a `main` sigue escaneando el historial completo.
2. Job `e2e`: `needs: changes`. Corre en paralelo con `backend` y `frontend`. Su `if:` no cambia.

## Descartado

- Escanear el historial completo en cada PR: tarda entre 170 y 311 s por corrida.
- Excluir archivos grandes del escaneo: pierde cobertura.

## Consecuencias

- `e2e` corre aunque fallen lint o tests de `backend` o `frontend`. El repo es público y los minutos son gratis, así que el costo es bajo.
- Los required checks no cambian: siguen siendo los mismos jobs.
- El push a `main` sigue escaneando el historial completo.
- Un secreto que entra solo por la resolución de un conflicto de merge no aparece en `git log -p`, ni antes ni después de este cambio.
- Reemplaza solo la frase "`e2e` mantiene `needs: [backend, frontend]`" del punto 2 de [ADR-0012](0012-ci-sin-jobs-de-codigo-en-prs-de-docs.md).
- Un PR ya no ve hallazgos ajenos a sus commits (historial viejo con una versión o configuración nueva de gitleaks, u otras ramas). Eso recién pone en rojo la corrida de `main`, que no bloquea ningún merge.
