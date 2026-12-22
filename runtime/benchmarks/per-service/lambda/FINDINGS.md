# Lambda — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-lambda-lifecycle` | boto3 `74405eee` | CreateFunction, Invoke, DeleteFunction |
| `boto3-lambda-list` | boto3 `74405eee` | ListFunctions |
| `boto3-lambda-get` | boto3 `74405eee` | GetFunction |
| `boto3-lambda-update-code` | boto3 `74405eee` | UpdateFunctionCode + Invoke |
| `serverless-node-lambda-sdk` | serverless/examples `516f3cc1` | SDK v3 Lambda in `aws-node-env-variables` cwd |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-17 | local `:4566` | **5/5 PASS** | No runtime gaps; invoke payload may JSON-decode twice after update |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/lambda/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |