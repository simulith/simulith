# RDS — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-rds-subnet-group` | boto3 `74405eee` | DB subnet group CRUD |
| `boto3-rds-param-group` | boto3 `74405eee` | Parameter group + DescribeDBParameters |
| `boto3-rds-proxy` | boto3 `74405eee` | DB proxy create/describe/delete |
| `boto3-rds-instance` | boto3 `74405eee` | Postgres instance lifecycle (Docker sidecar) |
| `serverless-node-rds-sdk` | serverless/examples `516f3cc1` | SDK v3 subnet group in `aws-node` |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-18 | local `:4566` | **5/5 PASS** | Instance pin needs Docker for sidecar |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/rds/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |