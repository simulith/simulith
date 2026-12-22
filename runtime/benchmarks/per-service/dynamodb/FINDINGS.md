# DynamoDB — external benchmark findings

Traceability for [catalog.json](catalog.json) and extra **probes** (tests not in the five pins). Update this file after each benchmark pass.

**Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Catalog pins (5)

| Id | Repository @ SHA (prefix) | Lens |
| --- | --- | --- |
| `pynamodb-connection` | [PynamoDB](https://github.com/pynamodb/PynamoDB) `7b600001` | Python ORM |
| `boto3-dynamodb` | [boto3](https://github.com/boto/boto3) `74405eee` | Official SDK types |
| `dynamodump-backup-restore` | [dynamodump](https://github.com/bchew/dynamodump) `92e0c563` | Backup/restore CLI |
| `serverless-node-dynamodb` | [serverless/examples](https://github.com/serverless/examples) `516f3cc1` | Serverless + SDK v3 |
| `realworld-dynamodb-lambda` | [realworld-dynamodb-lambda](https://github.com/anishkny/realworld-dynamodb-lambda) `27e78166` | App + GSI |

---

## Run history

| Date | Simulith | Endpoint | Catalog result | Notes |
| --- | --- | --- | --- | --- |
| 2026-11-19 | `simulith-dev` (Docker) | `http://127.0.0.1:4566` | **5/5 PASS** | ~78s; full PynamoDB pin; inspector 40× DynamoDB, 4× expected 400 |
| 2026-11-13 | local dev (`master` area) | `http://127.0.0.1:4566` | **5/5 PASS** | ~74s; inspector 30× DynamoDB, 1× expected `DeleteTable` 400 on missing table |

**Re-run command (repo root):**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/dynamodb/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Probes (issue hunting — not in catalog)

Tests kept out of [external-benchmarks.md](../../../docs/external-benchmarks.md) pins until compatibility improves.

### `pynamodb` — `test_connection_integration`

| Field | Value |
| --- | --- |
| **Test** | `tests/integration/base_integration_test.py::test_connection_integration` |
| **Same repo/SHA as pin** | `pynamodb-connection` |
| **Last run** | 2026-11-19 |
| **Result** | **PASS** (promoted to catalog pin) |
| **Symptom** | (historical) `table.get(PROVISIONED_THROUGHPUT)` was `None` after DescribeTable — GSI + LSI table |
| **Likely API** | `dynamodb.DescribeTable` — `Table.ProvisionedThroughput` + GSI throughput on provisioned tables |
| **Backlog** | Closed — billing inference + normalize on describe (regression test) |

**Re-run probe (after `pynamodb-connection` clone exists):**

```powershell
$env:PYNAMODB_INTEGRATION_TEST_DDB_URL="http://127.0.0.1:4566"
$env:AWS_ACCESS_KEY_ID="test"
$env:AWS_SECRET_ACCESS_KEY="test"
$env:AWS_DEFAULT_REGION="us-east-1"
cd runtime/artifacts/external-benchmarks/pynamodb-connection/src
..\venv\Scripts\python.exe -m pytest tests/integration/base_integration_test.py::test_connection_integration --tb=short
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| CreateTable without `BillingMode` but with `ProvisionedThroughput` (PynamoDB/boto3 legacy shape) → DescribeTable missing throughput | **Fixed** | `effectiveBillingMode()` in `table.go` (2026-11-13) |
| PutItem `attribute_not_exists (#attr)` with space before `(` | **Fixed** | `condition.go` normalize (2026-11-13) |
| Query `KeyConditionExpression` PynamoDB `(... AND begins_with (#n, :m))` | **Fixed** | `unwrapExpressionParens` + `normalizeFunctionCallSpacing` in `expression.go` (2026-11-13) |
| DescribeTable `ProvisionedThroughput` (original note) | **Fixed** | Billing inference + `normalizeTableDescriptionForResponse` |
| Full `test_connection_integration` (was pin subset `__describe_as_needed`) | **Promoted** | Catalog pins (2026-11-19) |

Probe promoted; pin is the full integration test in `catalog.json`.

### Probe run log (detailed)

| Date | Step reached | Error |
| --- | --- | --- |
| 2026-11-13 | `update_table` / throughput | `ProvisionedThroughput` None (stale table + billing default) |
| 2026-11-13 | after reset + billing fix | PutItem condition rejected |
| 2026-11-13 | after condition fix | Query: hash key not constrained in KeyConditionExpression |
| 2026-11-13 | after Query parse fix | **PASS** — full `test_connection_integration` |
