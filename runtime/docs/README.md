# Runtime Docs

Documentation specific to the Simulith local runtime module.

## Documentation layers

| Layer | Location | Purpose |
| --- | --- | --- |
| **Shipped behavior** | This folder (`runtime/docs/`) | How to use Simulith today |

**Truth tables:** operations → [`compatibility-matrix.md`](compatibility-matrix.md) · API summary → [`aws-parity-overview.md`](aws-parity-overview.md) · Console UI → [`console-parity-overview.md`](console-parity-overview.md).

## Onboarding

| Guide | Purpose |
| --- | --- |
| [Quickstart](quickstart.md) | **Start here** — run Simulith in under 5 min, seed + AWS CLI smoke |
| [Using Simulith (local vs AWS)](using-simulith.md) | **After Docker is up** — workflows, endpoints, Simulith vs AWS |
| [How Simulith works](architecture.md) | **Architecture tour** — what runs where, request flow, persistence, how compatibility is measured |
| [Service depth tiers](service-depth-tiers.md) | Runnable vs IaC metadata vs sidecar — all **24** matrix areas |
| [AWS CLI examples](aws-cli-examples.md) | Copy-paste CLI cookbook for DynamoDB, SQS, SSM, S3, and Lambda |
| [SDK examples](sdk-examples.md) | Go, Node.js, and Python SDK cookbook for DynamoDB and SQS (Lambda: [lambda.md](lambda.md)) |
| [Terraform integration](terraform-integration.md) | IaC with `hashicorp/aws`; **[green path apply/destroy](terraform-integration.md#green-path-iac)** |
| [Terraform examples](../examples/terraform/) | Runnable modules (`dynamodb/`, `sqs/`, `ssm/`, `s3/`, `lambda/`) |

## Service & platform guides (shipped)

| Guide | Purpose |
| --- | --- |
| [Docker](docker.md) | Image, Compose, volumes, healthcheck, container config |
| [GitHub Actions](github-actions.md) | [`simulith/setup-action`](https://github.com/simulith/setup-action) — start Simulith in CI and export the endpoint |
| [External benchmarks](external-benchmarks.md) | Clone three pinned open-source repos and run their integration tests on port 4566 |
| [Top-10 benchmarks](top10-benchmarks.md) | 10 real-world GitHub projects (Serverless, RealWorld, SDKs) evaluated against Simulith |
| [Per-service external benchmarks](per-service-external-benchmarks.md) | Five pinned public repos per service area + `FINDINGS.md` traceability (issue discovery) |
| [Console](console.md) | Web GUI — health, seed/reset, **22** service panels (+ Request Inspector, Verify) |
| [Console workshop](console-workshop.md) | Per-service manual tutorial (UX + panel verification) |
| [Cost Explorer (estimate)](cost-explorer.md) | Local AWS-style cost estimate · `ce:GetCostAndUsage` · `simulith verify cost` |
| [Admin API](admin-api.md) | `/_simulith/v1/*` local administration routes |
| [Persistence](persistence.md) | SQLite state, reset, config |
| [DynamoDB](dynamodb.md) | Table/item operations — **can / cannot** lists |
| [SQS](sqs.md) | Queue/message operations, AWS Query protocol |
| [SSM](ssm.md) | Parameter Store Get/Put/Delete; `simulith verify ssm` |
| [S3](s3.md) | Bucket/object operations, REST/XML protocol |
| [Lambda](lambda.md) | Function CRUD, invoke, SQS event source mapping; `simulith verify lambda`; seeded `demo-fn` |
| [API Gateway](apigateway.md) | REST API CRUD, integrations, invoke; `simulith verify apigateway` |
| [Secrets Manager](secretsmanager.md) | Secret CRUD + GetSecretValue; `simulith verify secretsmanager` |
| [Cognito](cognito.md) | User Pool + Admin APIs; `simulith verify cognito` |
| [SES](ses.md) | Identity, templates, Send*; `simulith verify ses` |
| [SNS](sns.md) | Topics, Publish, Subscribe fan-out; `simulith verify sns`; seeded `demo-alarm` |
| [EventBridge](eventbridge.md) | Rules, targets, PutEvents; `simulith verify eventbridge` |
| [CloudWatch Logs](cloudwatch.md) | Log groups, streams, PutLogEvents; `simulith verify cloudwatch` |
| [CloudWatch Metrics](cloudwatch-metrics.md) | PutMetricData, ListMetrics, GetMetricStatistics, GetMetricData |
| [CloudWatch Alarms](cloudwatch-alarms.md) | PutMetricAlarm, DescribeAlarms, DeleteAlarms, SetAlarmState |
| [CloudWatch Dashboards](cloudwatch-dashboards.md) | PutDashboard, GetDashboard, ListDashboards, DeleteDashboards |
| [EC2](ec2.md) | **Entry** — compute, Auto Scaling, EBS overview (honest sidecar model); `simulith verify ec2` |
| [VPC](vpc.md) | VPC/subnet/SG/routes/endpoints (networking on EC2 API); `simulith verify vpc` |
| [EBS](ebs.md) | EBS volume metadata — detail; linked from [ec2.md](ec2.md) |
| [RDS](rds.md) | Postgres sidecar + proxy; `simulith verify rds` |
| [IAM](iam.md) | Roles for RDS Proxy runtime |
| [Route 53](route53.md) | Hosted zones + records; `simulith verify route53` |
| [ACM](acm.md) | DNS-validated certificates; `simulith verify acm` |
| [CloudFront](cloudfront.md) | OAC + distributions (local CDN metadata); `simulith verify cloudfront` |
| [CloudFormation](cloudformation.md) | Stack control plane + Serverless v3 resource subset (hello-serverless green path) |
| [KMS](kms.md) | CMK encrypt/decrypt slice |
| [Seed](seed.md) | Curated fixtures (`simulith seed`) |
| [Snapshot](snapshot.md) | Full state save/restore |
| [Compatibility](compatibility.md) | `simulith verify` / `report` vs real AWS; **CI parity smoke** |
| [Compatibility matrix](compatibility-matrix.md) | Operation × API status × verify coverage |
| [AWS parity overview](aws-parity-overview.md) | **Simulith vs AWS API** — % by service, Terraform gaps |
| [Console parity overview](console-parity-overview.md) | **Maintainer** — Console vs AWS Console sync (not in public mirror) |
| [Protocol](protocol.md) | AWS JSON wire format and errors |
| [Smithy contracts](smithy-contracts.md) | API model source (maintainer) |

