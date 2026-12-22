# Security policy

## Scope

Simulith is a **local development and CI emulator**. It is not meant to be exposed to untrusted networks or to hold real data or credentials. By default the runtime binds to `127.0.0.1`, accepts dummy credentials, and does not verify SigV4 signatures unless `SIMULITH_VALIDATE_SIGV4=true` is set.

In scope, for example:

- Ways for a request to read or write files outside the configured state directory.
- Code execution on the host beyond what a feature documents (Lambda subprocesses and Docker sidecars run code by design).
- Vulnerabilities in the official container images or release binaries.
- Secrets accidentally committed to this repository.

Usually out of scope: missing authentication when Simulith is bound to `0.0.0.0` or published on a public network, differences from AWS IAM authorization (Simulith does not enforce IAM policies), and denial of service against a local process.

## Reporting a vulnerability

Please **do not open a public issue**.

1. Preferred: use **Report a vulnerability** on the repository's **Security** tab (GitHub private vulnerability reporting).
2. Alternative: email **simulithcloud@gmail.com** with "SECURITY" in the subject.

Include the affected version or commit, steps to reproduce, and the impact you expect.

## What to expect

Simulith has one maintainer working on it part time. There is **no guaranteed response time**. Best effort is to acknowledge reports within about two weeks and to coordinate a fix and disclosure date with you. Please allow up to 90 days before public disclosure, or less if a fix ships earlier.

## Supported versions

Only the latest release gets fixes. Older releases are not patched.
