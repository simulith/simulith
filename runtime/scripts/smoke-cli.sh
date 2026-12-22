#!/usr/bin/env bash
# MVP smoke against a running Simulith (requires AWS CLI v2).
# Usage:
#   cd runtime && ./scripts/smoke-cli.sh
# Env: AWS_ENDPOINT (default http://127.0.0.1:4566), AWS_DEFAULT_REGION (default us-east-1)
set -euo pipefail

# Git Bash on Windows rewrites --name /app/... to a drive path; see quickstart troubleshooting.
if [[ -n "${MSYSTEM:-}" ]]; then
  export MSYS2_ARG_CONV_EXCL="${MSYS2_ARG_CONV_EXCL:-*}"
fi

ENDPOINT="${AWS_ENDPOINT:-http://127.0.0.1:4566}"
REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="$REGION"

echo "==> health"
curl -sf "$ENDPOINT/health" | grep -q '"status":"ok"'

echo "==> SSM (seeded /app/demo/* if simulith seed was run)"
if aws ssm get-parameter --name /app/demo/api-url \
  --endpoint-url "$ENDPOINT" --region "$REGION" >/dev/null 2>&1; then
  VALUE="$(aws ssm get-parameter --name /app/demo/api-url \
    --endpoint-url "$ENDPOINT" --region "$REGION" \
    --query 'Parameter.Value' --output text)"
  test "$VALUE" = "http://localhost:8080"
  BATCH="$(aws ssm get-parameters --names /app/demo/env /app/demo/api-url /app/nope \
    --endpoint-url "$ENDPOINT" --region "$REGION" \
    --query 'length(Parameters)' --output text)"
  test "$BATCH" -eq 2
  INVALID="$(aws ssm get-parameters --names /app/demo/env /app/demo/api-url /app/nope \
    --endpoint-url "$ENDPOINT" --region "$REGION" \
    --query 'length(InvalidParameters)' --output text)"
  test "$INVALID" -eq 1
  COUNT="$(aws ssm get-parameters-by-path --path /app/demo --recursive \
    --endpoint-url "$ENDPOINT" --region "$REGION" \
    --query 'length(Parameters)' --output text)"
  test "$COUNT" -ge 2
  echo "    seeded parameters OK (get-parameters + get-parameters-by-path)"
else
  echo "    no seed — ephemeral put/get"
  aws ssm put-parameter --name "/smoke/cli" --value "cli-smoke" --type String --overwrite \
    --endpoint-url "$ENDPOINT" --region "$REGION" >/dev/null
  VALUE="$(aws ssm get-parameter --name "/smoke/cli" \
    --endpoint-url "$ENDPOINT" --region "$REGION" \
    --query 'Parameter.Value' --output text)"
  test "$VALUE" = "cli-smoke"
fi

echo "==> SSM delete (ephemeral)"
aws ssm put-parameter --name "/smoke/delete-me" --value "gone" --type String --overwrite \
  --endpoint-url "$ENDPOINT" --region "$REGION" >/dev/null
aws ssm delete-parameter --name "/smoke/delete-me" \
  --endpoint-url "$ENDPOINT" --region "$REGION" >/dev/null
if aws ssm get-parameter --name "/smoke/delete-me" \
  --endpoint-url "$ENDPOINT" --region "$REGION" >/dev/null 2>&1; then
  echo "    delete failed: parameter still exists" >&2
  exit 1
fi
echo "    delete OK"

echo "==> DynamoDB (seeded Demo table if present)"
if aws dynamodb describe-table --table-name Demo \
  --endpoint-url "$ENDPOINT" --region "$REGION" >/dev/null 2>&1; then
  aws dynamodb get-item \
    --table-name Demo \
    --key '{"Id":{"S":"1"}}' \
    --endpoint-url "$ENDPOINT" --region "$REGION" \
    --query 'Item.Name.S' --output text | grep -q .
  echo "    Demo table OK (run simulith seed if this failed before)"
else
  echo "    skip Demo (no seed); creating ephemeral table"
  aws dynamodb create-table \
    --table-name SmokeCLI \
    --attribute-definitions AttributeName=Id,AttributeType=S \
    --key-schema AttributeName=Id,KeyType=HASH \
    --billing-mode PAY_PER_REQUEST \
    --endpoint-url "$ENDPOINT" --region "$REGION" >/dev/null
fi

echo "==> SQS (seeded demo-queue if present)"
QUEUE_URL="http://127.0.0.1:4566/000000000000/demo-queue"
if aws sqs get-queue-attributes --queue-url "$QUEUE_URL" \
  --attribute-names QueueArn \
  --endpoint-url "$ENDPOINT" --region "$REGION" >/dev/null 2>&1; then
  aws sqs receive-message --queue-url "$QUEUE_URL" \
    --endpoint-url "$ENDPOINT" --region "$REGION" \
    --query 'Messages[0].Body' --output text | grep -q .
  echo "    demo-queue OK"
else
  echo "    skip demo-queue (run simulith seed for full SQS smoke)"
fi

echo "OK — smoke-cli passed ($ENDPOINT)"
