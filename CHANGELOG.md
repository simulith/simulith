# Changelog

All notable changes to Simulith are recorded here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Security

- Refresh npm lockfiles for Console and Serverless examples: bump direct dependencies (Vite, react-router-dom) and apply `package.json` overrides for transitive packages in the Serverless v3 toolchain without moving to Serverless Framework v4.

### Added

- First public source release under the Apache License 2.0. Development continues from the published `v0.406.2` runtime and Console images; earlier release notes are on the GitHub Releases page of [simulith/setup-action](https://github.com/simulith/setup-action/releases).
- DynamoDB UpdateExpression: `if_not_exists` in `SET` clauses, including number `+` / `-` combinations and the extended verify scenario `update-expression-if-not-exists`.
- Fix SET validation to be syntax-only (existing operands work in `c = c + :inc`), reject nested paths, snapshot evaluation across REMOVE/ADD/SET clauses, and preserve number precision in SET/ADD arithmetic.
