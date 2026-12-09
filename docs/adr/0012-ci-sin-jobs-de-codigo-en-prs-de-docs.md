# ADR-0012: CI sin jobs de código en PRs de solo documentación (Propuesto, 2026-12-09)

## Contexto

`ci.yml` corre en cada PR los jobs `backend` (Postgres 19, tests con tag `integration`, cobertura, golangci-lint, govulncheck), `frontend` (`npm ci`, `gen:api`, lint, build, audit) y `e2e` (build de imágenes y Playwright). `e2e` es el más largo: timeout de 30 minutos. Un PR que solo cambia documentación (`docs/**` o `*.md`) no toca nada de eso y, aun así, espera todos los jobs.

Los jobs son required checks. `ci.yml:17` prohíbe `paths-ignore` a nivel workflow: un workflow filtrado por ruta no reporta y el PR queda esperando el check. El ahorro tiene que salir de condicionar jobs, no de filtrar el workflow.

## Decisión

1. Job `changes`, siempre corre. En `pull_request` compara los archivos entre la base y el head del PR. Si todos son `docs/**` o `*.md`, deja `code=false`. En `push` deja `code=true`.
2. `backend`, `frontend` y `e2e` corren solo con `code=true`, mediante `if:`. `e2e` mantiene `needs: [backend, frontend]`.
3. `scripts`, `actionlint`, `secrets` y `links` corren siempre. `links` valida justamente los `.md`.
4. `pr-title` no cambia.

Supuesto a verificar en un PR real: un job saltado por `if:` cuenta como satisfecho en una required check. Si no se cumple, este ADR se revisa.

## Descartado

- `paths-ignore` en el workflow: deja sin reportar los required checks (`ci.yml:17`).
- Workflow separado para docs: duplica nombres de checks y complica la protección de rama.
- Acción de terceros para detectar cambios: una dependencia más para un `git diff` y un `case`.

## Consecuencias

- Un PR de docs no consume minutos de backend, frontend ni e2e.
- Un `.md` que el código lee como entrada deja de disparar tests en PRs de docs. Aceptado: `docs/**` y `*.md` se tratan como documentación sin excepciones.
- Al aceptarse, `AGENTS.md` suma la regla y `ci.yml` se cambia en el mismo PR.
