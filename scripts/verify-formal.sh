#!/usr/bin/env bash
# Full formal verification pipeline:
# 1) Quint typecheck & unit tests
# 2) Quint Rust simulator (5,000 samples x 25 steps)
# 3) Quint -> TLA+ compile
# 4) Apalache bounded symbolic verification
# 5) TLC exhaustive fairness (WF/SF) liveness + safety checking
# 6) Deterministic seeded ITF trace export for Go/Rust conformance tests
set -euo pipefail
cd "$(dirname "$0")/.."

export QUINT_HOME="${QUINT_HOME:-/mnt/rec/.quint}"
export XDG_CACHE_HOME="${XDG_CACHE_HOME:-/mnt/rec/.cache}"
TLA_JAR="${TLA_JAR:-/home/xrak/.local/share/tla/tla2tools.jar}"
TLC_ROOT="${TLC_ROOT:-/mnt/rec/.tlc-states}"
SPECS=(job_lifecycle executor_ipc round_clock_session auth_tenant backend_races frontend_state reputation_curriculum hub_frontend)

mkdir -p specs/tla specs/itf "$TLC_ROOT/work" "$TLC_ROOT/meta"
trap 'rm -rf -- "$TLC_ROOT"' EXIT

echo "=== [1/6] Quint typecheck & unit tests ==="
for spec in "${SPECS[@]}"; do
  quint typecheck "specs/quint/${spec}.qnt"
  quint test --main "$spec" "specs/quint/${spec}.qnt"
done

echo "=== [2/6] Quint Rust simulation (5000 x 25) ==="
for spec in "${SPECS[@]}"; do
  quint run --backend rust --main "$spec" --max-samples 5000 --max-steps 25 \
    --invariant inv_all_safety "specs/quint/${spec}.qnt"
done

echo "=== [3/6] Quint -> TLA+ compile ==="
for spec in "${SPECS[@]}"; do
  quint compile --target tlaplus --main "$spec" --out "specs/tla/${spec}.tla" "specs/quint/${spec}.qnt"
done

echo "=== [4/6] Apalache bounded symbolic verification ==="
for spec in "${SPECS[@]}"; do
  steps=8
  if [[ "$spec" == "job_lifecycle" ]]; then
    steps=6
  fi
  quint verify --backend apalache --main "$spec" --verbosity=1 \
    --max-steps "$steps" --invariant inv_all_safety "specs/quint/${spec}.qnt"
done

echo "=== [5/6] TLC fairness (WF/SF) liveness + safety ==="
test -f "$TLA_JAR" || { echo "Missing tla2tools.jar at $TLA_JAR" >&2; exit 1; }
cp specs/tla/Apalache.tla specs/tla/Variants.tla specs/tla/*_fair.tla specs/tla/*.cfg "$TLC_ROOT/work/"
for spec in "${SPECS[@]}"; do
  echo "--- TLC [$spec] ---"
  sed 's/:=/=/g' "specs/tla/${spec}.tla" > "$TLC_ROOT/work/${spec}.tla"
  rm -rf "$TLC_ROOT/meta/"*
  (
    cd "$TLC_ROOT/work"
    java -XX:+UseParallelGC -cp "$TLA_JAR" tlc2.TLC -workers auto -deadlock \
      -metadir "$TLC_ROOT/meta" -config "${spec}.cfg" "${spec}_fair.tla"
  )
done

echo "=== [6/6] Seeded ITF trace export ==="
for spec in "${SPECS[@]}"; do
  rm -f "specs/itf/${spec}_"*.itf.json
  quint run --backend rust --main "$spec" --seed=0x20261229 \
    --max-samples 100 --n-traces 15 --max-steps 25 \
    --out-itf "specs/itf/${spec}_{seq}.itf.json" "specs/quint/${spec}.qnt"
done

echo "VERIFY_FORMAL_OK"
