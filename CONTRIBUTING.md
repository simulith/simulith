# Contributing to Simulith

Thanks for your interest. Please read this page first. It sets expectations so nobody wastes time.

The default integration branch is **`main`**. Open pull requests against `main`.

AI-assisted contributions are welcome; you must understand, test, and take responsibility for what you submit.

## How to send a change

1. **Fork and clone** the repository.
2. **Create a branch** from `main` for your change.
3. **Make the change** with tests (see [Development setup](#development-setup) and the [Pull request checklist](#pull-request-checklist)).
4. **Commit** with DCO sign-off: `git commit -s`.
5. **Push** to your fork and **open a pull request** against `main`. Use a **pull request title** in conventional form (`feat:`, `fix:`, `docs:`, and similar); merged pull requests are squash-merged, so that title becomes the commit on `main`.

With [GitHub CLI](https://cli.github.com/):

```bash
gh repo fork simulith/simulith --clone
cd simulith
git switch -c my-change main
# edit, test, then:
git commit -s -m "fix: dynamodb support ReturnValuesOnConditionCheckFailure"
git push -u origin my-change
gh pr create --base main --title "fix: dynamodb support ReturnValuesOnConditionCheckFailure"
```

Without `gh`, fork the repository on GitHub, then clone your fork and add `upstream`:

```bash
git clone https://github.com/YOUR_USER/simulith.git
cd simulith
git remote add upstream https://github.com/simulith/simulith.git
```

For the branch, commits, and push, the rest is the same as above; open the pull request from the GitHub page.

**CI for outside contributors:** GitHub Actions checks on pull requests from forks stay **pending** until a maintainer approves the workflow run. That is normal; it does not mean the change is ignored.

| Kind of change | Open an issue first? |
| --- | --- |
| New AWS service or operation | Yes |
| New feature | Yes |
| Large refactor | Yes |
| Bug fix | No |
| Docs | No |
| Tests | No |

For rows marked **Yes**, wait for a clear "yes" from the maintainer before writing a lot of code.

You do **not** need access to a real AWS account to contribute. The maintainer compares behaviour against AWS when it matters for review.

## Maintenance reality

- Simulith has **one maintainer** who works on it **part time, roughly 4 hours a week**.
- There are **no promised response times** for issues, pull requests, or questions. Some will wait weeks. Some may be closed without a detailed review if they do not fit the project direction.
- Small, focused pull requests with tests get reviewed first. Large changes without prior discussion will probably not be merged.
- The project direction (which AWS services, and how deep) is decided by the maintainer. Opening an issue to discuss is welcome. It does not commit anyone to build it.
- This repository is where Simulith is developed. The maintainer's own changes go through the same pull requests and CI as everyone else's.
- Roles and how decisions are made are described in [GOVERNANCE.md](GOVERNANCE.md).

## Before you start

- **Bugs and feature ideas:** use the [issue templates](https://github.com/simulith/simulith/issues/new/choose) on GitHub (they ask for version, reproduction steps, and redacted output).
- **Security issues:** do not open a public issue. See [SECURITY.md](SECURITY.md).

## Development setup

Requirements: Go 1.25 or newer, Node.js 20 or newer (Console only), Python 3.8+ (doc consistency checks), Docker (optional: RDS/EC2 sidecars and image builds).

```bash
# Runtime
cd runtime
go build ./cmd/simulith
go vet ./...
go test ./...

# Console
cd console
npm ci
npm run typecheck
npm run build
npm run test:inspector
```

Run the runtime locally with `go run ./cmd/simulith start` (listens on `127.0.0.1:4566`). See [runtime/docs/quickstart.md](runtime/docs/quickstart.md). The CI workflow in [.github/workflows/ci.yml](.github/workflows/ci.yml) is the reference for every check a pull request must pass.

### Windows (PowerShell)

Examples in this repo often use Bash line continuations (`\`). In PowerShell, use backticks for line breaks or paste one line per flag. For AWS CLI JSON, pass a file with forward slashes: `--item file://C:/temp/item.json`. For multiline GitHub CLI pull request bodies: `gh pr create --title "..." --body-file pr-body.md`.

## Pull request checklist

- One topic per pull request.
- Tests for new behaviour. Runtime handlers should have Go tests next to the handler. HTTP behaviour changes should also update or add a `simulith verify` scenario when practical.
- If you add, change, or remove an AWS operation, update [runtime/docs/compatibility-matrix.md](runtime/docs/compatibility-matrix.md) and the service guide under `runtime/docs/` in the same pull request.
- CI is green.
- No secrets, real AWS account IDs, customer names, or personal data in code, fixtures, or docs. Use `123456789012` for account IDs and `example.com` for domains.

## Developer Certificate of Origin (DCO)

Simulith uses the [Developer Certificate of Origin 1.1](https://developercertificate.org/) instead of a CLA. By signing off a commit you certify that you wrote the change or otherwise have the right to submit it under the project's license (Apache-2.0).

Add a `Signed-off-by` line to **every commit**:

```bash
git commit -s -m "dynamodb: support ReturnValuesOnConditionCheckFailure"
```

which produces:

```text
Signed-off-by: Your Name <your.email@example.com>
```

Use your real name (or the name you are publicly known by) and an email you can be reached at. Pull requests with unsigned commits cannot be merged. To fix the last commit: `git commit --amend -s`. For several commits: `git rebase --signoff main`.

Full DCO text:

```text
Developer Certificate of Origin
Version 1.1

Copyright (C) 2004, 2006 The Linux Foundation and its contributors.

Everyone is permitted to copy and distribute verbatim copies of this
license document, but changing it is not allowed.

Developer's Certificate of Origin 1.1

By making a contribution to this project, I certify that:

(a) The contribution was created in whole or in part by me and I
    have the right to submit it under the open source license
    indicated in the file; or

(b) The contribution is based upon previous work that, to the best
    of my knowledge, is covered under an appropriate open source
    license and I have the right under that license to submit that
    work with modifications, whether created in whole or in part
    by me, under the same open source license (unless I am
    permitted to submit under a different license), as indicated
    in the file; or

(c) The contribution was provided directly to me by some other
    person who certified (a), (b) or (c) and I have not modified
    it.

(d) I understand and agree that this project and the contribution
    are public and that a record of the contribution (including all
    personal information I submit with it, including my sign-off) is
    maintained indefinitely and may be redistributed consistent with
    this project or the open source license(s) involved.
```

## License of contributions

Contributions are accepted under the [Apache License 2.0](LICENSE) (inbound = outbound, see section 5 of the license). You keep the copyright on your contribution.

## Code of conduct

Participation is governed by the [Code of Conduct](CODE_OF_CONDUCT.md).
