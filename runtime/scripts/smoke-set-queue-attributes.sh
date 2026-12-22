#!/usr/bin/env bash
# Feature smoke: SetQueueAttributes + RedrivePolicy round-trip (requires running Simulith).
set -euo pipefail

if [[ -n "${MSYSTEM:-}" ]]; then
  export MSYS2_ARG_CONV_EXCL="${MSYS2_ARG_CONV_EXCL:-*}"
fi

ENDPOINT="${AWS_ENDPOINT:-http://127.0.0.1:4566}"
REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="$REGION"

echo "==> create ephemeral queue"
QUEUE_URL="$(aws sqs create-queue --queue-name attr-smoke-test \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --query 'QueueUrl' --output text)"
test -n "$QUEUE_URL"

echo "==> set VisibilityTimeout=90"
aws sqs set-queue-attributes --queue-url "$QUEUE_URL" \
  --attributes VisibilityTimeout=90 \
  --endpoint-url "$ENDPOINT" --region "$REGION"

VT="$(aws sqs get-queue-attributes --queue-url "$QUEUE_URL" \
  --attribute-names VisibilityTimeout \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --query 'Attributes.VisibilityTimeout' --output text)"
test "$VT" = "90"
echo "    VisibilityTimeout OK"

echo "==> set RedrivePolicy"
aws sqs set-queue-attributes --queue-url "$QUEUE_URL" \
  --attributes '{ "RedrivePolicy": "{\"deadLetterTargetArn\":\"arn:aws:sqs:us-east-1:000000000000:my-dlq\",\"maxReceiveCount\":5}" }' \
  --endpoint-url "$ENDPOINT" --region "$REGION"

RP="$(aws sqs get-queue-attributes --queue-url "$QUEUE_URL" \
  --attribute-names RedrivePolicy \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --query 'Attributes.RedrivePolicy' --output text)"
echo "$RP" | grep -q 'deadLetterTargetArn'
echo "$RP" | grep -q 'maxReceiveCount'
echo "    RedrivePolicy round-trip OK"

echo "==> QueueDoesNotExist on missing queue"
if aws sqs set-queue-attributes \
  --queue-url "http://127.0.0.1:4566/000000000000/missing-attr-smoke" \
  --attributes VisibilityTimeout=30 \
  --endpoint-url "$ENDPOINT" --region "$REGION" 2>/dev/null; then
  echo "    expected failure for missing queue" >&2
  exit 1
fi
echo "    QueueDoesNotExist OK"

echo "==> cleanup"
aws sqs delete-queue --queue-url "$QUEUE_URL" \
  --endpoint-url "$ENDPOINT" --region "$REGION"

echo "OK — set-queue-attributes smoke passed ($ENDPOINT)"
