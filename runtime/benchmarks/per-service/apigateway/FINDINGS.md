# API Gateway — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-apigw-crud` | boto3 `74405eee` | CreateRestApi / GetRestApi / DeleteRestApi |
| `boto3-apigw-list` | boto3 `74405eee` | GetRestApis membership |
| `boto3-apigw-resource` | boto3 `74405eee` | CreateResource + GetResources |
| `boto3-apigw-method` | boto3 `74405eee` | PutMethod / GetMethod (root GET) |
| `serverless-node-apigw-sdk` | serverless/examples `516f3cc1` | SDK v3 in `aws-node-rest-api` cwd |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-17 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/apigateway/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |