# ADR-0001: Nuevo repo Kaizen Gaucho, código como contrato, documentación mínima (Aceptado, 2026-12-08)

## Contexto

El repo anterior, con el nombre previo de la app, tenía siete documentos de visión, requerimientos, modelo, arquitectura, integraciones, roadmap y flujo, más wireframes, antes de tener código. Esa documentación se desalineaba del código. Este repo arranca desde el código de la rama `develop` del repo anterior, sin su historial.

## Decisión

1. Nuevo repo `kaizen-gaucho`, con el nombre de la app ya renombrado. El repo anterior queda como referencia de solo lectura.
2. El contrato es el código, los tests, `openapi.yaml` y las migraciones.
3. Docs solo para decisiones (`docs/adr/`) y reglas de negocio (`docs/reglas-de-negocio.md`).
4. Rama única `main`: se elimina `develop` y el backport automático.
5. ADRs renumerados con 4 dígitos. Mapa desde el repo anterior: 001→0002, 003→0003, 004→0004, 006→0005, 015→0006, 022→0007, 023→0008 (condensado), 025→0009. El 024 (backport) se descarta.

## Consecuencias

- Menos documentos que mantener; el código es la fuente de verdad.
- Se pierde el detalle de diseño de los documentos anteriores. Queda en el repo anterior.
- Los ADR condensados conservan solo las decisiones de las que el código depende.
