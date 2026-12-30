#!/usr/bin/env bash
# Deploy the 3-tier SOCL-X Docker Compose stack (PostgreSQL + Redis + MongoDB + Rust /v3 + Go + Next.js).
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."

LOCK_FILE="${DEPLOY_LOCK:-/tmp/socl-x-docker-deploy.lock}"
COMPOSE_FILE="${COMPOSE_FILE:-compose.yaml}"
WEB_URL="${WEB_URL:-http://127.0.0.1:${WEB_PORT:-13100}${NEXT_PUBLIC_BASE_PATH:-/ClassX}}"
PROJECT_NAME="$(awk '/^name:/ {print $2; exit}' "$COMPOSE_FILE")"
PROJECT_NAME="${PROJECT_NAME:-socl-x}"

exec 9>"$LOCK_FILE"
flock -n 9 || { echo "Another Docker deployment is in progress" >&2; exit 1; }

if [[ ! -f .env ]]; then
  echo "Missing .env file (copy from .env.example and set required secrets)." >&2
  exit 1
fi

command -v docker >/dev/null || { echo "docker is required" >&2; exit 1; }
command -v curl >/dev/null || { echo "curl is required" >&2; exit 1; }
command -v python3 >/dev/null || { echo "python3 is required" >&2; exit 1; }

docker compose -f "$COMPOSE_FILE" config -q

services=(engine control web)
tagged_rollback=()
for svc in "${services[@]}"; do
  img="${PROJECT_NAME}-${svc}"
  if docker image inspect "${img}:latest" >/dev/null 2>&1; then
    docker tag "${img}:latest" "${img}:rollback"
    tagged_rollback+=("$img")
  fi
done

check_json_ok() {
  local url="$1"
  local body
  body=$(curl --noproxy '*' --max-time 6 -fsS "$url") || return 1
  python3 -c 'import json, sys; d = json.load(sys.stdin); sys.exit(0 if d.get("ok") is True else 1)' <<<"$body"
}

check_stack() {
  check_json_ok "${WEB_URL}/api/readyz" || return 1
  check_json_ok "${WEB_URL}/api/engine/health" || return 1
  test "$(curl --noproxy '*' --max-time 6 -sS -o /dev/null -w '%{http_code}' "${WEB_URL}/api/courses")" = 401 || return 1
  test "$(curl --noproxy '*' --max-time 6 -sS -o /dev/null -w '%{http_code}' "${WEB_URL}/api/stream")" = 401 || return 1
  curl --noproxy '*' --max-time 6 -fsS -o /dev/null "${WEB_URL}/login" || return 1
}

rollback() {
  trap - ERR INT TERM
  echo "Deployment failed; attempting rollback..." >&2
  if [[ ${#tagged_rollback[@]} -gt 0 ]]; then
    for img in "${tagged_rollback[@]}"; do
      docker tag "${img}:rollback" "${img}:latest" || true
    done
    docker compose -f "$COMPOSE_FILE" up -d --no-build --wait engine control web || true
    if check_stack; then
      echo "Rollback healthy on ${WEB_URL}" >&2
    else
      echo "Rollback health check FAILED; inspect docker compose logs" >&2
    fi
  else
    echo "No prior :rollback images available." >&2
  fi
  exit 1
}

trap rollback ERR INT TERM
docker compose -f "$COMPOSE_FILE" build engine control web
docker compose -f "$COMPOSE_FILE" up -d --wait
check_stack
trap - ERR INT TERM

echo "SOCL-X Docker stack healthy at ${WEB_URL}"
