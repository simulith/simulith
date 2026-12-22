#!/usr/bin/env python3
"""Rewrite monorepo-only markdown links for the public simulith-docs mirror."""
from __future__ import annotations

import re
import sys
from pathlib import Path

CURSOR_LINK_RE = re.compile(r"\[([^\]]+)\]\([^)]*cursor[^)]*\)", re.IGNORECASE)
BACKTICK_CURSOR_RE = re.compile(
    r"\[`([^`]+)`\]\([^)]*cursor[^)]*\)", re.IGNORECASE
)
MARKDOWN_LINK_RE = re.compile(r"\[([^\]]+)\]\(([^)]+)\)")
DOCS_PATH_RE = re.compile(r"^(?:\.\./)+docs/(.+)$")
DOCKERHUB_RE = re.compile(r"(?:\.\./)+dockerhub/", re.IGNORECASE)
CONSOLE_REPO_RE = re.compile(r"(?:\.\./)+console/README\.md$", re.IGNORECASE)
RUNTIME_README_RE = re.compile(r"^(?:\.\./)+README\.md$")
SCRIPTS_RE = re.compile(r"(?:\.\./)+scripts/", re.IGNORECASE)
SEEDS_RE = re.compile(r"(?:\.\./)+seeds/", re.IGNORECASE)
GITHUB_RE = re.compile(r"(?:\.\./)+\.github/", re.IGNORECASE)
INFRA_RE = re.compile(r"(?:\.\./)+infrastructure/", re.IGNORECASE)
MAINTAINER_DOCS = frozenset(
    {
        "protocol.md",
        "smithy-contracts.md",
        "aws-parity-overview.md",
        "trust-bundle.md",
        "CHANGELOG.md",
        "console-parity-overview.md",
        "release.md",
        "public-docs-audience.md",
        "simulith-docs.md",
    }
)

HUB_RUNTIME = "https://hub.docker.com/r/simulith/simulith"
HUB_CONSOLE = "https://hub.docker.com/r/simulith/console"


def depth_from_root(md_file: Path, mirror_root: Path) -> int:
    rel_dir = md_file.parent.relative_to(mirror_root)
    return len(rel_dir.parts)


def link_to_root_doc(md_file: Path, mirror_root: Path, doc_path: str) -> str:
    path_part, sep, anchor = doc_path.partition("#")
    ups = depth_from_root(md_file, mirror_root)
    prefix = "../" * ups
    return f"{prefix}{path_part}{sep}{anchor}" if sep else f"{prefix}{path_part}"


def rewrite_target(target: str, md_file: Path, mirror_root: Path) -> str | None:
    target = target.strip()
    if not target or target.startswith(("http://", "https://", "mailto:", "#")):
        return target

    path_part, sep, anchor = target.partition("#")
    anchor_suffix = sep + anchor if sep else ""

    base_name = Path(path_part).name
    if base_name in MAINTAINER_DOCS:
        return None

    docs_match = DOCS_PATH_RE.match(path_part)
    if docs_match:
        return link_to_root_doc(md_file, mirror_root, docs_match.group(1) + anchor_suffix)

    if path_part == "release.md" or path_part.endswith("/release.md"):
        return "https://simulith.dev" + anchor_suffix

    if Path(path_part).name == "RELEASING.md":
        return "https://github.com/simulith/simulith/blob/main/RELEASING.md" + anchor_suffix

    if DOCKERHUB_RE.search(path_part):
        if "console" in path_part.lower():
            return HUB_CONSOLE + anchor_suffix
        return HUB_RUNTIME + anchor_suffix

    if CONSOLE_REPO_RE.match(path_part):
        return link_to_root_doc(md_file, mirror_root, "console.md" + anchor_suffix)

    if RUNTIME_README_RE.match(path_part):
        return link_to_root_doc(md_file, mirror_root, "README.md" + anchor_suffix)

    if (
        SCRIPTS_RE.search(path_part)
        or GITHUB_RE.search(path_part)
        or INFRA_RE.search(path_part)
        or SEEDS_RE.search(path_part)
    ):
        return None

    return target


def rewrite_markdown(text: str, md_file: Path, mirror_root: Path) -> str:
    text = CURSOR_LINK_RE.sub(r"\1", text)
    text = BACKTICK_CURSOR_RE.sub(r"`\1`", text)
    text = text.replace("../examples/", "examples/")
    text = text.replace("](../examples/", "](examples/")
    text = re.sub(r"\(\.\./\.\./cursor[^)]*\)", "", text, flags=re.IGNORECASE)
    text = re.sub(r"`node cursor/[^`]+`", "`maintainer workflow`", text)
    text = re.sub(r"node cursor/[^\s)]+", "maintainer workflow", text)

    def repl(match: re.Match[str]) -> str:
        label, target = match.group(1), match.group(2)
        new_target = rewrite_target(target, md_file, mirror_root)
        if new_target is None:
            return label
        return f"[{label}]({new_target})"

    text = MARKDOWN_LINK_RE.sub(repl, text)
    text = re.sub(r"\n{3,}", "\n\n", text)
    return text


def main() -> int:
    if len(sys.argv) < 3:
        print("usage: rewrite-docs-mirror-links.py <mirror-root> <file.md> [...]", file=sys.stderr)
        return 1

    mirror_root = Path(sys.argv[1]).resolve()
    exit_code = 0
    for arg in sys.argv[2:]:
        md_file = Path(arg).resolve()
        if not md_file.is_file() or md_file.suffix.lower() != ".md":
            continue
        try:
            md_file.relative_to(mirror_root)
        except ValueError:
            print(f"skip (outside mirror): {md_file}", file=sys.stderr)
            exit_code = 1
            continue
        original = md_file.read_text(encoding="utf-8")
        updated = rewrite_markdown(original, md_file, mirror_root)
        if updated != original:
            md_file.write_text(updated, encoding="utf-8")
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
