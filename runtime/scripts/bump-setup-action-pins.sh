#!/usr/bin/env bash
# Rewrite documented setup-action / Docker Hub pins to a release tag.
# Used when cutting a release (RELEASING.md) and by publish-setup-action.sh.
set -euo pipefail

TAG="${1:-}"
if [ -z "$TAG" ]; then
  echo "usage: bump-setup-action-pins.sh vX.Y.Z [file...]" >&2
  exit 1
fi
TAG="${TAG#v}"
TAG="v${TAG}"
VERSION="${TAG#v}"

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"

if [ "$#" -gt 1 ]; then
  shift
  FILES=("$@")
else
  FILES=(
    "$ROOT/setup-action/README.md"
    "$ROOT/runtime/docs/github-actions.md"
    "$ROOT/runtime/dockerhub/simulith/README.md"
  )
fi

for f in "${FILES[@]}"; do
  if [ ! -f "$f" ]; then
    echo "skip missing: $f" >&2
    continue
  fi
  sed -i "s|simulith/setup-action@v[0-9][0-9.]*|simulith/setup-action@${TAG}|g" "$f"
  sed -i "s|version: v[0-9][0-9.]*|version: ${TAG}|g" "$f"
  sed -i "s|simulith/simulith:0\.[0-9][0-9.]*|simulith/simulith:${VERSION}|g" "$f"
done

echo "setup-action pins → ${TAG}"
