# Console parity overview — Simulith Console vs AWS Console

Consolidated view of **Simulith Console vs AWS Management Console** for all **shipped service panels** (Foundation through RDS): what the **local web UI ships today**, what is **missing**, and **backlog IDs**.

> **How to run Console:** [`console.md`](console.md) · App: [`../../console/`](../../console/README.md)  
> **API/runtime parity (% ops, verify):** [`aws-parity-overview.md`](aws-parity-overview.md) — different dimension  

Last updated: 2026-12-07 (EC2 **Tier 3** sidecar + Session Manager epic / **v0.389.0** — Console EC2 panel + SSH hint; interactive shell via CLI [`aws-cli/ec2-ssm`](../examples/aws-cli/ec2-ssm/)). Prior: Console T2 optional through **v0.374.0**. **T2 queue:** complete.

---

## Parity rule (all shipped panels)

**Apply to every service panel below:**

| Condition | Action |
| --- | --- |
| AWS Management Console offers a flow **and** Simulith runtime implements the API | Simulith Console **must** ship the equivalent UI (or mark **out of scope** with reason in this doc) |
| AWS offers the capability **only** via CLI/SDK/Terraform (no console UI) | Simulith Console may stay CLI/SDK — document workaround |
| Simulith runtime does **not** implement the API yet | Gap is **runtime** first — see [`aws-parity-overview.md`](aws-parity-overview.md) / service backlog |
| AWS Console does **not** offer the flow (e.g. inline InitiateAuth tokens) | Not Console parity — optional DX only |

**Process:** on each Console or runtime story, update **this file’s panel section** + executive summary notes.

### UX layout

| Pattern | Use |
| --- | --- |
| **Lovable (target)** | Two-column responsive `split-view` (resource list on left via `ResourceList`/`ResourceRow`, selection detail & inline actions on right) for operational management/networking/security services (KMS, EventBridge, VPC, Route 53, Secrets Manager, ACM, CloudFront) and DynamoDB (`split-view ddb-layout`), plus `PageHeader` + `DataTable` + `ClickableRow` with stacked tabs where deep resource inspection is needed (S3, SQS). |
| **Optional `unsupported` nav** | Rare sidebar entries may set `unsupported` + `N/A` badge when no runtime panel exists; **EC2** is a normal Compute nav item. |

**Aligned with Lovable UX:** DynamoDB adopts `<div className="split-view ddb-layout">` with a left 280px `ResourceList` (showing table names, keys, item count, and ACTIVE status) and right-side active table header, tabs (`Overview`, `Explore items`, `Indexes`), and item query/scan operations. KMS, EventBridge, Route 53, Secrets Manager, ACM, and CloudFront adopt `ResourceList` and `ResourceRow` in their left columns, eliminating cramped multi-column HTML tables. **EC2** panel lists instances (**RunInstances** / **TerminateInstances** — **Docker SSH sidecar** when Docker is available) and **EBS volumes** (Create/Describe/Delete/**Attach**/**Detach**) via the runtime EC2 API. **Session Manager** shell is CLI/plugin only — [`aws-cli/ec2-ssm`](../examples/aws-cli/ec2-ssm/); not an in-Console terminal.

---

## Executive summary

Simulith Console is a **local ops dashboard** (Docker + Vite), not a full clone of AWS Console. **Shipped panels:** DynamoDB, SQS, SSM, S3, Lambda, API Gateway, Secrets Manager, EventBridge, **CloudWatch** (5 tabs), Cognito, SES, SNS, **EC2**, VPC, RDS, **IAM**, **KMS**, **Route 53**, **ACM**, **CloudFront**, **CloudFormation**, **Billing** (local cost estimate), and Verify import.

| Panel | Shipped flows **in Console UI** | Reference set* | **Shipped** | Notes |
| --- | --- | ---: | ---: | --- |
| **Dashboard** | Health, seed, reset; **service-grid inventory counts** | 4 | **4 / 4 (100%)** | Parity metrics widget deferred |
| **DynamoDB** | List/create/delete table; Scan + Query lite; put/edit/delete item (Simple + JSON document); Lovable `ddb-layout` split-view + resource-list (✅); GSI query, FilterExpression incl. **contains** / **begins_with** / **exists**; create/delete index, Scan on GSI; **Streams** tab + enable/disable stream | 9 | **9 / 9 (100%)** | — |
| **SQS** | Lovable table + tabs; create/edit/delete queue; peek; send; poll 1–10; delete/return; purge; DLQ attrs + redrive; FIFO create/send | 8 | **8 / 8 (100%)** | — |
| **SSM** | Browse by path; **DescribeParameters** Name **Equals** / **BeginsWith**; put/edit/delete **String**, **StringList**, **SecureString**; **DeleteParameters** batch | 6 | **6 / 6 (100%)** | Other ParameterFilters → CLI |
| **S3** | List/create/delete bucket; Lovable bucket table + Objects/Properties/Permissions (✅); policy, CORS, tags, versioning edit; SSE-S3 + **SSE-KMS** default encryption and block public access; multipart upload | 9 | **9 / 9 (100%)** | — |
| **Lambda** | Lovable tables + detail; invoke, config, ESM, layers, code upload; **Monitor** tab | 8 | **8 / 8 (100%)** | No graph widgets; metrics not auto-emitted on invoke |
| **API Gateway** | Lovable API table + **Resources** / **Stages** / **Test** tabs; **CreateRestApi** dialog; add route, deploy lite, invoke, delete; custom domains | 7 | **7 / 7 (100%)** | Full multi-step wizard → CLI/Terraform |
| **Secrets Manager** | List/create/delete secrets; reveal value | 4 | **4 / 4 (100%)** | Rotation UI deferred |
| **EventBridge** | Lovable rules table + detail; **PutRule** / delete + targets; **PutEvents**; **CreateEventBus** / **DeleteEventBus** | 5 | **5 / 5 (100%)** | — |
| **CloudWatch Logs** | Lovable log group table + stacked streams/events; FilterLogEvents; **CreateLogGroup** + **PutLogEvents**; **DeleteLogGroup**; **DeleteLogStream**; Lambda deep-link | 6 | **6 / 6 (100%)** | — |
| **CloudWatch Metrics** | List metrics; **GetMetricData**; **PutMetricData** | 3 | **3 / 3 (100%)** | GetMetricStatistics → CLI |
| **CloudWatch Alarms** | **DescribeAlarms**; **PutMetricAlarm** / **DeleteAlarms**; **SetAlarmState**; SNS **InsufficientDataActions** on create/edit | 4 | **4 / 4 (100%)** | Alarm history → CLI |
| **CloudWatch Dashboards** | List/create/edit/delete dashboard JSON (**PutDashboard** / **DeleteDashboards**) | 2 | **2 / 2 (100%)** | No widget rendering |
| **CloudWatch Insights** | Run Logs Insights query; view results table (**StartQuery** + **GetQueryResults**) | 1 | **1 / 1 (100%)** | CWLI subset only; full parser deferred |
| **Cognito** | Pools; clients/groups/JWKS; users list/detail; user admin actions | 9 | **9 / 9** | Hosted UI out of scope; delete user → runtime gap |
| **CloudFormation** | List/describe stacks; resources; events; template; create/update/delete stack | 6 | **6 / 6** | JSON template editor (no designer wizard) |
| **SES** | Lovable 3-tab layout + template edit; outbox; send test | 8 | **8 / 8 (100%)** | Real SMTP out of scope |
| **SNS** | Lovable table + tabs; subscriptions; delivery log; create/subscribe/publish; delete topic / unsubscribe; FIFO create/publish and exact-match filter policy; topic **Attributes** tab | 9 | **9 / 9 (100%)** | Filter operators beyond exact string match stay out of the panel |
| **EC2** | List instances (DescribeInstances); launch (RunInstances); terminate; EBS list/create/delete/attach/detach | 6 | **6 / 6 (100%)** | Start/stop/reboot; key pairs → browser demo only |
| **VPC** | List VPCs/subnets/SG; **CreateVpc** / subnet / SG; **Create network** wizard-lite | 4 | **4 / 4 (100%)** | ENI wizard deferred |
| **RDS** | List/create/delete DB instances (postgres); **DB Proxies** tab (create target, delete) | 5 | **5 / 5 (100%)** | mysql/mariadb engine UI disabled |
| **IAM** | ListRoles browse; GetRole; attached policies; policy JSON; RDS Proxy bundle | 4 | **4 / 4 (100%)** | — |
| **KMS** | List aliases; describe key; create CMK + alias; encrypt/decrypt; **ScheduleKeyDeletion** | 5 | **5 / 5 (100%)** | Mock crypto notice |
| **Route 53** | List zones; create zone; list records; UPSERT A/CNAME; delete record | 6 | **6 / 6 (100%)** | Local DNS stub; private zone UI deferred |
| **ACM** | List certificates; request DNS-validated cert; describe metadata; list tags; delete certificate | 5 | **5 / 5 (100%)** | Local validation stub; add/remove tags UI deferred |
| **CloudFront** | List distributions; get distribution + OAC; create OAC + distribution; delete distribution | 6 | **6 / 6 (100%)** | Local CDN stub |
| **Billing** | Date presets; **GetCostAndUsage** by **SERVICE**; **Costs by usage type** incl. Lambda GB-s; **Sync inventory** | 5 | **5 / 5 (100%)** | Local estimate only — not AWS Billing / CUR |
| **Verify** | Import verify JSON report | 1 | **1 / 1 (100%)** | Run verify from CLI |
| **Cross-cutting** | Same-origin proxy; admin peek | 2 | **2 / 2 (100%)** | Snapshot UI deferred |
| **Total (weighted)** | — | **103** | **reference set** | See panel sections for **open AWS Console gaps** (runtime ✅, Console ❌) |

\* **Reference set** = core flows documented per panel. **100% here does not mean zero gaps** — check each panel’s **Gap / backlog** column and the Console area backlog for **AWS Console flows missing in UI** while runtime APIs exist.

### Open T2 gaps (post-oleada, **v0.367.0**)

The **ordered T2 queue #1–#9** is **complete** — no mandatory Console parity items remain there. **Optional depth wave** is also **shipped** (**v0.368.0–v0.372.0**). Remaining optional / blocked gaps:

| Panel | AWS Console flow | Runtime | Notes |
| --- | --- | --- | --- |

**Validation smoke:** `node runtime/scripts/run-console-v2-smoke.mjs` (Compose on `:9080` or `cd console && npm run test:panel-smoke` with local Vite) — **SDK depth** on all shipped panels; Insights **StartQuery** polls **GetQueryResults** until `Complete`. **CI Console job** runs `test:panel-smoke` then full Playwright. **Browser UI:** `npm run test:e2e` — legacy (`smoke.spec.ts`, `ssm-dynamodb.spec.ts`, `inspector-community.spec.ts`), `panel-routes.spec.ts`, and `panel-depth-batch1.spec.ts` … `panel-depth-batch5.spec.ts`.

---

## How to read the tables

| Column | Meaning |
| --- | --- |
| **AWS Console** | Typical capability in AWS Management Console |
| **Simulith Console** | What the SPA ships today (`console/`) |
| **Gap / backlog** | Not in UI; often or service when runtime API also missing |
| **Workaround** | CLI, SDK, or admin API until backlog ships |

When **runtime API already supports** an action but Console does not, the gap is **Console parity** — **required** if AWS Console offers the same flow (see parity rule above). When the API is also missing, see [`aws-parity-overview.md`](aws-parity-overview.md) and service future-work.

---

## Dashboard

Guide: [console.md](console.md) · Admin: [admin-api.md](admin-api.md)

| AWS Console (concept) | Simulith Console | Gap |
| --- | --- | --- |
| Service health / region context | **Connected** status, runtime listen, region | Live verify trigger — CLI only |
| Load demo / sample data | **Seed demo data** (`POST /_simulith/v1/seed`) | — |
| Clear sandbox | **Reset local state** | — |
| Service inventory | **Service grid** — best-effort `{N} resources` per panel (list APIs) | Not AWS account inventory |
| Account switcher, IAM | Not applicable (single local account) | Out of scope |

---

## Request Inspector panel

Guide: [console.md](console.md) · Admin: [admin-api.md](admin-api.md#get-_simulithv1inspectorrequests)

| AWS Console / DX flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| Live traffic inspection & monitor | **Request Inspector** (`/inspector`) — live feed auto-refreshing every 2.5s | — |
| HTTP & SDK error diagnostics | Status code tones, error alert boxes, code/message diagnostics | — |
| Unsupported parameter diagnostics | Postel's Law graceful degradation warnings banner | — |
| Filter & search traffic | Filter by status (`errors`, `2xx`, `4xx`, `5xx`), service picker, search query | — |
| Payload & header inspection | Format request/response headers, body JSON with clipboard copy | — |
| Clear history | **Clear History** (`POST /_simulith/v1/inspector/clear`) | In-memory only (not disk-persisted) |

---

## Billing panel

Guide: [console.md](console.md) · API: [cost-explorer.md](cost-explorer.md) · Admin: [admin-api.md](admin-api.md) (`cost/inventory/refresh`)

| AWS Console (Billing / Cost Explorer concept) | Simulith Console | Gap / backlog |
| --- | --- | --- |
| Date range for spend view | Presets — Today, 7d, 30d, This month | Custom multi-month picker → limited (`GET /_simulith/v1/cost/months`) |
| Costs grouped by **service** | **GetCostAndUsage** `GroupBy` **SERVICE** — service table + trend | — |
| Costs grouped by **usage type** | **Costs by usage type** table — e.g. Lambda **Lambda-GB-Second** + request units | — |
| Persisted resource cost (storage, RDS, etc.) | **Sync inventory** — `POST /_simulith/v1/cost/inventory/refresh` + **Fixed:*** rows | — |
| Real invoice, credits, tax, RI/SP, tags, CUR | **Estimate only** notice — reference us-east-1 list prices | Out of scope (local education) |

---

## DynamoDB panel

Guide: [console.md](console.md) · API: [dynamodb.md](dynamodb.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List tables | **ListTables** — full-width table + **ClickableRow** | — |
| Table overview | **DescribeTable** — Overview tab (keys, billing, item count, ARN) | Metrics tab — out of scope |
| Create table (wizard) | **CreateTable** — hash key String only | Sort key / GSI / TTL wizards — CLI/Terraform |
| Delete table | **DeleteTable** + confirm | — |
| Browse items (Scan/Query) | **Explore items** — index select, Query/Scan **Scan on GSI**, FilterExpression comparisons + **contains** / **begins_with** / **exists** | — |
| Create / replace item | **Put item** — Form + **JSON document** segmented editor | — |
| Edit item attributes | **Edit** — Simple scalars or **JSON document** (GetItem → PutItem) | — |
| Delete item | **Delete item** + confirm | — |
| Global secondary indexes tab | Indexes tab — list, **Create index**, **Delete index**; **Edit throughput** on PROVISIONED | — |
| Streams tab | **ListStreams** / **DescribeStream** / **GetRecords**; **Enable** / **Disable stream** via UpdateTable | — |
| Metrics tab | Not in UI | Out of scope for Console |

---

## SQS panel

Guide: [console.md](console.md) · API: [sqs.md](sqs.md) · Peek: [admin-api.md](admin-api.md#get-_simulithv1sqsmessages)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| Queue table + detail tabs | **ListQueues** table (type, approximate counts, DLQ column) + **Send and receive** / **Details** / **Dead-letter queue** tabs | — |
| Create / edit queue attributes | **CreateQueue**, **SetQueueAttributes** (visibility, retention, delay, **RedrivePolicy** stored) | — |
| Delete queue | **DeleteQueue** + confirm | — |
| View messages (without consuming) | **Peek** via `GET /_simulith/v1/sqs/messages` | AWS has no exact peek — Simulith admin route |
| Send message | **SendMessage** on Send tab | — |
| Poll / delete / return messages | **ReceiveMessage** (1–10) + **DeleteMessage** + **ChangeMessageVisibility** (return) + **Purge queue** | — |
| DLQ redrive | **Start DLQ redrive** → **StartMessageMoveTask** | — |
| ~~FIFO queues~~ | **Shipped** — Console + runtime `.fifo` / MessageGroupId | — |

---

## SSM panel

Guide: [console.md](console.md) · API: [ssm.md](ssm.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| Browse parameters by path | **GetParametersByPath** — path prefix input | — |
| Filter by parameter name | **DescribeParameters** — Name **Equals** / **BeginsWith** | Other ParameterFilters → CLI |
| View parameter value | Table column | — |
| Create / update parameter | **PutParameter** — **String**, **StringList** (comma-separated), or **SecureString** (mock encryption notice) | — |
| Delete parameter | **DeleteParameter** + confirm | — |
| Delete multiple parameters | **DeleteParameters** — multi-select under path | — |

---

## S3 panel

Guide: [console.md](console.md) · API: [s3.md](s3.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List buckets | **ListBuckets** — general-purpose bucket inventory table | — |
| Create / delete bucket | **CreateBucket** form; **DeleteBucket** + confirm (empty only) | — |
| Browse objects | **ListObjectsV2** — **breadcrumbs** + folder delimiter browse + prefix find | — |
| Create folder | **PutObject** `application/x-directory` key ending `/` | — |
| Object detail | Object overview (key, size, ETag, S3 URI) | Version list UI → CLI when versioning off |
| Upload object | File input → **PutObject** (&lt; 5 MiB) or **multipart** upload | — |
| Download object | **GetObject** → browser download | — |
| Delete object | **DeleteObject** + confirm | — |
| Delete multiple objects | **DeleteObjects** — multi-select on listed page | — |
| Copy object | **CopyObject** — same/cross-bucket copy dialog | — |
| Bucket properties (versioning, tags, encryption) | **Properties** tab — **PutBucketVersioning** Enable/Suspend; tags **Edit**; default encryption SSE-S3, **SSE-KMS**, or Disabled | — |
| Bucket permissions (block public, policy, CORS) | **Permissions** tab — policy JSON and CORS JSON edit; block public access edit saves the four flags | — |
| Move / rename object | Not in UI | Optional: CopyObject + delete source pattern (DX) |

---

## Lambda panel

Guide: [console.md](console.md) · API: [lambda.md](lambda.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List functions | **ListFunctions** — searchable resource list | — |
| Function detail navigation | **object-head** + tabs: Configuration · Test · Code · Triggers · Monitor | — |
| View metrics / alarms | **Monitor** tab — **GetMetricStatistics** + **DescribeAlarms** filtered by `FunctionName` | AWS graph widgets; auto Lambda metrics |
| Upload / replace function code | **Code** tab — **UpdateFunctionCode** (.zip) | Inline editor / container image → CLI |
| View configuration | **GetFunction** — Configuration tab (runtime, handler, role, timeout, memory, env, layers) | — |
| Edit configuration | **UpdateFunctionConfiguration** — timeout, memory, runtime, handler, env JSON | Layers/VpcConfig edit deferred |
| Test invoke | **Invoke** — JSON payload + response (RequestResponse) | Requires node/python3 on runtime host |
| View logs after invoke | Optional **GetLogEvents** poll on `/aws/lambda/<name>` + link to CloudWatch Logs | Best-effort; not full Log tail streaming |
| Delete function | **DeleteFunction** + confirm | — |
| Create / update code | Not in UI | CLI / Terraform (`examples/terraform/lambda`) |
| Event source mappings (Triggers) | **List/Create/Get/DeleteEventSourceMapping** — function Triggers tab (SQS queue picker, batch size, enabled) | — |
| Layers catalog | **ListLayers** / **ListLayerVersions** / **GetLayerVersion** — Layers tab | — |
| Publish layer version | **PublishLayerVersion** — zip upload + compatible runtimes | — |
| Delete layer version | **DeleteLayerVersion** — confirm on Layers tab | — |

---

## API Gateway panel

Guide: [console.md](console.md) · API: [apigateway.md](apigateway.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| API table + detail tabs | **GetRestApis** table + **Resources** / **Stages** / **Test** tabs | — |
| View resources (tree) | **GetResources** — resource list + Add route / Create method (lite) | Method list per resource → future |
| Stage invoke URL | **Stages** tab — **GetStage**; copyable invoke URL | **GetStages** not in runtime — manual stage name |
| Test HTTP invoke | **Test** tab — **fetch** stage or direct path; custom headers | Requires deployed stage + Lambda proxy |
| Delete API | **DeleteRestApi** + confirm | — |
| Create resource + method + Lambda proxy | **CreateResource**, **PutMethod**, **PutIntegration** — Add route dialog | — |
| Create deployment / new stage | **Stages** tab — **CreateDeployment**, **CreateStage** | Existing stage not updated (no UpdateStage) |
| Create REST API | **CreateRestApi** — name + description dialog | Full multi-step wizard → CLI / Terraform (`examples/terraform/apigateway`) |
| Custom domain names | **Custom domain names** tab — **GetDomainNames** + mappings | — |
| Base path mappings | **GetBasePathMappings** (V1) + **GetApiMappings** (V2) tables | — |

---

## EventBridge panel

Guide: [console.md](console.md) · API: [eventbridge.md](eventbridge.md) · Peek: [admin-api.md](admin-api.md#get-_simulithv1eventbridgerules)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List rules | **ListRules** — rule selector | — |
| View rule / schedule | **DescribeRule** — state, schedule, bus, description | — |
| View targets | **ListTargetsByRule** | — |
| Last invocation time | Admin **`/_simulith/v1/eventbridge/rules`** (`lastInvokedAt`) | Not in AWS ListRules |
| Create rule + optional Lambda target | **PutRule** + **PutTargets** — schedule or event pattern dialog | — |
| Delete rule (and targets) | **RemoveTargets** + **DeleteRule** with confirm | — |
| PutEvents (test send) | **PutEvents** — bus Select, source, detail-type, JSON detail | — |
| Custom event buses | **ListEventBuses**; **Create event bus** / **Delete event bus** table | — |

---

## CloudWatch Logs panel

Guide: [console.md](console.md) · API: [cloudwatch.md](cloudwatch.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List log groups | **DescribeLogGroups** — group selector | — |
| List log streams | **DescribeLogStreams** — stream selector | — |
| View log events | **GetLogEvents** — recent events in detail pane | — |
| Open from Lambda invoke | `/cloudwatch?logGroup=/aws/lambda/…` — newest stream auto-selected | — |
| Create log group; write log event | **Create log group** + **Write log event** | — |
| Delete log group | **Delete log group** on selected group | Delete stream only → CLI |
| FilterLogEvents | **FilterLogEvents** — filter text on log group (optional stream) | — |

---

## CloudWatch Insights panel

Guide: [console.md](console.md) · API: [cloudwatch.md](cloudwatch.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| Run Logs Insights query | **StartQuery** + **GetQueryResults** — log group, time range, query, results table | — |
| Full CWLI language | Partial subset |  remainder |

---

## CloudWatch Metrics panel

Guide: [console.md](console.md) · API: [cloudwatch-metrics.md](cloudwatch-metrics.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List metrics | **ListMetrics** — namespace + metric selectors | — |
| View metric graph / statistics | **GetMetricStatistics** — last-hour table | — |
| PutMetricData | **Put metric data** dialog | — |
| GetMetricData | Metrics tab batch query | GetMetricStatistics |

---

## CloudWatch Alarms panel

Guide: [console.md](console.md) · API: [cloudwatch-alarms.md](cloudwatch-alarms.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List alarms | **DescribeAlarms** — alarm list + detail | — |
| Create / delete alarm | **Create alarm** + **Delete** | — |
| SNS action ARNs | **Notify on ALARM / OK / INSUFFICIENT_DATA** on create; **SNS actions** edit | — |
| Set alarm state | **Set state** dialog — **SetAlarmState** | — |
| Alarm history | Not in UI |  remainder |

---

## CloudWatch Dashboards panel

Guide: [console.md](console.md) · API: [cloudwatch-dashboards.md](cloudwatch-dashboards.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List dashboards | **ListDashboards** — dashboard name list | — |
| View dashboard definition | **GetDashboard** — ARN, last modified, JSON body | — |
| Create / update dashboard | **PutDashboard** — create dialog + **Edit JSON** | Widget rendering |
| Delete dashboard | **DeleteDashboards** — confirm | — |
| Widget rendering / live metrics | Not in UI | Body stored as opaque JSON |

---

## Cognito panel

Guide: [console.md](console.md) · API: [cognito.md](cognito.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List user pools | **ListUserPools** — pool selector | — |
| View pool | **DescribeUserPool** — id, ARN, status, created | — |
| App clients | **ListUserPoolClients** | — |
| Groups | **ListGroups** | — |
| JWKS | Link to `/{userPoolId}/.well-known/jwks.json` | — |
| List users | **ListUsers** — Users tab, pagination | — |
| User detail | **AdminGetUser** — attributes JSON (incl. `custom:*`) | — |
| Create user | **AdminCreateUser** form on Users tab | — |
| Set password | **AdminSetUserPassword** (permanent) | — |
| Confirm user | **AdminConfirmSignUp** when UNCONFIRMED | — |
| Enable / disable user | **AdminEnableUser** / **AdminDisableUser** | — |
| Delete user | Not in UI | Runtime lacks AdminDeleteUser |
| Create / delete pool or clients | Not in UI | CLI / Terraform (`examples/terraform/cognito`) |
| Hosted UI / View login pages | Not in UI | Out of scope (AWS managed login) |
| InitiateAuth token test | **Auth debugger** tab — InitiateAuth / AdminInitiateAuth | Optional DX only — not AWS Console parity; USER_SRP_AUTH → CLI |

---

## SNS panel

Guide: [console.md](console.md) · API: [sns.md](sns.md) · Peek: [admin-api.md](admin-api.md#get-_simulithv1snsmessages) · Lovable layout (2026-09)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| Topic table | **ListTopics** table (type, ARN, subscription count) | — |
| Subscriptions / publish / delivery log tabs | **ListSubscriptionsByTopic**, inline **Publish**, admin delivery log | — |
| Create topic / subscribe / publish | **CreateTopic**, **Subscribe** (SQS/Lambda pickers), **Publish** | — |
| Delete topic | **DeleteTopic** (confirm) | — |
| Delete subscription | **Unsubscribe** per subscription (confirm) | — |
| FIFO topics | **CreateTopic** type FIFO (name ends with `.fifo`) and **Publish** with message group id and deduplication id | High-throughput FIFO and content-based dedup stay on the API (`ContentBasedDeduplication`) |
| Subscription filter policy | Optional JSON on **Subscribe**; exact string match against publish message attributes | `anything-but`, prefix, numeric, exists, and message-body scope are rejected |

---

## SES panel

Guide: [console.md](console.md) · API: [ses.md](ses.md) · Peek: [admin-api.md](admin-api.md#get-_simulithv1sesoutbox)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List identities | **ListIdentities** + verification status | — |
| List templates | **ListTemplates** | — |
| Send test email | **SendEmail** / **SendTemplatedEmail** — captured to local outbox | — |
| Sent / captured mail | Admin **`/_simulith/v1/ses/outbox`** (local outbox) | Not an AWS SES API |
| Delete outbox message | Admin **`DELETE /_simulith/v1/ses/outbox?messageId=…`** + row delete in Console | Not an AWS SES API |
| Verify email identity | **VerifyEmailIdentity** — auto-verified locally | — |
| Delete identity | **DeleteIdentity** — confirm per row | — |
| Create template | **CreateTemplate** — name, subject, text/HTML | — |
| Delete template | **DeleteTemplate** — confirm per row | — |
| Real SMTP delivery | Not in UI | Explicitly out of scope (capture only) |

---

## EC2 panel

Guide: [console.md](console.md) · API: [vpc.md](vpc.md) (networking) · [ebs.md](ebs.md) (volumes)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List instances | **DescribeInstances** — Instances tab | — |
| Launch instance | **RunInstances** — subnet + SG from VPC panel data; **SSH** command when Docker sidecar port assigned | No placement groups |
| Terminate instance | **TerminateInstances** — stops sidecar container | — |
| EBS volumes | **DescribeVolumes** / **CreateVolume** / **DeleteVolume** / **AttachVolume** / **DetachVolume** — EBS volumes tab | No real block I/O |
| Session Manager shell | Not in UI | **StartSession** + plugin streaming on runtime; use [`aws ssm start-session`](../examples/aws-cli/ec2-ssm/) |
| Start / stop / reboot | Not in UI | Runtime has no Start/StopInstances |
| Key pairs | Browser-local demo tab | Runtime **ImportKeyPair** via API; Console tab still demo-only |

---

## VPC panel

Guide: [console.md](console.md) · API: [vpc.md](vpc.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List VPCs | **DescribeVpcs** — VPC selector | — |
| View subnets | **DescribeSubnets** (filtered by VPC) | — |
| Security groups + rules | **DescribeSecurityGroups** — ingress/egress summary | — |
| Create VPC / subnet / SG | Per-resource dialogs + **Create network** wizard-lite | Full Terraform `network-min` (IGW, routes) |
| Delete VPC resources | Row delete actions | Subnet/SG must be empty before VPC delete |
| Real ENI / network isolation | Not in UI | Metadata path only (see vpc.md) |

---

## RDS panel

Guide: [console.md](console.md) · API: [rds.md](rds.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List DB instances | **DescribeDBInstances** — instance selector | — |
| Instance detail + endpoint | Engine, status, subnet group, sidecar host:port | — |
| Create / delete DB instances | **CreateDBInstance** / **DeleteDBInstance** — postgres | mysql/mariadb disabled in UI |
| RDS Proxy list + targets + pool | **DescribeDBProxies** / **DescribeDBProxyTargets** — proxy selector | — |
| Create / delete DB proxy | **CreateDBProxy** / **DeleteDBProxy** — form + target registration | — |

---

## IAM panel

Guide: [console.md](console.md) · API: [iam.md](iam.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| Role browse | **ListRoles** table + **GetRole** detail | — |
| Attached managed policies | **ListAttachedRolePolicies** + **GetPolicy** document | Policy enforcement not simulated |
| Create RDS Proxy role | **CreateRole** + **CreatePolicy** + **AttachRolePolicy** bundle | — |
| Detach / delete role | **DetachRolePolicy** per policy; **DeleteRole** when no attachments | Inline **DeleteRolePolicy** via CLI |
| Trust / permission JSON | Assume-role + policy document viewers | Users/groups out of scope |

---

## KMS panel

Guide: [console.md](console.md) · API: [kms.md](kms.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List keys / aliases | **ListAliases** — alias selector | Keys without aliases → create alias or CLI |
| Key detail | **DescribeKey** by alias or key id | — |
| Create CMK + alias | **CreateKey** + optional **CreateAlias** | — |
| Schedule key deletion | **ScheduleKeyDeletion** — pending window 7–30 days | — |
| Encrypt / decrypt | Local round-trip (**Encrypt** / **Decrypt**) | Mock envelope — not AWS ciphertext |

---

## Route 53 panel

Guide: [console.md](console.md) · API: [route53.md](route53.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| Hosted zones list | **ListHostedZones** — zone selector | — |
| Create hosted zone | **CreateHostedZone** form | Private zone UI deferred |
| Record sets list | **ListResourceRecordSets** — filterable list in zone | — |
| UPSERT A / CNAME | **ChangeResourceRecordSets** UPSERT | — |
| Delete record set | **ChangeResourceRecordSets** DELETE (confirm; NS/SOA not deletable) | — |
| DNS resolution | Not applicable | Local metadata stub only |

---

## ACM panel

Guide: [console.md](console.md) · API: [acm.md](acm.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| Certificates list | **ListCertificates** — cert selector | — |
| Request certificate | **RequestCertificate** (DNS validation) | Email validation deferred |
| Certificate detail | **DescribeCertificate** — domain, status, validation options | — |
| Certificate tags | **ListTagsForCertificate** — read-only tag list on describe | Add/remove tags deferred (runtime) |
| Delete certificate | **DeleteCertificate** — confirm dialog | — |
| Validation | Local stub notice | Not a real CA or DNS resolver |

---

## CloudFront panel

Guide: [console.md](console.md) · API: [cloudfront.md](cloudfront.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| Distributions list | **ListDistributions** — distribution selector | — |
| Distribution detail | **GetDistribution** + **GetOriginAccessControl** | — |
| Create OAC + distribution | **CreateOriginAccessControl** + **CreateDistribution** forms | — |
| Delete distribution | **DeleteDistribution** (If-Match from **GetDistribution**; confirm) | — |
| Edge caching | Not applicable | Local metadata stub only |

---

## Verify panel

Guide: [console.md](console.md) · Schema: [compatibility.md](compatibility.md) · CI artifacts: [compatibility.md — CI](compatibility.md#continuous-integration-github-actions)

| Flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| View local verify report | **Upload** `.simulith/verify-last.json` or paste JSON | — |
| View CI parity smoke JSON | **Upload** `verify-{dynamodb,sqs,ssm,s3}.json` or `verify-docker-*.json` from artifact zip | Live GitHub artifact URL fetch — auth/CORS |
| Structured parity diff | **Upload** report with `diffDetail` — table Path / AWS / Simulith | — |
| Run verify from UI | Not in UI | CLI `simulith verify` or CI pipeline |
| HTML diff report | Not in UI | `simulith report --output-html` CLI |

---

## Cross-cutting (Console product)

| Topic | Simulith Console | Gap / backlog |
| --- | --- | --- |
| Same-origin `/runtime` + `/_simulith` proxy | Shipped (nginx / Vite) | — |
| Snapshot save/restore UI | CLI + admin API only | Optional UI (no FW yet) |
| Verify / CI parity report in UI | **File upload** + scenario table (`/verify`) | Live verify run; GitHub URL fetch |
| Single-port demo (one URL) | **`docker-compose.all-in-one.yml`** — Console on `:9080` only | Optional runtime-port overlay for `:4566` |
| X-Ray | Not in scope | Expansion service |

---

## CloudFormation panel

Guide: [console.md](console.md) · API: [cloudformation.md](cloudformation.md)

| AWS Console flow | Simulith Console | Gap / backlog |
| --- | --- | --- |
| List stacks | **ListStacks** — stack selector | — |
| Stack overview | **DescribeStacks** — status, params | — |
| Resources | **ListStackResources** | — |
| Events | **DescribeStackEvents** | — |
| Template | **GetTemplate** — JsonBlock view | — |
| Create / update / delete stack | **CreateStack** / **UpdateStack** / **DeleteStack** — JSON template + parameters | No template designer wizard |

---

## Out of scope (Console)

- Full AWS Console feature parity (wizards, dashboards, alarms, tags UI for every resource)
- Services beyond shipped set (ECS, …)
- Multi-account, multi-region, SSO
- Replacing AWS CLI/SDK for automation or CI

---

## Active Console backlog (AWS Console parity)

**Rule:** all shipped panels.

**Shipped through** (Alarms create/delete). wires Lambda **Monitor** tab.

| Priority | Panel | Gap (next) | Clase |
| --- | --- | --- | --- |
| optional | Cognito | ~~ InitiateAuth debugger~~ | T5 DX shipped |

**Fase 7b** ✅.

---

## Maintenance

Update this overview when:

- Shipping or removing a **Console panel** capability ([`console.md`](console.md) same PR).
- Closing an that changes Console UX.
- Changing smoke coverage (`run-console-v2-smoke.mjs`).

**Do not** duplicate API operation tables here — link to [`compatibility-matrix.md`](compatibility-matrix.md) and [`aws-parity-overview.md`](aws-parity-overview.md).

On ship, update **one line** in [`aws-parity-overview.md`](aws-parity-overview.md) Console summary (executive cross-link only).

---

## Related

- [console.md](console.md) — run, architecture, troubleshooting
- [aws-parity-overview.md](aws-parity-overview.md) — API / Terraform executive summary
- [compatibility-matrix.md](compatibility-matrix.md) — HTTP operation truth table
- [admin-api.md](admin-api.md) — seed, reset, peek routes
