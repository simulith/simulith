# Governance

Simulith uses a **Lead Maintainer** model: one person is accountable for the project and has the final say, and other people can take on clearly scoped responsibility as the project grows.

## Today

Simulith is **maintained by one person, part time**. There are no guaranteed response times for issues, pull requests, or security reports. See [CONTRIBUTING.md](CONTRIBUTING.md) for what that means in practice. The roles below describe how responsibility is shared when more people get involved; most of them are empty for now. Current role holders are listed in [MAINTAINERS.md](MAINTAINERS.md).

## Roles

**Contributor** — anyone who opens an issue, comments, improves docs, or sends a pull request. No permissions needed. Contributions are accepted under Apache-2.0 with a DCO sign-off.

**Triager** — helps keep the tracker usable: labels issues, asks for reproductions, closes duplicates and stale reports. Triagers do not merge code.

**Maintainer** — owns an **area** (for example a group of AWS services, the Console, the setup action, or the docs). Within that area a maintainer reviews and merges pull requests and keeps CI green. A maintainer cannot, without Lead Maintainer approval, change this governance document, the license, the trademark policy, release infrastructure or publishing channels, or the list of maintainers.

**Lead Maintainer** — currently Mauricio Cadavid. The Lead Maintainer has final authority over:

- project direction and roadmap;
- licensing;
- the Simulith name, logo, trademark, and brand;
- release infrastructure and publishing channels: the GitHub organization, the `simulith/*` images on Docker Hub, npm packages, and the simulith.dev domain;
- adding and removing Triagers and Maintainers.

## How decisions are made

- **Day to day: lazy consensus.** A pull request that passes CI and gets an approving review from someone responsible for that area can be merged if nobody raises an objection.
- **Contested changes** are discussed in the open, in the pull request, the issue, or GitHub Discussions. People should explain trade-offs and try to converge. If they cannot, the Lead Maintainer makes the call and writes down why.
- **Governance, license, trademark, and release infrastructure** are decided by the Lead Maintainer.

## Compatibility principle

Simulith is only useful if its AWS behaviour can be trusted. So:

- A change that alters AWS-facing behaviour (request parsing, responses, errors, persisted state) needs a test.
- Behaviour claims should be backed by the [compatibility matrix](runtime/docs/compatibility-matrix.md) and, where practical, a `simulith verify` scenario. The matrix is updated in the same pull request as the code.
- **Partial but documented beats silently wrong.** It is better to return a clear "not supported" error and list a limit in the docs than to return a response that looks like AWS but behaves differently.

## Becoming a Maintainer or Triager

1. Build a track record: useful reviews, issues, and merged pull requests in an area over a sustained period.
2. Someone (you, a Maintainer, or the Lead Maintainer) nominates you, publicly or privately.
3. The Lead Maintainer approves. The role is scoped to a named area and recorded in [MAINTAINERS.md](MAINTAINERS.md).

People can step down at any time by saying so. Roles can be removed by the Lead Maintainer, for example after long inactivity or a Code of Conduct violation.

## Conduct

Everyone in project spaces follows the [Code of Conduct](CODE_OF_CONDUCT.md).

## Changing this document

Changes to this document are made by the Lead Maintainer through a pull request.
