#!/usr/bin/env bash
# Full end-to-end verification gate for SOCL-X.
set -euo pipefail
cd "$(dirname "$0")/.."

export CARGO_HOME="${CARGO_HOME:-/mnt/rec/.cargo}"
export RUSTUP_HOME="${RUSTUP_HOME:-/mnt/rec/.rustup}"
export CARGO_TARGET_DIR="${CARGO_TARGET_DIR:-/mnt/rec/.cargo-target-socl-x}"
export GOPATH="${GOPATH:-/mnt/rec/go}"
export GOCACHE="${GOCACHE:-/mnt/rec/.cache/go-build}"
export XDG_CACHE_HOME="${XDG_CACHE_HOME:-/mnt/rec/.cache}"
export QUINT_HOME="${QUINT_HOME:-/mnt/rec/.quint}"
export PNPM_STORE_DIR="${PNPM_STORE_DIR:-/mnt/rec/.pnpm-store}"

echo "=== [1/8] Formal verification ==="
bash scripts/verify-formal.sh

echo "=== [2/8] Rust /v3 engine tests & release build ==="
cargo test --locked --manifest-path engine/Cargo.toml
cargo build --locked --release --manifest-path engine/Cargo.toml

echo "=== [3/8] Go control plane race tests & ITF conformance ==="
go test -race -count=1 ./...

echo "=== [4/8] Python time-sync tests ==="
python3 -m unittest discover -s tools/time-sync

echo "=== [5/8] Node schedule & frontend state ITF tests ==="
node --test tests/schedule.test.mjs tests/frontend_state.test.mjs tests/hub_frontend.test.mjs

echo "=== [6/8] Next.js gates (Biome, ESLint, typecheck, arch:check, knip, ds tests) & dual builds ==="
pnpm check
pnpm typecheck
pnpm arch:check
pnpm knip
pnpm test:ds
pnpm build
NEXT_PUBLIC_BASE_PATH=/ClassX pnpm build

echo "=== [7/8] Docker Compose & deploy script validation ==="
POSTGRES_PASSWORD=dummy REDIS_PASSWORD=dummy MONGO_ROOT_PASSWORD=dummy \
  APP_SECRET_KEY=dummy-secret-key-for-config-check-1234 ADMIN_USERNAMES=admin \
  docker compose -f compose.yaml config -q
docker compose -f compose.test.yaml config -q
bash -n tools/deploy-docker.sh tools/deploy-classx.sh

echo "=== [8/8] Live 3-tier Docker integration E2E tests ==="
(
  trap 'docker compose -f compose.test.yaml down -v' EXIT
  docker compose -f compose.test.yaml up -d --wait
  TEST_ENGINE_BIN="${CARGO_TARGET_DIR}/release/socl-engine" \
    go test -race -count=1 -v -tags=integration ./internal/integration/...
)

echo "VERIFY_ALL_OK"
