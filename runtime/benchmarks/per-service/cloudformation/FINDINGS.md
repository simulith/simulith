# CloudFormation — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-cfn-stack` | boto3 `74405eee` | Stack create / describe / delete |
| `boto3-cfn-events` | boto3 `74405eee` | DescribeStackEvents |
| `boto3-cfn-resources` | boto3 `74405eee` | Resources, list, GetTemplate |
| `boto3-cfn-validate` | boto3 `74405eee` | ValidateTemplate + capabilities |
| `serverless-node-cfn-sdk` | serverless/examples `516f3cc1` | SDK v3 stack lifecycle in `aws-node` |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-19 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/cloudformation/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |