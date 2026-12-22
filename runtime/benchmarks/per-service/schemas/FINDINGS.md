# EventBridge Schemas — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-sch-registry` | boto3 `74405eee` | Registry CRUD + ListRegistries |
| `boto3-sch-schema-crud` | boto3 `74405eee` | Schema CRUD |
| `boto3-sch-list` | boto3 `74405eee` | ListSchemas |
| `boto3-sch-discoverer` | boto3 `74405eee` | Discoverer on default bus |
| `serverless-node-sch-sdk` | serverless/examples `516f3cc1` | SDK v3 registry/schema in `aws-node` |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-19 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/schemas/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |