# Per-service external benchmark catalogs

Five pinned public repositories per **matrix service area**, run via:

`CATALOG_PATH=runtime/benchmarks/per-service/<service>/catalog.json`  
`node runtime/scripts/run-10-benchmarks.mjs`

**Runbook:** [per-service-external-benchmarks.md](../../docs/per-service-external-benchmarks.md)

| Service | Catalog | Findings log |
| --- | --- | --- |
| `dynamodb` | [dynamodb/catalog.json](dynamodb/catalog.json) | [dynamodb/FINDINGS.md](dynamodb/FINDINGS.md) |
| `sqs` | [sqs/catalog.json](sqs/catalog.json) | [sqs/FINDINGS.md](sqs/FINDINGS.md) |
| `s3` | [s3/catalog.json](s3/catalog.json) | [s3/FINDINGS.md](s3/FINDINGS.md) |
| `ssm` | [ssm/catalog.json](ssm/catalog.json) | [ssm/FINDINGS.md](ssm/FINDINGS.md) |
| `sns` | [sns/catalog.json](sns/catalog.json) | [sns/FINDINGS.md](sns/FINDINGS.md) |
| `lambda` | [lambda/catalog.json](lambda/catalog.json) | [lambda/FINDINGS.md](lambda/FINDINGS.md) |
| `secretsmanager` | [secretsmanager/catalog.json](secretsmanager/catalog.json) | [secretsmanager/FINDINGS.md](secretsmanager/FINDINGS.md) |
| `eventbridge` | [eventbridge/catalog.json](eventbridge/catalog.json) | [eventbridge/FINDINGS.md](eventbridge/FINDINGS.md) |
| `apigateway` | [apigateway/catalog.json](apigateway/catalog.json) | [apigateway/FINDINGS.md](apigateway/FINDINGS.md) |
| `cognito` | [cognito/catalog.json](cognito/catalog.json) | [cognito/FINDINGS.md](cognito/FINDINGS.md) |
| `ses` | [ses/catalog.json](ses/catalog.json) | [ses/FINDINGS.md](ses/FINDINGS.md) |
| `iam` | [iam/catalog.json](iam/catalog.json) | [iam/FINDINGS.md](iam/FINDINGS.md) |
| `kms` | [kms/catalog.json](kms/catalog.json) | [kms/FINDINGS.md](kms/FINDINGS.md) |
| `cloudwatch` | [cloudwatch/catalog.json](cloudwatch/catalog.json) | [cloudwatch/FINDINGS.md](cloudwatch/FINDINGS.md) |
| `route53` | [route53/catalog.json](route53/catalog.json) | [route53/FINDINGS.md](route53/FINDINGS.md) |
| `rds` | [rds/catalog.json](rds/catalog.json) | [rds/FINDINGS.md](rds/FINDINGS.md) |
| `acm` | [acm/catalog.json](acm/catalog.json) | [acm/FINDINGS.md](acm/FINDINGS.md) |
| `cloudfront` | [cloudfront/catalog.json](cloudfront/catalog.json) | [cloudfront/FINDINGS.md](cloudfront/FINDINGS.md) |
| `cloudformation` | [cloudformation/catalog.json](cloudformation/catalog.json) | [cloudformation/FINDINGS.md](cloudformation/FINDINGS.md) |
| `ec2` | [ec2/catalog.json](ec2/catalog.json) | [ec2/FINDINGS.md](ec2/FINDINGS.md) |
| `cloudwatch-metrics` | [cloudwatch-metrics/catalog.json](cloudwatch-metrics/catalog.json) | [cloudwatch-metrics/FINDINGS.md](cloudwatch-metrics/FINDINGS.md) |
| `schemas` | [schemas/catalog.json](schemas/catalog.json) | [schemas/FINDINGS.md](schemas/FINDINGS.md) |
| `cost-explorer` | [cost-explorer/catalog.json](cost-explorer/catalog.json) | [cost-explorer/FINDINGS.md](cost-explorer/FINDINGS.md) |
| `ebs` | [ebs/catalog.json](ebs/catalog.json) | [ebs/FINDINGS.md](ebs/FINDINGS.md) |
| `vpc` | [vpc/catalog.json](vpc/catalog.json) | [vpc/FINDINGS.md](vpc/FINDINGS.md) |

Add a new folder when starting the next service: `<service>/catalog.json` + `<service>/FINDINGS.md`.
