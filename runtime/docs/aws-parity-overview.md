# AWS parity overview — Simulith

Consolidated view of **Simulith vs AWS** for **twenty-four** shipped services: what is **implemented**, what is **missing**, **coverage percentages**, and **Terraform** status.

> **Audience:** evaluators comparing Simulith to AWS at scale. **Developers** can use [compatibility-matrix.md](compatibility-matrix.md) and service guides for day-to-day work.

> **Important:** **Tier A %** = **`available / ref`** on a curated op list per service ([methodology](#tier-a-methodology-standard)) — the **reliable** progress metric. **Tier B** is **indicative only** ([methodology](#tier-b-indicative-not-audited)) — do not treat as precise AWS parity.

> **Console panels:** [console.md](console.md) · **Operation × verify:** [compatibility-matrix.md](compatibility-matrix.md)  

Last updated: 2026-11-24 (Auto Scaling Groups + Launch Templates).

---

## Which number should I use?

| Question | Where to look | Reliable? |
| --- | --- | --- |
| Did we ship what we promised for POC / Terraform / workers? | **Tier A** — `% (available / ref)` in the table below | **Yes** — enumerated per service |
| Does a curated scenario exist? | **Verify** column + **[Verify depth](#verify-depth-scenario-coverage)** | **Yes** — scenario coverage (262/262). CI smoke does not compare to AWS |
| Does behavior match real AWS? | A recorded full parity run (no `--skip-aws`) — [Confirmed against AWS](#confirmed-against-aws) | **Only for that run** — not the verify column and not CI |
| How much of a service is scenario-backed, not just shipped? | **[Verify depth](#verify-depth-scenario-coverage)** — `% (ops with verify / ops)` | **Yes** — derived from the scenario map; coverage, not an AWS match |
| How much of the full AWS API catalog exists? | **AWS catalog scale** (Tier B) | **Indicative only** — see [Tier B methodology](#tier-b-indicative-not-audited) |
| Are Console, seed, and public docs done? | [Expansion surfaces](#expansion-surfaces-service-readiness) | **Yes** — checklist |
| Why **23** matrix areas but **21** AWS verify in the Total row? | Executive **Verify scenarios** column (coverage, not a CI match) | **Yes** — **21** areas have scenarios that can compare to AWS; CI still runs smoke. **EBS** and **Cost Explorer** are **Simulith-only** (`verify ec2`, `verify cost`) |

**Rule of thumb:** trust **Tier A** for what shipped and **verify depth** for scenario coverage. Treat a match to AWS as true only where [Confirmed against AWS](#confirmed-against-aws) records a run. Tier B bands are rough context, not a sales percentage.

---

## Executive summary

| Service | API ops **available** | Verify scenarios (`simulith verify`) | Tier A coverage* | AWS catalog scale† |
| --- | ---: | ---: | ---: | ---: |
| **DynamoDB** | 18 | 18 / 18 (100%) | **100%** (17 / 17) | medium (~38%‡) |
| **SQS** | 19 | 19 / 19 (100%) | **100%** (15 / 15) | medium–high (~64%‡) |
| **SSM** (Parameter Store + Session bridge) | 15 | 14 / 15 ops in matrix (`verify ssm` + `verify ec2` `ec2-ssm-session-control`) | **100%** (10 / 10) | high (~83%‡) |
| **S3** | 23 | 11 / 11 scenarios (missing bucket) | **100%** (9 / 9 ref) | medium (~50%‡) |
| **Lambda** | 22 | 10 / 10 scenarios | **100%** (7 / 7 Tier A) | low (~29%‡) |
| **API Gateway** | 14 | 5 / 5 scenarios | **100%** (4 / 4 Tier A) | low (~18%‡) |
| **Secrets Manager** | 6 | 3 / 3 scenarios | **100%** (4 / 4) | low (~5%‡) |
| **Cognito** | 27 | 5 / 5 scenarios | **100%** (20 / 20) | **low subset** |
| **SES** | 4 | 2 / 2 scenarios | **100%** (12 / 12) | **low subset** |
| **SNS** | 10 | 3 / 3 scenarios (DisplayName) | **100%** (10 / 10) | **low subset** |
| **EventBridge** | 8 | 5 / 5 scenarios | **100%** (16 / 16) | **low subset** |
| **CloudWatch Logs** | 6 | 5 / 5 scenarios | **100%** (6 / 6) | **low subset** |
| **CloudWatch Metrics** | 8 | 3 / 3 scenarios | **100%** (4 / 4) | **low subset** |
| **VPC** | 13 | 5 / 5 scenarios | **100%** (17 / 17) | **low subset** |
| **Auto Scaling (EC2 capacity)** | 4 | Simulith-only — `simulith verify ec2` `autoscaling-launch-template-group` | **100%** (4 / 4) | **low subset** |
| **RDS** | 9 | 2 / 2 scenarios | **100%** (17 / 17) | **low subset** |
| **IAM** | 7 | 7 / 7 scenarios (missing role) | **100%** (9 / 9) | **low subset** |
| **KMS** | 15 | 3 / 3 scenarios (UpdateAlias) | **100%** (12 / 12) | **low subset** |
| **Route 53** | 7 | 2 / 2 scenarios | **100%** (7 / 7) | **low subset** |
| **ACM** | 5 | 3 / 3 scenarios | **100%** (5 / 5) | **low subset** |
| **CloudFront** | 12 | 5 / 5 scenarios | **100%** (9 / 9) | **low subset** |
| **CloudFormation** | 7 | 4 / 4 scenarios (nested; EC2 ASG) | **100%** (6 / 6 control plane + resources subset) | **low subset** |
| **EBS (EC2 API)** | 2 | 2 / 2 scenarios (metadata-only; `verify ec2`) | **100%** (5 / 5) | **low subset** |
| **Cost Explorer (local estimate)** | 1 | Simulith-only — `simulith verify cost` (3 scenarios) | **100%** (1 / 1) | **low subset** |
| **Total** | **262** | **24** matrix areas — **21** AWS scenario-backed · **3** Simulith-only | **~100%** Tier A (226 / 226 ref) | — |

\* **Tier A — POC / IaC / worker patterns:** `% (available / ref)` on a **curated, enumerated op list** per service ([methodology](#tier-a-methodology-standard)). **Use this for progress.**

† **AWS catalog scale (Tier B — indicative):** rough sense of Simulith vs the **full AWS API surface**. **Not CI-gated; denominators are manual estimates** (Foundation) or **not audited** (expansion → **low subset** only). See [Tier B methodology](#tier-b-indicative-not-audited).

‡ Foundation / B1–B4 only: legacy **`~NN% (available / ~catalog)`** from a one-time manual pass (~45 DynamoDB ops, ~22 SQS, …). Treat as **order-of-magnitude**, not a contract.

**How to read progress:** **Tier A** = committed eval/IaC ops shipped · **Verify** = scenario coverage (CI is Simulith-only smoke) · **Confirmed against AWS** = a recorded full-parity run · **Tier B** = rough catalog context only · [Expansion surfaces](#expansion-surfaces-service-readiness) = Terraform / Console / seed / docs.

**Lambda expansion:** complete (v0.15.0–v0.23.0). **API Gateway B3:** complete (v0.24.0–v0.30.0). **Secrets Manager B4:** complete (v0.31.0–v0.36.0). Seed demo secret **`demo-secret`** in default fixture.

---

## Tier A methodology (standard)

Same rules as Foundation (DynamoDB / SQS / SSM) and expansion B1–B4 (S3 / Lambda / API Gateway / Secrets Manager).

| Rule | Detail |
| --- | --- |
| **Unit** | Individual **AWS API operation names** (not matrix row groups, not Console flows) |
| **Reference set** | Enumerated per service below; open gaps stay in the set with in `future-work/` |
| **Numerator** | Ops in the set marked **available** in [`compatibility-matrix.md`](compatibility-matrix.md) |
| **Denominator** | Total ops in that service’s Tier A list (includes P2/P3 deferrals still counted, e.g. FIFO, `SignUp`) |
| **Display** | **`NN% (available / ref)`** — e.g. **93% (14 / 15)** |
| **≠ AWS parity** | Full AWS catalog → [Tier B](#tier-b-indicative-not-audited) (indicative bands only) |

When shipping a **new service**, add the Tier A table to `future-work/<svc>/README.md` and this overview in the same PR. Tier B: label **low subset** until a catalog denominator is audited (optional future).

---

## Confirmed against AWS

CI does not compare responses to AWS. A full parity run (no `--skip-aws`) on 2026-12-11 — region `us-east-1`, Simulith `http://127.0.0.1:4570` — passed for DynamoDB 6/6, SQS 13/13, SSM 10/10, SNS 2/2, Secrets Manager 3/3, S3 10/10, EventBridge 5/5, and CloudWatch Logs 9/9. Other services have verify scenarios; AWS confirmation is per run, not the CI default.

## Verify depth (scenario coverage)

**Tier A says what Simulith ships; depth says how much of it a scenario exercises.** Depth is scenario coverage (262/262), including KMS `UpdateAlias` and SNS `SetTopicAttributes`. It is not a count of responses confirmed against AWS. CI smoke (`ci-verify-smoke.sh`, `--skip-aws`) runs those scenarios without that comparison. Read Tier A, depth, and [Confirmed against AWS](#confirmed-against-aws) as three different facts.

| Rule | Detail |
| --- | --- |
| **Depth** | Available rows named in `runtime/internal/verify/opmap/coverage.json` ÷ available rows for that service in [`compatibility-matrix.md`](compatibility-matrix.md) |
| **Unit** | **Matrix rows** — same unit as *API ops available* above, not the individual op names Tier A counts |
| **Bar** | **≥ 5 operations with verify** (or all of them, when a service publishes fewer than 5) **and** depth **≥ 60%** |
| **Why both** | The count alone passes services that are broad and thinly tested: CloudFront clears 5 operations at 42% depth |
| **Source** | Generated from `internal/verify/opmap/coverage.json` by `runtime/scripts/check-verify-depth.py` — CI fails on hand edits |

The bar approximates the “verify for the **top 5 ops**” rule in the AWS top-services gap study. Scenario **counts** are not comparable across services — one Cognito scenario drives six operations, one SQS scenario drives one — which is why depth is measured on operations.

<!-- BEGIN generated: verify-depth -->

| Service | Ops | With verify | Depth | Bar |
| --- | ---: | ---: | ---: | --- |
| DynamoDB | 18 | 18 | **100%** | yes |
| SQS | 19 | 19 | **100%** | yes |
| SSM | 15 | 15 | **100%** | yes |
| S3 | 23 | 23 | **100%** | yes |
| Lambda | 22 | 22 | **100%** | yes |
| API Gateway | 14 | 14 | **100%** | yes |
| Secrets Manager | 6 | 6 | **100%** | yes |
| Cognito | 27 | 27 | **100%** | yes |
| SES | 4 | 4 | **100%** | yes |
| SNS | 10 | 10 | **100%** | yes |
| EventBridge | 8 | 8 | **100%** | yes |
| CloudWatch Logs | 6 | 6 | **100%** | yes |
| CloudWatch Metrics | 8 | 8 | **100%** | yes |
| VPC | 13 | 13 | **100%** | yes |
| Auto Scaling (EC2 capacity) | 4 | 4 | **100%** | yes |
| RDS | 9 | 9 | **100%** | yes |
| IAM | 7 | 7 | **100%** | yes |
| KMS | 15 | 15 | **100%** | yes |
| Route 53 | 7 | 7 | **100%** | yes |
| ACM | 5 | 5 | **100%** | yes |
| CloudFront | 12 | 12 | **100%** | yes |
| CloudFormation | 7 | 7 | **100%** | yes |
| EBS (EC2 API) | 2 | 2 | **100%** | yes |
| Cost Explorer (local estimate) | 1 | 1 | **100%** | yes |
| **Total** | **262** | **262** | **~100%** | **24 / 24 at bar** |

<!-- END generated: verify-depth -->

**Services below the bar** keep a follow-up in their area backlog.

---

## Tier B (indicative — not audited)

Tier B answers: **roughly how much of AWS’s full API catalog does Simulith cover?** Today this is **not** a reliable metric — document it for context only.

| Issue | Detail |
| --- | --- |
| **No mechanical source** | Unlike Tier A, Tier B is **not** computed from [`compatibility-matrix.md`](compatibility-matrix.md) + Smithy in CI |
| **Foundation / B1–B4** | Legacy **`~NN%`** used manual catalog guesses (~45 DynamoDB ops, ~22 SQS, ~12 SSM, ~40 S3, …) from a one-time review — **order-of-magnitude** |
| **Expansion services** | Placeholder **`~300`** denominators were **never audited** — removed from the executive table; use **low subset** instead |
| **Numerator inconsistency** | “API ops available” counts **matrix rows**, while Tier A counts **individual operation names** — Tier B % mixed both; do not reconcile |
| **What to trust** | **Tier A `(available / ref)`**, **verify scenarios**, and the **compatibility matrix** — not Tier B % |

**Future (optional):** script against vendored Smithy / AWS API models per service to replace bands with audited denominators — same rigor as Tier A.

---

## Expansion surfaces (service readiness)

Per-service checklist beyond raw API counts — same **seven surfaces**.

| Service | Tier A API | Verify | Terraform | Console | Seed | Docs sync |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| **DynamoDB** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **SQS** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **SSM** | 90% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **S3** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Lambda** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **API Gateway** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Secrets Manager** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Cognito** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **SES** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **SNS** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **EventBridge** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **CloudWatch Logs** | 100% | ✅ | ✅ | ✅ | — | — |
| **CloudWatch Metrics** | 100% | ✅ | ✅ | ✅ | — | — |
| **VPC** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **RDS** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **IAM** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **KMS** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Route 53** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **ACM** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **CloudFront** | 100% | ✅ | ✅ | ✅ | ✅ | ✅ |
| **CloudFormation** | 100% | — | — | ✅ | — | ✅ |

**Legend:** ✅ shipped · ⏳ open in `future-work/` (expansion depth) · **—** not applicable (e.g. CFN has no Terraform green path or seed fixture; Serverless green path in [serverless-integration.md](serverless-integration.md); verify tracked as).

**Tier A aggregate:** **~100% (226 / 226 ref)** across 24 services — derived from the executive summary above by `runtime/scripts/check-tier-a-aggregate.py`; do not edit by hand.

---

## How to read the tables

| Column | Meaning |
| --- | --- |
| **Available** | HTTP handler shipped — see service guide for documented limits |
| **Verify** | Curated scenario exists. CI runs it as Simulith-only smoke. Matching AWS is a separate full-parity run |
| **Gap** | Not implemented; often tracked as in future-work |
| **Partial** | Works for Terraform/CLI subset with documented deviations |

---

## DynamoDB

Guide: [dynamodb.md](dynamodb.md)

### Implemented (functional)

| Category | Operations |
| --- | --- |
| Table lifecycle | CreateTable, DescribeTable, ListTables, DeleteTable, UpdateTable |
| Items | PutItem, **BatchWriteItem**, **BatchGetItem**, **TransactWriteItems**, **TransactGetItems**, GetItem, UpdateItem, DeleteItem, Query, Scan |
| Tags | TagResource, UntagResource, ListTagsOfResource |
| Streams | ListStreams, DescribeStream, GetShardIterator, GetRecords — one open shard |

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Streams multi-shard, retention trim | P3 |
| DynamoDB Streams → Lambda (ESM + poller) | P3 shipped initial |
| TTL, export/import, real PITR restore | P3 |

### Tier A reference set (17 ops)

17 **available** = **100%** Tier A DynamoDB coverage.

---

## SQS

Guide: [sqs.md](sqs.md)

### Implemented (functional)

CreateQueue (standard, idempotent), SendMessage, SendMessageBatch, ReceiveMessage (long poll), DeleteMessage, DeleteMessageBatch, GetQueueAttributes, GetQueueUrl, ListQueues, DeleteQueue, **PurgeQueue**, **ChangeMessageVisibility** (batch), SetQueueAttributes, **ListDeadLetterSourceQueues**, **StartMessageMoveTask**, **TagQueue** / **UntagQueue** / **ListQueueTags**.

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| ~~FIFO queues~~ | — |
| TagQueue / ListQueueTags | — |

**Admin peek (non-AWS route):** `GET /_simulith/v1/sqs/messages` — shipped; used for local debug, not AWS API parity.

### Tier A reference set (15 ops)

19 **available** = **100%** Tier A (15 / 15 ref). **`simulith verify sqs`** — 14 scenarios including **`queue-tags`**, **`dlq-redrive`**, and **`missing-queue`**.

---

## SSM Parameter Store

Guide: [ssm.md](ssm.md)

### Implemented (functional)

PutParameter, GetParameter, DeleteParameter, **DeleteParameters**, GetParameters, GetParametersByPath, DescribeParameters (supported filters), **AddTagsToResource**, **RemoveTagsFromResource**, **ListTagsForResource**. **Session Manager (EC2 sidecar):** DescribeInstanceInformation, GetConnectionStatus, StartSession, TerminateSession, DescribeSessions (control plane; DescribeSessions verified).

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Full ParameterFilters / labels | P3 |
| Runnable SDK samples (Go/Node/Python) | DX |

### Tier A reference set (10 ops)

10 **available** — Parameter Store Tier A ops plus **DescribeParameters** `Name` + **`Type`** filters; labels / advanced filters remain P3.

---

## Terraform vs Simulith

Guide: [terraform-integration.md](terraform-integration.md) · Examples: [`../examples/terraform/`](../examples/terraform/)

### Green path matrix

| Module | Apply | Destroy | Notes |
| --- | --- | --- | --- |
| [`dynamodb/music/`](../examples/terraform/dynamodb/music/) | Green | Green | CreateTable, DescribeTable, DeleteTable |
| [`dynamodb/user-table/`](../examples/terraform/dynamodb/user-table/) | Green | Green | PK + 2 GSIs, tags, SSE, PITR metadata (`environment=dev` default) |
| [`sqs/`](../examples/terraform/sqs/) | Green | Green | DeleteQueue tombstone; destroy ~60–90s — [README](../examples/terraform/sqs/README.md) |
| [`ssm/`](../examples/terraform/ssm/) | Green | Green | Put/Get/Describe/Delete; `-parallelism=1` |
| [`ssm/parameters/`](../examples/terraform/ssm/parameters/) | Green | Green | `/SIMULITH/DEV/*`; `dev.tfvars` / `dev.aws.tfvars` |
| [`s3/`](../examples/terraform/s3/) | Green | Green | 1 bucket + 2 objects; `s3_use_path_style = true` |
| [`lambda/`](../examples/terraform/lambda/) | Green | Green | 1 function + 1 queue + 1 ESM; `endpoints { lambda, sqs }` |

### Terraform — still pending

| Item | Impact |
| --- | --- |
| Terraform CI job (apply/destroy in GitHub Actions) | Repeatable IaC smoke |
| Import for SQS queues | Secondary workflows |
| Prod-only `.example` files (GSI prod, FIFO, SSE) | Expect partial — not green without reading limits |

DynamoDB **import** for tables and SSM **import** for parameters are **documented**. SQS import remains secondary.

---

## Console vs AWS Console

**Full panel-by-panel analysis:** [`console.md`](console.md).

Simulith Console (Verify panel + all-in-one Compose) ships panels through **IAM** plus verify import (~**60 / 60** reference flows — see [`console.md`](console.md)).

---

## S3

Guide: [s3.md](s3.md)

### Implemented (functional)

CreateBucket (idempotent), ListBuckets, DeleteBucket (empty), PutObject, GetObject, HeadObject, DeleteObject, CopyObject, DeleteObjects (batch), ListObjects (v1 marker), ListObjectsV2 (prefix, max-keys, continuation-token), **ListObjectVersions** (current object version IDs), **multipart upload** (CreateMultipartUpload, UploadPart, CompleteMultipartUpload, AbortMultipartUpload), bucket versioning / SSE-S3 / lifecycle / tagging config, **bucket CORS** (Put/Get/Delete).

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| SSE-KMS | P3 |
| Noncurrent version history / delete markers | P3 |

### Tier A reference set (9 ops)

CreateBucket, ListBuckets, DeleteBucket, PutObject, GetObject, HeadObject, DeleteObject, ListObjectsV2, Put/Get bucket versioning.

9 **available** = **100%** Tier A S3 (9 / 9). CopyObject / DeleteObjects / multipart / SSE-S3 / lifecycle / tagging are shipped extras outside this ref set.

---

## Lambda

Guide: [lambda.md](lambda.md)

### Implemented

CreateFunction, ListFunctions, GetFunction, DeleteFunction, InvokeFunction (sync + async Event), UpdateFunctionCode, **UpdateFunctionConfiguration** (`VpcConfig` subnets + security groups), **SQS Event Source Mapping** (Create/List/Get/Delete + background poll), **Function URLs**, **Lambda Layers** (publish/list/get/delete + `Layers` on CreateFunction). Default seed includes **`demo-fn`**.

Metadata in SQLite (`lambda_functions`, `lambda_event_source_mappings`, `lambda_layer_versions`). Function zip at `{data-dir}/lambda/{name}/code.zip`; layer zips at `{data-dir}/lambda/layers/{name}/{version}/code.zip`.

**ESM poller:** enabled mappings poll SQS every ~1s, invoke target function with `Records` batch, delete messages on success.

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Aliases, versions, Go runtime | P3 |

**Shipped:** async invoke (`InvocationType: Event`) and Function URLs.

**Shipped:** Lambda Layers (`PublishLayerVersion`, layer CRUD, `Layers` on CreateFunction, nodejs `NODE_PATH` on invoke). **:** python `PYTHONPATH` on invoke.

**Shipped:** `VpcConfig` on CreateFunction / UpdateFunctionConfiguration; invoke reachability to RDS Proxy endpoint (`127.0.0.1:<port>`) when VpcConfig set. Terraform [`examples/terraform/lambda-vpc-rds/full-stack-min/`](../examples/terraform/lambda-vpc-rds/full-stack-min/). No real ENI — metadata + host-network invoke path.

### Tier A reference set (7 ops)

7 **available** = **100%** Tier A Lambda coverage.

---

## API Gateway

Guide: [apigateway.md](apigateway.md)

### Implemented

CreateRestApi, GetRestApis, GetRestApi, DeleteRestApi, CreateResource, PutMethod, PutIntegration (`AWS_PROXY`), CreateDeployment, CreateStage, stage HTTP invoke (`/_user_request_/` → Lambda). `simulith verify apigateway`, Terraform green path, Console panel (including **CreateRestApi** dialog), default seed REST API **`demo-api`** (stage `dev` → `demo-fn`). SQLite `apigateway_*` tables. SigV4 `apigateway` for management; invoke path without SigV4.

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| HTTP API (v2), authorizers, custom domains | P3 |

Management + stage invoke operations — see [apigateway.md](apigateway.md) and [compatibility-matrix.md](compatibility-matrix.md).

---

## Secrets Manager

Guide: [secretsmanager.md](secretsmanager.md)

### Implemented

CreateSecret, DescribeSecret, PutSecretValue, GetSecretValue, ListSecrets, DeleteSecret, GetResourcePolicy stub (plain `SecretString`). **TagResource / UntagResource** with `Tags` on DescribeSecret and ListSecrets (Terraform tags on multi-root `03-secrets`; ListSecrets tags). `simulith verify secretsmanager` (3 scenarios). Terraform green path [`examples/terraform/secretsmanager/`](../examples/terraform/secretsmanager/). Console panel `/secretsmanager`. Default seed secret **`demo-secret`**. SQLite `secretsmanager_secrets`. SigV4 `secretsmanager` + `X-Amz-Target: SecretsManager.*`.

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Console, seed | — |
| Rotation, resource policies, KMS CMK | P3 |

See [secretsmanager.md](secretsmanager.md) for limits.

---

## Cognito

Guide: [cognito.md](cognito.md)

### Implemented

CreateUserPool, DescribeUserPool, ListUserPools, DeleteUserPool, UpdateUserPool; UserPoolClient CRUD; **UpdateUserPoolClient**; **AddCustomAttributes** + **SchemaAttributes** on describe; **ListUsers**; Group CRUD; UserPoolDomain CRUD (metadata); JWKS GET `/{userPoolId}/.well-known/jwks.json`. AdminCreateUser, AdminGetUser, AdminSetUserPassword, AdminConfirmSignUp, AdminEnableUser, AdminDisableUser, AdminInitiateAuth (RS256 Access/Id tokens). **InitiateAuth** / **RespondToAuthChallenge** (USER_PASSWORD_AUTH, USER_SRP_AUTH). **SignUp**, **ConfirmSignUp**, **ForgotPassword**, **ConfirmForgotPassword**, **ChangePassword**. **Lambda triggers** PreSignUp + PostConfirmation on admin + public signup lifecycle. **User pool MFA config** SetUserPoolMfaConfig / GetUserPoolMfaConfig. **User pool tags** TagResource / UntagResource / ListTagsForResource (verified). Terraform green path [`examples/terraform/cognito/`](../examples/terraform/cognito/). **`simulith verify cognito`** (4 scenarios). Console panel `/cognito`. Default seed pool **`demo-pool`**. Product messaging + docs sync.

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Console / seed / messaging | P1–P2 |
| Hosted UI / OAuth | P3 |

### Tier A reference set (20 ops)

| Operation | Tier A | Status |
| --- | ---: | --- |
| CreateUserPool, DescribeUserPool, DeleteUserPool | ✓ | available |
| CreateUserPoolClient, ListUserPoolClients, DeleteUserPoolClient | ✓ | available |
| CreateGroup, GetGroup, ListGroups, DeleteGroup | ✓ | available |
| JWKS `GET /.well-known/jwks.json` | ✓ | available |
| AdminCreateUser, AdminGetUser, AdminSetUserPassword, AdminConfirmSignUp | ✓ | available |
| AdminEnableUser, AdminDisableUser, AdminInitiateAuth | ✓ | available |
| **SignUp**, **ConfirmSignUp** | ✓ | available |

20 **available** = **100%** Tier A Cognito (20 / 20). Shipped extras (ListUserPools, UpdateUserPool, UpdateUserPoolClient, AddCustomAttributes, ListUsers, UserPoolDomain, InitiateAuth, ForgotPassword, ChangePassword, Lambda triggers, Set/Get UserPoolMfaConfig, TagResource / UntagResource / ListTagsForResource) include ops outside this ref set.

---

## SES

Guide: [ses.md](ses.md)

### Implemented

VerifyEmailIdentity, DeleteIdentity, ListIdentities, GetIdentityVerificationAttributes; CreateTemplate / GetTemplate / UpdateTemplate / DeleteTemplate / ListTemplates; SendEmail / SendTemplatedEmail / SendRawEmail (local outbox). Terraform green path [`examples/terraform/ses/`](../examples/terraform/ses/). **`simulith verify ses`** (2 scenarios). Console panel `/ses`. Default seed identity **`demo@simulith.local`** + template **`demo-template`**. Product messaging + docs sync.

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Seed demo identity/template | P2 |
| Public messaging (landing/Hub) | P2 |
| Public docs sync (mirror smoke) | P2 |

### Tier A reference set (12 ops)

VerifyEmailIdentity, DeleteIdentity, ListIdentities, GetIdentityVerificationAttributes; CreateTemplate, GetTemplate, UpdateTemplate, DeleteTemplate, ListTemplates; SendEmail, SendTemplatedEmail, SendRawEmail.

12 **available** = **100%** Tier A SES (12 / 12).

---

## SNS

Guide: [sns.md](sns.md)

### Implemented

CreateTopic, DeleteTopic, ListTopics, GetTopicAttributes, SetTopicAttributes, Publish, Subscribe, GetSubscriptionAttributes, Unsubscribe, ListSubscriptionsByTopic. **FIFO topics** and subscription **FilterPolicy** exact string match. Publish fan-out to **Lambda** (async) and **SQS** subscriptions. Terraform green path [`examples/terraform/sns/`](../examples/terraform/sns/). **`simulith verify sns`** (3 scenarios). Wired on `:4566` Query API; SQLite `sns_topics` / `sns_subscriptions` / `sns_messages`. CloudWatch alarm actions publish to SNS. Default seed topic **`demo-alarm`**.

### Tier A reference set (10 ops)

CreateTopic, DeleteTopic, ListTopics, GetTopicAttributes, SetTopicAttributes, Publish, Subscribe, GetSubscriptionAttributes, Unsubscribe, ListSubscriptionsByTopic.

10 **available** = **100%** Tier A SNS (10 / 10).

---

## EventBridge

Guide: [eventbridge.md](eventbridge.md)

### Implemented

PutRule, DeleteRule, DescribeRule, ListRules, EnableRule, DisableRule, PutTargets, RemoveTargets, ListTargetsByRule; **PutEvents** on default and custom buses with event-pattern rules → Lambda; **CreateEventBus** / **DeleteEventBus** / **DescribeEventBus** / **ListEventBuses**; **archive CRUD + replay**; **Schemas registry + discoverer** REST subset; schedule poller → Lambda InvokeSync. Terraform green path [`examples/terraform/eventbridge/`](../examples/terraform/eventbridge/). **`simulith verify eventbridge`** (5 scenarios).

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Console panel | P1 |

### Tier A reference set (16 ops)

PutRule, DeleteRule, DescribeRule, ListRules, EnableRule, DisableRule, PutTargets, RemoveTargets, ListTargetsByRule, PutEvents; CreateEventBus, DeleteEventBus, DescribeEventBus, ListEventBuses; CreateArchive, DescribeArchive, ListArchives, UpdateArchive, DeleteArchive, StartReplay, DescribeReplay, ListReplays, CancelReplay.

16 **available** = Tier A EventBridge core + custom buses + archive/replay.

---

## CloudWatch Logs

Guide: [cloudwatch.md](cloudwatch.md)

### Implemented

CreateLogGroup, DeleteLogGroup, DescribeLogGroups, CreateLogStream, DescribeLogStreams, PutLogEvents, **GetLogEvents**, **FilterLogEvents**, **StartQuery** / **GetQueryResults** / **StopQuery** (CWLI subset); CFN `AWS::Logs::LogGroup` real resource. Terraform green path [`examples/terraform/cloudwatch/`](../examples/terraform/cloudwatch/). **`simulith verify cloudwatch`** (5 scenarios). Console `/cloudwatch` panels (**Logs**, **Metrics**, **Alarms**, **Insights**). Seed **`/aws/lambda/demo-fn`**. Product messaging + docs sync.

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Logs Insights (full CWLI) | P3 |
| Public docs sync (mirror smoke) | P2 |

### Tier A reference set (6 ops)

CreateLogGroup, DeleteLogGroup, DescribeLogGroups, CreateLogStream, DescribeLogStreams, PutLogEvents.

6 **available** = **100%** Tier A CloudWatch Logs (6 / 6). Matrix groups some rows; executive summary counts **6 matrix rows** — see [compatibility-matrix.md](compatibility-matrix.md).

---

## CloudWatch Metrics

Guide: [cloudwatch-metrics.md](cloudwatch-metrics.md)

### Implemented

PutMetricData, ListMetrics, GetMetricStatistics, **GetMetricData**. **Dashboards CRUD** — PutDashboard, GetDashboard, ListDashboards, DeleteDashboards (see [cloudwatch-dashboards.md](cloudwatch-dashboards.md)). Terraform green path [`examples/terraform/cloudwatch-metrics/`](../examples/terraform/cloudwatch-metrics/). **`simulith verify cloudwatch-metrics`** (3 scenarios).

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Alarms depth / dashboard rendering | P3 |

### Tier A reference set (4 ops)

PutMetricData, ListMetrics, GetMetricStatistics, GetMetricData.

4 **available** = **100%** Tier A CloudWatch Metrics (4 / 4). See [compatibility-matrix.md](compatibility-matrix.md).

---

## VPC (EC2 networking)

Guide: [vpc.md](vpc.md)

### Implemented

CreateVpc / DescribeVpcs / DeleteVpc / ModifyVpcAttribute / DescribeVpcAttribute; CreateSubnet / DescribeSubnets / DeleteSubnet; CreateSecurityGroup + ingress/egress rules; **CreateLaunchTemplate / DescribeLaunchTemplates / DeleteLaunchTemplate** (SQLite); **RunInstances / TerminateInstances / DescribeInstances / DescribeAvailabilityZones** (metadata-only compute; SSH sidecar); IGW attach/detach; **Elastic IP** (AllocateAddress / Describe / Disassociate / Release); **NAT Gateway** (Create/Describe/Delete — stub ENI + documentation-range public IP; no packet NAT); **Network ACLs** (default + custom metadata — no packet filter); route tables + routes (`GatewayId` or `NatGatewayId`) + associations; gateway VPC endpoints (S3/DynamoDB metadata); **Interface VPC endpoints** (subnet/SG/private DNS + stub ENI/DNS entries — no PrivateLink data plane); CreateTags / DescribeTags. **Lambda `VpcConfig`** on CreateFunction / UpdateFunctionConfiguration; invoke reaches RDS Proxy endpoint when configured (metadata path — no real ENI). Terraform green path [`examples/terraform/vpc/network-min/`](../examples/terraform/vpc/network-min/) (apply + destroy) + [`vpc/interface-endpoint-min/`](../examples/terraform/vpc/interface-endpoint-min/) + [`vpc/nat-gateway-min/`](../examples/terraform/vpc/nat-gateway-min/) + [`vpc/network-acl-min/`](../examples/terraform/vpc/network-acl-min/) + [`ec2/instance-min/`](../examples/terraform/ec2/instance-min/) (`aws_instance`) + [`lambda-vpc-rds/full-stack-min/`](../examples/terraform/lambda-vpc-rds/full-stack-min/) (apply local). **Console panel `/vpc`** (DescribeVpcs/subnets/SG). Public docs sync. **`simulith verify vpc`** (5 scenarios).

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Public messaging (landing/Hub) | P2 |
| Seed demo VPC | P2 |
| Public docs sync (mirror smoke) | P2 |

### Tier A reference set (17 ops)

CreateVpc, DescribeVpcs, DeleteVpc; CreateSubnet, DescribeSubnets, DeleteSubnet; CreateSecurityGroup, DescribeSecurityGroups, AuthorizeSecurityGroupIngress, AuthorizeSecurityGroupEgress; CreateInternetGateway, AttachInternetGateway; CreateRouteTable, DescribeRouteTables, CreateRoute, AssociateRouteTable; CreateVpcEndpoint (gateway + **Interface** metadata); Lambda **VpcConfig** on CreateFunction / UpdateFunctionConfiguration.

17 **available** = **100%** Tier A VPC (17 / 17). NAT Gateway + EIP and Network ACLs are shipped beyond this original ref set — metadata only; no packet path.

---

## Auto Scaling (EC2 capacity)

Guide: [compatibility-matrix.md](compatibility-matrix.md#auto-scaling-ec2-capacity)

**CreateAutoScalingGroup** / **UpdateAutoScalingGroup** / **DeleteAutoScalingGroup** / **DescribeAutoScalingGroups** with launch-template reference; **SetDesiredCapacity**; **DescribeAutoScalingInstances**; stub **DescribeScalingActivities**. Synchronous desired-capacity reconciliation via EC2 SSH sidecar (`LaunchInstanceCount`). **Launch templates** live on the EC2 Query API (VPC matrix rows).

### Tier A reference set (4 ops)

CreateAutoScalingGroup, UpdateAutoScalingGroup, DeleteAutoScalingGroup, DescribeAutoScalingGroups (SetDesiredCapacity + DescribeAutoScalingInstances shipped as extras).

4 **available** = **100%** Tier A Auto Scaling (4 / 4).

---

## RDS (Postgres sidecar)

Guide: [rds.md](rds.md)

### Implemented

CreateDBSubnetGroup / DescribeDBSubnetGroups / DeleteDBSubnetGroup; CreateDBParameterGroup / DescribeDBParameterGroups / DeleteDBParameterGroup; **ModifyDBParameterGroup / DescribeDBParameters** (user params persisted; not applied to sidecar); CreateDBInstance / **ModifyDBInstance** / DescribeDBInstances / DeleteDBInstance (**Postgres 15 Docker sidecar**; backup/maintenance metadata); **CreateDBProxy / DescribeDBProxies / DeleteDBProxy**; **ModifyDBProxy** (idle/debug metadata); **RegisterDBProxyTargets / DescribeDBProxyTargets / DeregisterDBProxyTargets**; **ModifyDBProxyTargetGroup / DescribeDBProxyTargetGroups** (pool config persisted; not enforced). Instance endpoint `127.0.0.1:<hostPort>`; proxy endpoint `127.0.0.1:<proxyPort>` via TCP relay. Terraform green path [`examples/terraform/rds/postgres-min/`](../examples/terraform/rds/postgres-min/) (apply + destroy) + [`proxy-min/`](../examples/terraform/rds/proxy-min/) (apply local) + [`vpc-rds-proxy-min/`](../examples/terraform/rds/vpc-rds-proxy-min/). **Console panel `/rds`** (DescribeDBInstances). Default seed instance **`demo-db`**. Product messaging + docs sync. SQLite `rds_db_*`. SigV4 `rds` + `X-Amz-Target: AmazonRDSv2014-10-31.*`. **`simulith verify rds`** (2 scenarios; Docker required).

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Seed demo instance | P2 |
| Public messaging (landing/Hub) | P2 |
| Public docs sync (mirror smoke) | P2 |
| MySQL / MariaDB engines | P3 |

### Tier A reference set (17 ops)

CreateDBSubnetGroup, DescribeDBSubnetGroups, DeleteDBSubnetGroup; CreateDBParameterGroup, DescribeDBParameterGroups, DeleteDBParameterGroup; ModifyDBParameterGroup, DescribeDBParameters; CreateDBInstance, ModifyDBInstance, DescribeDBInstances, DeleteDBInstance; CreateDBProxy, DescribeDBProxies, DeleteDBProxy; RegisterDBProxyTargets, DeregisterDBProxyTargets; ModifyDBProxyTargetGroup (stub).

17 **available** = **100%** Tier A RDS (17 / 17). ModifyDBInstance and ModifyDBProxy / DescribeDBProxyTargetGroups are shipped extras outside this original ref set.

---

## KMS

Guide: [kms.md](kms.md)

### Implemented

CreateKey / DescribeKey; CreateAlias / **UpdateAlias** / ListAliases / DeleteAlias; Encrypt / Decrypt; ScheduleKeyDeletion (mock symmetric envelope); **EnableKeyRotation / DisableKeyRotation / GetKeyRotationStatus** (rotation metadata); **TagResource / UntagResource / ListResourceTags** (CMK tags). Secrets Manager accepts `KmsKeyId` on CreateSecret. **Terraform green path** [`examples/terraform/kms/cmk-min/`](../examples/terraform/kms/cmk-min/) — apply + destroy with `enable_key_rotation`. **`simulith verify kms`** (3 scenarios; UpdateAlias). **Console panel `/kms`** (list aliases, describe, create CMK + alias, encrypt/decrypt). SQLite `kms_keys`, `kms_aliases`. SigV4 `kms` JSON 1.1 (`TrentService.*`).

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Grants / multi-Region / AWS-identical key-material rotation | P3 |

### Tier A reference set (12 ops)

CreateKey, DescribeKey, CreateAlias, ListAliases, DeleteAlias, Encrypt, Decrypt, GetKeyPolicy, ScheduleKeyDeletion, GetKeyRotationStatus, EnableKeyRotation, DisableKeyRotation (CMK + Terraform destroy + rotation metadata).

12 **available** = **100%** Tier A KMS (12 / 12). **+3 ops** (ListResourceTags, TagResource, UntagResource) and **UpdateAlias** in matrix total **15** for KMS service row.

---

## Route 53

Guide: [route53.md](route53.md)

### Implemented

CreateHostedZone / ListHostedZones / GetHostedZone / DeleteHostedZone; ChangeResourceRecordSets / ListResourceRecordSets / GetChange (A/CNAME subset). **Terraform green path** [`examples/terraform/route53/zone-min/`](../examples/terraform/route53/zone-min/) — apply + destroy. **`simulith verify route53`** (2 scenarios). **Console panel `/route53`** (list zones, create zone, UPSERT A). SQLite `route53_*`. SigV4 `route53` REST/XML + JSON. **Local DNS stub** — records not served by a real resolver.

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Alias records, routing policies, health checks | P2+ |
| Private zones + VPC association | P3 |

### Tier A reference set (7 ops)

CreateHostedZone, ListHostedZones, GetHostedZone, DeleteHostedZone, ChangeResourceRecordSets, ListResourceRecordSets, GetChange (hosted zone + A/CNAME).

7 **available** = **100%** Tier A Route 53 (7 / 7).

---

## ACM

Guide: [acm.md](acm.md)

### Implemented

RequestCertificate / DescribeCertificate / ListCertificates / DeleteCertificate / ListTagsForCertificate (DNS validation subset). **Local validation stub** — first describe/list flips `PENDING_VALIDATION` → `ISSUED`; no real CA or DNS resolver. **Terraform green path** [`examples/terraform/acm/cert-min/`](../examples/terraform/acm/cert-min/) — hosted zone + certificate + validation records + `aws_acm_certificate_validation`; apply + destroy. **`simulith verify acm`** (3 scenarios; tags + delete lifecycle). **Console panel `/acm`** (list, request, describe). **Seed** demo cert **`demo.simulith.local`** (fixed ARN, ISSUED). SQLite `acm_*`. SigV4 `acm` JSON 1.1.

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Email validation, imported certs, private CA | P2+ |
| Cross-region replication | P3 |

### Tier A reference set (5 ops)

RequestCertificate, DescribeCertificate, ListCertificates, DeleteCertificate, ListTagsForCertificate (DNS-validated cert slice).

5 **available** = **100%** Tier A ACM (5 / 5).

---

## CloudFront

Guide: [cloudfront.md](cloudfront.md)

CreateOriginAccessControl / GetOriginAccessControl / CreateDistribution / GetDistribution / ListDistributions / GetDistributionConfig / UpdateDistribution / DeleteDistribution / DeleteOriginAccessControl (OAC + distribution metadata). **ListCachePolicies / GetCachePolicy** AWS managed catalog. **TagResource** distribution tags; **IsIPV6Enabled** and SPA custom errors. **Terraform green path** [`examples/terraform/cloudfront/cdn-min/`](../examples/terraform/cloudfront/cdn-min/) and [`web-prod-min/`](../examples/terraform/cloudfront/web-prod-min/) (`Managed-CachingOptimized`). **`simulith verify cloudfront`** (5 scenarios — `distribution-tags` + depth). **Console panel `/cloudfront`**. **Seed** demo OAC + distribution **`E0DEMOCF00001`**. SQLite `cloudfront_*`. SigV4 `cloudfront` REST/XML.

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Real edge caching / POP | P3 |
| Lambda@Edge, WAF, signed URLs | P3 |

### Tier A reference set (9 ops)

CreateOriginAccessControl, GetOriginAccessControl, CreateDistribution, GetDistribution, ListDistributions, GetDistributionConfig, UpdateDistribution, DeleteDistribution, DeleteOriginAccessControl (OAC + distribution slice).

9 **available** = **100%** Tier A CloudFront (9 / 9). Shipped extras (ListCachePolicies / GetCachePolicy / TagResource) are outside this ref set.

---

## CloudFormation

Guide: [cloudformation.md](cloudformation.md)

CreateStack / UpdateStack / DeleteStack / DescribeStacks / DescribeStackEvents / DescribeStackResources / ListStackResources (sync lifecycle). Template parse + provision: **Lambda**, **IAM**, **API Gateway**, **EventBridge**, **`AWS::S3::Bucket`**, **`AWS::S3::BucketPolicy`**, **`AWS::Lambda::LayerVersion`** `Content`. **Serverless v3** green path [`examples/serverless/hello-serverless/`](../examples/serverless/hello-serverless/) with [`serverless-simulith`](../examples/serverless/serverless-simulith/) plugin (npm). **Console panel `/cloudformation`** read-only. Deploy via CLI/SDK/Serverless through `:4566` or Console `/runtime` proxy — [serverless-integration.md](serverless-integration.md). **`simulith verify cloudformation`** (4 scenarios — stack lifecycle, validate-template, nested-stack; nested; EC2 LT+ASG). SQLite `cfn_*` tables. SigV4 `cloudformation` Query API.

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| Change sets, drift, deep nested exports | P3 |

### Tier A reference set (6 ops)

CreateStack, UpdateStack, DeleteStack, DescribeStacks, DescribeStackEvents, DescribeStackResources (control plane).

6 **available** = **100%** Tier A CloudFormation (6 / 6). Resource types and ListStackResources are documented in [cloudformation.md](cloudformation.md).

---

## IAM

Guide: [iam.md](iam.md)

### Implemented

CreateRole / GetRole / **UpdateRole** / DeleteRole; CreatePolicy / GetPolicy / **GetPolicyVersion** / DeletePolicy; AttachRolePolicy / DetachRolePolicy / ListAttachedRolePolicies; **PutRolePolicy / GetRolePolicy / DeleteRolePolicy** / **ListRolePolicies** (inline names) (RDS Proxy + Lambda execution-role subset); **ListRoles**. **TagRole / ListRoleTags / UntagRole**. **TagPolicy / ListPolicyTags / UntagPolicy**. **`MaxSessionDuration`** on roles. Terraform green-path [`examples/terraform/iam/proxy-roles-min/`](../examples/terraform/iam/proxy-roles-min/) and [`examples/terraform/iam/lambda-roles-min/`](../examples/terraform/iam/lambda-roles-min/). **`simulith verify iam`** (7 scenarios; inline role policy; ListRoles; policy tags; role tags; missing role). **Console panel `/iam`** (ListRoles, GetRole, attached policies, RDS Proxy bundle). SQLite `iam_*`. SigV4 `iam` Query API.

### Notable gaps (tracked)

| Gap | Priority |
| --- | --- |
| AWS managed policy catalog / instance profiles | P3 |

### Tier A reference set (9 ops)

CreateRole, GetRole, DeleteRole; CreatePolicy, GetPolicy, DeletePolicy; AttachRolePolicy, DetachRolePolicy, ListAttachedRolePolicies (RDS Proxy role subset).

9 **available** = **100%** Tier A IAM (9 / 9). Lambda inline execution roles are shipped extras outside this original ref set.

---

## EBS (EC2 API)

Guide: [ebs.md](ebs.md)

**CreateVolume** / **DescribeVolumes** / **DeleteVolume** / **AttachVolume** / **DetachVolume** on the EC2 Query API — metadata in SQLite; no block storage.

### Tier A reference set (5 ops)

CreateVolume, DescribeVolumes, DeleteVolume, AttachVolume, DetachVolume (EBS metadata —/002).

2 **available** matrix rows = **100%** Tier A EBS (5 / 5). Tier A counts individual operation names; the matrix groups volume APIs in two rows.

---

## What to do next (priority)

**Next depth:** Available rows with a verify scenario are **262/262** (`UpdateAlias` and `SetTopicAttributes`). Hosted UI and MFA TOTP stay deferred.

| Priority | Theme |
| --- | --- |
---

## Maintenance

Update this overview when:

- Shipping or removing an HTTP operation ([`compatibility-matrix.md`](compatibility-matrix.md) same PR).
- Changing Terraform green path status ([`terraform-integration.md`](terraform-integration.md)).
- Shipping Console capabilities ([`console.md`](console.md) + [`console.md`](console.md)).

**Do not** copy the full matrix here — link to it. **Do not** list P2 backlog in detail.

---

## Related

- [compatibility-matrix.md](compatibility-matrix.md) — operation-level truth table
- [compatibility.md](compatibility.md) — running verify
- [smithy-contracts.md](smithy-contracts.md) — structural contract (Smithy AST)
- [console.md](console.md) — Console vs AWS Console (UI)
