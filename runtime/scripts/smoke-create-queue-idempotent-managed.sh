#!/usr/bin/env bash
# Managed feature smoke: seed → start → idempotent CreateQueue CLI → stop.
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

echo "→ seed"
go run ./cmd/simulith seed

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

echo "→ feature smoke"
./scripts/smoke-create-queue-idempotent.sh

echo "→ stop server (PID $SPID)"
