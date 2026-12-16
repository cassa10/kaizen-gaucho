# AGENTS.md

Reglas para humanos y agentes que tocan este repo. Mínimas a propósito.

## Etapa actual: solo desarrollo

- No se deploya. Todo se desarrolla y prueba en local (Docker) y se pushea a git. No activar `DEPLOY_ENABLED` ni tocar el VPS. `cd.yml` corre solo a mano: el push a `main` no publica imágenes ni releases (ADR-0008 y ADR-0009 en pausa, ver [ADR-0013](docs/adr/0013-pausa-de-cd-y-deploy-en-desarrollo.md)).
- Se revisa cuando haya varias versiones de la app funcionando de punta a punta.
- Paso a paso: cambios chicos, cada uno con sus tests. La doc crece solo cuando el código lo pide.

## Contrato

- Código, tests, `backend/api/openapi.yaml` y migraciones son el contrato. Lo que no está en el código no existe.
- Docs solo para decisiones (`docs/adr/`) y reglas de negocio (`docs/reglas-de-negocio.md`). Un ID de regla (RN-xx) solo vale si está en `docs/reglas-de-negocio.md`. No agregar docs de diseño ni de roadmap. Excepción: `docs/design/` guarda las pantallas (`.excalidraw` + PNG) como referencia visual, no como contrato; si difieren del código, manda el código. Excepción: `docs/plantilla-issue.md` es la plantilla de los issues.
- Arquitectura, patrón, stack o CI nuevos: ADR nuevo. Un ADR aceptado no se edita: se reemplaza.
- Migraciones forward-only: una migración aplicada no se edita.

## Código

- Simplicidad primero (KISS, YAGNI): nada de capas, puertos ni opciones "por si acaso". Un puerto nace con su segundo consumidor real.
- Cambios quirúrgicos: no refactorizar lo que no se toca.
- Todo cambio de comportamiento trae tests. Si cambia la API: actualizar `openapi.yaml` y regenerar el cliente con `npm run gen:api`.
- Dependencias en `backend/`: `adapters` → `ports` / `app` → `domain`. `domain` y `app` con 100 % de cobertura.
- Ownership: toda consulta filtra por `user_id` (RN-19).
- Versiones: solo LTS o stable con soporte activo, verificadas contra la fuente oficial. Nunca beta, RC ni EOL.
- Sin secretos en el repo: solo variables de entorno y `.env.example` con placeholders. Excepción: las contraseñas de los roles de prueba del ambiente local (Docker, CI y e2e) pueden ir en texto plano; solo valen en ese ambiente.
- Imágenes del frontend: los mapas de bits van en WebP (o AVIF si conviene), con la resolución del tamaño de uso. Los íconos y vectores van en SVG. Aplica cada vez que se agrega o reemplaza una imagen del frontend.

## Git y PRs

- Commits y títulos de PR en Conventional Commits (`feat`, `fix`, `chore`, `docs`, `ci`, `refactor`, `test`, `perf`, `build`, `revert`, `style`).
- `main` es la única rama de larga vida. Todo cambio entra por PR desde una rama corta; no se pushea directo a `main`. Los releases salen de ramas `release/`, `patch/` o `major/` (ADR-0008).
- Antes de analizar o cambiar código: `git fetch origin` y trabajar sobre `origin/main` (rama nueva con `git switch -c <rama> origin/main`). El `main` local puede estar desactualizado.
- No reescribir historia publicada.
- Un PR que solo cambia documentación (`docs/**` o `*.md`) no corre `backend`, `frontend` ni `e2e` (ADR-0012). `scripts`, `actionlint`, `secrets` y `links` corren siempre.
- Pendientes que quedan fuera de un PR (deuda, riesgos detectados en el review, mejoras diferidas): crear un issue en GitHub del repo con la estructura de [docs/plantilla-issue.md](docs/plantilla-issue.md). No dejarlos solo en el cuerpo del PR ni en comentarios del código.
- Todo issue nuevo entra al [project de GitHub](https://github.com/users/cassa10/projects/3) y es sub-issue de un padre: el issue con etiqueta `release` de su versión (`gh issue list --label release`) o una `epic`. En el project se cargan `Priority` (P0 a P2) y `Size` (XS a XL); `Status` arranca en `Backlog`. Si la versión no está clara, se pregunta antes de crearlo.

## Pruebas locales

- Al cerrar un issue con cambios de frontend, antes de abrir el PR: levantá el stack de dev (`docker compose -f deploy/compose.dev.yaml up -d`) y probá en el navegador los flujos afectados.
- Si aparece un error: PR de fix si está dentro del scope del issue; issue nuevo si está fuera.
- Dejá la evidencia como comentario en el PR y en el issue: qué se probó en local, con qué commit, el resultado y, si hay error, su línea exacta.

## Idioma

- Docs y comentarios en español rioplatense; identificadores en inglés.

## Antes de un PR

- Backend (`backend/`): `go vet ./...`, `go test ./...`, `go test -tags integration ./...` y `sh scripts/check-coverage.sh`.
- Frontend (`frontend/`): `npm run lint`, `npm run typecheck`, `npm run format:check`, `npm run test` y `npm run build`.
- CI corre todo lo anterior en PRs con código y falla si el cliente generado quedó desactualizado.
