# ADR-0023 · Aviso global de conexión (Aceptado, 2026-12-20)

## Contexto

El aviso amarillo de [ADR-0019](0019-errores-y-estados-de-espera-comunes.md) solo miraba `navigator.onLine`. Y con datos en caché, [ADR-0020](0020-errores-de-carga-y-reintentos.md) deja la vista como está cuando un refetch de fondo falla. Si el servidor no contesta pero el navegador cree que hay red, la persona ve datos viejos sin enterarse (#228). Este ADR complementa a los dos: no reemplaza ninguno de sus puntos.

## Decisión

Un único aviso global, `OfflineNotice` en `AppShell`, con dos estados y el mismo botón Reintentar:

1. **Navegador sin red** (`navigator.onLine` falso): "Sin conexión a internet. Lo que ves puede estar desactualizado." Gana si los dos estados coinciden.
2. **Servidor sin contestar**: "No pudimos actualizar los datos. Lo que ves puede estar desactualizado." Se deriva de la caché de TanStack Query: hay alguna consulta activa en error, con datos en caché, y `classifyError` la clasifica como `network`, `timeout` o `server`. No cuentan un 4xx, un 401, un error desconocido ni las fallas de mutaciones, que siguen con su diálogo (ADR-0019).
3. **Reintentar** vuelve a pedir solo las consultas activas (`refetchQueries({ type: "active" })`). Nunca repite una escritura. El botón queda con el foco y marcado como ocupado mientras espera.
4. **Sin datos en caché** no cambia: la falla sube al `ErrorView` (ADR-0020, punto 1).
5. **Cuándo se va**: el aviso del servidor, cuando las consultas activas traen datos; el de internet, con el evento `online`. Al volver la red TanStack ya repite lo que quedó viejo (`refetchOnReconnect`), así que no se suma otro refetch.

## Consecuencias

- Cualquier consulta activa que falle en un refetch de fondo con datos en caché levanta el aviso hasta que tenga éxito o se toque Reintentar, también las `OPTIONAL` de ADR-0020 (conteo del Inbox, enlace a la guía, etiquetas).
- `classifyError` lee como `network` un `TypeError` de código propio: uno que salga en un refetch con datos levanta el aviso aunque el servidor esté bien.
- Sin red, TanStack pausa las lecturas (`networkMode` por defecto) y no llegan a ser un error: ese caso lo cubre el estado de internet. Reintentar sin red no espera a lo pausado; sigue solo al volver la red.
- Al volver la red puede verse un instante "No pudimos actualizar los datos…" hasta que termina el refetch. Se acepta.

## Descartados

- Un aviso por pantalla o por consulta: duplica el aviso y cada pantalla nueva tendría que acordarse de ponerlo.
- Consultar al servidor cada tanto para saber si está vivo: más tráfico y otro punto de falla, cuando la caché ya sabe qué pedido falló.
