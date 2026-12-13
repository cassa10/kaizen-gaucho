# ADR-0018 — Router HTTP con chi

Estado: aceptado.

## Contexto

El router de la API repetía la aplicación de autenticación y de encabezados de caché en cada ruta protegida. Esa repetición facilita que una ruta nueva omita alguno de los dos.

## Decisión

Usar chi v5 para registrar las rutas y aplicar los middleware por grupo. El adaptador conserva la interfaz estándar `http.Handler` y el contrato de OpenAPI.

## Consecuencias

El backend incorpora una dependencia directa. Las pruebas comparan las rutas registradas con OpenAPI y cubren la compatibilidad de ruteo con el comportamiento anterior.
