# ADR-0020: Errores de carga, reintentos y recuperación en el frontend (Aceptado, 2026-12-19)

## Contexto

[ADR-0019](0019-errores-y-estados-de-espera-comunes.md) dejó los componentes comunes y dijo que cada pantalla decidía si lanzaba los errores de carga al `errorElement`. Al migrar todas las pantallas (#218, parte 2) eso dio huecos: una pantalla podía quedar en blanco o en un esqueleto eterno (un 429 o un 404 sin dueño), una consulta del marco que fallaba se llevaba puesto el menú, y Reintentar de `ErrorView` vaciaba también lo que el marco mostraba bien. Este ADR reemplaza esa parte de las consecuencias de ADR-0019; el resto sigue vigente.

## Decisión

1. **Regla por defecto, en `queryClient`.** Una consulta que falla sin datos en caché lanza al `errorElement` (`ErrorView`), sea cual sea el error. Una sola excepción: el 401, que resuelve el flujo de sesión (renueva o manda a /login con aviso). Si el 401 llega con la sesión todavía abierta, la renovación falló por otra razón (red, 5xx), nadie va a redirigir y también sube. Con datos en caché, un refetch que falla deja la vista como está. Va en los defaults y no por consulta para que una pantalla nueva no se olvide de cubrirlo.
2. **Excepciones, siempre explícitas y por llamada.**
   - `OPTIONAL` (`frontend/src/state/optionalQuery.ts`, último parámetro del hook): la consulta no es la pantalla. Si falla, la pantalla sigue con su aviso en línea o sin ese dato. Se usa en el marco (conteo del Inbox, enlace a la guía, saludo) y en las consultas auxiliares: etiquetas, pistas, listas de un formulario, el catálogo de emojis, el historial de un área, las acciones de un selector. El criterio: si la pantalla sigue sirviendo sin ese dato, es opcional.
   - `throwUnlessNotFound`: el 404 lo maneja la pantalla (`useProject`: el proyecto ya no existe; `useDailyPlan`: no hay plan guardado). Cualquier otro 404 sube, como el de Hoy.
   - Cada observador decide por sí mismo: el marco y una pantalla pueden compartir la clave (el conteo del Inbox) y, si falla de entrada, el marco sigue y la pantalla cae en `ErrorView`.
3. **ErrorView según el error.** El título es siempre "Algo no salió bien". En un 429 el cuerpo es el aviso amarillo del clasificador (esperar unos minutos); con cualquier otro error, el cuerpo común.
4. **413 es error de formulario**, igual que 400 y 422: repetir el envío no lo cambia.
5. **Reintentos de consultas.** Por defecto: hasta dos reintentos, solo de lo que puede salir distinto (5xx, red, desconocido); un 4xx falla igual y repetirlo solo demora el aviso. Con la espera por defecto de TanStack son unos 3 s antes de rendirse. `useProject`, `useToday` y `useDailyPlan` conservan su tope propio de tres reintentos, con la misma regla de qué se reintenta (`retryable`: un 404 no). Las mutaciones no se reintentan solas: solo con el Reintentar del diálogo.
6. **Recuperación de ErrorView.** Al aparecer, descarta las consultas inactivas que fallaron sin datos: con `throwOnError` TanStack no las vuelve a pedir al montarse y volver a la pantalla por el menú repetiría el error viejo. Reintentar y Volver al inicio se bloquean mientras recuperan (anillo y controles deshabilitados), no traen de vuelta a quien ya se fue a otra pantalla y dejan abrir el enlace aparte con ctrl, cmd o botón del medio. Además vacían las consultas inactivas (las de la pantalla que se cayó) y vuelven a pedir las activas (las del marco, que sigue montado). Así el menú no pierde su conteo y un dato envenenado que la pantalla comparte con el marco igual se reemplaza. Vaciar solo las inactivas no alcanza: el dato roto del conteo del Inbox lo tiene el marco y rompería otra vez al volver a montar.
7. **Login.** Un 5xx, la red caída o un error desconocido al entrar abren el diálogo rojo con Reintentar, que repite el mismo envío. 401 y 422 quedan en rojo en la pantalla; 429 y sesión vencida, en amarillo. Se saca el aviso amarillo de "sin servicio".
8. **Un diálogo a la vez, sin perder avisos.** Si otra acción falla con un diálogo abierto, su error espera en fila y sale al cerrarse el anterior. La respuesta de un Reintentar solo toca su propio diálogo. Un Reintentar que no responde se corta a los 20 s y muestra el error de red, con Reintentar de nuevo. Si algo cierra el `<dialog>` por fuera de React, el evento `close` lo saca de la fila. Tras un Reintentar que sale bien, el foco vuelve al botón que abrió el diálogo si sigue usable; si no, al título de la pantalla.

## Consecuencias

- Una consulta nueva sube a `ErrorView` sin hacer nada. Para que no lo haga hay que pedir `OPTIONAL` o `throwUnlessNotFound`, y esa decisión queda visible en la llamada.
- Los tests de pantalla que prueban un aviso en línea de una consulta opcional deben montarse con la regla real (`throwOnError: throwOnLoadFailure`): con otra, no prueban que la consulta haya salido de la regla.
- **Riesgo conocido.** Reintentar vuelve a mandar el pedido. En un alta (POST) que ya había llegado al servidor y cuya respuesta se perdió, puede quedar un registro duplicado. No hay clave de idempotencia todavía; se sigue en #221.

## Descartados

- Lanzar por consulta (`throwOnError` en cada hook): cerca de treinta ediciones y un olvido deja una pantalla en blanco.
- Vaciar toda la caché al recuperar: el marco pierde lo que mostraba bien y parpadea.
- Descartar el segundo error mientras hay un diálogo abierto: una acción fallida quedaría sin avisar.
