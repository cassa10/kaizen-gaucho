# ADR-0002: Arquitectura hexagonal y stack (Aceptado, 2026-12-06)

## Contexto

App personal de un solo dueño, de hasta 50 usuarios, en un VPS compartido con PostgreSQL y Caddy ya existentes. Las reglas de negocio tienen que poder testearse sin infraestructura. Origen: ADR-001 del repo anterior.

## Decisión

1. Backend en Go como monolito modular hexagonal. Un binario `api` sirve la REST y la CLI `kaizen` va en la misma imagen (ADR-0007).
2. Dependencias en una sola dirección: `adapters` → `ports` / `app` → `domain`. `backend/.golangci.yml` (depguard) lo impone.
3. Layout: `cmd/api`, `cmd/kaizen`, `internal/domain/<contexto>`, `internal/app/<contexto>`, `internal/ports/{inbound,outbound}`, `internal/adapters/{http,postgres,crypto}`, `internal/platform/*`.
4. Frontend en React 19 y TypeScript con Vite, SPA responsive. El cliente de API se genera desde el OpenAPI.
5. PostgreSQL 19, la versión del servidor compartido, con base y roles dedicados de mínimo privilegio.
6. Caddy con HTTPS detrás de Cloudflare, imágenes en GHCR y CI/CD con GitHub Actions.
7. API REST bajo `/api/v1`, contract-first con OpenAPI. Errores según RFC 9457.

## Consecuencias

- Las reglas se testean sin infraestructura. `domain` y `app` tienen gate de 100 % de cobertura.
- Dos lenguajes y un paso de generación del cliente. Hay más código de mapeo que en un CRUD simple: un puerto nace solo con un consumidor real.
- Monolito con techo de escala, aceptado para hasta 50 usuarios. Descartados: NestJS, FastAPI, microservicios, Next.js con SSR, SQLite y GraphQL.
