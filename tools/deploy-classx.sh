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
systemctl is-active --quiet "$service"
sudo -n true

work=$(mktemp -d "$router/.classx-build-XXXXXX")
trap 'rm -rf -- "$work"' EXIT
# Copy only build inputs. Never send runtime settings, user data or logs to Next.
cp -a --reflink=auto app components lib third_party node_modules package.json pnpm-lock.yaml \
  pnpm-workspace.yaml next.config.ts tsconfig.json next-env.d.ts "$work/"
if [[ -d public ]]; then cp -a public "$work/"; fi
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
# Let open tabs finish fetching chunks from the previous release.
cp -a --update=none "$current/.next/standalone/.next/static/." "$static/"

switch_release() {
  ln -s "$1" "$work/link"
  mv -Tf "$work/link" "$current"
  sudo -n systemctl restart "$service"
}
check_release() {
  local base="$1/ClassX" path
  for path in "" /login /courses /connect /admin "/_next/static/$build_id/_buildManifest.js" /api/engine/health; do
    curl --noproxy '*' --max-time 6 -fsS -o /dev/null "$base$path" || return 1
  done
  test "$(curl --noproxy '*' --max-time 6 -sS -o /dev/null -w '%{http_code}' "$base/api/courses")" = 401
}

# Compare the pointer again, in case another operator released during the build.
test "$(readlink "$current")" = "$previous"
rollback() {
  trap - ERR INT TERM
  if [[ "$(readlink "$current")" == "$(basename "$release")" ]]; then
    echo "Restoring $previous" >&2
    switch_release "$previous"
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
echo "Serving $release on 127.0.0.1:13100/ClassX (previous $previous)"
