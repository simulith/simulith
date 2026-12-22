#!/usr/bin/env python3
"""Validate console inspector known-limit index against compatibility-matrix.md.

The index (console/src/data/inspector-known-limits.json) may only cite operations
whose API status in the matrix is partial or gap — never available.

Run from repo root:
  python3 runtime/scripts/check-inspector-limit-index.py
"""
from __future__ import annotations

import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
MATRIX = ROOT / "runtime" / "docs" / "compatibility-matrix.md"
INDEX = ROOT / "console" / "src" / "data" / "inspector-known-limits.json"

SECTION_RE = re.compile(r"^## (?P<title>.+)$", re.M)
ROW_RE = re.compile(
    r"^\|(?P<op>[^|]+)\|(?P<status>[^|]+)\|(?P<verify>[^|]+)\|", re.M
)
NON_SERVICE_SECTIONS = {"Summary", "Legend", "Verify scenario index"}

ALLOWED_STATUSES = {"partial", "gap"}

# Matrix section heading -> inspector `req.service` values (lowercase).
SECTION_TO_INSPECTOR_SERVICES: dict[str, list[str]] = {
    "CloudWatch Metrics": ["cloudwatch"],
}


def parse_matrix(text: str) -> dict[tuple[str, str], str]:
    """Map (section title, operation) -> status token."""
    rows: dict[tuple[str, str], str] = {}
    sections = list(SECTION_RE.finditer(text))
    for i, section in enumerate(sections):
        title = section.group("title").strip()
        if title in NON_SERVICE_SECTIONS:
            continue
        end = sections[i + 1].start() if i + 1 < len(sections) else len(text)
        body = text[section.end() : end]
        for row in ROW_RE.finditer(body):
            op = row.group("op").strip()
            if not op or op == "Operation" or set(op) <= set("- :"):
                continue
            status = row.group("status").strip().lower().split()[0]
            rows[(title, op)] = status
    return rows


def main() -> int:
    errors: list[str] = []

    if not INDEX.is_file():
        errors.append(f"missing index: {INDEX.relative_to(ROOT)}")
        print("\n".join(errors), file=sys.stderr)
        return 1

    index = json.loads(INDEX.read_text(encoding="utf-8"))
    matrix_rows = parse_matrix(MATRIX.read_text(encoding="utf-8"))

    for i, entry in enumerate(index.get("entries") or []):
        prefix = f"index entries[{i}]"
        section = (entry.get("matrixSection") or "").strip()
        operation = (entry.get("operation") or "").strip()
        status = (entry.get("status") or "").strip().lower()
        services = entry.get("services") or []

        if not section or not operation:
            errors.append(f"{prefix}: matrixSection and operation are required")
            continue

        matrix_status = matrix_rows.get((section, operation))
        if matrix_status is None:
            errors.append(
                f"{prefix}: no matrix row for {section!r} / {operation!r}"
            )
            continue

        if matrix_status == "available":
            errors.append(
                f"{prefix}: operation {operation!r} is available in the matrix "
                f"but listed in the inspector limit index"
            )
            continue

        if status and status not in ALLOWED_STATUSES:
            errors.append(f"{prefix}: status {status!r} must be partial or gap")
            continue

        if status and status != matrix_status:
            errors.append(
                f"{prefix}: index status {status!r} != matrix status {matrix_status!r}"
            )

        expected_services = SECTION_TO_INSPECTOR_SERVICES.get(section)
        if expected_services is not None:
            norm = [str(s).lower() for s in services]
            for exp in expected_services:
                if exp not in norm:
                    errors.append(
                        f"{prefix}: services {services!r} should include inspector "
                        f"service {exp!r} for matrix section {section!r}"
                    )

    if errors:
        print("check-inspector-limit-index: FAIL", file=sys.stderr)
        for e in errors:
            print(f"  - {e}", file=sys.stderr)
        return 1

    print("check-inspector-limit-index: OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
