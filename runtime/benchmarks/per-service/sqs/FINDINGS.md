# SQS — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-sqs` | boto3 `74405eee` | Resource create/send/receive |
| `serverless-node-sqs-worker` | serverless/examples `516f3cc1` | SDK v3 + Lambda handlers |
| `serverless-python-sqs-worker` | serverless/examples `516f3cc1` | MessageAttributes |
| `boto3-sqs-batch-purge` | boto3 `74405eee` | Batch, attributes, purge |
| `boto3-sqs-fifo` | boto3 `74405eee` | FIFO + MessageGroupId |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-13 | local `simulith.exe` @ branch | **5/5 PASS** | MessageAttributes (query + JSON), FIFO content-based dedup |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/sqs/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| JSON `SendMessage` `MessageAttributes` not flattened | closed | `json_handler.go` `flattenJSONMessageAttributes` |
| JSON `ReceiveMessage` empty `StringValue` in attrs | closed | `parseReceiveMessages` XML `Value` attr unmarshaling |
| Query `MessageAttribute.N.Value.StringValue` (boto3) | closed | `ParseMessageAttributes` |
| FIFO without dedup id / no content-based dedup default | closed | `NormalizeCreateQueueAttributes` |
| Fixed FIFO pin name vs async `DeleteQueue` | closed | catalog uses unique `.fifo` name per run |
