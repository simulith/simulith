# SSM — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-ssm-lifecycle` | boto3 `74405eee` | put/get/path/describe/delete |
| `boto3-ssm-securestring` | boto3 `74405eee` | SecureString + decryption |
| `boto3-ssm-get-parameters` | boto3 `74405eee` | GetParameters batch |
| `boto3-ssm-tags` | boto3 `74405eee` | Tags on create + add/list |
| `serverless-node-ssm-sdk` | serverless/examples `516f3cc1` | SDK v3 SSM in Node template |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-13 | local `simulith.exe` @ branch | **5/5 PASS** | No runtime gaps; SDK v3 pin via serverless examples + `npm install @aws-sdk/client-ssm` |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/ssm/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |
