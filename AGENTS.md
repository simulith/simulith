# Agent and automation guide

Human contributors should read [CONTRIBUTING.md](CONTRIBUTING.md) first. This file is a short map for AI coding agents and similar tools — it does not replace the contributor guide.

## Repository

- **Default branch:** `main`
- **Layout:** `runtime/` (Go emulator and CLI), `console/` (web Console), `setup-action/` (GitHub Action), root policy docs (`CONTRIBUTING.md`, `SECURITY.md`, …)

## Build and test

```bash
cd runtime && go build ./cmd/simulith && go vet ./... && go test ./...
cd console && npm ci && npm run typecheck && npm run build && npm run test:inspector
```

When you touch verify scenarios or their docs: `python3 runtime/scripts/check-verify-scenarios.py` (and related `runtime/scripts/check-*.py` checks that CI runs). Public docs mirror: `bash runtime/scripts/build-docs-mirror.sh` then `bash runtime/scripts/smoke-docs-mirror.sh`.

## Change rules

- One topic per pull request; **DCO sign-off** on every commit (`git commit -s`).
- Adding, changing, or removing an **AWS HTTP operation** updates [runtime/docs/compatibility-matrix.md](runtime/docs/compatibility-matrix.md) and the matching service guide under `runtime/docs/` in the same change.
- Behaviour changes should include Go tests; update or add `simulith verify` scenarios when practical.
- Do not commit secrets, tokens, real `.env` files, real AWS account IDs, or customer data in code, fixtures, or docs.

## More detail

Process, review expectations, and full DCO text: [CONTRIBUTING.md](CONTRIBUTING.md).