#!/usr/bin/env bash
# CI parity smoke against Simulith in Docker Compose.
# Starts runtime via compose, seeds in-container, runs verify from host CLI against :4566.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$ROOT"

# shellcheck source=ci-verify-services.sh
source "$SCRIPT_DIR/ci-verify-services.sh"
if ! verify_services_selected; then
  echo "OK — no verify commands selected"
  exit 0
fi

SIMULITH="${SIMULITH_BIN:-./bin/simulith}"
ARTIFACTS_DIR="${ARTIFACTS_DIR:-artifacts}"
HEALTH_URL="${SIMULITH_HEALTH_URL:-http://127.0.0.1:4566/health}"
COMPOSE_MODE="${COMPOSE_MODE:-runtime}"

if [[ ! -x "$SIMULITH" ]] && [[ "$SIMULITH" != *"go run"* ]]; then
  echo "Building simulith to $SIMULITH" >&2
  mkdir -p "$(dirname "$SIMULITH")"
  go build -o "$SIMULITH" ./cmd/simulith
fi

run_simulith() {
  if [[ "$SIMULITH" == *"go run"* ]]; then
    # shellcheck disable=SC2086
    go run ./cmd/simulith "$@"
  else
    "$SIMULITH" "$@"
  fi
}

compose_cmd() {
  docker compose "$@"
}

case "$COMPOSE_MODE" in
  runtime)
    COMPOSE_ARGS=(-f docker-compose.yml)
    ;;
  all-in-one)
    COMPOSE_ARGS=(-f docker-compose.all-in-one.yml -f docker-compose.all-in-one.runtime-port.yml)
    ;;
  *)
    echo "Unknown COMPOSE_MODE=$COMPOSE_MODE (use runtime or all-in-one)" >&2
    exit 1
    ;;
esac

export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export SIMULITH_ENDPOINT="${SIMULITH_ENDPOINT:-http://127.0.0.1:4566}"

mkdir -p "$ARTIFACTS_DIR"

cleanup() {
  compose_cmd "${COMPOSE_ARGS[@]}" down -v --remove-orphans 2>/dev/null || true
}
trap cleanup EXIT

if command -v ss >/dev/null 2>&1; then
  if ss -lnt '( sport = :4566 )' 2>/dev/null | grep -q 4566; then
    echo "Port 4566 already in use; stop Simulith first." >&2
    exit 1
  fi
fi

# CI prebuilds this image through buildx so it can read the shared layer cache;
# a plain `compose build` reads no cache and recompiles from zero. Keyed on the
# image being present rather than on a CI flag, so the script behaves the same
# everywhere: build when missing, reuse when already there.
# Restricted to `runtime` mode: all-in-one also builds console, which this check
# says nothing about.
RUNTIME_IMAGE="${SIMULITH_COMPOSE_IMAGE:-simulith-runtime:local}"
if [[ "$COMPOSE_MODE" == "runtime" ]] && docker image inspect "$RUNTIME_IMAGE" >/dev/null 2>&1; then
  echo "→ reusing prebuilt $RUNTIME_IMAGE (skipping docker compose build)"
else
  echo "→ docker compose build (${COMPOSE_MODE})"
  compose_cmd "${COMPOSE_ARGS[@]}" build
fi

echo "→ docker compose seed (one-off container)"
compose_cmd "${COMPOSE_ARGS[@]}" run --rm --no-deps --entrypoint simulith simulith seed

echo "→ docker compose up --wait"
compose_cmd "${COMPOSE_ARGS[@]}" up -d --wait

echo "→ wait health ($HEALTH_URL)"
ready=0
for _ in $(seq 1 90); do
  if curl -sf "$HEALTH_URL" >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 0.5
done
if [[ "$ready" -ne 1 ]]; then
  echo "Simulith did not become healthy within timeout." >&2
  compose_cmd "${COMPOSE_ARGS[@]}" logs simulith >&2 || true
  exit 1
fi
curl -sf "$HEALTH_URL" | grep -q '"status":"ok"'

run_verify() {
  local svc="$1"
  local output="$2"
  shift 2
  if ! should_verify "$svc"; then
    echo "→ skip verify $svc"
    return 0
  fi
  echo "→ verify $svc $*"
  run_simulith verify "$svc" "$@" --output "$ARTIFACTS_DIR/$output"
}

# RDS verify omitted: Postgres sidecar needs docker on the Simulith runtime host; the shipped
# container image does not bundle docker/docker.sock (see Parity smoke job for verify rds).
# RDS seed demo-db is skipped in-container when docker is unavailable (warn only).
echo "Docker verify subset: ${DOCKER_VERIFY_SERVICES[*]} (VERIFY_SERVICES=${VERIFY_SERVICES:-all})"
run_verify dynamodb verify-docker-dynamodb.json --skip-aws --endpoint "$SIMULITH_ENDPOINT"
run_verify sqs verify-docker-sqs.json --skip-aws --endpoint "$SIMULITH_ENDPOINT"
run_verify ssm verify-docker-ssm.json --skip-aws --endpoint "$SIMULITH_ENDPOINT"
run_verify s3 verify-docker-s3.json --skip-aws --endpoint "$SIMULITH_ENDPOINT"
run_verify lambda verify-docker-lambda.json --skip-aws --endpoint "$SIMULITH_ENDPOINT"
run_verify apigateway verify-docker-apigateway.json --skip-aws --endpoint "$SIMULITH_ENDPOINT"
run_verify secretsmanager verify-docker-secretsmanager.json --skip-aws --endpoint "$SIMULITH_ENDPOINT"

replay_recorded_fixtures

echo "OK — Docker parity verify smoke passed; artifacts in $ARTIFACTS_DIR/"
