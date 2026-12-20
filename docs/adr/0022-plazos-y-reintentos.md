# ADR-0022 · Plazos y reintentos de pedidos interactivos (Aceptado, 2026-12-20)

## Contexto

El límite del diálogo de [ADR-0020](0020-errores-de-carga-y-reintentos.md) dejaba sin límite el envío inicial. El servidor puede haber guardado el cambio aunque el navegador pierda la respuesta.

## Decisión

Se actualizan los tiempos del punto 6 de [ADR-0019](0019-errores-y-estados-de-espera-comunes.md) y los puntos 5 y 8 de ADR-0020. Se conserva el anillo a los 300 ms, se avisa a los 3 s y cada pedido tiene un plazo de 15 s por defecto. Reintentar a mano inicia un plazo nuevo y mantiene la clave del alta de [ADR-0021](0021-idempotencia-en-altas.md).

- Cada carga comparte el plazo entre los intentos de TanStack Query y sus esperas. Todas las lecturas admiten hasta dos reintentos por defecto, incluidos Hoy, el plan diario y el detalle del proyecto. Un vencimiento o una cancelación corta los reintentos. Si el último observador se va, la señal de la consulta cancela el pedido.
- Las escrituras siguen sin reintentos automáticos ante fallos transitorios. Al vencer, el formulario recupera el control sin esperar la actualización de la caché. Navegar no cancela una escritura que pudo haberse confirmado. Una actualización posterior de la caché es una lectura independiente.
- El límite también cubre la espera de una renovación compartida. La rotación del token conserva sus 20 s para evitar interrumpir una rotación confirmada. Un pedido que venció mientras esperaba ya no se envía.

## Consecuencias

El servicio web de ambos Compose recibe `KAIZEN_REQUEST_TIMEOUT_MS` y `KAIZEN_READ_RETRIES` desde el entorno. Vite los lee al arrancar en desarrollo. En la imagen compilada, Caddy los incorpora al HTML al servirlo. Se puede cambiar la configuración recreando el servicio web y recargando la página. El cliente valida los rangos de `deploy/.env.example` y usa el valor predeterminado de cada opción inválida.
