#!/usr/bin/env python3
"""Remove internal engineering references from the public simulith-docs mirror."""
from __future__ import annotations

import re
import sys
from pathlib import Path

# Entire sections aimed at maintainers (not end users).
SECTION_DROP_RES = [
    re.compile(r"\n## Maintenance\b[\s\S]*?(?=\n## |\Z)", re.MULTILINE),
    re.compile(r"\n## What to do next \(priority\)\b[\s\S]*?(?=\n## |\Z)", re.MULTILINE),
]

# Lines pointing at removed maintainer-only docs (historical sanitize patterns).
MAINTAINER_MIRROR_LINE_RES = [
    re.compile(r"^Maintainer validator evidence.*$", re.MULTILINE),
    re.compile(
        r"^Unmodified validator layer 3/4 evidence is \*\*maintainer-only\*\*.*$",
        re.MULTILINE,
    ),
    re.compile(
        r"^Unmodified customer Terraform is validated \*\*externally\*\*.*validation-process\.md.*$",
        re.MULTILINE,
    ),
]

STORY_VALIDATION_RE = re.compile(
    r"\n> \*\*Story validation:\*\*[\s\S]*?(?=\n\n---|\n\n## )",
    re.MULTILINE,
)

INTERNAL_BLOCKQUOTE_RE = re.compile(
    r"\n> \*\*(?:Backlog(?: \(gaps\))?|Backlog IDs|MVP scope|Policy)[^*\n]*\*\*[^\n]*"
    r"(?:\n>[^\n]*)*",
    re.MULTILINE,
)

MAINTAINER_BLOCKQUOTE_RE = re.compile(
    r"\n> Machine-readable:[^\n]*(?:\n> Regenerate:[^\n]*)?",
    re.MULTILINE,
)

LAST_UPDATED_RE = re.compile(
    r"(Last updated:\s*\d{4}-\d{2}-\d{2})\s*\([^)]*(?:SML-|FW-)[^)]*\)",
    re.IGNORECASE,
)

# Parentheses that only exist to cite stories/backlog IDs.
INTERNAL_PAREN_RE = re.compile(
    r"\s*\((?:[^)]*(?:SML-\d+|FW-(?:[A-Z]+-\d+|PRD-\d+)|STORY-\d+)[^)]*)\)",
    re.IGNORECASE,
)

# Trailing em-dash clauses that cite stories, e.g. " — FW-PRD-012 / SML-060"
TRAILING_STORY_CLAUSE_RE = re.compile(
    r"\s+—\s+(?:"
    r"FW-(?:[A-Z]+-\d+|PRD-\d+)(?:\s*/\s*SML-\d+)?"
    r"|SML-\d+"
    r")[^.\n]*",
    re.IGNORECASE,
)

CURSOR_BACKTICK_RE = re.compile(r"`cursor/[^`]+`")
INTERNAL_BACKTICK_RE = re.compile(r"`(?:runtime/)?internal/[^`]+`")
FUTURE_WORK_BACKTICK_RE = re.compile(
    r"`(?:\.\./)*cursor/company/future-work/[^`]*`|"
    r"`future-work/[^`]*`|"
    r"`(?:\.\./)*cursor/analysis/[^`]*`",
    re.IGNORECASE,
)

MAINTAINER_LINE_RES = [
    re.compile(r"^\s*\*\*Shipped stories:\*\*.*$", re.MULTILINE),
    re.compile(r"^\s*\*\*Validation smoke:\*\*.*$", re.MULTILINE),
    re.compile(r"^\s*Validation: `(?:node cursor/|maintainer workflow)[^`]*`.*$", re.MULTILINE),
    re.compile(r"^\s*.*node cursor/scripts/.*$", re.MULTILINE),
    re.compile(r"^\s*\*\*Backlog IDs:\*\*.*$", re.MULTILINE),
    re.compile(r"^\s*\*\*Expansion backlog:\*\*.*$", re.MULTILINE),
    re.compile(r"^\s*\*\*Automated equivalent\*\*.*$", re.MULTILINE),
    re.compile(r"^\s*Schema reference: `runtime/internal/[^`]+`\.?\s*$", re.MULTILINE),
    re.compile(r"^\s*Product roadmap:.*cursor/.*$", re.MULTILINE),
    re.compile(r"^\s*Validation steps for SML-\d+:.*$", re.MULTILINE),
    re.compile(r"^\s*\| Protocol & errors.*$", re.MULTILINE),
    re.compile(r"^\s*\| Smithy contracts.*$", re.MULTILINE),
    re.compile(r"^\s*- \[?protocol\.md\]?.*$", re.MULTILINE),
    re.compile(r"^\s*- \[?smithy-contracts\.md\]?.*$", re.MULTILINE),
    re.compile(r"^\s*- \[?mvp-work-plan\.md\]?.*$", re.MULTILINE),
    re.compile(r"^\s*- \[?release\.md\]?.*$", re.MULTILINE | re.IGNORECASE),
    re.compile(
        r"^\s*\(Engineering doc —.*$",
        re.MULTILINE | re.IGNORECASE,
    ),
    re.compile(r"^.*cursor/company/future-work.*$", re.MULTILINE | re.IGNORECASE),
    re.compile(r"^.*Future work:.*cursor/.*$", re.MULTILINE | re.IGNORECASE),
    re.compile(
        r"^\s*\*\*Layer 3 — unmodified prod validator:\*\*.*$",
        re.MULTILINE | re.IGNORECASE,
    ),
]
HEADING_STORY_SUFFIX_RE = re.compile(
    r"^(#{1,6}\s+.+?)\s+\((?:SML-\d+|FW-[^)]+)\)\s*$",
    re.MULTILINE,
)

# Table cells: "yes (`scenario`) (SML-062)" — keep scenario, drop story tail if any left
TABLE_STORY_TAIL_RE = re.compile(r"\s+\(SML-\d+[^)]*\)")


def sanitize_text(text: str) -> str:
    text = STORY_VALIDATION_RE.sub("", text)
    text = INTERNAL_BLOCKQUOTE_RE.sub("", text)
    text = MAINTAINER_BLOCKQUOTE_RE.sub("", text)
    for pat in SECTION_DROP_RES:
        text = pat.sub("", text)

    text = LAST_UPDATED_RE.sub(r"\1.", text)
    text = INTERNAL_PAREN_RE.sub("", text)
    text = TRAILING_STORY_CLAUSE_RE.sub("", text)
    text = HEADING_STORY_SUFFIX_RE.sub(r"\1", text)
    text = TABLE_STORY_TAIL_RE.sub("", text)

    text = CURSOR_BACKTICK_RE.sub("", text)
    text = INTERNAL_BACKTICK_RE.sub("the runtime", text)
    text = FUTURE_WORK_BACKTICK_RE.sub("the product backlog", text)

    for pat in MAINTAINER_LINE_RES:
        text = pat.sub("", text)

    for pat in MAINTAINER_MIRROR_LINE_RES:
        text = pat.sub("", text)

    # Residual standalone story/backlog tokens in prose.
    text = re.sub(r"\bSML-\d+\b", "", text)
    text = re.sub(r"\bFW-(?:[A-Z]+-\d+|PRD-\d+)\b", "", text)
    text = re.sub(r"\bSTORY-\d+\b", "", text)

    # Internal roadmap phase labels (B7, B10, etc.) — not end-user vocabulary.
    text = re.sub(r"\bB(?:7|8|9|10)(?:\+|\s*[–-]\s*B\d+)?\b", "", text)
    text = re.sub(r"\bedge stack\b", "DNS, TLS, and CDN services", text, flags=re.IGNORECASE)
    text = re.sub(r"\bpost-B10\b", "future expansion", text, flags=re.IGNORECASE)

    # Trim trailing spaces on lines (preserve markdown structure).
    text = "\n".join(line.rstrip() for line in text.splitlines())
    text = re.sub(r"\n{3,}", "\n\n", text)
    return text.strip() + "\n"


def sanitize_file(path: Path) -> bool:
    original = path.read_text(encoding="utf-8")
    updated = sanitize_text(original)
    if updated != original:
        path.write_text(updated, encoding="utf-8")
        return True
    return False


def main() -> int:
    if len(sys.argv) < 2:
        print("usage: sanitize-public-docs.py <mirror-root> [file.md ...]", file=sys.stderr)
        return 1

    mirror_root = Path(sys.argv[1]).resolve()
    if not mirror_root.is_dir():
        print(f"missing mirror: {mirror_root}", file=sys.stderr)
        return 1

    if len(sys.argv) > 2:
        targets = [Path(a).resolve() for a in sys.argv[2:]]
    else:
        targets = []
        for pattern in ("*.md", "*.tf", "*.example"):
            targets.extend(mirror_root.rglob(pattern))
        targets = sorted(set(targets))

    changed = 0
    for md in targets:
        if not md.is_file():
            continue
        try:
            md.relative_to(mirror_root)
        except ValueError:
            print(f"skip (outside mirror): {md}", file=sys.stderr)
            continue
        if sanitize_file(md):
            changed += 1

    print(f"sanitize ok ({mirror_root}) — {changed} file(s) updated")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
