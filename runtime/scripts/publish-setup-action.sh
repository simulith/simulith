#!/usr/bin/env bash
# Copy setup-action/ to the public repo simulith/setup-action.
# With TAG set, attach runtime archives to that GitHub Release.
# ASSETS_DIR defaults to a download of the same tag from this repository.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
PUBLIC_REPO="${SIMULITH_SETUP_ACTION_REPO:-simulith/setup-action}"
BRANCH="${SETUP_ACTION_BRANCH:-main}"
TAG="${TAG:-}"
ASSETS_DIR="${ASSETS_DIR:-}"
TOKEN="${SIMULITH_SETUP_ACTION_TOKEN:-}"

if ! command -v gh >/dev/null 2>&1; then
  echo "gh is required" >&2
  exit 1
fi

# GitHub release/upload occasionally returns 5xx — retry with backoff (publish job is idempotent).
gh_with_retry() {
  local max="${GH_RETRY_MAX:-5}"
  local delay="${GH_RETRY_DELAY_SEC:-15}"
  local attempt=1
  while true; do
    if "$@"; then
      return 0
    fi
    local ec=$?
    if [ "$attempt" -ge "$max" ]; then
      return "$ec"
    fi
    echo "gh failed (exit ${ec}), retry ${attempt}/${max} in ${delay}s: $*" >&2
    sleep "$delay"
    attempt=$((attempt + 1))
    delay=$((delay * 2))
  done
}

if [ -n "$TOKEN" ]; then
  export GH_TOKEN="$TOKEN"
fi

if ! gh repo view "$PUBLIC_REPO" >/dev/null 2>&1; then
  gh repo create "$PUBLIC_REPO" --public \
    --description "Start Simulith on GitHub Actions. Release binaries live here." \
    --homepage "https://simulith.dev"
fi

work="$(mktemp -d)"
cleanup() { rm -rf "$work"; }
trap cleanup EXIT

remote="https://github.com/${PUBLIC_REPO}.git"
if [ -n "$TOKEN" ]; then
  remote="https://x-access-token:${TOKEN}@github.com/${PUBLIC_REPO}.git"
fi

if ! git clone --branch "$BRANCH" "$remote" "$work" 2>/dev/null; then
  rm -rf "$work"
  mkdir -p "$work"
  git -C "$work" init -b "$BRANCH"
  git -C "$work" remote add origin "$remote"
fi

cp "$ROOT/setup-action/action.yml" "$work/action.yml"
cp "$ROOT/setup-action/start.sh" "$work/start.sh"
cp "$ROOT/setup-action/README.md" "$work/README.md"
if [ -n "$TAG" ]; then
  bash "$ROOT/runtime/scripts/bump-setup-action-pins.sh" "$TAG" "$work/README.md"
fi
cp "$ROOT/LICENSE" "$work/LICENSE"
cp "$ROOT/NOTICE" "$work/NOTICE"
chmod +x "$work/start.sh"

git -C "$work" config user.name "github-actions[bot]"
git -C "$work" config user.email "41898282+github-actions[bot]@users.noreply.github.com"

git -C "$work" add action.yml start.sh README.md LICENSE NOTICE
if git -C "$work" diff --staged --quiet; then
  echo "Action files unchanged."
else
  if [ -n "$TAG" ]; then
    git -C "$work" commit -m "Publish setup-action ${TAG} (README pins + action files)."
  else
    git -C "$work" commit -m "Publish the Simulith setup action."
  fi
  git -C "$work" push origin "HEAD:${BRANCH}"
fi

if [ -z "$TAG" ]; then
  echo "No TAG — skipped release assets."
  exit 0
fi

if [ -z "$ASSETS_DIR" ]; then
  ASSETS_DIR="$(mktemp -d)"
  trap 'rm -rf "$work" "$ASSETS_DIR"' EXIT
  SOURCE_REPO="${GITHUB_REPOSITORY:-$(gh repo view --json nameWithOwner -q .nameWithOwner)}"
  gh release download "$TAG" --repo "$SOURCE_REPO" --dir "$ASSETS_DIR"
fi

notes="$(mktemp)"
version="${TAG#v}"
cat > "$notes" <<EOF
Runtime binaries for ${TAG}.

\`\`\`bash
docker pull simulith/simulith:${version}
\`\`\`

Pin the action to this tag. Guides: https://github.com/simulith/simulith-docs
EOF

shopt -s nullglob
assets=("$ASSETS_DIR"/*.tar.gz "$ASSETS_DIR"/*.zip "$ASSETS_DIR"/checksums.txt)
if [ "${#assets[@]}" -eq 0 ]; then
  echo "No release assets in ${ASSETS_DIR}" >&2
  exit 1
fi

if ! gh release view "$TAG" --repo "$PUBLIC_REPO" >/dev/null 2>&1; then
  gh_with_retry gh release create "$TAG" --repo "$PUBLIC_REPO" --target "$BRANCH" \
    --title "$TAG" --notes-file "$notes" "${assets[@]}"
else
  gh_with_retry gh release upload "$TAG" --repo "$PUBLIC_REPO" --clobber "${assets[@]}"
fi

echo "Published ${PUBLIC_REPO} ${TAG} (${#assets[@]} assets)"
