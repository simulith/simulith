# VPC — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

EC2 Query API (`ec2` client) — metadata networking per `runtime/docs/vpc.md`. Complements the EC2-area pin set in [`../ec2/`](../ec2/) with route tables, NAT, NACLs, and gateway endpoints.

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-vpc-route-igw` | boto3 `74405eee` | Route table + IGW `0.0.0.0/0` |
| `boto3-vpc-nat-gateway` | boto3 `74405eee` | NAT Gateway + NAT route |
| `boto3-vpc-network-acl` | boto3 `74405eee` | Network ACL ingress allow |
| `boto3-vpc-gateway-endpoint` | boto3 `74405eee` | S3 gateway VPC endpoint |
| `serverless-node-vpc-sdk` | serverless/examples `516f3cc1` | SDK v3 route table lifecycle |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-19 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/vpc/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none)_ | | |