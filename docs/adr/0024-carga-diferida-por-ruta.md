# ADR-0024 · Carga diferida por ruta

## Contexto

El skeleton inicial del #235 adelanta lo que se ve en una carga en frío, pero el formulario de ingreso sigue esperando el JavaScript de toda la app. Con los perfiles del #235, el formulario apareció cerca de los 5,63 s en 3G y de los 1,63 s en 4G lenta.

## Decisión

- El login y las guardas de sesión van en el módulo de entrada. El marco privado y cada pantalla privada se cargan mediante `React.lazy` al renderizarlos. Las rutas de Hábitos comparten su componente.
- Mientras se carga el marco se muestra el skeleton de pantalla completa. Al cambiar de ruta dentro del marco, el skeleton ocupa el contenido y el menú queda disponible.
- Un import fallido cae en el `ErrorView` de su ruta. La acción para recuperar el módulo recarga el documento, lo que permite leer los nombres vigentes del build. Los errores de render y de consultas mantienen el reintento del [ADR-0020](0020-errores-de-carga-y-reintentos.md).

## Consecuencias

- La primera visita a una pantalla privada pide sus módulos. El estado de borradores de Revisión semanal vive en el marco y se conserva al navegar.
- Si hace falta recargar por un módulo fallido, se descarta el estado que vive solo en memoria, como en cualquier recarga de la app.
