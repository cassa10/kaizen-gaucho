# ADR-0004: Autenticación privada (Aceptado, 2026-12-07)
## Contexto
App en internet de un solo dueño, sin registro público (RN-20) ni correo, así que no hay recuperación de contraseña. SPA y API comparten origen: el access token vive en memoria y el refresh en cookie `HttpOnly`. Origen: ADR-004 del repo anterior; los números de sección §1 a §16 se conservan porque el código los cita.
## Decisión
1. Contraseñas con Argon2id (OWASP): `m=19456` KiB, `t=2`, `p=1`, clave de 32 bytes, sal de 16 bytes (RFC 9106 §3.1). Al verificar se usan los parámetros guardados; un hash fuera de topes (`m` ≤ 256 MiB, `t` 1-10, `p` 1-8, sal 16-64 bytes) se rechaza sin calcularlo. Máximo 4 cómputos a la vez.
2. Política de contraseña: 12 a 128 puntos de código, sin reglas de composición. Se valida solo al crear la cuenta.
3. Access JWT HS256 con `golang-jwt/jwt/v5`, vida 15 min, claims `sub`, `role`, `iat` y `exp`. El parser acepta solo HS256 y exige `exp`.
4. `KAIZEN_JWT_SIGNING_KEY` de al menos 32 bytes generados con CSPRNG. La API no arranca con una clave más corta.
5. Refresh token opaco de 256 bits. En la base solo queda `HMAC-SHA-256(KAIZEN_TOKEN_HMAC_KEY, token)` en `token_hash`. La clave HMAC tiene al menos 32 bytes y es distinta de la del JWT.
6. Rotación en cada uso, en una transacción: la fila actual queda revocada y la nueva entra en la misma `family_id`. La revocación es condicional, así que en una carrera gana un solo pedido.
7. Reusar un refresh revocado revoca toda la familia, responde 401 y borra la cookie.
8. Sin ventana de gracia: un refresh en vuelo por pestaña y un lock con `navigator.locks` entre pestañas. El access token vive solo en memoria, nunca en localStorage ni sessionStorage.
9. Vencimiento absoluto de la familia: 30 días desde el login. La rotación no lo extiende.
10. Cookie `kaizen_refresh`: `HttpOnly`, `Secure` (también en local), `SameSite=Strict`, `Path=/api/v1/auth`, `Expires` igual al vencimiento de la familia.
11. CSRF: `POST /auth/refresh` y `POST /auth/logout` exigen `Content-Type: application/json` (400 si no), junto con `SameSite=Strict` y sin CORS.
12. Logout revoca la familia y borra la cookie. Es idempotente: 204 también sin cookie. El access vigente sirve hasta su `exp`, como máximo 15 min.
13. Login genérico: usuario inexistente, contraseña incorrecta y cuenta `disabled` responden el mismo 401 `invalid-credentials`. Sin usuario, se verifica contra un hash señuelo.
14. Ownership: el middleware pone `user_id` desde el Bearer y los casos de uso lo reciben de ahí, nunca del body ni de la URL. Recurso ajeno o inexistente: 404 (RN-19).
15. Rate limit del login en memoria: 5 fallos por 15 min, por email normalizado y por IP. Los intentos en curso cuentan. Responde 429 con `Retry-After`. El mapa tiene tope de 10 000 claves.
16. Alta solo por CLI: `kaizen admin create` lee la contraseña de stdin (máximo 1024 bytes, UTF-8 válido). Falla si ya hay un admin, y lo garantiza el índice único parcial `users_single_admin` (RN-20).
## Consecuencias
- Un refresh robado sirve una sola vez, y la base sola no alcanza sin la clave HMAC. Cada 30 días hay que volver a entrar.
- Riesgo: detrás de Cloudflare y dos Caddy, el límite por IP se comporta como global hasta propagar `CF-Connecting-IP` (pendiente, ADR-026 aún sin escribir). El rate limit en memoria asume un solo proceso `api`.
- Mínimo de 12 caracteres, por debajo de NIST SP 800-63B-4 (15). Es decisión del dueño y se puede revisar con un ADR nuevo.
