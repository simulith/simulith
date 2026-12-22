# Secrets Manager — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-sm-lifecycle` | boto3 `74405eee` | CreateSecret, GetSecretValue, DeleteSecret |
| `boto3-sm-put-value` | boto3 `74405eee` | PutSecretValue |
| `boto3-sm-describe` | boto3 `74405eee` | DescribeSecret |
| `boto3-sm-list-tags` | boto3 `74405eee` | ListSecrets + TagResource |
| `serverless-node-sm-sdk` | serverless/examples `516f3cc1` | SDK v3 in encrypted-env template cwd |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-17 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/secretsmanager/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |