# Simulith Runtime (`simulith/simulith`)

Local **AWS-compatible runtime** for development and testing — one HTTP endpoint (default **`:4566`**). Use with AWS CLI/SDK: `--endpoint-url http://127.0.0.1:4566`.

> **Prefer a browser UI?** Run with [`simulith/console`](https://hub.docker.com/r/simulith/console) — see [Run with Console](#run-with-console-recommended) below.

---

## Quick start

```bash
docker pull simulith/simulith:latest
docker run --rm -p 4566:4566 simulith/simulith:latest
curl http://127.0.0.1:4566/health   # {"status":"ok"}
```

Pin a version: `simulith/simulith:0.408.0` (binaries: [GitHub Releases](https://github.com/simulith/setup-action/releases)). **`latest`** tracks the newest release.

**CI:** [GitHub Actions](https://github.com/simulith/simulith-docs/blob/main/github-actions.md) — `uses: simulith/setup-action@v0.408.0`.

---

## Run with Console (recommended)

One entry URL at **http://localhost:9080** (Console proxies the runtime). The runtime container must be named **`simulith`** on the same Docker network.

```bash
docker network create simulith-net 2>/dev/null || true

docker pull simulith/simulith:latest
docker pull simulith/console:latest

docker run -d --name simulith --network simulith-net \
  -v simulith-data:/app/.simulith \
  simulith/simulith:latest

docker run -d --name simulith-console --network simulith-net \
  -p 9080:8080 \
  simulith/console:latest
```

Open **http://localhost:9080** · Health: `curl http://127.0.0.1:9080/runtime/health`

**Compose (published images, Console on :9080):**

```bash
SIMULITH_VERSION=0.408.0 docker compose \
  -f docker-compose.all-in-one.published.yml \
  -f docker-compose.all-in-one.sidecar.yml up -d
```

Use the **sidecar** overlay when you need **RDS Postgres sidecars** or **EC2 SSH sidecars** (host Docker socket + `user: root` on the runtime service). Without it, Console and runtime-only APIs still work; EC2 launch and RDS seed skip or fail sidecar starts.

**Explore the UI:** [Console guide](https://github.com/simulith/simulith-docs/blob/main/console.md) · [Console workshop](https://github.com/simulith/simulith-docs/blob/main/console-workshop.md)

Optional: add `-p 4566:4566` on the runtime container for direct CLI/SDK access.

**Stop:** `docker rm -f simulith-console simulith && docker network rm simulith-net`

---

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `SIMULITH_HOST` | `0.0.0.0` | Bind address |
| `SIMULITH_PORT` | `4566` | HTTP port inside the container |

**Persistence:** SQLite under `/app/.simulith` — mount a volume to keep data across restarts:

```bash
docker run --rm -p 4566:4566 -v simulith-data:/app/.simulith simulith/simulith:latest
```

**RDS Postgres sidecar (Docker-in-Docker):** the image includes **`docker-cli`**. Mount the host socket and run as **`root`** so `CreateDBInstance` can start Postgres sidecars (default `simulith` user cannot access the socket):

```bash
docker run -d --name simulith --user root \
  -p 4566:4566 \
  -v simulith-data:/app/.simulith \
  -v /var/run/docker.sock:/var/run/docker.sock \
  simulith/simulith:latest
```

See [RDS guide](https://github.com/simulith/simulith-docs/blob/main/rds.md) for limits.

---

## AWS services (summary)

Hub overviews stay short — **guides, examples, and parity details** live in [simulith/simulith-docs](https://github.com/simulith/simulith-docs).

| Service | In this image | Learn more |
| --- | --- | --- |
| DynamoDB, SQS, SSM | ✅ Available | [Docs index](https://github.com/simulith/simulith-docs) |
| S3 | ✅ Available | [S3 guide](https://github.com/simulith/simulith-docs/blob/main/s3.md) |
| Lambda | ✅ CRUD + invoke* | [Lambda guide](https://github.com/simulith/simulith-docs/blob/main/lambda.md) |
| API Gateway | ✅ REST subset | [API Gateway guide](https://github.com/simulith/simulith-docs/blob/main/apigateway.md) |
| Secrets Manager | ✅ Secret CRUD + GetSecretValue | [Secrets Manager guide](https://github.com/simulith/simulith-docs/blob/main/secretsmanager.md) |
| EventBridge | ✅ Scheduled rules → Lambda | [EventBridge guide](https://github.com/simulith/simulith-docs/blob/main/eventbridge.md) |
| SNS | ✅ Topics, Publish, Subscribe (Lambda/SQS fan-out) | [SNS guide](https://github.com/simulith/simulith-docs/blob/main/sns.md) |
| CloudWatch Logs | ✅ Log groups + PutLogEvents | [CloudWatch Logs guide](https://github.com/simulith/simulith-docs/blob/main/cloudwatch.md) |
| CloudWatch Metrics | ✅ PutMetricData + ListMetrics | [CloudWatch Metrics guide](https://github.com/simulith/simulith-docs/blob/main/cloudwatch-metrics.md) |
| Cognito | ✅ User pools + admin APIs | [Cognito guide](https://github.com/simulith/simulith-docs/blob/main/cognito.md) |
| SES | ✅ Email identities, templates, send APIs | [SES guide](https://github.com/simulith/simulith-docs/blob/main/ses.md) |
| VPC | ✅ VPCs, subnets, security groups | [VPC guide](https://github.com/simulith/simulith-docs/blob/main/vpc.md) |
| RDS | ✅ PostgreSQL + RDS Proxy (Docker sidecar) | [RDS guide](https://github.com/simulith/simulith-docs/blob/main/rds.md) |
| IAM | ✅ Roles and policies (RDS Proxy) | [IAM guide](https://github.com/simulith/simulith-docs/blob/main/iam.md) |
| KMS | ✅ Customer master keys + encrypt/decrypt | [KMS guide](https://github.com/simulith/simulith-docs/blob/main/kms.md) |
| Route 53 | ✅ Hosted zones + DNS records | [Route 53 guide](https://github.com/simulith/simulith-docs/blob/main/route53.md) |
| ACM | ✅ DNS-validated certificates | [ACM guide](https://github.com/simulith/simulith-docs/blob/main/acm.md) |
| CloudFront | ✅ OAC + distributions (local CDN metadata) | [CloudFront guide](https://github.com/simulith/simulith-docs/blob/main/cloudfront.md) |
| CloudFormation | ✅ Stack lifecycle + Serverless deploy subset | [CloudFormation guide](https://github.com/simulith/simulith-docs/blob/main/cloudformation.md) · [`serverless-simulith` on npm](https://www.npmjs.com/package/serverless-simulith) |
| EC2 (metadata + EBS) | ✅ Instances + EBS volumes on EC2 API (metadata-only) | [EBS / EC2 guide](https://github.com/simulith/simulith-docs/blob/main/ebs.md) |
| Cost Explorer (estimate) | ✅ Local on-demand estimate (`ce` API) | [Cost Explorer guide](https://github.com/simulith/simulith-docs/blob/main/cost-explorer.md) |

**Twenty-four** service areas in the [compatibility matrix](https://github.com/simulith/simulith-docs/blob/main/compatibility-matrix.md) — guides, Terraform examples, Serverless hello path, and operation limits are in [simulith-docs](https://github.com/simulith/simulith-docs).

\* **Lambda invoke** runs handlers via subprocess — this image does **not** include Node.js or Python. Use a [native install](https://github.com/simulith/simulith-docs/blob/main/quickstart.md) for invoke, or extend the image.

Full operation list: [Compatibility matrix](https://github.com/simulith/simulith-docs/blob/main/compatibility-matrix.md)

---

## Image

| Item | Value |
| --- | --- |
| Base | `alpine:3.20` · non-root user |
| Entrypoint | `simulith start` |
| Health | `GET /health` |

---

## Troubleshooting

| Issue | Fix |
| --- | --- |
| Port in use | `-p 8787:4566` (or another host port) |
| Console cannot reach runtime | Name the runtime container `simulith`; same Docker network |
| Stale data | Remove volume or use admin `reset` |

---

## Links

- **Documentation:** [simulith/simulith-docs](https://github.com/simulith/simulith-docs) — [Quickstart](https://github.com/simulith/simulith-docs/blob/main/quickstart.md) · [GitHub Actions](https://github.com/simulith/simulith-docs/blob/main/github-actions.md) · [Compatibility matrix](https://github.com/simulith/simulith-docs/blob/main/compatibility-matrix.md)
- **Product site:** [simulith.dev](https://simulith.dev) — [Using Simulith](https://simulith.dev/#using-simulith)
- **Console image:** [simulith/console](https://hub.docker.com/r/simulith/console)

## Open source

- **Source:** [github.com/simulith/simulith](https://github.com/simulith/simulith) — runtime, Console, examples, and release pipelines
- **License:** [Apache License 2.0](https://github.com/simulith/simulith/blob/main/LICENSE)
