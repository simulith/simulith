# Changelog

All notable changes to Simulith are recorded here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.407.0] - 2026-12-23

First public source release in [simulith/simulith](https://github.com/simulith/simulith) under the [Apache License 2.0](LICENSE). Binaries and images continue from the `v0.406.2` line published via [simulith/setup-action](https://github.com/simulith/setup-action/releases); earlier release notes remain on that repository.

### Added

- DynamoDB `UpdateExpression`: `if_not_exists` in `SET` clauses, including number `+` / `-` arithmetic, with extended verify scenario coverage.

### Changed

- DynamoDB `SET` assignments on nested paths (for example `SET a.b = :v`) now return `ValidationException` instead of writing a literal top-level attribute name.
- Go **1.25** is required to build the runtime.

### Security

- Refreshed npm lockfiles for Console and Serverless examples: bumped direct dependencies (Vite, react-router-dom) and applied `package.json` overrides for transitive packages in the Serverless v3 toolchain without moving to Serverless Framework v4.
- Routine dependency updates for Go and JavaScript dependencies (Dependabot and manual bumps).

### Fixed

- **S3 (native Windows):** Percent-encode unsafe object-key path segments on disk (including `%`) so Serverless deployment artifacts with ISO-8601 colons in keys no longer fail with `failed to put object`; legacy disk paths are not used when that would collide with another key (for example `a:b` vs literal `a%3Ab`).
- **Serverless example:** `hello-serverless` postinstall installs `serverless-simulith` plugin deps; README clarifies plugin activation requires an explicit Simulith signal (`AWS_ENDPOINT_URL`, `SIMULITH=1`, or `AWS_PROFILE=simulith`), not `custom.simulith.endpoint` alone.
- Runtime passes `go vet` cleanly; CI runs `go vet` on the runtime module.
- Lambda **python3** invoke on Windows tries `python` when `python3` is not on `PATH`.
- Release workflow rehearsals on branch refs (no `v*` tag): GoReleaser snapshot builds and Docker smoke tests without writing registry build-cache manifests.

### Documentation

- Contributor and agent guidance (`AGENTS.md`, `CONTRIBUTING.md`, and related docs).
- Public docs mirror and messaging sync checks restored in CI.