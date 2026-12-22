<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/design/logo-oscuro.svg">
    <img src="docs/design/logo-claro.svg" alt="Kaizen Gaucho" width="260">
  </picture>
</h1>

Mejora continua con temple propio.

App personal de productividad para un solo dueño (hasta 50 usuarios). Hoy el código cubre la identidad privada: login, sesiones y alta de admin por CLI. El resto del producto todavía no tiene código.

## El concepto

- **Kaizen (改善):** la disciplina de la mejora continua: dividir una meta anual grande en trimestres, meses, semanas y pasos concretos de todos los días.
- **Gaucho:** la templanza, la autonomía y el oficio de orientarse en campo abierto, adaptarse cuando cambia el clima (los imprevistos del laburo o de la vida) y seguir avanzando con lo esencial sin perder el norte.

## Stack

- **Backend:** Go 1.27.5, arquitectura hexagonal, API REST bajo `/api/v1` con contrato OpenAPI, PostgreSQL 19 y migraciones con goose.
- **Frontend:** Node 26.15.1, React 19.3.1, TypeScript 6.0.3, Vite 8.4.1, TanStack Query y React Router.
- **Deploy:** imágenes Docker `api` y `web` (Caddy 2.11.9) en GHCR, GitHub Actions y deploy por SSH a un VPS compartido.

## Correr en local

Todo corre en Docker. No hace falta Go ni Node en el host. Desde la raíz del repo:

```bash
docker compose -f deploy/compose.dev.yaml up -d    # api: http://127.0.0.1:8080 · web: http://127.0.0.1:5173
docker compose -f deploy/compose.dev.yaml down -v  # borra también los datos de dev
```

En dev, el admin de prueba lo crea solo el servicio `seed` al levantar el stack (solo local). Por defecto el admin es `admin@example.test` con contraseña `local-only-dev-admin`. Para cambiarlos, ponelos en `deploy/.env`, que no se versiona:

```bash
cp deploy/.env.example deploy/.env   # después poné tu email y tu contraseña (de 12 a 128 caracteres)
```

Si falta alguna de las dos variables, el seed avisa y el resto del stack levanta igual. Si la base ya tiene un admin, el seed no crea otro (RN-20: solo puede haber un admin). Para cambiar el admin de dev hay que resetear con `docker compose -f deploy/compose.dev.yaml down -v`, que borra también los datos de dev. Con ese admin creado, el alta manual de abajo falla por RN-20; el alta manual es la que aplica a producción.

Admin inicial, con el stack de dev levantado (contraseña por stdin, de 12 a 128 caracteres):

```bash
read -rs KAIZEN_ADMIN_PW
printf '%s\n' "$KAIZEN_ADMIN_PW" | docker compose -f deploy/compose.dev.yaml run --rm -T api go run ./cmd/kaizen admin create --email <email> --display-name <nombre>
unset KAIZEN_ADMIN_PW
```

## MCP de Codex para desarrollo local

Abrí la raíz como proyecto de confianza después de revisar [la configuración](.codex/config.toml).
Instalá la CLI de [CodeGraph](https://github.com/colbymchenry/codegraph) en el PATH
(versión probada 1.6.2). En PowerShell, desde la raíz:

```powershell
$env:DO_NOT_TRACK = "1"
codegraph init
codegraph status
docker compose -f deploy/compose.dev.yaml up -d
docker compose -f deploy/compose.dev.yaml ps web
codex mcp list
```

El índice queda en `.codegraph/` y se puede regenerar con `codegraph index`.
No hace falta ejecutar `codegraph install` ni registrar servidores globales.

[Playwright MCP](https://github.com/microsoft/playwright-mcp) usa Docker y Chromium con perfil
efímero. Al abrir Codex, la web debe estar corriendo como `kaizen-gaucho-dev-web-1`.
El navegador comparte su red y entra a `http://localhost:5173` sin publicar puertos
adicionales. Si cambiaste el nombre de Compose, ajustá `container:` en el TOML.
Si recreaste la web, reiniciá la sesión de Codex. Probá abrir el formulario de acceso
con Playwright sin usar cuentas reales. Las pruebas E2E siguen siendo independientes.

## Tests

```bash
# Backend: unitarios y gate de cobertura (100 % en domain y app)
docker run --rm -v "$PWD:/repo" -w /repo/backend golang:1.27.5-alpine go test ./...
docker run --rm -v "$PWD:/repo" -w /repo/backend golang:1.27.5-alpine sh scripts/check-coverage.sh

# Frontend: lint, tipos, tests y build
docker run --rm -v "$PWD:/repo" -w /repo/frontend node:26.15.1-alpine sh -c "npm ci && npm run lint && npm run typecheck && npm run test && npm run build"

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
