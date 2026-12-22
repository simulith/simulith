#!/usr/bin/env bash
# Feature smoke: SendMessageBatch + DeleteMessageBatch (requires running Simulith).
set -euo pipefail

if [[ -n "${MSYSTEM:-}" ]]; then
  export MSYS2_ARG_CONV_EXCL="${MSYS2_ARG_CONV_EXCL:-*}"
fi

ENDPOINT="${AWS_ENDPOINT:-http://127.0.0.1:4566}"
REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="$REGION"

echo "==> create queue"
QUEUE_URL="$(aws sqs create-queue --queue-name batch-smoke-q \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --query 'QueueUrl' --output text)"
test -n "$QUEUE_URL"

echo "==> send-message-batch (2 ok + 1 bad body)"
SEND_OUT="$(aws sqs send-message-batch \
  --queue-url "$QUEUE_URL" \
  --entries Id=ok1,MessageBody=alpha Id=ok2,MessageBody=beta Id=bad,MessageBody= \
  --endpoint-url "$ENDPOINT" --region "$REGION" --output json)"
echo "$SEND_OUT" | grep -q '"Id": "ok1"' || { echo "$SEND_OUT"; exit 1; }
echo "$SEND_OUT" | grep -q '"Id": "bad"' || { echo "$SEND_OUT"; exit 1; }
echo "    partial send OK"

echo "==> receive two messages"
RECEIPT1="$(aws sqs receive-message --queue-url "$QUEUE_URL" \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --query 'Messages[0].ReceiptHandle' --output text)"
RECEIPT2="$(aws sqs receive-message --queue-url "$QUEUE_URL" \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --query 'Messages[0].ReceiptHandle' --output text)"
test -n "$RECEIPT1" && test -n "$RECEIPT2"

echo "==> delete-message-batch (valid + invalid handle)"
DEL_OUT="$(aws sqs delete-message-batch \
  --queue-url "$QUEUE_URL" \
  --entries Id=good,ReceiptHandle="$RECEIPT1" Id=invalid,ReceiptHandle=not-a-handle \
  --endpoint-url "$ENDPOINT" --region "$REGION" --output json)"
echo "$DEL_OUT" | grep -q 'ReceiptHandleIsInvalid' || { echo "$DEL_OUT"; exit 1; }
echo "    partial delete OK"

aws sqs delete-message --queue-url "$QUEUE_URL" --receipt-handle "$RECEIPT2" \
  --endpoint-url "$ENDPOINT" --region "$REGION"

echo "==> cleanup"
aws sqs delete-queue --queue-url "$QUEUE_URL" --endpoint-url "$ENDPOINT" --region "$REGION"

echo "OK — send/delete message batch smoke passed ($ENDPOINT)"
