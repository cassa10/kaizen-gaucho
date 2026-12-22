#!/usr/bin/env bash
# E2E local: replica el job "e2e" de .github/workflows/ci.yml con todo en Docker.
# Uso (Git Bash en Windows, desde la raíz del repo):
#   bash scripts/e2e-local.sh
# Requisitos: Docker (Docker Desktop). Nada se instala en el host.
# Red propia (no --network host, Docker Desktop en Windows). El browser entra por localhost:8080
# (Playwright comparte el network namespace del contenedor web) para que Chromium acepte cookies Secure.
set -euo pipefail

# Git Bash no debe reescribir rutas de contenedor.
export MSYS_NO_PATHCONV=1
# Ruta Windows (C:/...) para los -v de Docker; en Linux cae a pwd normal.
REPO="$(pwd -W 2>/dev/null || pwd)"

PREFIX=kaizen-e2e
NET="$PREFIX-net"
MIGRATE_URL="postgres://kaizen_migrator:local-only-migrator@db:5432/kaizen?sslmode=disable"
APP_URL="postgres://kaizen_app:local-only-app@db:5432/kaizen?sslmode=disable"

cleanup() {
  local rc=$?
  # Como en CI: si algo falla, muestra los logs de api y web.
  if [ "$rc" -ne 0 ]; then
    docker logs "$PREFIX-api" || true
    docker logs "$PREFIX-web" || true
  fi
  # Borra solo lo creado por este script (contenedores con sus volúmenes anónimos, red y volumen de node_modules).
  docker rm -fv "$PREFIX-pw" "$PREFIX-web" "$PREFIX-api" "$PREFIX-db" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
  docker volume rm "$PREFIX-pw-nm" >/dev/null 2>&1 || true
  exit "$rc"
}
trap cleanup EXIT

# 1. Imágenes: api (contexto backend) y web (Dockerfile en deploy/, contexto raíz del repo).
docker build --build-arg VERSION=ci -t kaizen-gaucho-api:ci backend
docker build -f deploy/web.Dockerfile -t kaizen-gaucho-web:ci .

# 2. PostgreSQL de servicio, recién creado, en la red propia (alias "db").
docker network create "$NET" >/dev/null
docker run -d --name "$PREFIX-db" --network "$NET" --network-alias db \
  -e POSTGRES_DB=kaizen -e POSTGRES_PASSWORD=postgres postgres:19.0-alpine >/dev/null
# Espera hasta que acepte conexiones TCP (el init de la imagen reinicia el servidor).
for _ in $(seq 1 60); do
  if docker run --rm --network "$NET" -e PGPASSWORD=postgres postgres:19.0-alpine \
    psql -h db -U postgres -d kaizen -Atc 'select 1' >/dev/null 2>&1; then
    break
  fi
  sleep 2
done

# 3. Roles de mínimo privilegio: kaizen_migrator (dueño) y kaizen_app (DML).
docker run --rm --network "$NET" -e PGPASSWORD=postgres -v "$REPO/deploy/postgres/init:/init:ro" \
  postgres:19.0-alpine psql -h db -U postgres -d kaizen -v ON_ERROR_STOP=1 -f /init/01-roles.sql

# 4. Migraciones con el rol migrator.
docker run --rm --network "$NET" --entrypoint /app/kaizen -e KAIZEN_MIGRATE_DATABASE_URL="$MIGRATE_URL" \
  kaizen-gaucho-api:ci migrate up

# 5. Paso de operador (01-roles.sql): kaizen_app no escribe goose_db_version.
docker run --rm --network "$NET" -e DSN="$MIGRATE_URL" postgres:19.0-alpine \
  sh -c 'psql "$DSN" -v ON_ERROR_STOP=1 -c "REVOKE INSERT, UPDATE, DELETE ON goose_db_version FROM kaizen_app;"'

# 6. Secretos nuevos en cada corrida, solo en variables de entorno (nunca impresos ni en el repo).
#    Misma longitud que openssl rand -base64 32 / 24 (busybox del contenedor golang, sin instalar nada).
gen_secret() {
  docker run --rm golang:1.27.5-alpine sh -c "head -c $1 /dev/urandom | base64 | tr -d '\n'"
}
KAIZEN_JWT_SIGNING_KEY="$(gen_secret 32)"
KAIZEN_TOKEN_HMAC_KEY="$(gen_secret 32)"
E2E_EMAIL="e2e@kaizen.test"
E2E_PASSWORD="$(gen_secret 24)"
export KAIZEN_JWT_SIGNING_KEY KAIZEN_TOKEN_HMAC_KEY E2E_EMAIL E2E_PASSWORD

# 7. Admin inicial con la CLI de la imagen api. La contraseña entra por stdin, nunca por argumentos (ADR-0004 §16).
printf '%s\n' "$E2E_PASSWORD" | docker run --rm -i --network "$NET" --entrypoint /app/kaizen \
  -e KAIZEN_DATABASE_URL="$APP_URL" kaizen-gaucho-api:ci admin create --email "$E2E_EMAIL" --display-name "E2E"

# 8. API (alias "api", que usa Caddy de la imagen web) y web (8081 del host -> 8080 del contenedor).
docker run -d --name "$PREFIX-api" --network "$NET" --network-alias api \
  -e KAIZEN_ENV=local -e KAIZEN_HTTP_ADDR=:8080 -e KAIZEN_DATABASE_URL="$APP_URL" \
  -e KAIZEN_JWT_SIGNING_KEY -e KAIZEN_TOKEN_HMAC_KEY kaizen-gaucho-api:ci >/dev/null
docker run -d --name "$PREFIX-web" --network "$NET" --network-alias web \
  -p 127.0.0.1:8081:8080 kaizen-gaucho-web:ci >/dev/null

# 9. Espera a /readyz de la api y a la web (desde la red, con un contenedor node descartable).
ready=0
for _ in $(seq 1 60); do
  if docker run --rm --network "$NET" node:26.14.0-alpine node -e "fetch('http://api:8080/readyz').then((r) => { if (!r.ok) process.exit(1); return fetch('http://web:8080/'); }).then((r) => { if (!r.ok) process.exit(1); }).catch(() => process.exit(1))"; then
    ready=1
    break
  fi
  sleep 2
done
[ "$ready" -eq 1 ] || { echo "api/web no respondieron a tiempo"; exit 1; }

# 10. Los probes no son públicos por la web: /readyz debe dar 404.
docker run --rm --network "$NET" node:26.14.0-alpine node -e "fetch('http://web:8080/readyz').then((r) => { console.log('readyz via web:', r.status); process.exit(r.status === 404 ? 0 : 1); })"

# 11. Playwright en su imagen oficial (v1.66.0, igual que frontend/package.json).
#     --network container:<web>: localhost:8080 es la web, así Chromium trata el origen como seguro y acepta la cookie Secure.
docker run --rm --name "$PREFIX-pw" --network "container:$PREFIX-web" \
  -e E2E_BASE_URL=http://localhost:8080 -e E2E_EMAIL -e E2E_PASSWORD \
  -v "$REPO/frontend:/work/frontend" -v "$PREFIX-pw-nm:/work/frontend/node_modules" \
  -w /work/frontend mcr.microsoft.com/playwright:v1.66.0-noble \
  sh -c 'npm ci && npx playwright test'

echo "E2E OK"
