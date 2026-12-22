# CloudFront — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-cf-oac` | boto3 `74405eee` | Origin Access Control CRUD |
| `boto3-cf-cache-policy` | boto3 `74405eee` | Managed cache policies |
| `boto3-cf-distribution` | boto3 `74405eee` | Distribution lifecycle |
| `boto3-cf-list-dist` | boto3 `74405eee` | ListDistributions |
| `serverless-node-cf-sdk` | serverless/examples `516f3cc1` | SDK v3 OAC in `aws-node` |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-18 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/cloudfront/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |