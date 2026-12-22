# SES — external benchmark findings

**Catalog:** [catalog.json](catalog.json) · **Runbook:** [per-service-external-benchmarks.md](../../../docs/per-service-external-benchmarks.md)

---

## Pins (5)

| Id | Source @ SHA | Lens |
| --- | --- | --- |
| `boto3-ses-identity` | boto3 `74405eee` | VerifyEmailIdentity / ListIdentities / GetIdentityVerificationAttributes |
| `boto3-ses-send` | boto3 `74405eee` | SendEmail (local outbox) |
| `boto3-ses-template-crud` | boto3 `74405eee` | CreateTemplate / GetTemplate / DeleteTemplate |
| `boto3-ses-list-templates` | boto3 `74405eee` | ListTemplates |
| `serverless-node-ses-sdk` | serverless/examples `516f3cc1` | SDK v3 in `aws-node-ses-receive-email-body` cwd |

---

## Run history

| Date | Simulith | Result | Notes |
| --- | --- | --- | --- |
| 2026-11-18 | local `:4566` | **5/5 PASS** | No runtime gaps |

**Re-run:**

```powershell
$env:CATALOG_PATH="runtime/benchmarks/per-service/ses/catalog.json"
node runtime/scripts/run-10-benchmarks.mjs
```

---

## Open gaps (from probes)

| Gap | Status | Resolved in |
| --- | --- | --- |
| _(none yet)_ | | |