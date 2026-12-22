#!/usr/bin/env python3
"""Push runtime/dockerhub/*/README.md to Docker Hub repository overviews (full_description)."""

from __future__ import annotations

import json
import os
import sys
import urllib.error
import urllib.request

REPOS = (
    ("simulith", "simulith", "runtime/dockerhub/simulith/README.md"),
    ("simulith", "console", "runtime/dockerhub/console/README.md"),
)


def repo_root() -> str:
    env = os.environ.get("GITHUB_WORKSPACE")
    if env and os.path.isdir(os.path.join(env, "runtime")):
        return env
    here = os.path.dirname(os.path.abspath(__file__))
    return os.path.dirname(here)


def login(username: str, password: str) -> str:
    req = urllib.request.Request(
        "https://hub.docker.com/v2/users/login/",
        data=json.dumps({"username": username, "password": password}).encode(),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=60) as resp:
        data = json.loads(resp.read())
    token = data.get("token")
    if not token:
        raise RuntimeError("Docker Hub login response missing token")
    return token


def patch_overview(jwt: str, namespace: str, repository: str, full_description: str, dry_run: bool) -> None:
    url = f"https://hub.docker.com/v2/repositories/{namespace}/{repository}/"
    if dry_run:
        print(f"DRY RUN: PATCH {url} ({len(full_description)} bytes)")
        return
    req = urllib.request.Request(
        url,
        data=json.dumps({"full_description": full_description}).encode(),
        headers={
            "Authorization": f"JWT {jwt}",
            "Content-Type": "application/json",
        },
        method="PATCH",
    )
    with urllib.request.urlopen(req, timeout=120) as resp:
        resp.read()


def main() -> int:
    dry_run = "--dry-run" in sys.argv
    username = os.environ.get("DOCKERHUB_USERNAME", "").strip()
    password = os.environ.get("DOCKERHUB_TOKEN", "").strip()
    if not username or not password:
        print("Missing DOCKERHUB_USERNAME or DOCKERHUB_TOKEN", file=sys.stderr)
        return 1

    root = repo_root()
    jwt = login(username, password)

    for namespace, repository, rel_path in REPOS:
        path = os.path.join(root, rel_path)
        if not os.path.isfile(path):
            print(f"Missing overview source: {path}", file=sys.stderr)
            return 1
        with open(path, encoding="utf-8") as handle:
            content = handle.read()
        try:
            patch_overview(jwt, namespace, repository, content, dry_run)
        except urllib.error.HTTPError as err:
            body = err.read().decode("utf-8", errors="replace")
            if err.code == 403 and "insufficient scope" in body:
                print(
                    f"Docker Hub PATCH {namespace}/{repository}: token lacks repository write scope "
                    "(Hub API full_description). Update DOCKERHUB_TOKEN — see RELEASING.md.",
                    file=sys.stderr,
                )
            else:
                print(f"Docker Hub PATCH {namespace}/{repository} failed: {err.code} {body}", file=sys.stderr)
            return 1
        print(f"Synced {namespace}/{repository} from {rel_path}")

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
