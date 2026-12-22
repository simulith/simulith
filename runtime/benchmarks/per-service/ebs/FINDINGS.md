# EBS — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

EC2 API (`ec2` client) — metadata-only volumes per `runtime/docs/ebs.md`.

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-ebs-volume-crud` | boto3 `74405eee` | Volume create / describe / delete |
| `boto3-ebs-gp3` | boto3 `74405eee` | `gp3` volume type |
| `boto3-ebs-attach` | boto3 `74405eee` | Attach / detach with RunInstances |
| `boto3-ebs-describe-filter` | boto3 `74405eee` | DescribeVolumes filter |
| `serverless-node-ebs-sdk` | serverless/examples `516f3cc1` | SDK v3 volume lifecycle |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-19 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/ebs/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |