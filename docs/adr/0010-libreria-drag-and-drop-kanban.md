# ADR-0010: Librería de drag and drop del Kanban (Propuesto, 2026-12-08)

## Contexto

El Kanban de E4 (HU-29 a HU-32 de kanso-criollo) necesita arrastrar acciones entre columnas, que son los contextos. WCAG 2.2 SC 2.5.7 (nivel AA) exige una alternativa de un solo puntero al arrastre. ADR-0006 limita las dependencias nuevas; este ADR no lo edita. Fuentes: https://registry.npmjs.org/@atlaskit/pragmatic-drag-and-drop ; https://unpkg.com/@atlaskit/pragmatic-drag-and-drop@4.0.0/CHANGELOG.md ; https://www.w3.org/WAI/WCAG22/Understanding/dragging-movements ; https://atlassian.design/components/pragmatic-drag-and-drop/accessibility-guidelines/

## Decisión

1. Arrastre con mouse y táctil: @atlaskit/pragmatic-drag-and-drop 4.0.0 y @atlaskit/pragmatic-drag-and-drop-live-region (latest 2.1.0 el 2026-12-08; la versión exacta se fija al implementar). Pragmatic 4.0.0 verificado en el registro npm el 2026-12-08.
2. Teclado y móvil: acción de menú «Mover a columna…», con anuncios por live region.

## Consecuencias

- El teclado y el menú son código nuestro.
- Pragmatic es vanilla y no hay adaptador oficial a React verificado: el adaptador lo escribimos nosotros.
- Pragmatic 4.0.0 quitó los shims de re-export: los imports de versiones anteriores ya no resuelven.
- Sin verificar todavía: arrastre táctil en iOS y Android, y convivencia del arrastre con el scroll horizontal de 7 columnas en mobile. Se prueban antes de cerrar E4.
- Descartado: @dnd-kit/react 0.5.3, porque es 0.x: semver permite cambios en cualquier release, y AGENTS.md pide stable con soporte activo.
- Descartado: @dnd-kit/core 6.3.1, porque es legacy y no tiene release desde 2024-12-05.
- Descartado: @hello-pangea/dnd 18.0.1, porque su último release es del 2025-02-09.
- Descartado: react-beautiful-dnd, porque está archivado en GitHub y no declara soporte para React 19 (peer dependency hasta React 18).
- Descartado: SortableJS y react-sortablejs, porque la accesibilidad no está documentada, y react-sortablejs no tiene release en npm desde 2022-05-31 (en GitHub, v6.1.5 es de 2023-06-01).
