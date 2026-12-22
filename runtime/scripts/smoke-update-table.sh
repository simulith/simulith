#!/usr/bin/env bash
# Feature smoke: UpdateTable (requires running Simulith).
set -euo pipefail

if [[ -n "${MSYSTEM:-}" ]]; then
  export MSYS2_ARG_CONV_EXCL="${MSYS2_ARG_CONV_EXCL:-*}"
fi

ENDPOINT="${AWS_ENDPOINT:-http://127.0.0.1:4566}"
REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="$REGION"

TABLE="ddb-update-$(date +%s)"

ddb_update() {
  curl -sf -X POST "$ENDPOINT/" \
    -H "Content-Type: application/x-amz-json-1.0" \
    -H "X-Amz-Target: DynamoDB_20120810.UpdateTable" \
    -d "$1"
}

ddb_describe() {
  curl -sf -X POST "$ENDPOINT/" \
    -H "Content-Type: application/x-amz-json-1.0" \
    -H "X-Amz-Target: DynamoDB_20120810.DescribeTable" \
    -d "{\"TableName\":\"$TABLE\"}"
}

echo "==> create-table $TABLE"
aws dynamodb create-table \
  --endpoint-url "$ENDPOINT" --region "$REGION" \
  --table-name "$TABLE" \
  --attribute-definitions AttributeName=Id,AttributeType=S \
  --key-schema AttributeName=Id,KeyType=HASH \
  --billing-mode PAY_PER_REQUEST >/dev/null

echo "==> update-table deletion protection (HTTP JSON — CLI may not send DeletionProtectionEnabled)"
ddb_update "{\"TableName\":\"$TABLE\",\"DeletionProtectionEnabled\":true}" >/dev/null

DESC="$(ddb_describe)"
echo "$DESC" | grep -q '"DeletionProtectionEnabled":true' || { echo "$DESC"; exit 1; }

echo "==> delete-table blocked by deletion protection"
if aws dynamodb delete-table --endpoint-url "$ENDPOINT" --region "$REGION" --table-name "$TABLE" 2>/dev/null; then
  echo "expected delete to fail" >&2
  exit 1
fi

echo "==> disable deletion protection and add GSI"
ddb_update "{
  \"TableName\":\"$TABLE\",
  \"DeletionProtectionEnabled\":false,
  \"AttributeDefinitions\":[
    {\"AttributeName\":\"Id\",\"AttributeType\":\"S\"},
    {\"AttributeName\":\"GsiHash\",\"AttributeType\":\"S\"}
  ],
  \"GlobalSecondaryIndexUpdates\":[{
    \"Create\":{
      \"IndexName\":\"GsiHash-index\",
      \"KeySchema\":[{\"AttributeName\":\"GsiHash\",\"KeyType\":\"HASH\"}],
      \"Projection\":{\"ProjectionType\":\"ALL\"}
    }
  }]
}" >/dev/null

DESC2="$(ddb_describe)"
echo "$DESC2" | grep -q 'GsiHash-index' || { echo "$DESC2"; exit 1; }

echo "==> cleanup"
aws dynamodb delete-table --endpoint-url "$ENDPOINT" --region "$REGION" --table-name "$TABLE" >/dev/null

echo "OK — update-table smoke passed ($ENDPOINT)"
