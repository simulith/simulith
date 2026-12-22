#!/usr/bin/env bash
# Feature smoke: DeleteTable cascade (requires running Simulith).
set -euo pipefail

if [[ -n "${MSYSTEM:-}" ]]; then
  export MSYS2_ARG_CONV_EXCL="${MSYS2_ARG_CONV_EXCL:-*}"
fi

ENDPOINT="${AWS_ENDPOINT:-http://127.0.0.1:4566}"
REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="$REGION"

TABLE="ddb-del-smoke-$(date +%s)"

echo "==> create-table $TABLE"
aws dynamodb create-table \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$TABLE" \
  --attribute-definitions AttributeName=Id,AttributeType=S \
  --key-schema AttributeName=Id,KeyType=HASH \
  --billing-mode PAY_PER_REQUEST >/dev/null

echo "==> put-item (2 rows)"
aws dynamodb put-item \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$TABLE" \
  --item '{"Id":{"S":"1"},"Val":{"S":"a"}}'
aws dynamodb put-item \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$TABLE" \
  --item '{"Id":{"S":"2"},"Val":{"S":"b"}}'

echo "==> delete-table"
DEL_OUT="$(aws dynamodb delete-table \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$TABLE" --output json)"
echo "$DEL_OUT" | grep -q '"TableName": "'"$TABLE"'"' || { echo "$DEL_OUT"; exit 1; }

echo "==> describe-table (expect not found)"
set +e
DESC_ERR="$(aws dynamodb describe-table \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$TABLE" 2>&1)"
set -e
echo "$DESC_ERR" | grep -qi 'ResourceNotFoundException' || { echo "$DESC_ERR"; exit 1; }

echo "OK — delete-table smoke passed ($ENDPOINT)"
