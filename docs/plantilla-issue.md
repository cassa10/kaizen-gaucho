# Plantilla de issue

Todos los issues del repo usan esta estructura. Copiá el bloque, completalo y borrá las secciones que no apliquen (menos "Problema" y "Dónde").

## Título

Conventional Commits, igual que los PRs: `tipo(alcance): resumen corto`. Ejemplo: `fix(inbox): FindSegment y el INSERT de Process no comparten transacción`.

## Cuerpo

```markdown
## Problema

Qué falla o qué falta, en una o dos frases. Qué ve el usuario o qué rompe.

## Dónde

- `ruta/al/archivo.go`, método o función involucrada.
- Tests o reglas relacionadas (`RN-xx` solo si está en `docs/reglas-de-negocio.md`).

## Por qué importa / cuándo se da

Impacto real y condición para que ocurra. Si hoy no se puede dar, decir qué lo habilitaría.

## Opciones

1. Opción recomendada, con su costo.
2. Alternativa.

## Origen

PR, review o conversación donde se detectó (`owner/repo#123`).
```

## Reglas

- Un issue por pendiente. Si son independientes, no se agrupan.
- Sin secretos ni datos personales.
- Español rioplatense; identificadores y rutas en inglés, tal como están en el código.
