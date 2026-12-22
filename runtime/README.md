# Simulith Runtime

Local AWS-compatible runtime for the Simulith MVP.

This module is the **product core**: a Go HTTP server that AWS CLI and SDKs can target for local development and compatibility testing. The web Console lives in `console/`.

## MVP scope

- **Services**: DynamoDB, SQS, Parameter Store (SSM)
- **Stack**: Go, SQLite, Cobra CLI, Docker

## Structure

```text
runtime/
├─ cmd/simulith/          # Binary entrypoint
├─ cli/                   # Cobra commands (start, reset, seed, verify)
├─ internal/
│  ├─ config/             # YAML + env + flag merge
│  ├─ runtime/            # HTTP server and lifecycle
│  ├─ protocol/           # AWS request/response parsing
│  ├─ contracts/          # Smithy/SDK contract definitions
│  ├─ state/              # SQLite persistence
│  └─ services/
│     ├─ dynamodb/
│     ├─ sqs/
│     └─ ssm/
├─ tests/                 # Integration and compatibility tests
├─ docs/                  # Runtime-specific documentation
├─ examples/              # Runnable samples outside Go module
│  ├─ go/
│  ├─ nodejs/
│  └─ terraform/          # IaC by service (dynamodb/, sqs/)
├─ config.example.yaml
├─ Dockerfile
└─ docker-compose.yml          # runtime only (:4566)
└─ docker-compose.all-in-one.yml   # workshop demo — Console :9080 only
```

## Quick start

See **[docs/quickstart.md](docs/quickstart.md)** for the full onboarding path (Docker or native, seed, AWS CLI smoke test).

Reference docs: [docs/README.md](docs/README.md) · [docker.md](docs/docker.md) · [aws-cli-examples.md](docs/aws-cli-examples.md) · [sdk-examples.md](docs/sdk-examples.md) · [terraform-integration.md](docs/terraform-integration.md)

Runnable samples: [examples/go/](examples/go/) · [examples/nodejs/](examples/nodejs/) · [examples/terraform/](examples/terraform/) (by service)

## Environment variables

| Variable | Default | Description |
| --- | --- | --- |
| `SIMULITH_HOST` | `127.0.0.1` | Bind address. Use `0.0.0.0` in Docker so port mapping works from the host. |
| `SIMULITH_LOG_LEVEL` | `info` | Log level: debug, info, warn, error |
| `SIMULITH_VALIDATE_SIGV4` | `false` | When `true`, verify SigV4 signatures (requires credentials below) |
| `SIMULITH_AWS_ACCESS_KEY_ID` | — | Access key for strict SigV4 mode |
| `SIMULITH_AWS_SECRET_ACCESS_KEY` | — | Secret key for strict SigV4 mode |
| `SIMULITH_AWS_REGION` | `us-east-1` | Region used in SigV4 credential scope |
| `SIMULITH_STATE_DRIVER` | `sqlite` | Local persistence driver |
| `SIMULITH_STATE_PATH` | `./.simulith/state.db` | SQLite database path for table metadata |

### Config file

Auto-loads `./config.yaml` when present, or use `--config path`. See [docs/quickstart.md](docs/quickstart.md).

**Precedence:** `--host` / `--port` > env > file > defaults.

## Commands

| Command | Status |
| --- | --- |
| `simulith start` (or bare `simulith`) | **Available** |
| AWS JSON protocol (`POST /`) | **Available** — stub responses |
| SigV4 (optional validation) | **Available** — off by default |
| AWS JSON error envelopes | **Available** — see [docs/protocol.md](docs/protocol.md) |
| DynamoDB | **Available** — [docs/dynamodb.md](docs/dynamodb.md), [docs/persistence.md](docs/persistence.md) |
| SQS CreateQueue | **Available** — [docs/sqs.md](docs/sqs.md) |
| SQS SendMessage | **Available** — [docs/sqs.md](docs/sqs.md) |
| SQS ReceiveMessage | **Available** — [docs/sqs.md](docs/sqs.md) |
| SQS DeleteMessage | **Available** — [docs/sqs.md](docs/sqs.md) |
| `simulith reset` | **Available** — clears DynamoDB + SQS SQLite state |
| `simulith seed` | **Available** — [docs/seed.md](docs/seed.md) |
| `simulith snapshot save\|restore` | **Available** — [docs/snapshot.md](docs/snapshot.md) |
| `simulith verify dynamodb` | **Available** — see [docs/compatibility.md](docs/compatibility.md) |
| `simulith report` | **Available** — render HTML from verify JSON reports |
