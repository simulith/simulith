# Runtime scripts

## Automated smoke (no AWS CLI)

End-to-end HTTP smoke used in CI and validation prompts:

```bash
cd runtime
go test ./internal/runtime -run TestSmoke_MVP -count=1
```

Covers: `/health`, SSM Put/Get, DynamoDB CreateTable/Put/Get/ListTables/DeleteTable, SQS CreateQueue.

Implementation: `internal/runtime/server_test.go` (`TestSmoke_MVP`).

## CLI smoke (live server + AWS CLI)

Requires Simulith running and [AWS CLI v2](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html).

```bash
cd runtime
go run ./cmd/simulith start   # other terminal
./scripts/smoke-cli.sh
```

Optional seed first (server stopped): `go run ./cmd/simulith seed`

Environment:

| Variable | Default |
| --- | --- |
| `AWS_ENDPOINT` | `http://127.0.0.1:4566` |
| `AWS_DEFAULT_REGION` | `us-east-1` |

## CI parity verify smoke

Same sequence as GitHub Actions job **Parity smoke** (managed server + verify trio):

```bash
cd runtime
go build -o bin/simulith ./cmd/simulith
SIMULITH_BIN=./bin/simulith ARTIFACTS_DIR=artifacts bash ./scripts/ci-verify-smoke.sh
```

`VERIFY_SERVICES` defaults to every service. Set `sqs,ssm` to run that subset, or `none` to exit before startup. The same variable applies to `ci-verify-smoke-docker.sh` (Docker still only executes DynamoDB, SQS, SSM, S3, Lambda, API Gateway, and Secrets Manager).

Both smoke scripts call `replay_recorded_fixtures` after `--skip-aws`. That runs `verify sqs --replay-fixtures testdata/parity-fixtures/sqs` when JSON files are present. The committed files are a sandbox AWS recording (`source: aws`). Refresh them with `bash ./scripts/record-sqs-fixtures.sh` (live AWS, Simulith already running).

Per-service benchmark catalogs follow `BENCHMARK_SERVICES` (`all`, `none`, or `sqs,s3`):

```bash
BENCHMARK_SERVICES=sqs bash ./scripts/ci-per-service-benchmarks.sh
```

CI picks both values from the diff via `node runtime/scripts/ci-affected-services.mjs`. See [compatibility.md](../docs/compatibility.md#continuous-integration-github-actions).

## AWS parity (nightly, real AWS)

Same service catalog as the smoke script, but **without** `--skip-aws` (parity mode). Requires AWS credentials for the sandbox account and `SIMULITH_VERIFY_LAMBDA_ROLE_ARN`. Run it manually against a sandbox account you control; this repository has no scheduled real-AWS workflow.

The script fails the process only when a **gate** service report is dirty. Services with known AWS gaps are **report-only** (still executed; listed in `artifacts/parity-summary.md`). `PARITY_STRICT=true` fails on those as well. `PARITY_PLAN_ONLY=true` prints the catalog and exits. `bash ./scripts/ci-verify-aws-parity.sh --self-test` checks classification without AWS.

```bash
cd runtime
go build -o bin/simulith ./cmd/simulith
export AWS_PROFILE=simulith-sandbox   # or any profile with parity permissions
export SIMULITH_VERIFY_LAMBDA_ROLE_ARN=arn:aws:iam::123456789012:role/simulith-verify-lambda-role
SIMULITH_BIN=./bin/simulith ARTIFACTS_DIR=artifacts bash ./scripts/ci-verify-aws-parity.sh
```

## CI parity verify smoke (Docker Compose)

Same sequence as GitHub Actions job **Parity smoke (Docker)**:

```bash
cd runtime
go build -o bin/simulith ./cmd/simulith
SIMULITH_BIN=./bin/simulith ARTIFACTS_DIR=artifacts bash ./scripts/ci-verify-smoke-docker.sh
```

Optional all-in-one stack: `COMPOSE_MODE=all-in-one bash ./scripts/ci-verify-smoke-docker.sh`

Requires Docker and Docker Compose v2. See [compatibility.md](../docs/compatibility.md#docker-compose-verify).

## Public IaC corpus

Apply and destroy five pinned `terraform-aws-modules` modules against Simulith. The runner writes a throwaway root under `artifacts/iac-corpus/work/` (provider endpoints plus the minimum arguments). It does not edit the upstream module. Catalog: `benchmarks/iac-corpus/catalog.json`. Report: `artifacts/iac-corpus/report.json` (pass/fail per service).

```bash
# Simulith already listening on :4566, started with SIMULITH_SQS_DELETE_GRACE_SECONDS=0.
node scripts/run-iac-corpus.test.mjs
node scripts/run-iac-corpus.mjs
```

Nightly and corpus PRs: `.github/workflows/iac-corpus-nightly.yml`.

## External benchmarks

Clone three pinned open-source repositories and run their integration tests against a Simulith process on port 4566. Catalog and pins: [external-benchmarks.md](../docs/external-benchmarks.md).

**Per-service (5 repos, traceability):** [per-service-external-benchmarks.md](../docs/per-service-external-benchmarks.md) — set `CATALOG_PATH=runtime/benchmarks/per-service/<service>/catalog.json` and run `node runtime/scripts/run-10-benchmarks.mjs`; update `<service>/FINDINGS.md` after each pass.

```bash
node runtime/scripts/run-external-benchmarks.mjs --check
node runtime/scripts/run-external-benchmarks.mjs
```

## Docker Hub overviews

Push `runtime/dockerhub/*/README.md` to Hub repository descriptions (API):

```bash
cd runtime
python3 scripts/sync-dockerhub-overviews.py          # needs DOCKERHUB_USERNAME + DOCKERHUB_TOKEN
python3 scripts/sync-dockerhub-overviews.py --dry-run
```

CI: automatic on `release.yml` publish; manual: `gh workflow run sync-dockerhub-overviews.yml`.
