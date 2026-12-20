# ADR-0021 · Idempotencia en las altas (Aceptado, 2026-12-20)

## Contexto

El diálogo de [ADR-0020](0020-errores-de-carga-y-reintentos.md) permite reintentar un POST cuya respuesta se perdió. El servidor pudo haber confirmado el alta. Comparar títulos impediría dos capturas intencionales iguales.

## Decisión

Cada envío de un formulario de alta genera un UUID. Reintentar conserva el pedido y su `Idempotency-Key`. El encabezado es opcional para los clientes existentes. Las operaciones cubiertas figuran en OpenAPI.

Después de autenticar, el middleware reserva la clave por usuario en PostgreSQL. La clave única serializa pedidos simultáneos. Una huella de la URI y los bytes del cuerpo distingue el reintento de otro pedido con la misma clave, que recibe 409.

La reserva, la escritura de negocio y la respuesta 201 comparten una transacción. El adaptador PostgreSQL obtiene la transacción del contexto también para las lecturas previas, para evitar pedir una segunda conexión. Los repositorios que abren transacciones internas usan savepoints. Ante un error se revierte todo. La respuesta se envía después del commit.

## Consecuencias

Durante 24 horas se puede recuperar la respuesta original aunque el recurso haya cambiado. La próxima alta confirmada con clave de esa cuenta limpia las entradas vencidas. Hasta entonces quedan almacenadas, y borrar la cuenta las elimina por cascada.

Un envío nuevo, incluso después de recargar la página, genera otra clave. No se reintentan escrituras automáticamente. Para extender el patrón a otra alta hay que incluir todas sus escrituras en la misma transacción.
