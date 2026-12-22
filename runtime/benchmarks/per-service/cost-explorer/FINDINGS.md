# Cost Explorer — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-ce-group-service` | boto3 `74405eee` | GetCostAndUsage × SERVICE |
| `boto3-ce-group-usage` | boto3 `74405eee` | GetCostAndUsage × USAGE_TYPE |
| `boto3-ce-monthly` | boto3 `74405eee` | MONTHLY ungrouped |
| `boto3-ce-dim-service` | boto3 `74405eee` | GetDimensionValues SERVICE |
| `serverless-node-ce-sdk` | serverless/examples `516f3cc1` | SDK v3 after metering call |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-19 | local `:4566` | **5/5 PASS** | Probes prime metering via List* calls |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/cost-explorer/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |