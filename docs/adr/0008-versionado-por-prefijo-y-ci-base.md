# ADR-0008: Versionado por prefijo de rama y CI base (Aceptado, 2026-12-06)

## Contexto

Un solo desarrollador que trabaja con agentes de IA abre PRs. Integrar no debe publicar: publicar tiene que ser una decisión explícita. Origen: ADR-023 del repo anterior, condensado. Sus ramas `develop` y el backport se descartan (ADR-0001).

## Decisión

1. Rama única `main`. Los PRs se mergean con merge commit.
2. El prefijo de la rama del PR define la publicación: `release/` sube minor, `patch/` sube patch y `major/` sube major. Otros prefijos (`feat/`, `fix/`, `chore/`, `docs/`) se integran sin publicar.
3. CD toma el último tag `vX.Y.Z` y aplica el bump. Sin tag previo, la primera versión es `0.1.0`. El cálculo está en `scripts/next-version.sh`, con test en el job `scripts`. El disparo manual acepta una versión exacta.
4. CD crea el tag `vX.Y.Z` y una GitHub Release con notas generadas (`.github/release.yml`). Un commit con tag no se vuelve a publicar.
5. Checks requeridos en `main`: `scripts`, `actionlint`, `secrets` (gitleaks desde su imagen oficial con tag fijado), `links` y `pr-title`.

## Consecuencias

- Integrar es barato y reversible. Publicar depende del prefijo, así que hay que revisarlo antes de abrir el PR a `main`.
- Un prefijo equivocado publica una versión distinta de la prevista. Se corrige con el disparo manual y una versión exacta.
- Descartados: semantic-release por commits (publicar sería efecto del merge) y squash para releases (cambia los SHA).
