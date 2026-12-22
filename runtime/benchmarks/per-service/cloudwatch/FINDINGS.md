# CloudWatch Logs — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-cw-log-group` | boto3 `74405eee` | CreateLogGroup / DescribeLogGroups / DeleteLogGroup |
| `boto3-cw-log-stream` | boto3 `74405eee` | CreateLogStream / DescribeLogStreams |
| `boto3-cw-put-get` | boto3 `74405eee` | PutLogEvents / GetLogEvents |
| `boto3-cw-filter` | boto3 `74405eee` | FilterLogEvents |
| `serverless-node-cw-logs-sdk` | serverless/examples `516f3cc1` | SDK v3 in `aws-node` cwd |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-18 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/cloudwatch/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |