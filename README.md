# Simulith

**Simulith is a free, open-source local AWS emulator.** One Go binary listens on port `4566` and speaks the AWS wire protocols, so the real AWS CLI, SDKs, Terraform, and the Serverless Framework can run against your machine instead of an AWS account. A web Console (port `9080`) lets you browse and edit local resources.

Twenty-four service areas are covered at different depths: DynamoDB, SQS, SNS, SSM Parameter Store, S3, Lambda, API Gateway, Secrets Manager, EventBridge, CloudWatch (Logs, Metrics, Alarms, Dashboards), Cognito, SES, IAM, KMS, VPC, EC2/EBS/Auto Scaling, RDS (PostgreSQL sidecar), Route 53, ACM, CloudFront, CloudFormation, and a local Cost Explorer estimate. What each one does and does not do is listed in the [compatibility matrix](runtime/docs/compatibility-matrix.md) and the [service depth tiers](runtime/docs/service-depth-tiers.md).

> Simulith is not affiliated with Amazon Web Services. It is a development and test tool, not a replacement for AWS.

## Quick start

```bash
# Runtime only, published image
docker run -d --name simulith -p 4566:4566 -e SIMULITH_HOST=0.0.0.0 simulith/simulith:latest

aws --endpoint-url http://127.0.0.1:4566 --region us-east-1 dynamodb list-tables
```

Any credentials work against the local endpoint. For the Console, seeded demo data, Compose files, and the native (from source) path, follow the [quickstart](runtime/docs/quickstart.md).

Build from source (Go 1.25+):

```bash
cd runtime
go build -o simulith ./cmd/simulith
./simulith start            # http://127.0.0.1:4566
```

Or install the CLI with the Go toolchain:

```bash
go install github.com/simulith/simulith/runtime/cmd/simulith@latest
```

In GitHub Actions use the [setup action](setup-action/README.md): `uses: simulith/setup-action@<tag>`.

## Repository layout

| Path | What it is |
| --- | --- |
| [`runtime/`](runtime/README.md) | The emulator: Go server, CLI (`start`, `seed`, `reset`, `snapshot`, `verify`, `report`), docs, examples, benchmarks |
| [`runtime/docs/`](runtime/docs/README.md) | User and service guides, compatibility matrix |
| [`runtime/examples/`](runtime/examples/) | Runnable Terraform, AWS CLI, SDK, and Serverless examples |
| [`console/`](console/README.md) | Web Console (React + Vite), served by nginx in the `simulith/console` image |
| [`setup-action/`](setup-action/README.md) | GitHub Action that starts Simulith in CI |

## How compatibility is measured

`simulith verify <service>` runs scenario suites against Simulith and, optionally, a real AWS account, and writes a JSON report. CI runs them in `--skip-aws` mode, which proves a scenario exists and Simulith accepts it. Whether responses match AWS is recorded separately per run. See [compatibility.md](runtime/docs/compatibility.md).

## Project status and support

Simulith is developed in the open in this repository by a single maintainer, part time. There are **no guaranteed response times**. Bug reports with a reproduction are the most useful contribution. See [CONTRIBUTING.md](CONTRIBUTING.md) before opening a large pull request, and [GOVERNANCE.md](GOVERNANCE.md) for how decisions are made.

- Contributing: [CONTRIBUTING.md](CONTRIBUTING.md) (pull requests target **`main`**; DCO sign-off required) · [Issues](https://github.com/simulith/simulith/issues)
- Governance: [GOVERNANCE.md](GOVERNANCE.md) · Maintainers: [MAINTAINERS.md](MAINTAINERS.md)
- Security: [SECURITY.md](SECURITY.md)
- Code of conduct: [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)
- Releases: [RELEASING.md](RELEASING.md) · [CHANGELOG.md](CHANGELOG.md)

## License

Licensed under the [Apache License 2.0](LICENSE). See [NOTICE](NOTICE) for attributions, including the AWS API models vendored under `runtime/internal/contracts/models/`, and [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md) for dependencies.

"Simulith" is a trademark of Mauricio Cadavid; the license does not grant rights to the name or logo. See [TRADEMARKS.md](TRADEMARKS.md).
