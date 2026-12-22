# KMS — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-kms-key-crud` | boto3 `74405eee` | CreateKey / DescribeKey / ScheduleKeyDeletion |
| `boto3-kms-encrypt-roundtrip` | boto3 `74405eee` | Encrypt / Decrypt |
| `boto3-kms-alias` | boto3 `74405eee` | CreateAlias + DescribeKey by alias |
| `boto3-kms-list-aliases` | boto3 `74405eee` | ListAliases (per CMK) |
| `serverless-node-kms-sdk` | serverless/examples `516f3cc1` | SDK v3 in `aws-node` cwd |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-18 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/kms/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| `ListKeys` unsupported on Simulith (`ValidationException`) | documented | use `ListAliases` probe instead |