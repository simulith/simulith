#!/usr/bin/env bash
# Feature smoke: ListTables discovery + pagination (requires running Simulith).
set -euo pipefail

if [[ -n "${MSYSTEM:-}" ]]; then
  export MSYS2_ARG_CONV_EXCL="${MSYS2_ARG_CONV_EXCL:-*}"
fi

ENDPOINT="${AWS_ENDPOINT:-http://127.0.0.1:4566}"
REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="$REGION"

TABLE_A="ddb-list-a-$(date +%s)"
TABLE_B="ddb-list-b-$(date +%s)"

echo "==> create-table $TABLE_A and $TABLE_B"
for T in "$TABLE_A" "$TABLE_B"; do
  aws dynamodb create-table \
    --endpoint-url "$ENDPOINT" --region "$REGION" \
    --table-name "$T" \
    --attribute-definitions AttributeName=Id,AttributeType=S \
    --key-schema AttributeName=Id,KeyType=HASH \
    --billing-mode PAY_PER_REQUEST >/dev/null
done

echo "==> list-tables (expect both names)"
LIST_OUT="$(aws dynamodb list-tables \
  --endpoint-url "$ENDPOINT" --region "$REGION" --output json)"
echo "$LIST_OUT" | grep -q "\"$TABLE_A\"" || { echo "$LIST_OUT"; exit 1; }
echo "$LIST_OUT" | grep -q "\"$TABLE_B\"" || { echo "$LIST_OUT"; exit 1; }

echo "==> list-tables --limit 1 (pagination)"
PAGE1="$(aws dynamodb list-tables \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --limit 1 --output json)"
LAST="$(echo "$PAGE1" | grep -o '"LastEvaluatedTableName": "[^"]*"' | head -1 | sed 's/.*: "\(.*\)"/\1/')"
test -n "$LAST"

PAGE2="$(aws dynamodb list-tables \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --limit 10 --exclusive-start-table-name "$LAST" --output json)"
echo "$PAGE2" | grep -q '"TableNames"' || { echo "$PAGE2"; exit 1; }

echo "==> cleanup"
for T in "$TABLE_A" "$TABLE_B"; do
  aws dynamodb delete-table --endpoint-url "$ENDPOINT" --region "$REGION" --table-name "$T" >/dev/null
done

echo "OK — list-tables smoke passed ($ENDPOINT)"
