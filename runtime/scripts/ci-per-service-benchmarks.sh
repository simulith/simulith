#!/usr/bin/env bash
# Per-service benchmark catalogs for the services in BENCHMARK_SERVICES.
#   all  — every runtime/benchmarks/per-service/*/catalog.json
#   none — exit 0
#   a,b  — those folders; a folder without catalog.json is skipped
# Missing every requested catalog is a failure (typo). A catalog run failure fails the script.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

SELECTION="${BENCHMARK_SERVICES:-none}"
if [[ "$SELECTION" == "none" || -z "$SELECTION" ]]; then
  echo "BENCHMARK_SERVICES=none — skipping per-service benchmarks"
  exit 0
fi

if [[ "$SELECTION" == "all" ]]; then
  SELECTION=""
  for dir in benchmarks/per-service/*; do
    if [[ -f "$dir/catalog.json" ]]; then
      SELECTION+="${dir##*/},"
    fi
  done
  SELECTION="${SELECTION%,}"
  echo "BENCHMARK_SERVICES=all → $SELECTION"
fi

SIMULITH="${SIMULITH_BIN:-./bin/simulith}"
if [[ ! -x "$SIMULITH" ]]; then
  echo "Building simulith to $SIMULITH" >&2
  mkdir -p "$(dirname "$SIMULITH")"
  go build -o "$SIMULITH" ./cmd/simulith
fi

export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export AWS_REGION="${AWS_REGION:-us-east-1}"
export SIMULITH_ENDPOINT="${SIMULITH_ENDPOINT:-http://127.0.0.1:4566}"

"$SIMULITH" start &
SPID=$!
trap 'kill "$SPID" 2>/dev/null || true; wait "$SPID" 2>/dev/null || true' EXIT

echo "→ wait health ($SIMULITH_ENDPOINT/health)"
ready=0
for _ in $(seq 1 90); do
  if curl -sf "$SIMULITH_ENDPOINT/health" >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 0.5
done
if [[ "$ready" -ne 1 ]]; then
  echo "Simulith did not become healthy within timeout." >&2
  exit 1
fi

ran=0
IFS=',' read -ra items <<< "$SELECTION"
for item in "${items[@]}"; do
  item="${item// /}"
  [[ -z "$item" ]] && continue
  catalog="benchmarks/per-service/$item/catalog.json"
  if [[ ! -f "$catalog" ]]; then
    echo "→ no per-service catalog for $item — skip"
    continue
  fi
  echo "→ benchmark $item ($catalog)"
  ran=1
  CATALOG_PATH="$catalog" node scripts/run-10-benchmarks.mjs
done

if [[ "$ran" -eq 0 ]]; then
  echo "No per-service catalogs matched BENCHMARK_SERVICES=${BENCHMARK_SERVICES:-none}" >&2
  exit 1
fi

echo "OK — per-service benchmarks passed"
