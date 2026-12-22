# Simulith Console

Dockerized web UI for the local Simulith runtime — product surface for local AWS-compatible development.

**UI:** Console **v3** (dark OKLCH, `ConsoleShell`, Lovable tables + stacked detail) with a dashboard, sidebar navigation, and shared **ActionButton** / **FormSection** / **FormDialog** components across service panels.

## What it does (v3)

- **Shell** — dark OKLCH theme, Radix UI primitives, categorized sidebar (**ConsoleShell**) with unsupported service tooltips and badges (EC2); shared **`ActionButton`** / **`ConsoleSelect`** and AWS-style **`FormDialog`** grid (DynamoDB pilot)
- **Dashboard** — runtime health, **seed** and **reset**, **service-grid** cards with live `{N} resources` per service (IAM count via **ListRoles**)
- **Request Inspector** — live HTTP/SDK traffic monitor, payload inspection, and runtime error diagnostics with Postel's law warnings; header and filter toolbar use `ActionButton` / `ConsoleSelect`; **documented limit** hint + compatibility matrix link on failed calls that match the built-in index; **Report this failure** mailto to `simulithcloud@gmail.com` for undocumented failures, without bodies/headers/IP
- **Billing** — local **AWS-style cost estimate** (service + usage-type breakdown, Lambda GB-s); driven by API metering and inventory sync — **estimate only**, not AWS Billing. Guide: [cost-explorer.md](../runtime/docs/cost-explorer.md)
- **DynamoDB** — Lovable master-detail `split-view ddb-layout` with `ResourceList` (foundation): live tables master list with keys and item counts, Overview / Explore items / Indexes / **Streams** (enable/disable stream), Form+JSON item editor, Query lite + **Scan on GSI**, GSI query + scalar FilterExpression + create/delete index, duplicate table, create table
- **SQS** — Lovable queue table + **Send and receive** / **Details** / **DLQ** tabs; create/edit/delete queue, poll 1–10, return message; peek (admin); **DLQ redrive** via **StartMessageMoveTask**; FIFO create/send
- **SSM** — Lovable parameters table (name/type/value, inline Edit) + stacked detail; **DescribeParameters** Name **Equals** / **BeginsWith**; PutParameter **String** / **StringList** / **SecureString**, **DeleteParameters** batch
- **S3** — Lovable bucket table + Objects/Properties/Permissions; upload/download/copy/delete, **DeleteObjects** batch; bucket policy, CORS, tags, versioning Enable/Suspend; SSE-S3 default encryption and block public access
- **Lambda** — Lovable function/layer tables + stacked detail; tabs Configuration/Test/Code/Triggers/**Monitor** (CloudWatch stats + related alarms); edit config, **UpdateFunctionCode**, invoke + log poll, ESM, layers
- **API Gateway** — Lovable API table + **Resources** / **Stages** / **Test** tabs; **Create API** dialog; add route, deploy lite, stage invoke, delete API; **Custom domain names**
- **Secrets Manager** — Lovable two-column `split-view` with `ResourceList`; list secrets, reveal value, create and delete secrets
- **EventBridge** — Lovable two-column `split-view` with `ResourceList`; rules table + rules detail with targets; create/delete rule + optional Lambda target; **CreateEventBus** / **DeleteEventBus**; last invoke peek; **Send test event**
- **CloudWatch** — Lovable layout on **Logs**, **Metrics**, **Alarms**, **Dashboards**, **Insights**; Logs create/write/**delete log group**; **Metrics** **PutMetricData**; **Alarms** create/delete + **SetAlarmState** + SNS actions; **Dashboards** create/edit/delete JSON; Insights query UI (CWLI subset)
- **Cognito** — Lovable pool table + Overview/Users/**Auth debugger** (optional DX); JWKS; user admin
- **SES** — Lovable Identities/Templates/Outbox tabs + template edit; send test email; delete outbox rows; Cognito verification → outbox
- **SNS** — Lovable topic table + **Subscriptions** / **Publish** / **Delivery log** tabs; create/subscribe/publish, delete topic / unsubscribe; FIFO create/publish and exact-match subscription filter policy
- **EC2** — Instances + EBS volumes tabs on runtime API; **AttachVolume** / **DetachVolume** on EBS detail; key pairs browser demo
- **VPC** — Lovable two-column `split-view`; VPCs table + subnets/SG detail; **Create network** wizard-lite
- **RDS** — Lovable **DB instances** / **DB Proxies** tables + stacked detail; sidecar endpoint, targets, connection pool
- **IAM** — Lovable roles table + **ListRoles** browse; stacked policies/detail; detach policy + delete role
- **KMS** — Lovable two-column `split-view` with `ResourceList`; aliases table + key detail, schedule deletion, encrypt/decrypt
- **Route 53** — Lovable two-column `split-view` with `ResourceList`; hosted zones table + records detail with UPSERT A/CNAME
- **ACM** — Lovable two-column `split-view` with `ResourceList`; certificates table + validation and tags detail
- **CloudFront** — Lovable two-column `split-view` with `ResourceList`; distributions table + origins and OAC detail; create distribution (local CDN stub)
- **CloudFormation** — stacks table + stacked resources/events/template; read-only
- **Verify** — import compatibility JSON (`verify-last.json` or CI artifact files)

Deploy stacks via CLI, SDK, or [`serverless-simulith`](https://www.npmjs.com/package/serverless-simulith) — the Console panel is read-only. See [cloudformation.md](../runtime/docs/cloudformation.md) · [serverless-integration.md](../runtime/docs/serverless-integration.md).

**Deferred:** live verify run from Console, snapshot UI, full AWS Console parity, CFN create/update/delete from UI.

## Quick start — workshop demo (all-in-one)

From `runtime/` — **one command, one URL**:

```bash
docker compose -f docker-compose.all-in-one.yml up --build
```

Open **http://localhost:9080** (override: `SIMULITH_DEMO_PORT=9090`).

Runtime AWS traffic uses the Console proxy (`/runtime` → `simulith:4566`). Optional direct `:4566` on the host:

```bash
docker compose -f docker-compose.all-in-one.yml -f docker-compose.all-in-one.runtime-port.yml up --build
```

Smoke: `node runtime/scripts/run-compose-all-in-one-smoke.mjs`

## Quick start — dev overlay (two Compose files)

From `runtime/`:

```bash
docker compose -f docker-compose.yml -f docker-compose.console.yml up --build
```

Open **http://localhost:9080** — runtime also on **http://localhost:4566**

- Console proxies AWS calls to the runtime via `/runtime/` → `simulith:4566`
- Admin actions use `/_simulith/v1/*` on the runtime

## Local development

Terminal 1 — runtime:

```bash
cd runtime
go run ./cmd/simulith start
```

Terminal 2 — Console dev server (proxies to `:4566`):

```bash
cd console
npm install
npm run dev
```

Open **http://localhost:9080** (or the next free port Vite prints). Fixed port: `npm run dev:9082` → **http://localhost:9082**.

**Inspector failure report:** shows a pre-filled compose form; use **Open in Gmail** (works in the browser) or **Open mail app** (`mailto:` — needs a default desktop client).

## End-to-end tests

Playwright smoke against an isolated runtime (port **14566**, state in `console/.e2e-state/`) and the Vite dev server on **19080**. It does not use a runtime already listening on `:4566`.

**Legacy:** `smoke.spec.ts` (dashboard + SQS), `ssm-dynamodb.spec.ts` (SSM + DynamoDB), `inspector-community.spec.ts`, `panel-routes.spec.ts` (route shells).

**Panel depth (Gap B):** `panel-depth-batch1.spec.ts` … `panel-depth-batch5.spec.ts` — one primary flow per shipped service panel.

**Full workshop:** `workshop-full.spec.ts` mirrors [`runtime/docs/console-workshop.md`](../runtime/docs/console-workshop.md) sections 0–24. `npm run test:e2e:workshop` writes `e2e-artifacts/workshop-report.json` (gitignored) and per-section PNGs on failure. **Scheduled CI:** weekly + manual run via [`.github/workflows/console-workshop-nightly.yml`](../.github/workflows/console-workshop-nightly.yml); default PR CI still excludes this spec for speed.

```bash
cd console
npm install
npx playwright install chromium
npm run test:e2e
```

`npm run test:e2e:ui` opens the Playwright UI. CI runs `npm run test:e2e` (`chromium` project only — not the full workshop). The release Docker smoke stays the HTTP health check; image builds set `PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1`.

## Build image only

```bash
cd console
docker build -t simulith-console:local .
```

Run standalone (runtime must be reachable as `simulith:4566` — adjust nginx upstream or use Compose).

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `VITE_RUNTIME_BASE` | `/runtime` | AWS SDK endpoint path (via nginx proxy) |
| `VITE_AWS_REGION` | `us-east-1` | SDK region |

Runtime admin API (proxied):

| Method | Path | Action |
| --- | --- | --- |
| `GET` | `/_simulith/v1/status` | Extended status |
| `POST` | `/_simulith/v1/seed` | Default demo fixture |
| `POST` | `/_simulith/v1/reset` | Clear local state |
| `GET` | `/_simulith/v1/sqs/messages?queueName=` | Peek queue messages |

See [`runtime/docs/console.md`](../runtime/docs/console.md) for architecture and limitations.

## Verify report import

Console **Verify** panel (`/verify`) parses **`CompatibilityReport` v1** JSON client-side.

| Source | How |
| --- | --- |
| Local | Run `simulith verify dynamodb --save-last` (or sqs/ssm/s3), upload `.simulith/verify-last.json` |
| CI | GitHub Actions → **Parity smoke** job → download artifact **`parity-verify-reports`** → upload `verify-dynamodb.json`, `verify-sqs.json`, `verify-ssm.json`, and/or `verify-s3.json` |
| Paste | Copy JSON into the paste field on the Verify panel |

**Artifact URL:** paste a GitHub artifact URL does not work in the browser (authentication). Download the zip from Checks, extract JSON, upload files.

Fixtures for smoke: [`fixtures/`](fixtures/) (`verify-*-smoke.json`). Schema: [`runtime/internal/verify/report/types.go`](../runtime/internal/verify/report/types.go).
