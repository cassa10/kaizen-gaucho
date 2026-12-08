# ADR-0009: CI y CD con imágenes y deploy (Aceptado, 2026-12-07)

## Contexto

CD publica imágenes y despliega al VPS compartido. Todo lo que corre con privilegios allí tiene que quedar acotado. Origen: ADR-025 del repo anterior; reemplaza en parte ADR-0008 (checks requeridos y CD).

## Decisión

1. Jobs de CI. `backend`: vet, golangci-lint v2.15.0, tests unitarios e integración contra PostgreSQL 19, gate de cobertura 100 % en `domain` y `app`, y govulncheck. `frontend`: cliente generado sin diff, lint, Prettier, typecheck, Vitest, build y `npm audit --audit-level=high`. `e2e`: imágenes reales, migraciones con los roles reales y Playwright con Chromium.
2. CD en orden: `version` → `images` → `release` → `deploy`. `images` construye `kaizen-gaucho-api` y `kaizen-gaucho-web`, escanea con Trivy (falla solo por CRITICAL con fix) y publica en GHCR con SHA corto y `X.Y.Z`.
3. `deploy` corre solo en `main`, con `DEPLOY_ENABLED=true`, en el environment `production`. Sus secrets son `DEPLOY_HOST`, `DEPLOY_USER`, `DEPLOY_SSH_KEY` y `DEPLOY_KNOWN_HOSTS` (la línea pública del host, sin `ssh-keyscan`).
4. Deploy por SSH con digests: `deploy.sh` corre la migración, levanta los servicios y espera `/readyz` hasta 60 s. Si falla, vuelve al digest de `last-good.env`.
5. `api` y `migrate` llegan a PostgreSQL por el socket UNIX del host, con `scram-sha-256`. `kaizen_migrator` es dueño del esquema `public` (PostgreSQL 15 o superior).
6. La versión entra por ldflags (build-arg `VERSION`). El smoke test consulta `/api/v1/health` por SSH en el VPS.
7. Dependabot semanal para `github-actions`, `gomod`, `npm`, `docker` y `docker-compose`, apuntando a `main`.

## Consecuencias

- Lo que se despliega es lo que pasó los checks, por digest. El rollback vuelve al último digest sano.
- Sin `DEPLOY_ENABLED`, CD construye y publica pero no toca el VPS.
- El usuario de deploy equivale a root en el VPS: su clave va con `restrict,from=`. El deploy queda apagado hasta resolver ADR-011, que todavía no existe en este repo.
- Riesgo: un environment sin límite de rama permitiría deployar desde otra rama. El control principal es la regla `Deployment branches: Selected → main` del environment.
