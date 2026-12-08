# ADR-0006: Librerías del frontend (Aceptado, 2026-12-07)

## Contexto

ADR-0002 fija React, TypeScript y Vite para una SPA. No hace falta SSR porque es una app privada. El cliente de API sale del OpenAPI y nunca se escribe a mano. Origen: ADR-015 del repo anterior.

## Decisión

1. Router: React Router 8.5.3 en modo SPA declarativo.
2. Caché de datos del servidor: TanStack Query 5.108.6.
3. Cliente generado: `openapi-typescript` 7.13.0 genera `frontend/src/api/generated/schema.d.ts` desde `backend/api/openapi.yaml`, y `openapi-fetch` 0.17.0 lo consume. No se edita a mano; CI falla si hay diferencias.
4. Componentes: HTML semántico nativo, sin librería de componentes hasta el primer diálogo o combobox complejo. Ese momento requiere un ADR nuevo.

## Consecuencias

- Un cambio de contrato rompe el build de TypeScript, no producción.
- Pocas dependencias. Foco, teclado y lectores de pantalla se prueban a mano hasta tener un componente complejo.
- Descartado: TanStack Router, porque React Router en modo declarativo cubre la SPA sin una segunda librería de routing.
