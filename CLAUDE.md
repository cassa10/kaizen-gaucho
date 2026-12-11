# CLAUDE.md

Este repo sigue **AGENTS.md**. Leelo antes de cambiar algo.

- Código, tests, `openapi.yaml` y migraciones son el contrato: todo cambio de comportamiento trae sus tests.
- Decisión de arquitectura, stack o CI: proponé un ADR nuevo en `docs/adr/` antes de implementarla. Nunca edites un ADR aceptado.
- Reglas de negocio por ID (RN-xx) solo si están en `docs/reglas-de-negocio.md`.
- Docs en español rioplatense; identificadores en inglés. Versiones: solo LTS o stable con soporte activo.
- Commits y títulos de PR en Conventional Commits. Sin secretos en el repo.
- Pruebas locales al cerrar un issue con cambios de frontend: antes de abrir el PR, levantá el stack de dev (`docker compose -f deploy/compose.dev.yaml up -d`) y probá en el navegador los flujos afectados. Si aparece un error, PR de fix si está dentro del scope del issue; issue nuevo si está fuera. Dejá en el issue qué se probó.
