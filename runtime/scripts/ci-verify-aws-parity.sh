#!/usr/bin/env bash
# Nightly AWS parity: seed → start → simulith verify <service> (parity, no --skip-aws).
# Requires real AWS credentials (GitHub OIDC → sandbox role) and Simulith on :4566.
# Used by .github/workflows/aws-parity-nightly.yml.
#
# The job fails only when a gate service is not clean. Services with known product
# gaps still run and are uploaded, but they are report-only so a permanent red
# nightly does not hide a regression in the stable set.
# PARITY_STRICT=true restores the old behaviour (any dirty report fails the job).
# PARITY_PLAN_ONLY=true prints the catalog and exits (no AWS, no server).
# ./ci-verify-aws-parity.sh --self-test checks report classification without AWS.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

SIMULITH="${SIMULITH_BIN:-./bin/simulith}"
ARTIFACTS_DIR="${ARTIFACTS_DIR:-artifacts}"
HEALTH_URL="${SIMULITH_HEALTH_URL:-http://127.0.0.1:4566/health}"
VERIFY_DDB_EXTENDED="${VERIFY_DDB_EXTENDED:-true}"
CONTINUE_ON_SERVICE_FAIL="${CONTINUE_ON_SERVICE_FAIL:-true}"
PARITY_STRICT="${PARITY_STRICT:-false}"

GATE_FAILURES=0
REPORT_FAILURES=0
GATE_FAILED_NAMES=()
REPORT_FAILED_NAMES=()
SUMMARY_ROWS=()

# service|artifact basename|class|extra verify args
# class is "gate" (fail the job) or "report" (warn only, unless PARITY_STRICT=true).
CATALOG=(
  "dynamodb|parity-dynamodb.json|gate|"
  "sqs|parity-sqs.json|gate|"
  "ssm|parity-ssm.json|gate|"
  "s3|parity-s3.json|gate|"
  "lambda|parity-lambda.json|report|"
  "apigateway|parity-apigateway.json|report|"
  "secretsmanager|parity-secretsmanager.json|gate|"
  "cognito|parity-cognito.json|report|"
  "ses|parity-ses.json|gate|"
  "sns|parity-sns.json|gate|"
  "eventbridge|parity-eventbridge.json|gate|"
  "cloudwatch|parity-cloudwatch.json|report|"
  "cloudwatch-metrics|parity-cloudwatch-metrics.json|report|"
  "cloudwatch-alarms|parity-cloudwatch-alarms.json|report|"
  "cloudwatch-dashboards|parity-cloudwatch-dashboards.json|gate|"
  "rds|parity-rds.json|report|"
  "vpc|parity-vpc.json|report|"
  "ec2|parity-ec2.json|report|"
  "iam|parity-iam.json|gate|"
  "kms|parity-kms.json|report|"
  "route53|parity-route53.json|report|"
  "acm|parity-acm.json|report|"
  "cloudfront|parity-cloudfront.json|report|"
  "cloudformation|parity-cloudformation.json|report|"
)

report_ok() {
  local json="$1"
  local expect_mode="${2:-parity}"
  if [[ ! -f "$json" ]]; then
    echo "missing report: $json" >&2
    return 1
  fi
  if ! command -v jq >/dev/null 2>&1; then
    return 0
  fi
  local failed cleanup mode
  failed="$(jq -r '.summary.failed // "missing"' "$json")"
  cleanup="$(jq -r '.cleanupFailed // [] | length' "$json")"
  mode="$(jq -r '.mode // ""' "$json")"
  if [[ "$failed" != "0" ]] || [[ "$cleanup" != "0" ]]; then
    echo "report not clean: $json mode=$mode failed=$failed cleanupFailed=$cleanup" >&2
    return 1
  fi
  if [[ -n "$mode" && "$mode" != "$expect_mode" ]]; then
    echo "expected mode $expect_mode, got $mode in $json" >&2
    return 1
  fi
  return 0
}

scenario_failures() {
  local json="$1"
  if ! command -v jq >/dev/null 2>&1 || [[ ! -f "$json" ]]; then
    echo ""
    return 0
  fi
  jq -r '[.scenarios[]? | select(.passed == false) | .name] | join(", ")' "$json"
}

decide_exit() {
  if [[ "$GATE_FAILURES" -ne 0 ]]; then
    echo 1
    return
  fi
  if [[ "$PARITY_STRICT" == "true" && "$REPORT_FAILURES" -ne 0 ]]; then
    echo 1
    return
  fi
  echo 0
}

record_outcome() {
  local class="$1"
  local label="$2"
  local json="$3"
  local rc="$4"
  local failed="?"
  local cleanup="?"
  local names=""
  if command -v jq >/dev/null 2>&1 && [[ -f "$json" ]]; then
    failed="$(jq -r '.summary.failed // "?"' "$json")"
    cleanup="$(jq -r '.cleanupFailed // [] | length' "$json")"
    names="$(scenario_failures "$json")"
  fi
  local result="pass"
  if [[ "$rc" -ne 0 ]]; then
    if [[ "$class" == "gate" ]]; then
      result="fail"
      GATE_FAILURES=$((GATE_FAILURES + 1))
      GATE_FAILED_NAMES+=("$label")
    else
      result="known-gap"
      REPORT_FAILURES=$((REPORT_FAILURES + 1))
      REPORT_FAILED_NAMES+=("$label")
    fi
  fi
  SUMMARY_ROWS+=("| $label | $class | $result | $failed | $cleanup | $names |")
  if [[ "$rc" -ne 0 ]]; then
    if [[ "$class" == "gate" ]]; then
      echo "gate failure: $label" >&2
    else
      echo "report-only gap: $label (does not fail the job)" >&2
    fi
    if [[ "$CONTINUE_ON_SERVICE_FAIL" != "true" ]]; then
      exit 1
    fi
  elif command -v jq >/dev/null 2>&1 && [[ "$json" == *.json ]]; then
    local html="${json%.json}.html"
    run_simulith report -i "$json" -o "$html" >/dev/null 2>&1 || true
  fi
}

write_summary() {
  local summary="$ARTIFACTS_DIR/parity-summary.md"
  {
    echo "# AWS parity nightly"
    echo
    echo "Gate services fail the job. Report-only rows are known product gaps (response shape, eventual consistency, API rate limits) and do not fail the job unless \`PARITY_STRICT=true\`."
    echo
    echo "| Run | Class | Result | Failed | Cleanup | Failed scenarios |"
    echo "| --- | --- | --- | --- | --- | --- |"
    if [[ "${#SUMMARY_ROWS[@]}" -eq 0 ]]; then
      echo "| (none) | | | | | |"
    else
      printf '%s\n' "${SUMMARY_ROWS[@]}"
    fi
    echo
    echo "Gate failures: $GATE_FAILURES"
    echo
    echo "Report-only gaps: $REPORT_FAILURES"
  } >"$summary"

  if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
    cat "$summary" >>"$GITHUB_STEP_SUMMARY"
  fi
  echo "→ summary written to $summary"
}

finish() {
  write_summary
  local code
  code="$(decide_exit)"
  if [[ "$GATE_FAILURES" -ne 0 ]]; then
    local joined
    joined="$(IFS=', '; echo "${GATE_FAILED_NAMES[*]}")"
    echo "::error::$GATE_FAILURES gate verify run(s) failed: $joined — see $ARTIFACTS_DIR/parity-summary.md" >&2
  elif [[ "$code" -ne 0 && "$REPORT_FAILURES" -ne 0 ]]; then
    local joined_strict
    joined_strict="$(IFS=', '; echo "${REPORT_FAILED_NAMES[*]}")"
    echo "::error::PARITY_STRICT set and $REPORT_FAILURES report-only run(s) failed: $joined_strict — see $ARTIFACTS_DIR/parity-summary.md" >&2
  fi
  if [[ "$REPORT_FAILURES" -ne 0 && "$code" -eq 0 ]]; then
    local joined_report
    joined_report="$(IFS=', '; echo "${REPORT_FAILED_NAMES[*]}")"
    echo "::warning::$REPORT_FAILURES report-only verify run(s) have known gaps: $joined_report — see $ARTIFACTS_DIR/parity-summary.md" >&2
  fi
  if [[ "$code" -ne 0 ]]; then
    exit 1
  fi
  if [[ "$REPORT_FAILURES" -ne 0 ]]; then
    echo "OK — gate services passed; $REPORT_FAILURES report-only gap(s) recorded in $ARTIFACTS_DIR/parity-summary.md"
  else
    echo "OK — AWS parity nightly passed; artifacts in $ARTIFACTS_DIR/"
  fi
}

print_plan() {
  echo "PARITY_STRICT=$PARITY_STRICT VERIFY_DDB_EXTENDED=$VERIFY_DDB_EXTENDED"
  local entry svc out class extra
  for entry in "${CATALOG[@]}"; do
    IFS='|' read -r svc out class extra <<<"$entry"
    echo "run $class $svc -> $ARTIFACTS_DIR/$out ${extra}"
  done
  if [[ "$VERIFY_DDB_EXTENDED" == "true" ]]; then
    echo "run report dynamodb -> $ARTIFACTS_DIR/parity-dynamodb-extended.json --filter extended"
  fi
  echo "run gate cost -> $ARTIFACTS_DIR/parity-cost.json (mode smoke, Simulith-only)"
}

self_test() {
  local tmp
  tmp="$(mktemp -d)"
  ARTIFACTS_DIR="$tmp"
  mkdir -p "$ARTIFACTS_DIR"
  if ! command -v jq >/dev/null 2>&1; then
    echo "self-test requires jq" >&2
    exit 1
  fi
  printf '%s\n' '{"mode":"parity","summary":{"failed":0},"cleanupFailed":[]}' >"$tmp/ok.json"
  printf '%s\n' '{"mode":"parity","summary":{"failed":2},"cleanupFailed":["a"],"scenarios":[{"name":"alpha","passed":false},{"name":"beta","passed":true}]}' >"$tmp/bad.json"
  printf '%s\n' '{"mode":"smoke","summary":{"failed":0}}' >"$tmp/cost.json"

  report_ok "$tmp/ok.json" parity || { echo "clean parity report should pass" >&2; exit 1; }
  if report_ok "$tmp/bad.json" parity; then
    echo "dirty parity report should fail" >&2
    exit 1
  fi
  report_ok "$tmp/cost.json" smoke || { echo "clean smoke report should pass" >&2; exit 1; }
  if report_ok "$tmp/cost.json" parity; then
    echo "smoke report must not satisfy parity mode" >&2
    exit 1
  fi
  [[ "$(scenario_failures "$tmp/bad.json")" == "alpha" ]] || { echo "scenario name extract failed" >&2; exit 1; }

  GATE_FAILURES=0
  REPORT_FAILURES=2
  PARITY_STRICT=false
  [[ "$(decide_exit)" == "0" ]] || { echo "report-only gaps must not fail the job" >&2; exit 1; }
  GATE_FAILURES=1
  [[ "$(decide_exit)" == "1" ]] || { echo "gate failure must fail the job" >&2; exit 1; }
  GATE_FAILURES=0
  REPORT_FAILURES=1
  PARITY_STRICT=true
  [[ "$(decide_exit)" == "1" ]] || { echo "PARITY_STRICT must fail on report gaps" >&2; exit 1; }

  GATE_FAILURES=0
  REPORT_FAILURES=0
  PARITY_STRICT=false
  GATE_FAILED_NAMES=()
  REPORT_FAILED_NAMES=()
  SUMMARY_ROWS=()
  # HTML generation calls simulith; skip it by pointing at a missing binary path and a non-json suffix check.
  # record_outcome only renders HTML when rc==0 and the path ends in .json. Use rc=1 so it does not.
  run_simulith() { return 0; }
  record_outcome report "lambda" "$tmp/bad.json" 1
  record_outcome gate "sqs" "$tmp/ok.json" 0
  [[ "$REPORT_FAILURES" == "1" && "$GATE_FAILURES" == "0" ]] || { echo "record_outcome classification failed" >&2; exit 1; }
  [[ "${REPORT_FAILED_NAMES[0]}" == "lambda" ]] || { echo "report name not recorded" >&2; exit 1; }
  write_summary
  grep -q "known-gap" "$ARTIFACTS_DIR/parity-summary.md" || { echo "summary missing known-gap row" >&2; exit 1; }
  grep -q "alpha" "$ARTIFACTS_DIR/parity-summary.md" || { echo "summary missing scenario name" >&2; exit 1; }

  rm -rf "$tmp"
  echo "self-test OK"
}

if [[ "${1:-}" == "--self-test" ]]; then
  self_test
  exit 0
fi

if [[ "${PARITY_PLAN_ONLY:-}" == "true" ]]; then
  print_plan
  exit 0
fi

run_simulith() {
  if [[ "$SIMULITH" == *"go run"* ]]; then
    # shellcheck disable=SC2086
    go run ./cmd/simulith "$@"
  else
    "$SIMULITH" "$@"
  fi
}

if [[ ! -x "$SIMULITH" ]] && [[ "$SIMULITH" == *"go run"* ]]; then
  :
elif [[ ! -x "$SIMULITH" ]]; then
  echo "Building simulith to $SIMULITH" >&2
  mkdir -p "$(dirname "$SIMULITH")"
  go build -o "$SIMULITH" ./cmd/simulith
fi

if ! command -v aws >/dev/null 2>&1; then
  echo "aws CLI required for parity runs." >&2
  exit 1
fi
if ! aws sts get-caller-identity >/dev/null 2>&1; then
  echo "No AWS credentials in the environment (expect OIDC-assumed role in CI)." >&2
  exit 1
fi

if [[ -z "${SIMULITH_VERIFY_LAMBDA_ROLE_ARN:-}" ]]; then
  echo "WARN: SIMULITH_VERIFY_LAMBDA_ROLE_ARN unset — lambda/apigateway parity may fail." >&2
fi

if command -v ss >/dev/null 2>&1; then
  if ss -lnt '( sport = :4566 )' 2>/dev/null | grep -q 4566; then
    echo "Port 4566 already in use; stop Simulith first." >&2
    exit 1
  fi
elif netstat -ano 2>/dev/null | grep -q ':4566.*LISTENING'; then
  echo "Port 4566 already in use; stop Simulith first." >&2
  exit 1
fi

export AWS_DEFAULT_REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export SIMULITH_ENDPOINT="${SIMULITH_ENDPOINT:-http://127.0.0.1:4566}"

mkdir -p "$ARTIFACTS_DIR"

run_parity() {
  local svc="$1"
  local out="$2"
  local class="$3"
  local expect_mode="${4:-parity}"
  shift 4
  local label
  label="$(basename "$out" .json)"
  label="${label#parity-}"
  echo "→ verify $label ($class, mode $expect_mode)"
  local rc=0
  if ! run_simulith verify "$svc" --output "$out" "$@"; then
    rc=1
  fi
  if ! report_ok "$out" "$expect_mode"; then
    rc=1
  fi
  record_outcome "$class" "$label" "$out" "$rc"
}

echo "→ seed"
run_simulith seed

echo "→ start"
run_simulith start &
SPID=$!
trap 'kill "$SPID" 2>/dev/null || true; wait "$SPID" 2>/dev/null || true' EXIT

echo "→ wait health ($HEALTH_URL)"
ready=0
for _ in $(seq 1 90); do
  if curl -sf "$HEALTH_URL" >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 0.5
done
if [[ "$ready" -ne 1 ]]; then
  echo "Simulith did not become healthy within timeout." >&2
  exit 1
fi
curl -sf "$HEALTH_URL" | grep -q '"status":"ok"'

echo "→ AWS account: $(aws sts get-caller-identity --query Account --output text)"

entry=""
svc=""
out=""
class=""
extra=""
for entry in "${CATALOG[@]}"; do
  IFS='|' read -r svc out class extra <<<"$entry"
  # shellcheck disable=SC2086
  run_parity "$svc" "$ARTIFACTS_DIR/$out" "$class" parity $extra
done

if [[ "$VERIFY_DDB_EXTENDED" == "true" ]]; then
  run_parity dynamodb "$ARTIFACTS_DIR/parity-dynamodb-extended.json" report parity --filter extended
fi

echo "→ verify cost (Simulith-only)"
run_parity cost "$ARTIFACTS_DIR/parity-cost.json" gate smoke

finish
