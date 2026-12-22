# SNS — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-sns-lifecycle` | boto3 `74405eee` | create/list/attrs/publish/delete |
| `boto3-sns-sqs-fanout` | boto3 `74405eee` | Subscribe (sqs) + Publish + SQS receive |
| `boto3-sns-message-attributes` | boto3 `74405eee` | Publish with MessageAttributes |
| `boto3-sns-fifo` | boto3 `74405eee` | FIFO topic + dedup id replay |
| `serverless-node-sns-publish` | serverless/examples `516f3cc1` | SDK v3 Publish via `addNote.js` |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-17 | local `:4566` | **5/5 PASS** | No runtime gaps; serverless pin uses `aws-node-text-analysis-via-sns-post-processing` |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/sns/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |