# Releasing

Releases are cut from this repository by the Lead Maintainer (see [GOVERNANCE.md](GOVERNANCE.md)). Contributors do not need any of this.

## What a release produces

[`.github/workflows/release.yml`](.github/workflows/release.yml) runs when a release pull request is merged, on a pushed `v*` tag, or on manual **workflow_dispatch**:

| Job | Needs | Output |
| --- | --- | --- |
| Build binaries | nothing | GoReleaser archives for linux/darwin/windows × amd64/arm64 (`runtime/.goreleaser.yaml`), uploaded as a workflow artifact |
| Docker smoke | nothing (Docker Hub login optional, only for pull rate limits) | Runtime and Console images build and pass `/health` |
| Publish — GitHub Release & npm | publishing gate; optional `NPM_TOKEN` | GitHub Release with archives and checksums; `serverless-simulith` on npm |
| Publish — runtime / console image | publishing gate, `DOCKERHUB_USERNAME`, `DOCKERHUB_TOKEN` | Multi-arch `simulith/simulith` and `simulith/console` |
| Publish — public setup-action | publishing gate, `SIMULITH_SETUP_ACTION_TOKEN` | Action files and archives pushed to `simulith/setup-action` |
| Publish — Docker Hub overviews | Docker Hub secrets | Hub descriptions from `runtime/dockerhub/*/README.md` |

**Publishing is gated.** Nothing is pushed to GitHub Releases, npm, Docker Hub, or the public setup-action repo unless:

- a **`v*` tag is pushed** and the repository variable **`RELEASE_PUBLISH` is `true`**, or
- a **manual run** sets **`publish=true`** and the workflow runs on a **`v*` tag ref**.

**Warning:** With `RELEASE_PUBLISH=true`, pushing any `v*` tag publishes binaries, images, and the GitHub Release **publicly**. Tag-only pushes with `RELEASE_PUBLISH` unset or `false` still build and smoke-test but do not publish.

GHCR mirroring is opt-in with `RELEASE_GHCR_MIRROR=true`. Registry buildcache manifests on Docker Hub are updated only on a publishing run, not during rehearsals.

Secrets and variables (repository settings → Secrets and variables → Actions):

| Name | Kind | Used for |
| --- | --- | --- |
| `RELEASE_PUBLISH` | variable | Gate publish jobs on tag push |
| `RELEASE_GHCR_MIRROR` | variable | Optional GHCR mirror |
| `DOCS_MIRROR_SYNC` | variable | Sync `simulith/simulith-docs` on each release |
| `DOCKERHUB_USERNAME`, `DOCKERHUB_TOKEN` | secrets | Image push and Hub overview sync (token needs repository write) |
| `NPM_TOKEN` | secret | `serverless-simulith` publish (skipped with a warning when unset) |
| `SIMULITH_SETUP_ACTION_TOKEN` | secret | Push to `simulith/setup-action` (skipped with a warning when unset) |
| `SIMULITH_DOCS_SYNC_TOKEN` | secret | Push to `simulith/simulith-docs` (Contents write on that repository only) |
| `RELEASE_PLEASE_TOKEN` | secret, optional | Token used for the GitHub Release instead of `GITHUB_TOKEN` |

Fork pull requests never receive these secrets, and CI does not need them.

## Rehearsal (no publish)

Before the first real release—or after changing GoReleaser or Docker packaging—run a full build without publishing:

```bash
gh workflow run release.yml --ref main -f publish=false
```

Use any branch ref (for example `main`); a `v*` tag is **not** required. The workflow builds all GoReleaser archives and `checksums.txt`, uploads them as the **simulith-binaries** artifact, and runs Docker smoke tests. All **Publish —** jobs are skipped. GoReleaser uses `--snapshot` when the ref is not a `v*` tag.

`publish=true` on a branch ref is rejected immediately. To rehearse publish steps, dispatch from the release tag with `publish=true` (still only publishes if secrets and tokens are configured).

## Cutting a release

1. Make sure `main` is green, then run (needs a clean tree and an authenticated `gh`):

   ```bash
   node scripts/release.mjs prepare --dry-run   # optional: version and notes only
   node scripts/release.mjs prepare
   ```

   It opens the **Release vX.Y.Z** pull request with the changelog, version pins, and [parity history](runtime/docs/parity-release-history.md) updated. Notes come from `## [Unreleased]` in [CHANGELOG.md](CHANGELOG.md), or from the commit subjects when that section is empty.
2. Review the pull request and merge it. **With `RELEASE_PUBLISH=true` the merge publishes the release.** [`release-tag.yml`](.github/workflows/release-tag.yml) creates the tag and starts the **Release** workflow on it, plus the docs mirror when `DOCS_MIRROR_SYNC=true`.

Versioning follows semantic versioning on the `0.x` line: a `feat:` commit or a breaking change (`!`) since the last tag bumps the minor version, anything else bumps the patch version. Override with `--bump minor`, `--bump patch`, or `--version X.Y.Z`.

### If a release fails

- **Flaky step:** re-run the failed jobs. Publishing is safe to repeat: the GitHub Release is edited in place and npm skips an existing version.
- **Broken code:** fix it on `main` and release the next patch version. Never move or reuse a tag.
- **Tag exists but Release did not start:** `gh workflow run release.yml --ref vX.Y.Z -f publish=true`.

Pushing a `v*` tag by hand still works and follows the same publishing gate.

## Docs mirror

[`sync-simulith-docs.yml`](.github/workflows/sync-simulith-docs.yml) publishes `runtime/docs/` to `simulith/simulith-docs`. To run it without a release: `gh workflow run sync-simulith-docs.yml --ref main -f publish=true`. Leave `publish` off to only build and check the mirror.

## Docker Hub overviews only

`gh workflow run sync-dockerhub-overviews.yml` pushes `runtime/dockerhub/*/README.md` to Hub without a release.