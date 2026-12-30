#!/usr/bin/env bash
# Build and publish the registered SOCL-X frontend without replacing the root build.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."

router="$HOME/.local/share/socl-router"
current="$router/classx-current"
service=socl-classx.service
export PATH="$(dirname "$(readlink -f "$router/node")"):$PATH"
export NEXT_PUBLIC_BASE_PATH=/ClassX GO_API_BASE=http://127.0.0.1:18080 NEXT_TELEMETRY_DISABLED=1
exec 9>"$router/.classx-deploy.lock"
flock -n 9 || { echo 'Another ClassX deployment is in progress' >&2; exit 1; }
previous=$(readlink "$current")
test -f "$current/.next/standalone/server.js"
test -x node_modules/.bin/next
sudo -n true
command -v python3 >/dev/null || { echo 'python3 is required' >&2; exit 1; }

prev_build_id=""
if [[ -f "$current/.next/BUILD_ID" ]]; then
  prev_build_id=$(cat "$current/.next/BUILD_ID")
fi

work=$(mktemp -d "$router/.classx-build-XXXXXX")
trap 'rm -rf -- "$work"' EXIT
# Copy only build inputs. Never send runtime settings, user data or logs to Next.
inputs=(app components lib node_modules package.json pnpm-lock.yaml pnpm-workspace.yaml proxy.ts next.config.ts tsconfig.json next-env.d.ts)
if [[ -d third_party ]]; then inputs+=(third_party); fi
if [[ -d public ]]; then inputs+=(public); fi
cp -a --reflink=auto "${inputs[@]}" "$work/"
(
  cd "$work"
  node_modules/.bin/next build
  cp -a .next/static .next/standalone/.next/
  if [[ -d public ]]; then cp -a public .next/standalone/; fi
)

release=$(mktemp -d "$router/classx-XXXXXX")
mkdir "$release/.next"
mv "$work/.next/standalone" "$work/.next/BUILD_ID" "$release/.next/"
mv "$work"/{app,components,lib,next.config.ts,package.json} "$release/"
build_id=$(cat "$release/.next/BUILD_ID")
static="$release/.next/standalone/.next/static"
test -f "$static/$build_id/_buildManifest.js"

# Carry forward only the immediately previous build-id assets to avoid O(N^2) static growth.
if [[ -n "$prev_build_id" && -d "$current/.next/standalone/.next/static/$prev_build_id" ]]; then
  mkdir -p "$static/$prev_build_id"
  cp -a --update=none "$current/.next/standalone/.next/static/$prev_build_id/." "$static/$prev_build_id/"
fi

switch_release() {
  ln -s "$1" "$work/link"
  mv -Tf "$work/link" "$current"
  if systemctl is-active --quiet "$service"; then
    sudo -n systemctl restart "$service"
  else
    sudo -n systemctl start "$service"
  fi
}

check_json_ok() {
  local url="$1"
  local body
  body=$(curl --noproxy '*' --max-time 6 -fsS "$url") || return 1
  python3 -c 'import json, sys; d = json.load(sys.stdin); sys.exit(0 if d.get("ok") is True else 1)' <<<"$body"
}

check_release() {
  local base="$1/ClassX" path
  for path in "" /login /plan /courses /connect /admin/schedule "/_next/static/$build_id/_buildManifest.js"; do
    curl --noproxy '*' --max-time 6 -fsS -o /dev/null "$base$path" || return 1
  done
  check_json_ok "$base/api/engine/health" || return 1
  check_json_ok "$base/api/readyz" || return 1
  test "$(curl --noproxy '*' --max-time 6 -sS -o /dev/null -w '%{http_code}' "$base/api/courses")" = 401 || return 1
  test "$(curl --noproxy '*' --max-time 6 -sS -o /dev/null -w '%{http_code}' "$base/api/stream")" = 401 || return 1
}

# Compare the pointer again, in case another operator released during the build.
test "$(readlink "$current")" = "$previous"
rollback() {
  trap - ERR INT TERM
  if [[ "$(readlink "$current")" == "$(basename "$release")" ]]; then
    echo "Restoring $previous" >&2
    switch_release "$previous"
    curl --noproxy '*' --retry 10 --retry-delay 1 --retry-connrefused --max-time 4 -fs \
      -o /dev/null http://127.0.0.1:13100/ClassX/login || echo "Rollback login check FAILED" >&2
  fi
  exit 1
}
trap rollback ERR INT TERM
switch_release "$(basename "$release")"
curl --noproxy '*' --retry 10 --retry-delay 1 --retry-connrefused --max-time 4 -fs \
  -o /dev/null http://127.0.0.1:13100/ClassX/login
check_release http://127.0.0.1:13100
check_release http://127.0.0.1
trap - ERR INT TERM

# Prune old releases keeping the newest 3 (never removing current or previous).
current_base=$(basename "$(readlink "$current")")
prev_base=$(basename "$previous")
mapfile -t old_releases < <(ls -1dt "$router"/classx-?????? 2>/dev/null || true)
kept=0
for dir in "${old_releases[@]}"; do
  name=$(basename "$dir")
  if [[ "$name" == "$current_base" || "$name" == "$prev_base" ]]; then
    kept=$((kept + 1))
    continue
  fi
  if [[ $kept -lt 3 ]]; then
    kept=$((kept + 1))
  else
    rm -rf -- "$dir"
  fi
done

echo "Serving $release on 127.0.0.1:13100/ClassX (previous $previous)"
