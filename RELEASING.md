# Releasing

Releases are cut from this repository by the Lead Maintainer (see [GOVERNANCE.md](GOVERNANCE.md)). Contributors do not need any of this.

## What a release produces

[`.github/workflows/release.yml`](.github/workflows/release.yml) runs on a pushed `v*` tag, or on manual **workflow_dispatch**:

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
| `DOCKERHUB_USERNAME`, `DOCKERHUB_TOKEN` | secrets | Image push and Hub overview sync (token needs repository write) |
| `NPM_TOKEN` | secret | `serverless-simulith` publish (skipped with a warning when unset) |
| `SIMULITH_SETUP_ACTION_TOKEN` | secret | Push to `simulith/setup-action` (skipped with a warning when unset) |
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

1. Make sure `main` is green.
2. Move the `## [Unreleased]` notes in [CHANGELOG.md](CHANGELOG.md) under a new `## [X.Y.Z] - YYYY-MM-DD` heading. The release job copies that section into the GitHub Release notes.
3. Append a row for the release in [runtime/docs/parity-release-history.md](runtime/docs/parity-release-history.md) (same facts as [aws-parity-overview.md](runtime/docs/aws-parity-overview.md); do not guess counts).
4. Update version pins in docs: `bash runtime/scripts/bump-setup-action-pins.sh vX.Y.Z`, and `"version"` in `console/package.json` (run `npm install` in `console/` so `package-lock.json` matches). Fix any remaining version pins the script does not rewrite (for example `SIMULITH_VERSION=` in Docker Hub READMEs).
5. Open a pull request with those changes and merge it.
6. Tag the merge commit and push the tag (signed tag if you have a key; otherwise an annotated tag):

   ```bash
   git tag -s vX.Y.Z -m "vX.Y.Z"    # preferred when a signing key is configured
   # git tag -a vX.Y.Z -m "vX.Y.Z"  # use when you do not sign tags
   git push origin vX.Y.Z
   ```

7. Watch the **Release** workflow. With `RELEASE_PUBLISH=true`, images and the GitHub Release go public. Re-running publish jobs is safe: the GitHub Release is edited in place and npm skips an existing version.

Versioning follows semantic versioning on the `0.x` line: a new feature bumps the minor version, a fix bumps the patch version.

## Docker Hub overviews only

`gh workflow run sync-dockerhub-overviews.yml` pushes `runtime/dockerhub/*/README.md` to Hub without a release.