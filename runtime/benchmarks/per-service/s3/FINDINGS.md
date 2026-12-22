# S3 — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-s3-resource` | boto3 `74405eee` | Resource put/list/get + waiter |
| `boto3-s3-multipart` | boto3 `74405eee` | Resource MPU |
| `boto3-s3-client-depth` | boto3 `74405eee` | Client CRUD + copy + list |
| `serverless-node-s3-file-replicator` | serverless/examples `516f3cc1` | SDK v3 CopyObject |
| `boto3-s3-batch-delete` | boto3 `74405eee` | Batch delete |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-13 | local `simulith.exe` @ branch | **5/5 PASS** | pytest for boto3 module hooks; idempotent MPU abort after complete |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/s3/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| boto3 `setup_module` not run under `unittest` CLI | closed | catalog uses `pytest` + `AWS_DEFAULT_REGION=us-west-2` |
| Serverless handler reads `OUTPUT_BUCKET` at import | closed | catalog harness sets env before `import()` |
| `AbortMultipartUpload` after `CompleteMultipartUpload` (boto3 teardown) | closed | idempotent 204 when upload id gone (`multipart.go`) |
