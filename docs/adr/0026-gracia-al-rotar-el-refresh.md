# ADR-0026: Ventana de gracia al rotar el refresh (Aceptado, 2026-12-24)

## Contexto

Dos recargas muy seguidas cierran la sesión (issue 352). La segunda aborta el `POST /auth/refresh` en vuelo: el servidor ya rotó el token, pero el navegador no llegó a guardar la cookie nueva. La carga siguiente manda el token viejo, cuenta como reuso y se revoca toda la familia.

## Decisión

1. Un refresh revocado hace 10 s o menos todavía renueva. No se rota ese token sino el vigente de la familia, así queda un solo token vivo.
2. Sin token vigente (logout o familia revocada) se responde 401: un token con logout nunca renueva.
3. Pasados los 10 s, reusar un refresh revocado revoca toda la familia, responde 401 y borra la cookie.
4. Perder una carrera de rotación ya no cuenta como reuso: se vuelve a empezar, hasta 3 intentos en total. Si se agotan, responde 500 sin revocar ni borrar la cookie. La revocación sigue siendo condicional.
5. Rotar y revocar una familia se serializan bloqueando su primera fila: un logout simultáneo con una rotación no deja ningún token vivo.

## Descartado

- Seguir sin ventana de gracia: el `navigator.locks` entre pestañas no cubre un pedido abortado por una recarga.

## Consecuencias

- Durante los 10 s posteriores a una rotación, un token viejo robado también renueva. Al hacerlo revoca al sucesor legítimo: cuando el dueño presente el suyo fuera de la ventana, se revoca la familia. Si lo presenta dentro de la ventana, el robo no se detecta en ese momento.
- Un corte de red de más de 10 s que se come la respuesta sigue obligando a volver a entrar.
- Si el pedido abortado se procesa después del que sí recibió respuesta, el navegador se queda con un token ya revocado: la próxima renovación, fuera de la ventana, cierra la sesión igual.
- La ventana compara el reloj de la API con el de la base: un desfasaje entre ambos la agranda o la achica.
- Reemplaza, de [ADR-0004](0004-autenticacion-privada.md), solo el punto 7, la frase "Sin ventana de gracia" del punto 8 y la consecuencia "Un refresh robado sirve una sola vez". Del punto 6 sigue la revocación condicional.
