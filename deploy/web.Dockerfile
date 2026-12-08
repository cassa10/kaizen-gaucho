# Web image: compiled SPA served by Caddy (ADR-0005). Build context: repo root (excludes: web.Dockerfile.dockerignore).
FROM node:26.14.0-alpine AS build
WORKDIR /src/frontend
COPY frontend/ ./
# LoginPage imports the logo from ../../../../assets/brand: keep the repo layout.
COPY assets/brand/ /src/assets/brand/
RUN npm ci && npm run build

FROM caddy:2.11.9-alpine
# Non-root: Caddy listens on :8080 and only writes its state under /config and /data.
RUN addgroup -S -g 65532 app && adduser -S -D -H -u 65532 -G app app \
 && chown -R app:app /config /data
COPY --from=build /src/frontend/dist /srv
COPY deploy/web.Caddyfile /etc/caddy/Caddyfile
USER 65532:65532
