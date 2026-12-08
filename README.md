# Kaizen Gaucho

<img src="assets/brand/kaizen-gaucho-logo.webp" alt="Logo de Kaizen Gaucho" width="200">

Mejora continua con temple propio.

App personal de productividad para un solo dueño (hasta 50 usuarios). Hoy el código cubre la identidad privada: login, sesiones y alta de admin por CLI. El resto del producto todavía no tiene código.

## El concepto

- **Kaizen (改善):** la disciplina de la mejora continua: dividir una meta anual grande en trimestres, meses, semanas y pasos concretos de todos los días.
- **Gaucho:** la templanza, la autonomía y el oficio de orientarse en campo abierto, adaptarse cuando cambia el clima (los imprevistos del laburo o de la vida) y seguir avanzando con lo esencial sin perder el norte.

## Stack

- **Backend:** Go 1.27.4, arquitectura hexagonal, API REST bajo `/api/v1` con contrato OpenAPI, PostgreSQL 19 y migraciones con goose.
- **Frontend:** Node 26.14.0, React 19.3.1, TypeScript 6.0.3, Vite 8.4.1, TanStack Query y React Router.
- **Deploy:** imágenes Docker `api` y `web` (Caddy 2.11.9) en GHCR, GitHub Actions y deploy por SSH a un VPS compartido.

## Correr en local

Todo corre en Docker. No hace falta Go ni Node en el host. Desde la raíz del repo:

```bash
docker compose -f deploy/compose.dev.yaml up -d    # api: http://127.0.0.1:8080 · web: http://127.0.0.1:5173
docker compose -f deploy/compose.dev.yaml down -v  # borra también los datos de dev
```

Admin inicial, con el stack de dev levantado (contraseña por stdin, de 12 a 128 caracteres):

```bash
read -rs KAIZEN_ADMIN_PW
printf '%s\n' "$KAIZEN_ADMIN_PW" | docker compose -f deploy/compose.dev.yaml run --rm -T api go run ./cmd/kaizen admin create --email <email> --display-name <nombre>
unset KAIZEN_ADMIN_PW
```

## Tests

```bash
# Backend: unitarios y gate de cobertura (100 % en domain y app)
docker run --rm -v "$PWD:/repo" -w /repo/backend golang:1.27.4-alpine go test ./...
docker run --rm -v "$PWD:/repo" -w /repo/backend golang:1.27.4-alpine sh scripts/check-coverage.sh

# Frontend: lint, tipos, tests y build
docker run --rm -v "$PWD:/repo" -w /repo/frontend node:26.14.0-alpine sh -c "npm ci && npm run lint && npm run typecheck && npm run test && npm run build"

# E2E: todo en Docker, con claves y admin descartables por corrida
bash scripts/e2e-local.sh
```

Integración: `go test -tags integration ./...` con `KAIZEN_TEST_MIGRATE_DATABASE_URL` y `KAIZEN_TEST_DATABASE_URL` apuntando a un PostgreSQL 19 con los roles de `deploy/postgres/init/01-roles.sql`. CI lo corre en cada PR.

## Deploy

`deploy/` tiene el stack de producción (`compose.yaml`, `deploy.sh`) y `.github/workflows/cd.yml` publica las imágenes. El deploy al VPS queda apagado hasta activar `DEPLOY_ENABLED` (ver [ADR-0009](docs/adr/0009-ci-y-cd-con-imagenes-y-deploy.md)).

## Documentación

- [AGENTS.md](AGENTS.md): reglas de trabajo para humanos y agentes.
- [docs/adr/](docs/adr/): decisiones de arquitectura, stack y flujo.
- [docs/reglas-de-negocio.md](docs/reglas-de-negocio.md): reglas que el código hace cumplir.

## Licencia

Software propietario, todos los derechos reservados. Ver [LICENSE](LICENSE).
