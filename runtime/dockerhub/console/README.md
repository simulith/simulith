# Simulith Console (`simulith/console`)

Web **Console** for local Simulith — v3 UI (dark theme, categorized navigation, dashboard service grid, **Billing** with a local AWS-style cost estimate, **EC2** (instances + EBS volumes), split-view DynamoDB/S3). Browse services, import Verify reports, seed/reset/snapshot. **Not standalone:** it proxies to [`simulith/simulith`](https://hub.docker.com/r/simulith/simulith) on the Docker network (runtime container must be named **`simulith`**).

---

## Quick start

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

| Entry | URL |
| --- | --- |
| Console UI | http://localhost:9080 |
| Runtime via proxy | http://localhost:9080/runtime |

```bash
curl http://127.0.0.1:9080/runtime/health
aws dynamodb list-tables --endpoint-url http://127.0.0.1:9080/runtime --region us-east-1
```

**Stop:** `docker rm -f simulith-console simulith && docker network rm simulith-net`

**Runtime-only (CLI/SDK):** use [`simulith/simulith`](https://hub.docker.com/r/simulith/simulith) without this image.

---

## What this image does

| Path | Purpose |
| --- | --- |
| `/` | Console UI |
| `/runtime/*` | Proxy to AWS-compatible API (`simulith:4566`) |
| `/_simulith/*` | Admin API (seed, reset, snapshot) |

Panels and supported operations: [Console guide](https://github.com/simulith/simulith-docs/blob/main/console.md) · [Console workshop](https://github.com/simulith/simulith-docs/blob/main/console-workshop.md) (hands-on tour, seed + all panels) · [Compatibility matrix](https://github.com/simulith/simulith-docs/blob/main/compatibility-matrix.md)

**CloudWatch:** Logs, Metrics, Alarms, Dashboards, and Insights panels (subset — see [Console guide](https://github.com/simulith/simulith-docs/blob/main/console.md)). **SNS:** topics, subscriptions, publish, delivery log. **EC2:** instance metadata and EBS attach/detach. **Billing:** local cost estimate (not a real AWS bill). **CloudFormation / Serverless:** read-only **CloudFormation** panel (stacks, resources, events, template). Deploy/update/delete via CLI, SDK, or [`serverless-simulith`](https://www.npmjs.com/package/serverless-simulith) through `/runtime`. Guides: [SNS](https://github.com/simulith/simulith-docs/blob/main/sns.md) · [EBS / EC2](https://github.com/simulith/simulith-docs/blob/main/ebs.md) · [Cost Explorer](https://github.com/simulith/simulith-docs/blob/main/cost-explorer.md) · [CloudWatch Logs](https://github.com/simulith/simulith-docs/blob/main/cloudwatch.md) · [CloudFormation](https://github.com/simulith/simulith-docs/blob/main/cloudformation.md) · [Serverless integration](https://github.com/simulith/simulith-docs/blob/main/serverless-integration.md).

---

## Image

| Item | Value |
| --- | --- |
| Base | `nginx:1.27-alpine` + static React build |
| Port | `8080` inside container (map e.g. `-p 9080:8080`) |

---

## Links

- **Documentation:** [simulith/simulith-docs](https://github.com/simulith/simulith-docs) — [Console](https://github.com/simulith/simulith-docs/blob/main/console.md) · [Console workshop](https://github.com/simulith/simulith-docs/blob/main/console-workshop.md) · [Quickstart](https://github.com/simulith/simulith-docs/blob/main/quickstart.md)
- **Product site:** [simulith.dev](https://simulith.dev)
- **Runtime image:** [simulith/simulith](https://hub.docker.com/r/simulith/simulith)

## Open source

- **Source:** [github.com/simulith/simulith](https://github.com/simulith/simulith) (`console/` in the same repository)
- **License:** [Apache License 2.0](https://github.com/simulith/simulith/blob/main/LICENSE)
