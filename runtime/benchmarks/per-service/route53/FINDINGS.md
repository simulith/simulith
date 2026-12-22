# Route 53 — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-r53-zone-crud` | boto3 `74405eee` | CreateHostedZone / ListHostedZones / DeleteHostedZone |
| `boto3-r53-get-zone` | boto3 `74405eee` | GetHostedZone |
| `boto3-r53-a-record` | boto3 `74405eee` | ChangeResourceRecordSets + ListResourceRecordSets (A) |
| `boto3-r53-get-change` | boto3 `74405eee` | GetChange |
| `serverless-node-r53-sdk` | serverless/examples `516f3cc1` | SDK v3 CNAME in `aws-node` cwd |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-18 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/route53/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |