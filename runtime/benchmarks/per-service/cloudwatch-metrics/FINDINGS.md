# CloudWatch Metrics — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-cwm-put-list` | boto3 `74405eee` | PutMetricData / ListMetrics |
| `boto3-cwm-stats` | boto3 `74405eee` | GetMetricStatistics |
| `boto3-cwm-alarm` | boto3 `74405eee` | Metric alarms CRUD |
| `boto3-cwm-dashboard` | boto3 `74405eee` | Dashboard CRUD |
| `serverless-node-cwm-sdk` | serverless/examples `516f3cc1` | SDK v3 metrics in `aws-node` |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-19 | local `:4566` | **5/5 PASS** | Pin `@aws-sdk/client-cloudwatch@3.758.0` for Query API |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/cloudwatch-metrics/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| Latest `@aws-sdk/client-cloudwatch` (unpinned) may use JSON protocol and miss Simulith Query routing | documented | SDK pin `3.758.0` in catalog |