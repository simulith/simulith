#!/usr/bin/env bash
# Feature smoke: TagResource / UntagResource / ListTagsOfResource (requires running Simulith).
set -euo pipefail

if [[ -n "${MSYSTEM:-}" ]]; then
  export MSYS2_ARG_CONV_EXCL="${MSYS2_ARG_CONV_EXCL:-*}"
fi

ENDPOINT="${AWS_ENDPOINT:-http://127.0.0.1:4566}"
REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="$REGION"

TABLE="ddb-tags-$(date +%s)"

echo "==> create-table $TABLE"
CREATE_OUT="$(aws dynamodb create-table \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$TABLE" \
  --attribute-definitions AttributeName=Id,AttributeType=S \
  --key-schema AttributeName=Id,KeyType=HASH \
  --billing-mode PAY_PER_REQUEST \
  --tags Key=Environment,Value=dev Key=ManagedBy,Value=terraform \
  --output json)"
ARN="$(echo "$CREATE_OUT" | grep -o '"TableArn"[[:space:]]*:[[:space:]]*"[^"]*"' | head -1 | sed 's/.*"\([^"]*\)"$/\1/')"
if [[ -z "$ARN" ]]; then
  echo "missing TableArn in create output" >&2
  exit 1
fi

echo "==> list-tags (after create)"
LIST1="$(aws dynamodb list-tags-of-resource --endpoint-url "$ENDPOINT" --region "$REGION" --resource-arn "$ARN" --output json)"
echo "$LIST1" | grep -q '"Environment"' || { echo "$LIST1"; exit 1; }

echo "==> tag-resource (merge Environment=prod, add Purpose)"
aws dynamodb tag-resource --endpoint-url "$ENDPOINT" --region "$REGION" \
  --resource-arn "$ARN" \
  --tags Key=Environment,Value=prod Key=Purpose,Value=smoke >/dev/null

LIST2="$(aws dynamodb list-tags-of-resource --endpoint-url "$ENDPOINT" --region "$REGION" --resource-arn "$ARN" --output json)"
echo "$LIST2" | grep -q '"Value"[[:space:]]*:[[:space:]]*"prod"' || { echo "$LIST2"; exit 1; }
echo "$LIST2" | grep -q '"Purpose"' || { echo "$LIST2"; exit 1; }

echo "==> untag-resource ManagedBy"
aws dynamodb untag-resource --endpoint-url "$ENDPOINT" --region "$REGION" \
  --resource-arn "$ARN" --tag-keys ManagedBy >/dev/null

LIST3="$(aws dynamodb list-tags-of-resource --endpoint-url "$ENDPOINT" --region "$REGION" --resource-arn "$ARN" --output json)"
echo "$LIST3" | grep -q 'ManagedBy' && { echo "ManagedBy should be removed: $LIST3"; exit 1; }

echo "==> cleanup"
aws dynamodb delete-table --endpoint-url "$ENDPOINT" --region "$REGION" --table-name "$TABLE" >/dev/null

echo "OK — tags-resources smoke passed ($ENDPOINT)"
