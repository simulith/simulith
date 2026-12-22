#!/usr/bin/env bash
# CI parity smoke: seed → start → verify …/cognito/ses/eventbridge (--skip-aws) → JSON artifacts.
# Used by GitHub Actions job "Parity smoke" and reproducible locally after `go build -o bin/simulith ./cmd/simulith`.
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
VERIFY_DDB_EXTENDED="${VERIFY_DDB_EXTENDED:-true}"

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

if command -v ss >/dev/null 2>&1; then
  if ss -lnt '( sport = :4566 )' 2>/dev/null | grep -q 4566; then
    echo "Port 4566 already in use; stop Simulith first." >&2
    exit 1
  fi
elif netstat -ano 2>/dev/null | grep -q ':4566.*LISTENING'; then
  echo "Port 4566 already in use; stop Simulith first." >&2
  exit 1
fi

export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export SIMULITH_ENDPOINT="${SIMULITH_ENDPOINT:-http://127.0.0.1:4566}"

mkdir -p "$ARTIFACTS_DIR"

echo "→ seed"
run_simulith seed

echo "→ start"
run_simulith start &
SPID=$!
trap 'kill "$SPID" 2>/dev/null || true; wait "$SPID" 2>/dev/null || true' EXIT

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
  if [[ "$#" -gt 0 ]]; then
    echo "→ verify $svc $*"
  else
    echo "→ verify $svc (Simulith-only)"
  fi
  run_simulith verify "$svc" "$@" --output "$ARTIFACTS_DIR/$output"
}

run_verify dynamodb verify-dynamodb.json --skip-aws
run_verify sqs verify-sqs.json --skip-aws
run_verify ssm verify-ssm.json --skip-aws
run_verify s3 verify-s3.json --skip-aws
run_verify lambda verify-lambda.json --skip-aws
run_verify apigateway verify-apigateway.json --skip-aws
run_verify secretsmanager verify-secretsmanager.json --skip-aws
run_verify cognito verify-cognito.json --skip-aws
run_verify ses verify-ses.json --skip-aws
run_verify sns verify-sns.json --skip-aws
run_verify eventbridge verify-eventbridge.json --skip-aws
run_verify cloudwatch verify-cloudwatch.json --skip-aws
run_verify cloudwatch-metrics verify-cloudwatch-metrics.json --skip-aws
run_verify cloudwatch-alarms verify-cloudwatch-alarms.json --skip-aws
run_verify cloudwatch-dashboards verify-cloudwatch-dashboards.json --skip-aws
run_verify rds verify-rds.json --skip-aws
run_verify vpc verify-vpc.json --skip-aws
run_verify ec2 verify-ec2.json --skip-aws
run_verify iam verify-iam.json --skip-aws
run_verify kms verify-kms.json --skip-aws
run_verify route53 verify-route53.json --skip-aws
run_verify acm verify-acm.json --skip-aws
run_verify cloudfront verify-cloudfront.json --skip-aws

if should_verify dynamodb && [[ "${VERIFY_DDB_EXTENDED}" == "true" ]]; then
  echo "→ verify dynamodb --skip-aws --filter extended (optional)"
  run_simulith verify dynamodb --skip-aws --filter extended \
    --output "$ARTIFACTS_DIR/verify-dynamodb-extended.json"
fi

run_verify cost verify-cost.json

replay_recorded_fixtures

echo "OK — parity verify smoke passed; artifacts in $ARTIFACTS_DIR/"
