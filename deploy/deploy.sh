#!/usr/bin/env bash
# Deploy on the VPS. CD runs it over SSH with the image digests:
#   bash deploy.sh <ghcr.io/OWNER/kaizen-gaucho-api@sha256:...> <ghcr.io/OWNER/kaizen-gaucho-web@sha256:...>
# Runs migrations, starts api and web, waits for /readyz. On failure it goes back to the last good digests.
set -euo pipefail
cd "$(dirname "$0")"

new_api=${1:?missing api image (by digest)}
new_web=${2:?missing web image (by digest)}
state=last-good.env # digests of the last deploy that passed /readyz

# First deploy: no previous state, so nothing to roll back to.
prev_api=$(sed -n 's/^KAIZEN_API_IMAGE=//p' "$state" 2>/dev/null || true)
prev_web=$(sed -n 's/^KAIZEN_WEB_IMAGE=//p' "$state" 2>/dev/null || true)

compose() { docker compose -f compose.yaml "$@"; }

# /readyz is not routed by Caddy: probe it from the web container, inside the compose network.
ready() { timeout 5 docker compose -f compose.yaml exec -T web wget -q -O /dev/null http://api:8080/readyz; }

wait_ready() {
  local deadline=$((SECONDS + ${DEPLOY_READY_TIMEOUT:-60}))
  until ready; do
    (( SECONDS < deadline )) || return 1
    sleep 2
  done
}

rollback() {
  echo "deploy failed: $1" >&2
  if [[ -z "$prev_api" ]]; then
    echo "no previous deploy to roll back to" >&2
    exit 1
  fi
  echo "rolling back to $prev_api and $prev_web" >&2
  export KAIZEN_API_IMAGE=$prev_api KAIZEN_WEB_IMAGE=$prev_web
  if ! compose up -d || ! wait_ready; then
    echo "rollback failed: $prev_api does not pass /readyz, check the VPS" >&2
  fi
  exit 1
}

export KAIZEN_API_IMAGE=$new_api KAIZEN_WEB_IMAGE=$new_web

compose pull
# Migrations run before the app restarts. If they fail, the cut-over stops and the current version keeps running.
if ! compose --profile migrate run --rm migrate; then
  echo "migrations failed: previous version still running" >&2
  exit 1
fi

if ! compose up -d || ! wait_ready; then
  rollback "api did not pass /readyz within 60 s"
fi

printf 'KAIZEN_API_IMAGE=%s\nKAIZEN_WEB_IMAGE=%s\n' "$new_api" "$new_web" > "$state"
echo "deploy OK: $new_api $new_web"
