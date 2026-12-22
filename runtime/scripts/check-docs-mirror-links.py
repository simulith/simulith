#!/usr/bin/env python3
"""Verify internal markdown links and public-doc hygiene in the simulith-docs mirror."""
from __future__ import annotations

import re
import sys
from pathlib import Path

LINK_RE = re.compile(r"\[([^\]]*)\]\(([^)]+)\)")

FORBIDDEN_PATTERNS: list[tuple[str, re.Pattern[str]]] = [
    ("SML story id", re.compile(r"\bSML-\d+\b")),
    ("FW backlog id", re.compile(r"\bFW-(?:[A-Z]+-\d+|PRD-\d+)\b")),
    ("cursor/ path", re.compile(r"cursor/(?:company|analysis)/", re.IGNORECASE)),
    ("internal/ path", re.compile(r"(?:runtime/)?internal/", re.IGNORECASE)),
    ("internal repository", re.compile(r"simulith/simulith-internal", re.IGNORECASE)),
    ("roadmap phase code", re.compile(r"\bB(?:7|8|9|10)(?:\+|\s*[–-]\s*B\d+)?\b")),
    ("edge stack jargon", re.compile(r"\bedge stack\b", re.IGNORECASE)),
]

FORBIDDEN_SCAN_SUFFIXES = {".md", ".tf", ".example"}


def check_mirror(mirror_root: Path) -> list[tuple[str, str, str]]:
    broken: list[tuple[str, str, str]] = []
    for md in sorted(mirror_root.rglob("*.md")):
        text = md.read_text(encoding="utf-8")
        for match in LINK_RE.finditer(text):
            target = match.group(2).strip()
            if target.startswith(("http://", "https://", "mailto:", "#")):
                continue
            path_part, _, _anchor = target.partition("#")
            if not path_part:
                continue
            if path_part.startswith("/"):
                broken.append((str(md.relative_to(mirror_root)), target, "absolute path"))
                continue
            resolved = (md.parent / path_part).resolve()
            try:
                resolved.relative_to(mirror_root.resolve())
            except ValueError:
                broken.append((str(md.relative_to(mirror_root)), target, "outside mirror"))
                continue
            if not resolved.exists():
                broken.append((str(md.relative_to(mirror_root)), target, "missing file"))
    return broken


def check_forbidden(mirror_root: Path) -> list[tuple[str, str, str, int]]:
    hits: list[tuple[str, str, str, int]] = []
    for path in sorted(mirror_root.rglob("*")):
        if not path.is_file() or path.suffix not in FORBIDDEN_SCAN_SUFFIXES:
            continue
        text = path.read_text(encoding="utf-8")
        for line_no, line in enumerate(text.splitlines(), start=1):
            for label, pat in FORBIDDEN_PATTERNS:
                if pat.search(line):
                    hits.append((str(path.relative_to(mirror_root)), label, line.strip(), line_no))
                    break
    return hits


def main() -> int:
    args = [a for a in sys.argv[1:] if a != "--forbidden"]
    forbidden_only = "--forbidden" in sys.argv[1:]
    root = Path(args[0] if args else "dist/simulith-docs-mirror").resolve()
    if not root.is_dir():
        print(f"missing mirror: {root}", file=sys.stderr)
        return 1

    exit_code = 0

    if not forbidden_only:
        broken = check_mirror(root)
        if broken:
            for src, tgt, reason in broken:
                print(f"{src} -> {tgt} ({reason})", file=sys.stderr)
            print(f"link check fail: {len(broken)} broken", file=sys.stderr)
            exit_code = 1
        else:
            print(f"link check ok ({root})")

    if forbidden_only or "--forbidden" in sys.argv:
        hits = check_forbidden(root)
        if hits:
            for src, label, snippet, line_no in hits:
                preview = snippet if len(snippet) <= 120 else snippet[:117] + "..."
                print(f"{src}:{line_no} [{label}] {preview}", file=sys.stderr)
            print(f"forbidden pattern check fail: {len(hits)} hit(s)", file=sys.stderr)
            exit_code = 1
        elif forbidden_only:
            print(f"forbidden pattern check ok ({root})")

    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
