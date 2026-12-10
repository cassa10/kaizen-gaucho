# ADR-0013: Pausa de CD y deploy durante la etapa de desarrollo (Aceptado, 2026-12-10)

## Contexto

`AGENTS.md` declara la etapa actual como "solo desarrollo" y dice que ADR-0008 y ADR-0009 están "en pausa", pero ambos figuran como Aceptados y un ADR aceptado no se edita. Hace falta dejar la pausa registrada en un ADR propio. Estado real de `.github/workflows`:

- `ci.yml` corre en `push` y `pull_request` a `main`: jobs `changes`, `scripts`, `actionlint`, `secrets`, `links`, `backend`, `frontend` y `e2e` (los tres últimos condicionados por `changes`, ADR-0012).
- `pr-title.yml` corre en `pull_request` a `main`.
- `cd.yml` solo tiene `workflow_dispatch` (el disparo por `workflow_run` de CI está comentado). Un push a `main` no publica imágenes, tags ni releases. Su job `version` exige además `github.ref == refs/heads/main`.
- El job `deploy` exige `vars.DEPLOY_ENABLED == 'true'`; sin esa variable solo emite un aviso.

## Decisión

1. Se pausan hasta salir de la etapa de desarrollo: el disparo automático de CD tras CI en `main`, la publicación de imágenes en GHCR, el tag y la GitHub Release (ADR-0008 puntos 3 y 4; ADR-0009 puntos 2 y 6) y el deploy al VPS (ADR-0009 puntos 3, 4 y 5). `DEPLOY_ENABLED` no se activa y no se toca el VPS.
2. Siguen activos: `ci.yml` completo, `pr-title.yml`, los checks requeridos en `main` (ADR-0008 punto 5), el versionado por prefijo de rama como convención (sin efecto hasta reanudar), Dependabot (ADR-0009 punto 7) y los jobs de CI de ADR-0009 punto 1.
3. `cd.yml` queda como disparo manual. Cualquier corrida manual sigue sin deployar mientras `DEPLOY_ENABLED` no sea `true`.
4. Condición para reanudar: haber varias versiones de la app funcionando de punta a punta (criterio de revisión de `AGENTS.md`) y resolver ADR-011 (acceso SSH desde GitHub Actions), que todavía no existe en este repo. Reanudar pide un ADR nuevo que reemplace a este: restaurar el disparo `workflow_run` en `cd.yml`, definir el environment `production` y activar `DEPLOY_ENABLED`.

## Consecuencias

- ADR-0008 y ADR-0009 conservan su texto y siguen siendo la referencia de diseño para cuando se reanude. Este ADR solo suspende su ejecución.
- Integrar a `main` no publica nada, sea cual sea el prefijo de rama.
- Riesgo: el código de deploy (`deploy/`, `cd.yml`) puede desactualizarse sin que nadie lo ejercite. Se revisa al reanudar.
