#!/usr/bin/env bash
# Feature smoke: idempotent CreateQueue (requires running Simulith).
set -euo pipefail

if [[ -n "${MSYSTEM:-}" ]]; then
  export MSYS2_ARG_CONV_EXCL="${MSYS2_ARG_CONV_EXCL:-*}"
fi

ENDPOINT="${AWS_ENDPOINT:-http://127.0.0.1:4566}"
REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="$REGION"

echo "==> create-queue first time"
URL1="$(aws sqs create-queue --queue-name idem-smoke-q \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --query 'QueueUrl' --output text)"
test -n "$URL1"

echo "==> create-queue second time (idempotent)"
URL2="$(aws sqs create-queue --queue-name idem-smoke-q \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --query 'QueueUrl' --output text)"
test "$URL1" = "$URL2"
echo "    same URL OK"

echo "==> create with VisibilityTimeout=60"
URL3="$(aws sqs create-queue --queue-name idem-attr-q \
  --attributes VisibilityTimeout=60 \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --query 'QueueUrl' --output text)"
test -n "$URL3"

echo "==> mismatch VisibilityTimeout=90"
if aws sqs create-queue --queue-name idem-attr-q \
  --attributes VisibilityTimeout=90 \
  --endpoint-url "$ENDPOINT" --region "$REGION" 2>/dev/null; then
  echo "    expected QueueAlreadyExists for mismatched attrs" >&2
  exit 1
fi
echo "    mismatch rejected OK"

echo "==> matching recreate VisibilityTimeout=60"
URL4="$(aws sqs create-queue --queue-name idem-attr-q \
  --attributes VisibilityTimeout=60 \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --query 'QueueUrl' --output text)"
test "$URL3" = "$URL4"
echo "    matching attrs OK"

echo "==> cleanup"
aws sqs delete-queue --queue-url "$URL1" --endpoint-url "$ENDPOINT" --region "$REGION"
aws sqs delete-queue --queue-url "$URL3" --endpoint-url "$ENDPOINT" --region "$REGION"

echo "OK — create-queue idempotent smoke passed ($ENDPOINT)"
