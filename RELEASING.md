# Releasing

Releases are cut from this repository by the Lead Maintainer (see [GOVERNANCE.md](GOVERNANCE.md)). Contributors do not need any of this.

## What a release produces

[`.github/workflows/release.yml`](.github/workflows/release.yml) runs on a `v*` tag:

| Job | Needs | Output |
| --- | --- | --- |
| Build binaries | nothing | GoReleaser archives for linux/darwin/windows × amd64/arm64 (`runtime/.goreleaser.yaml`), uploaded as a workflow artifact |
| Docker smoke | nothing (Docker Hub login optional, only for pull rate limits) | Runtime and Console images build and pass `/health` |
| Publish — GitHub Release & npm | `RELEASE_PUBLISH=true`; optional `NPM_TOKEN` | GitHub Release with archives and checksums; `serverless-simulith` on npm |
| Publish — runtime / console image | `RELEASE_PUBLISH=true`, `DOCKERHUB_USERNAME`, `DOCKERHUB_TOKEN` | Multi-arch `simulith/simulith` and `simulith/console` |
| Publish — public setup-action | `RELEASE_PUBLISH=true`, `SIMULITH_SETUP_ACTION_TOKEN` | Action files and archives pushed to `simulith/setup-action` |
| Publish — Docker Hub overviews | Docker Hub secrets | Hub descriptions from `runtime/dockerhub/*/README.md` |

**Nothing is published unless the repository variable `RELEASE_PUBLISH` is `true`** (or a manual `workflow_dispatch` run sets `publish`). Without it, a tag only builds and smoke-tests. GHCR mirroring is opt-in with `RELEASE_GHCR_MIRROR=true`.

Secrets and variables (repository settings → Secrets and variables → Actions):

| Name | Kind | Used for |
| --- | --- | --- |
| `RELEASE_PUBLISH` | variable | Gate for every publish job |
| `RELEASE_GHCR_MIRROR` | variable | Optional GHCR mirror |
| `DOCKERHUB_USERNAME`, `DOCKERHUB_TOKEN` | secrets | Image push and Hub overview sync (token needs repository write) |
| `NPM_TOKEN` | secret | `serverless-simulith` publish (skipped with a warning when unset) |
| `SIMULITH_SETUP_ACTION_TOKEN` | secret | Push to `simulith/setup-action` (skipped with a warning when unset) |
| `RELEASE_PLEASE_TOKEN` | secret, optional | Token used for the GitHub Release instead of `GITHUB_TOKEN` |

Fork pull requests never receive these secrets, and CI does not need them.

## Cutting a release

1. Make sure `main` is green.
2. Move the `## [Unreleased]` notes in [CHANGELOG.md](CHANGELOG.md) under a new `## [X.Y.Z] - YYYY-MM-DD` heading. The release job copies that section into the GitHub Release notes.
3. Update version pins in docs: `bash runtime/scripts/bump-setup-action-pins.sh vX.Y.Z`, and `"version"` in `console/package.json`.
4. Open a pull request with those changes and merge it.
5. Tag the merge commit and push the tag:

   ```bash
   git tag -s vX.Y.Z -m "vX.Y.Z"
   git push origin vX.Y.Z
   ```

6. Watch the **Release** workflow. Re-running publish jobs is safe: the GitHub Release is edited in place and npm skips an existing version.

Versioning follows semantic versioning on the `0.x` line: a new feature bumps the minor version, a fix bumps the patch version.

## Docker Hub overviews only

`gh workflow run sync-dockerhub-overviews.yml` pushes `runtime/dockerhub/*/README.md` to Hub without a release.
