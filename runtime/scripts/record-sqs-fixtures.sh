#!/usr/bin/env bash
# Record SQS parity fixtures from a live AWS verify run.
# Requires Simulith running and AWS credentials. Writes one JSON file per
# compared scenario under testdata/parity-fixtures/sqs (or $1).
#
#   export AWS_PROFILE=simulith AWS_REGION=us-east-1
#   simulith start
#   runtime/scripts/record-sqs-fixtures.sh
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$ROOT"

OUT="${1:-$ROOT/testdata/parity-fixtures/sqs}"
echo "→ verify sqs --record-fixtures $OUT"
exec go run ./cmd/simulith verify sqs --record-fixtures "$OUT"
