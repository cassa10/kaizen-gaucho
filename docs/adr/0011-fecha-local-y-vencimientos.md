# ADR-0011: Fecha local del usuario y vencimientos calculados al leer (Propuesto, 2026-12-09)

## Contexto

Hoy, "Para hoy", "Vencido" y "Próximo a vencer" dependen del día del usuario. Hoy `users.timezone` (migración `00002_identity.sql`) se guarda y se devuelve en `GET /me`, pero ningún código lo aplica: no hay `LoadLocation` ni conversión. Tampoco hay scheduler, cron ni worker en el backend; el único proceso concurrente es el servidor HTTP.

La imagen de runtime es `gcr.io/distroless/static` (`backend/Dockerfile`), que no trae base de datos de zonas horarias del sistema.

Las columnas `is_today`, `action_date`, `follow_up_date` y `reminder_at` existen en `next_actions` (`00003_inbox.sql`) sin lectura ni escritura. Hace falta decidir cómo se representan y cuándo se evalúan.

## Decisión

1. "Hoy" se calcula en `app` con `outbound.Clock` y `time.LoadLocation(users.timezone)`. El binario embebe la base de zonas con `import _ "time/tzdata"`, porque la imagen distroless no la trae.
2. Las fechas de calendario (`action_date`, `follow_up_date`, `plan_date`, `target_date`) son de tipo `date`. Los instantes (`reminder_at`) son `timestamptz`.
3. El estado de vencimiento (`none`, `upcoming`, `overdue`) lo calcula el backend al leer y lo devuelve en la API. El frontend no recalcula.
4. No hay jobs, cron ni notificaciones. Avisar de forma activa (push, email) pide un ADR nuevo.

## Consecuencias

- Un cambio de zona horaria del usuario se refleja en la siguiente lectura, sin migrar datos.
- Un recordatorio vencido no avisa si el usuario no abre la app. Es una limitación aceptada para el MVP.
- `time/tzdata` suma unos cientos de KB al binario, a cambio de no depender de la imagen.
- Toda la lógica de "hoy" y de vencimiento queda en `domain` o `app` con tests al 100 % (`scripts/check-coverage.sh`), y se prueba con `outbound.Clock` falso.
- Descartado: worker o cron que marque vencidos, porque el MVP no tiene aviso activo y agrega operación sin beneficio visible.
- Descartado: calcular "hoy" y vencimientos en el frontend, porque duplica la lógica de zona horaria, queda fuera de la cobertura del backend y permite que la app y la API digan cosas distintas.
