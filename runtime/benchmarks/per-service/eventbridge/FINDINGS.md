# EventBridge — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-eb-rule` | boto3 `74405eee` | PutRule / DescribeRule / DeleteRule |
| `boto3-eb-put-events` | boto3 `74405eee` | PutEvents (default bus) |
| `boto3-eb-bus` | boto3 `74405eee` | CreateEventBus / List / Delete |
| `boto3-eb-list-enable` | boto3 `74405eee` | ListRules, Enable/Disable |
| `serverless-node-eb-sdk` | serverless/examples `516f3cc1` | SDK v3 in `aws-node-scheduled-cron` cwd |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-17 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/eventbridge/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |