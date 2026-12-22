# ACM — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-acm-request-describe` | boto3 `74405eee` | Request / Describe / Delete |
| `boto3-acm-list` | boto3 `74405eee` | ListCertificates |
| `boto3-acm-san` | boto3 `74405eee` | SubjectAlternativeNames |
| `boto3-acm-idempotency` | boto3 `74405eee` | IdempotencyToken |
| `serverless-node-acm-sdk` | serverless/examples `516f3cc1` | SDK v3 + ListTags in `aws-node` |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-18 | local `:4566` | **5/5 PASS** | Certs auto-issued locally |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/acm/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |