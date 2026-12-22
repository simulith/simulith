#!/usr/bin/env python3
"""Check published verify scenario names and counts against the Go source.

`allScenarios` in internal/verify/<pkg>/scenarios.go is what `simulith verify`
actually runs. Three documents repeat that list by hand — the scenario index in
compatibility-matrix.md, the CI table in compatibility.md and the `--skip-aws`
example in each service guide — and they drift silently. This derives the list
from the Go source and fails on any mismatch.

Run from repo root or runtime/:
  python3 runtime/scripts/check-verify-scenarios.py
"""
from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
VERIFY_DIR = ROOT / "runtime" / "internal" / "verify"
DOCS = ROOT / "runtime" / "docs"
MATRIX = DOCS / "compatibility-matrix.md"
COMPATIBILITY = DOCS / "compatibility.md"

# verify cost is always Simulith-only and has no --skip-aws flag.
ALWAYS_SIMULITH_ONLY = frozenset({"cost"})

# | Service | `simulith verify <cmd> [--skip-aws]` | N |
CI_ROW_RE = re.compile(
    r"^\| (?P<service>[^|]+?) \| `simulith verify (?P<cmd>[a-z0-9-]+)(?P<skip> --skip-aws)?` \| (?P<count>\d+) \|",
    re.M,
)
# `simulith verify <cmd> [--skip-aws]   # ... (N scenarios)`
GUIDE_COUNT_RE = re.compile(
    r"simulith verify (?P<cmd>[a-z0-9-]+)(?: --skip-aws)?[^\n(]*\((?P<count>\d+) scenarios\)"
)
SCENARIO_NAME_RE = re.compile(r"^\s*\{name:\s*\"(?P<name>[^\"]+)\"", re.M)
INDEX_SECTION_RE = re.compile(r"^## Verify scenario index$(?P<body>[\s\S]*?)(?=^## |\Z)", re.M)
INDEX_ROW_RE = re.compile(r"^\| (?P<service>[^|]+?) \| (?P<default>[^|]+) \| (?P<extended>[^|]+) \|$", re.M)


def read(path: Path) -> str:
    return path.read_text(encoding="utf-8")


def scenario_block(text: str, var: str) -> list[str] | None:
    """Names in `var scenarios = []scenario{...}`, in declaration order."""
    start = text.find(f"var {var} = []scenario{{")
    if start == -1:
        return None
    end = text.find("\n}", start)
    return SCENARIO_NAME_RE.findall(text[start:end])


def go_scenarios(cmd: str) -> tuple[list[str], list[str]] | None:
    """(default, extended) scenario names for a verify CLI command."""
    src = VERIFY_DIR / cmd.replace("-", "") / "scenarios.go"
    if not src.exists():
        return None
    text = read(src)
    default = scenario_block(text, "defaultScenarios")
    if default is None:
        default = scenario_block(text, "allScenarios") or []
    return default, scenario_block(text, "extendedScenarios") or []


def cell_names(cell: str) -> list[str]:
    return re.findall(r"`([^`]+)`", cell)


def check() -> list[str]:
    errors: list[str] = []
    compat = read(COMPATIBILITY)
    matrix = read(MATRIX)

    ci_rows = list(CI_ROW_RE.finditer(compat))
    if not ci_rows:
        return ["compatibility.md: CI verify smoke table not found"]

    index_body = INDEX_SECTION_RE.search(matrix)
    index_rows = (
        {m.group("service").strip(): m for m in INDEX_ROW_RE.finditer(index_body.group("body"))}
        if index_body
        else {}
    )
    if not index_rows:
        errors.append("compatibility-matrix.md: '## Verify scenario index' table not found")

    documented = set()
    for row in ci_rows:
        service = row.group("service").strip()
        cmd = row.group("cmd")
        documented.add(cmd)
        if cmd in ALWAYS_SIMULITH_ONLY:
            if row.group("skip"):
                errors.append(
                    f"compatibility.md: {service} is always Simulith-only; "
                    f"do not pass --skip-aws to `simulith verify {cmd}`"
                )
        elif not row.group("skip"):
            errors.append(f"compatibility.md: {service} CI row must include --skip-aws")
        found = go_scenarios(cmd)
        if found is None:
            errors.append(f"{service}: no internal/verify/{cmd.replace('-', '')}/scenarios.go")
            continue
        default, extended = found

        declared = int(row.group("count"))
        if declared != len(default):
            errors.append(
                f"compatibility.md: {service} declares {declared} default scenarios, "
                f"Go has {len(default)}"
            )

        index = index_rows.get(service)
        if index is None:
            if index_rows:
                errors.append(f"compatibility-matrix.md: no scenario index row for {service}")
        else:
            if cell_names(index.group("default")) != default:
                errors.append(
                    f"compatibility-matrix.md: {service} default scenarios differ from Go — "
                    f"expected {', '.join(default)}"
                )
            listed_extended = cell_names(index.group("extended"))
            if listed_extended != extended:
                expected = ", ".join(extended) if extended else "—"
                errors.append(
                    f"compatibility-matrix.md: {service} extended scenarios differ from Go — "
                    f"expected {expected}"
                )

        guide = DOCS / f"{cmd}.md"
        if guide.exists():
            for m in GUIDE_COUNT_RE.finditer(read(guide)):
                if m.group("cmd") == cmd and int(m.group("count")) != len(default):
                    errors.append(
                        f"{cmd}.md: says {m.group('count')} scenarios, Go has {len(default)}"
                    )

    for src in sorted(VERIFY_DIR.glob("*/scenarios.go")):
        pkg = src.parent.name
        if not any(cmd.replace("-", "") == pkg for cmd in documented):
            errors.append(f"compatibility.md: internal/verify/{pkg} has no row in the CI table")

    return errors


def main() -> int:
    errors = check()
    if errors:
        print("check-verify-scenarios: FAIL")
        for e in errors:
            print(f"  - {e}")
        return 1
    print("check-verify-scenarios: OK")
    return 0


if __name__ == "__main__":
    sys.exit(main())
