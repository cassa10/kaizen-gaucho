# ADR-0005: Empaquetado del SPA (Aceptado, 2026-12-07)

## Contexto

El SPA necesita un artefacto desplegable por digest, igual que la API. El VPS es compartido y su Caddy lo usan otros servicios, así que la app no puede controlar ese proxy. Origen: ADR-006 del repo anterior.

## Decisión

1. Imagen propia `ghcr.io/<owner>/kaizen-gaucho-web`, desde `caddy:2.11.9-alpine`, con el `dist/` del SPA y un Caddyfile interno.
2. El Caddy interno escucha en HTTP `:8080`, solo dentro de la red de compose. Sirve el SPA, hace proxy de `/api/*` a `api:8080` y responde 404 a `/healthz`, `/readyz` y `/metrics`.
3. Caché: `index.html` con `no-cache`, `/assets/*` inmutable y un asset inexistente responde 404.
4. Compose publica solo en `127.0.0.1:8090`. El Caddy del VPS hace `reverse_proxy` a ese puerto desde `deploy/Caddyfile.site`.
5. Tags con SHA corto y semver. El deploy usa el digest.

## Consecuencias

- Un digest describe el SPA, el Caddyfile interno y la versión de Caddy. El rollback va por digest, igual que `api`.
- Cada cambio del SPA reconstruye la imagen web. Hay dos Caddy en la cadena: el del VPS (TLS, headers, Cloudflare) y el interno.
- Riesgo: el Caddy interno solo ve la IP del Caddy del VPS. Hay que definir cómo se reenvía la IP real antes del primer deploy.
- Descartados: estáticos montados por volumen (no reproducible por digest) y tomar el Caddy compartido del VPS.
