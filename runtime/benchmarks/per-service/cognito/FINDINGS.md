# Cognito — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-cognito-pool-crud` | boto3 `74405eee` | CreateUserPool / DescribeUserPool / DeleteUserPool |
| `boto3-cognito-list` | boto3 `74405eee` | ListUserPools membership |
| `boto3-cognito-client` | boto3 `74405eee` | CreateUserPoolClient + ListUserPoolClients |
| `boto3-cognito-admin-user` | boto3 `74405eee` | AdminCreateUser / AdminGetUser |
| `serverless-node-cognito-sdk` | serverless/examples `516f3cc1` | SDK v3 in `aws-node-auth0-cognito-custom-authorizers-api` cwd |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-18 | local `:4566` | **5/5 PASS** | SDK v3 pin uses `PoolName` (not `poolName`) |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/cognito/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |