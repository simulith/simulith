#!/usr/bin/env bash
# Feature smoke: ReceiveMessage long polling (requires running Simulith).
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
QUEUE_URL="$(aws sqs create-queue --queue-name long-poll-smoke \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --query 'QueueUrl' --output text)"
test -n "$QUEUE_URL"

echo "==> long poll empty queue (wait-time-seconds 2)"
START_EPOCH="$(date +%s)"
OUT="$(aws sqs receive-message --queue-url "$QUEUE_URL" \
  --wait-time-seconds 2 \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --output json)"
END_EPOCH="$(date +%s)"
ELAPSED=$((END_EPOCH - START_EPOCH))
if [[ -n "$(echo "$OUT" | tr -d '[:space:]')" && "$OUT" != "{}" && "$OUT" != "null" ]]; then
  if echo "$OUT" | grep -q '"Body"'; then
    echo "    unexpected message on empty long poll: $OUT" >&2
    exit 1
  fi
fi
if [[ "$ELAPSED" -lt 1 ]]; then
  echo "    expected ~2s wait, elapsed=${ELAPSED}s" >&2
  exit 1
fi
echo "    empty long poll OK (elapsed=${ELAPSED}s)"

echo "==> send + long poll receive"
aws sqs send-message --queue-url "$QUEUE_URL" \
  --message-body "long-poll-cli" \
  --endpoint-url "$ENDPOINT" --region "$REGION" >/dev/null
BODY="$(aws sqs receive-message --queue-url "$QUEUE_URL" \
  --wait-time-seconds 5 \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --query 'Messages[0].Body' --output text)"
test "$BODY" = "long-poll-cli"
echo "    message received OK"

echo "==> queue default ReceiveMessageWaitTimeSeconds"
aws sqs set-queue-attributes --queue-url "$QUEUE_URL" \
  --attributes ReceiveMessageWaitTimeSeconds=2 \
  --endpoint-url "$ENDPOINT" --region "$REGION"
START_EPOCH="$(date +%s)"
aws sqs receive-message --queue-url "$QUEUE_URL" \
  --endpoint-url "$ENDPOINT" --region "$REGION" >/dev/null || true
END_EPOCH="$(date +%s)"
ELAPSED=$((END_EPOCH - START_EPOCH))
if [[ "$ELAPSED" -lt 1 ]]; then
  echo "    expected queue default wait, elapsed=${ELAPSED}s" >&2
  exit 1
fi
echo "    queue default wait OK (elapsed=${ELAPSED}s)"

echo "==> explicit short poll (wait-time-seconds 0)"
START_EPOCH="$(date +%s)"
aws sqs receive-message --queue-url "$QUEUE_URL" \
  --wait-time-seconds 0 \
  --endpoint-url "$ENDPOINT" --region "$REGION" >/dev/null || true
END_EPOCH="$(date +%s)"
ELAPSED=$((END_EPOCH - START_EPOCH))
if [[ "$ELAPSED" -gt 2 ]]; then
  echo "    expected immediate short poll, elapsed=${ELAPSED}s" >&2
  exit 1
fi
echo "    short poll OK (elapsed=${ELAPSED}s)"

echo "==> cleanup"
aws sqs delete-queue --queue-url "$QUEUE_URL" \
  --endpoint-url "$ENDPOINT" --region "$REGION"

echo "OK — long-polling smoke passed ($ENDPOINT)"
