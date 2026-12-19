# ADR-0019: Errores y estados de espera comunes en el frontend (Aceptado, 2026-12-19)

## Contexto

Antes de #218 el frontend solo tenía la pantalla 404. Un error de render dejaba la pantalla en blanco, cada vista armaba su propio texto de error ("No pudimos X. Probá de nuevo."), la sesión vencida redirigía a /login sin avisar y no había spinner ni skeleton: la carga inicial mostraba texto y las mutaciones solo deshabilitaban botones.

`<BrowserRouter>` con `<Routes>` ignora `errorElement`: solo funciona con un router de datos.

## Decisión

1. **Esquema mixto.** Rojo es error y amarillo es advertencia.
   - Falla una acción (guardar, borrar) por 5xx, red o error desconocido: diálogo rojo `role="alertdialog"` con Reintentar y Cerrar. Bloquea hasta cerrarlo.
   - No carga una vista o se rompe el render: vista "Algo no salió bien" en el `errorElement`.
   - 400/422 de un formulario: error rojo junto al campo y en el resumen del formulario.
   - Sin conexión, sesión vencida, 429 y "está tardando": aviso amarillo (`Notice`, ícono de triángulo).
2. **Un solo punto que decide.** `classifyError` (`frontend/src/shared/lib/classifyError.ts`) recibe el error de un pedido y devuelve `kind`, `display` (`modal`, `form` o `warning`), `message` y `retryable`. Reusa `HttpError` y `problemError`: no hay un tipo de error paralelo.

   | Error | display | Reintentar |
   | --- | --- | --- |
   | 400, 422 | `form` | no |
   | 404, 409 | `form` | no |
   | 401 | `warning` (sesión vencida) | no |
   | 429 | `warning` | no |
   | 403 | `modal` | no |
   | 5xx, red (`TypeError` o sin red en el navegador), cualquier otro | `modal` | sí |

   Los textos de `classifyError` son el piso. Una pantalla puede mostrar uno más específico (p. ej. "Ese segmento ya no existe") y usar el clasificador solo para saber si va al diálogo.
3. **Componentes compartidos** (`frontend/src/shared/ui`, `ErrorView` en `frontend/src/app`): `ErrorDialog` con su `ErrorDialogProvider` y el hook `useErrorDialog` (`showError(error, { title, retry })` abre el diálogo solo si el error es de los que lo piden), `ErrorView`, `Notice`, `Spinner` y `SlowNotice`, `Skeleton`. Token nuevo `--color-error` (AA en los dos temas).
4. **Router de datos.** `router.tsx` exporta `appRoutes` y `App` crea `createBrowserRouter(appRoutes)`. `ErrorView` es el `errorElement` en dos niveles: dentro del marco (el menú queda en pie) y en la raíz (lo que falle fuera del marco, las guardas o el login). Los tests montan `createMemoryRouter(appRoutes)`. Esto reemplaza el punto 1 de ADR-0006 (React Router en modo SPA declarativo): el router pasa al modo de datos con `createBrowserRouter`, sin loaders ni actions. El resto de ADR-0006 sigue vigente.
5. **Sesión vencida.** `Session` en estado `anonymous` lleva `expired: true` cuando un 401 al renovar corta una sesión que estaba abierta. /login lo avisa. Al arrancar sin sesión o tras cerrar a mano no hay aviso.
6. **Acción en curso.** Bloquea solo su formulario o diálogo (`fieldset` deshabilitado y `aria-busy`), no la app. El anillo aparece a los 300 ms para no parpadear y respeta `prefers-reduced-motion`. A los 5 s se suma el aviso "está tardando". La carga inicial usa skeleton, sin spinner visible.
7. **Adopción por pantalla.** El primer flujo es Configuración, Preferencias, Guardar. El resto de las pantallas migra después, una a una.

## Consecuencias

- Una pantalla nueva no arma sus errores a mano: clasifica con `classifyError` y abre `useErrorDialog`. `useErrorDialog` falla si falta el provider, que vive en la raíz del router.
- Los errores de carga de una vista (TanStack Query) no llegan al `errorElement` por sí solos: cada pantalla decide si los lanza (`throwOnError`) o los muestra en línea. Eso se resuelve al migrarlas.
- Los tests que montaban `<MemoryRouter><AppRoutes /></MemoryRouter>` pasan a `createMemoryRouter(appRoutes)`.

## Descartados

- Un error boundary de clase sobre `<Routes>`: repite lo que el router ya hace, incluido reiniciarse al navegar.
- Diálogo para todos los errores: un 400/422 se corrige junto al campo, no con un diálogo que bloquea.
- Aviso que desaparece solo para un 5xx: la persona puede no verlo y perder qué falló.
