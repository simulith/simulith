# IAM — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-iam-role-crud` | boto3 `74405eee` | CreateRole / GetRole / DeleteRole |
| `boto3-iam-list-roles` | boto3 `74405eee` | ListRoles |
| `boto3-iam-policy-crud` | boto3 `74405eee` | CreatePolicy / GetPolicy / DeletePolicy |
| `boto3-iam-attach` | boto3 `74405eee` | AttachRolePolicy + ListAttachedRolePolicies |
| `serverless-node-iam-sdk` | serverless/examples `516f3cc1` | SDK v3 in `aws-node` cwd |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-18 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/iam/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |