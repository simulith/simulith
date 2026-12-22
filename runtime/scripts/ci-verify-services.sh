# Shared by ci-verify-smoke.sh and ci-verify-smoke-docker.sh.
# Source this file; do not execute it.
#
# VERIFY_SERVICES:
#   unset or "all" — every host verify command
#   "none"         — skip verify commands
#   "sqs,ssm"      — that subset (names must be in HOST_VERIFY_SERVICES)

HOST_VERIFY_SERVICES=(
  acm
  apigateway
  cloudfront
  cloudwatch
  cloudwatch-alarms
  cloudwatch-dashboards
  cloudwatch-metrics
  cognito
  cost
  dynamodb
  ec2
  eventbridge
  iam
  kms
  lambda
  rds
  route53
  s3
  secretsmanager
  ses
  sns
  sqs
  ssm
  vpc
)

# Image smoke stays on the subset that does not need a Docker sidecar inside the
# runtime container (RDS). Names here are also in HOST_VERIFY_SERVICES.
DOCKER_VERIFY_SERVICES=(
  dynamodb
  sqs
  ssm
  s3
  lambda
  apigateway
  secretsmanager
)

should_verify() {
  local svc="$1"
  local selection="${VERIFY_SERVICES:-all}"
  if [[ "$selection" == "all" ]]; then
    return 0
  fi
  local wanted=",${selection// /},"
  [[ "$wanted" == *",$svc,"* ]]
}

validate_verify_services() {
  local selection="${VERIFY_SERVICES:-all}"
  if [[ "$selection" == "all" || "$selection" == "none" ]]; then
    return 0
  fi
  local known="" svc item any=0
  for svc in "${HOST_VERIFY_SERVICES[@]}"; do
    known+=" $svc "
  done
  local IFS=','
  read -ra items <<< "$selection"
  unset IFS
  for item in "${items[@]}"; do
    item="${item// /}"
    [[ -z "$item" ]] && continue
    any=1
    if [[ "$known" != *" $item "* ]]; then
      echo "Unknown VERIFY_SERVICES entry: $item" >&2
      echo "Known: ${HOST_VERIFY_SERVICES[*]}" >&2
      exit 1
    fi
  done
  if [[ "$any" -eq 0 ]]; then
    echo "VERIFY_SERVICES is empty" >&2
    exit 1
  fi
}

# replay_recorded_fixtures compares SQS to versioned AWS captures when the
# directory has JSON files. No credentials. Absent files skip quietly so CI
# stays green until a P-dev recording is committed.
replay_recorded_fixtures() {
  if ! should_verify sqs; then
    return 0
  fi
  local dir="$ROOT/testdata/parity-fixtures/sqs"
  local found=0 f
  for f in "$dir"/*.json; do
    if [[ -f "$f" ]]; then
      found=1
      break
    fi
  done
  if [[ "$found" -ne 1 ]]; then
    echo "→ skip sqs fixture replay (no recorded fixtures in testdata/parity-fixtures/sqs)"
    return 0
  fi
  echo "→ verify sqs --replay-fixtures"
  run_simulith verify sqs --replay-fixtures "$dir" --endpoint "$SIMULITH_ENDPOINT" \
    --output "$ARTIFACTS_DIR/verify-sqs-replay.json"
}

# Returns 1 when the caller should skip verify commands entirely.
verify_services_selected() {
  local selection="${VERIFY_SERVICES:-all}"
  if [[ "$selection" == "none" ]]; then
    echo "VERIFY_SERVICES=none — skipping verify commands"
    return 1
  fi
  validate_verify_services
  return 0
}
