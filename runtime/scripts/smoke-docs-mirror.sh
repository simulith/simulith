#!/usr/bin/env bash
# Smoke-check generated simulith-docs mirror.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
MIRROR="${MIRROR:-$ROOT/dist/simulith-docs-mirror}"

if [[ ! -d "$MIRROR" ]]; then
  echo "Missing mirror directory: $MIRROR" >&2
  echo "Run: bash scripts/build-docs-mirror.sh" >&2
  exit 1
fi

required=(
  README.md
  quickstart.md
  compatibility-matrix.md
  LICENSE
  lambda.md
  eventbridge.md
  cognito.md
  ses.md
  sns.md
  vpc.md
  rds.md
  kms.md
  route53.md
  acm.md
  cloudfront.md
  cloudformation.md
  cloudwatch.md
  cloudwatch-metrics.md
  iam.md
  examples/terraform/README.md
  examples/serverless/README.md
  examples/cloudformation/README.md
  examples/cloudformation/ec2-asg-min/README.md
  examples/aws-cli/lambda/README.md
  examples/aws-cli/secretsmanager/README.md
  examples/aws-cli/dynamodb-sqs/README.md
  examples/aws-cli/s3/README.md
)

for f in "${required[@]}"; do
  if [[ ! -f "$MIRROR/$f" ]]; then
    echo "smoke fail: missing $f" >&2
    exit 1
  fi
done

if command -v rg >/dev/null 2>&1; then
  if rg -i 'cursor/company|cursor/analysis' "$MIRROR" >/dev/null 2>&1; then
    echo "smoke fail: internal maintainer paths in mirror" >&2
    exit 1
  fi
fi

if command -v python3 >/dev/null 2>&1; then
  python3 "$ROOT/scripts/check-docs-mirror-links.py" "$MIRROR"
  python3 "$ROOT/scripts/check-docs-mirror-links.py" "$MIRROR" --forbidden
  python3 "$ROOT/scripts/check-docs-parity-sync.py"
  python3 "$ROOT/scripts/check-tier-a-aggregate.py"
  python3 "$ROOT/scripts/check-verify-depth.py"
  python3 "$ROOT/scripts/check-verify-scenarios.py"
  python3 "$ROOT/scripts/check-docs-service-scope.py"
else
  echo "smoke fail: python3 required for internal link check" >&2
  exit 1
fi

echo "✓ Docs mirror smoke passed ($MIRROR)"
