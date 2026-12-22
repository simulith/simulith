# EC2 (VPC) — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-ec2-vpc` | boto3 `74405eee` | VPC create / describe / delete |
| `boto3-ec2-subnet` | boto3 `74405eee` | Subnet lifecycle |
| `boto3-ec2-sg` | boto3 `74405eee` | Security group ingress |
| `boto3-ec2-igw` | boto3 `74405eee` | Internet gateway attach |
| `serverless-node-ec2-sdk` | serverless/examples `516f3cc1` | SDK v3 VPC in `aws-node` |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-19 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/ec2/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |