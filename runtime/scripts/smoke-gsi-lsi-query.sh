#!/usr/bin/env bash
# Feature smoke: GSI / LSI Query (requires running Simulith).
set -euo pipefail

if [[ -n "${MSYSTEM:-}" ]]; then
  export MSYS2_ARG_CONV_EXCL="${MSYS2_ARG_CONV_EXCL:-*}"
fi

ENDPOINT="${AWS_ENDPOINT:-http://127.0.0.1:4566}"
REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="$REGION"

TS="$(date +%s)"
GSI_TABLE="ddb-gsi-${TS}"
LSI_TABLE="ddb-lsi-${TS}"
INDEX_NAME="groupId-cognito_sub-index"
LSI_INDEX="CustomerId-Status-index"

echo "==> create-table with GSI $GSI_TABLE"
aws dynamodb create-table \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$GSI_TABLE" \
  --attribute-definitions \
    AttributeName=cognito_sub,AttributeType=S \
    AttributeName=groupId,AttributeType=S \
  --key-schema AttributeName=cognito_sub,KeyType=HASH \
  --global-secondary-indexes \
    "IndexName=${INDEX_NAME},KeySchema=[{AttributeName=groupId,KeyType=HASH},{AttributeName=cognito_sub,KeyType=RANGE}],Projection={ProjectionType=ALL}" \
  --billing-mode PAY_PER_REQUEST >/dev/null

echo "==> put-item (GSI)"
aws dynamodb put-item --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$GSI_TABLE" \
  --item '{"cognito_sub":{"S":"aaa"},"groupId":{"S":"grp-1"},"email":{"S":"a@example.com"}}' >/dev/null
aws dynamodb put-item --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$GSI_TABLE" \
  --item '{"cognito_sub":{"S":"bbb"},"groupId":{"S":"grp-1"},"email":{"S":"b@example.com"}}' >/dev/null
aws dynamodb put-item --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$GSI_TABLE" \
  --item '{"cognito_sub":{"S":"ccc"},"groupId":{"S":"grp-2"}}' >/dev/null

echo "==> query GSI (expect 2 items for prog-1)"
GSI_OUT="$(aws dynamodb query \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$GSI_TABLE" \
  --index-name "$INDEX_NAME" \
  --key-condition-expression "groupId = :p" \
  --expression-attribute-values '{":p":{"S":"grp-1"}}' \
  --output json)"
echo "$GSI_OUT" | grep -q '"Count": 2' || { echo "$GSI_OUT"; exit 1; }
echo "$GSI_OUT" | grep -q '"aaa"' || { echo "$GSI_OUT"; exit 1; }

echo "==> query unknown index (expect ValidationException)"
if aws dynamodb query \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$GSI_TABLE" \
  --index-name "missing-index" \
  --key-condition-expression "groupId = :p" \
  --expression-attribute-values '{":p":{"S":"grp-1"}}' \
  --output json 2>/dev/null; then
  echo "expected query on missing index to fail" >&2
  exit 1
fi

echo "==> create-table with LSI $LSI_TABLE"
aws dynamodb create-table \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$LSI_TABLE" \
  --attribute-definitions \
    AttributeName=CustomerId,AttributeType=S \
    AttributeName=OrderId,AttributeType=N \
    AttributeName=Status,AttributeType=S \
  --key-schema \
    AttributeName=CustomerId,KeyType=HASH \
    AttributeName=OrderId,KeyType=RANGE \
  --local-secondary-indexes \
    "IndexName=${LSI_INDEX},KeySchema=[{AttributeName=CustomerId,KeyType=HASH},{AttributeName=Status,KeyType=RANGE}],Projection={ProjectionType=ALL}" \
  --billing-mode PAY_PER_REQUEST >/dev/null

echo "==> put-item (LSI)"
aws dynamodb put-item --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$LSI_TABLE" \
  --item '{"CustomerId":{"S":"c1"},"OrderId":{"N":"1"},"Status":{"S":"A"}}' >/dev/null
aws dynamodb put-item --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$LSI_TABLE" \
  --item '{"CustomerId":{"S":"c1"},"OrderId":{"N":"2"},"Status":{"S":"B"}}' >/dev/null
aws dynamodb put-item --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$LSI_TABLE" \
  --item '{"CustomerId":{"S":"c2"},"OrderId":{"N":"1"},"Status":{"S":"A"}}' >/dev/null

echo "==> query LSI (expect 2 items for c1)"
LSI_OUT="$(aws dynamodb query \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$LSI_TABLE" \
  --index-name "$LSI_INDEX" \
  --key-condition-expression "CustomerId = :c" \
  --expression-attribute-values '{":c":{"S":"c1"}}' \
  --output json)"
echo "$LSI_OUT" | grep -q '"Count": 2' || { echo "$LSI_OUT"; exit 1; }

echo "==> cleanup"
aws dynamodb delete-table --endpoint-url "$ENDPOINT" --region "$REGION" --table-name "$GSI_TABLE" >/dev/null
aws dynamodb delete-table --endpoint-url "$ENDPOINT" --region "$REGION" --table-name "$LSI_TABLE" >/dev/null

echo "OK — gsi-lsi-query smoke passed ($ENDPOINT)"
