# Changelog

All notable changes to Simulith are recorded here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.408.1] - 2026-12-30

### Fixed

- **Console:** The browser tab favicon uses an **S** for Simulith.

## [0.408.0] - 2026-12-29

### Added

- **Console:** The browser tab uses the Simulith brand favicon.

### Changed

- **Public docs and Docker Hub:** Open-source messaging — links to [simulith/simulith](https://github.com/simulith/simulith), Apache-2.0, and contributing guidance in quickstart, using-simulith, the simulith-docs mirror index, and Hub overviews.

## [0.407.3] - 2026-12-28

### Changed

- **serverless-simulith:** `serverless` is now an optional peer dependency, so installing the plugin no longer pulls the Serverless CLI by itself.
- **hello-serverless example:** uses the maintained `osls` v3 CLI instead of the discontinued `serverless` package, which removes the vulnerable `decompress` and `simple-git` packages. Requires Node.js 20.19 or later.

## [0.407.2] - 2026-12-28

### Fixed

- **macOS build:** The S3 on-disk layout migration compiles on macOS again.
- **S3 keys containing `%`:** Objects written by v0.406.2 with a `%` in the key, which v0.407.0 could not read on Linux and Docker, are readable again.

### Changed

- **v0.407.1 was tagged but never published**, because its macOS build failed. This release includes everything listed under 0.407.1 below.

## [0.407.1] - 2026-12-24

### Fixed

- **S3 aws-chunked uploads:** Decode `Content-Encoding: aws-chunked` and `STREAMING-*` `x-amz-content-sha256` bodies on PutObject and UploadPart; stored bytes and ETags match decoded content-length. Malformed framing is rejected instead of stored as object data.
- **S3 Range requests:** `GetObject` and `HeadObject` honor `Range` for partial content (fixes corrupted `aws s3 cp` downloads for objects larger than the CLI multipart threshold).
- **S3 CopyObject:** `x-amz-copy-source` keys may contain `?`; only an unencoded `?versionId=` query suffix is stripped (other `?` characters stay in the key).
- **S3 GetObjectTagging:** Untagged objects return HTTP 200 with an empty `TagSet` (matches AWS), instead of `NoSuchTagSet` errors during metadata walks. **UploadPartCopy is still not implemented** — `aws s3 cp` for objects above the CLI multipart threshold (about 8 MB), within the same bucket or across buckets, may fail or use client fallbacks that Simulith does not fully emulate; copy smaller objects or use single-part uploads where needed.
- **S3 disk paths:** New writes use literal `<datadir>/<bucket>/<key>` on Linux/Docker (v0.406.2 style) and percent-encoded segments on native Windows when required. On Linux/Docker, **one-time startup migration** (first S3 layout ensure per process) renames v0.407.0 percent-encoded object **files** to literal paths when safe; clashes (object file vs key prefix, e.g. `t:x` vs `t:x/y`, or `d:1` vs `d%3A1/f`) are **skipped with a warning** — dual-path reads keep working. After a successful rename, empty encoded parent directories are removed so `DeleteBucket` can succeed. **Downgrading to v0.407.0** after migration may not see objects that were moved to literal paths. **PutObject** returns **409 Conflict** when the target path is the on-disk file another key resolves to (including v0.407.0 encoded paths while a stale v0.406.2 literal copy still exists). Reads and deletes on **every OS** try both layouts; writes and deletes refuse paths claimed by another key. PutObject commits bytes before metadata (Windows `MoveFileEx` replace); ranged reads retry once or return `PreconditionFailed` if the file changes mid-read.
- **S3 DeleteBucket:** Rejects delete when the bucket directory still contains any files, even if metadata counts are zero.
- **S3 bucket names:** Reject empty names, `..`, `_blobs`, and path separators at the state layer to avoid unsafe on-disk paths.
- **Distribution:** Runtime and Console container images include `THIRD_PARTY_LICENSES.md` and `TRADEMARKS.md` alongside `NOTICE`.
- **Serverless example:** README documents only what `serverless deploy` and `serverless info --verbose` actually print.

### Changed

- **Data note:** Objects uploaded with affected AWS CLI / SDK v3 streaming clients on Simulith ≤ v0.407.0 may already be stored with aws-chunked framing in the payload; they must be **re-uploaded** after upgrading.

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
- **`simulith verify` timeout:** every `verify` command was cut off after 5 minutes because the `verify cost` default overrode the shared flag. The other commands default to 20 minutes again; `verify cost` keeps 5 minutes.
- **`simulith verify dynamodb` / `ec2` cleanup:** tables, VPCs, instances, volumes and Auto Scaling resources are now torn down after failures, timeouts and a single Ctrl+C, and anything that cannot be deleted is listed in the report. Pressing Ctrl+C a second time forces an exit and can leave resources behind.
- **Verify scenarios:** corrected DynamoDB table tags, batch get, projection expression and 1 MB pagination; EC2 picks an availability zone that offers the instance type.
- Runtime passes `go vet` cleanly; CI runs `go vet` on the runtime module.
- Lambda **python3** invoke on Windows tries `python` when `python3` is not on `PATH`.
- Release workflow rehearsals on branch refs (no `v*` tag): GoReleaser snapshot builds and Docker smoke tests without writing registry build-cache manifests.

### Documentation

- Known DynamoDB differences from AWS are listed in `runtime/docs/compatibility.md`: bare reserved words are accepted, the 400 KB item limit is not enforced, page boundaries can differ and tag reads are immediately consistent.
- Contributor and agent guidance (`AGENTS.md`, `CONTRIBUTING.md`, and related docs).
- Public docs mirror and messaging sync checks restored in CI.