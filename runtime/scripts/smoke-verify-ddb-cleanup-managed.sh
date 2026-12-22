#!/usr/bin/env bash
# Managed smoke: start → verify dynamodb --skip-aws (×2) → list-tables → stop.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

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
ENDPOINT="${AWS_ENDPOINT:-http://127.0.0.1:4566}"

echo "→ start"
go run ./cmd/simulith start &
SPID=$!
trap 'kill "$SPID" 2>/dev/null || true' EXIT

echo "→ wait health"
for _ in $(seq 1 60); do
  if curl -sf http://127.0.0.1:4566/health >/dev/null 2>&1; then
    break
  fi
  sleep 0.5
done
curl -sf http://127.0.0.1:4566/health | grep -q '"status":"ok"'

echo "→ verify dynamodb --skip-aws (run 1)"
go run ./cmd/simulith verify dynamodb --skip-aws

echo "→ verify dynamodb --skip-aws (run 2)"
go run ./cmd/simulith verify dynamodb --skip-aws

echo "→ list-tables (no simulith-verify-* orphans)"
LIST_OUT="$(aws dynamodb list-tables --endpoint-url "$ENDPOINT" --region "$AWS_DEFAULT_REGION" --output json)"
if echo "$LIST_OUT" | grep -q 'simulith-verify-'; then
  echo "$LIST_OUT"
  exit 1
fi
echo "$LIST_OUT"

echo "OK — verify ddb cleanup smoke passed ($ENDPOINT)"
