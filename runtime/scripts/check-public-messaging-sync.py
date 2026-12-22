#!/usr/bin/env python3
"""Ensure public marketing copy matches compatibility-matrix service count.

Run from repo root:
  python3 runtime/scripts/check-public-messaging-sync.py

Fails when Docker Hub README, quickstart, or using-simulith copy drifts from the
matrix or retains a stale service count. Secret-free; reads only this repository.
"""
from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
MATRIX = ROOT / "runtime" / "docs" / "compatibility-matrix.md"
DOCKER_RUNTIME = ROOT / "runtime" / "dockerhub" / "simulith" / "README.md"
DOCKER_CONSOLE = ROOT / "runtime" / "dockerhub" / "console" / "README.md"
USING_SIMULITH = ROOT / "runtime" / "docs" / "using-simulith.md"
COMPAT_INTRO = ROOT / "runtime" / "docs" / "compatibility.md"
QUICKSTART = ROOT / "runtime" / "docs" / "quickstart.md"
RUNTIME_DOCS_README = ROOT / "runtime" / "docs" / "README.md"

REQUIRED_QUICKSTART_GUIDES = frozenset(
    {"ebs.md", "cost-explorer.md", "cloudformation.md", "cloudwatch-metrics.md"}
)

STALE_COUNT_RE = re.compile(
    r"\b(twenty-one|Twenty-one|21 services)\b",
    re.I,
)

STALE_FILES = [
    DOCKER_RUNTIME,
    DOCKER_CONSOLE,
    USING_SIMULITH,
    COMPAT_INTRO,
]


def matrix_service_count(text: str) -> int | None:
    m = re.search(r"\| Services in matrix \| (\d+) ", text)
    return int(m.group(1)) if m else None


def count_wording(n: int) -> re.Pattern[str]:
    words = {
        21: r"twenty[- ]one",
        22: r"twenty[- ]two",
        23: r"twenty[- ]three",
        24: r"twenty[- ]four",
        25: r"twenty[- ]five",
    }
    word = words.get(n)
    if word:
        return re.compile(rf"{word}|\b{n}\b", re.I)
    return re.compile(rf"\b{n}\b")


def main() -> int:
    errors: list[str] = []

    if not MATRIX.is_file():
        print(f"missing {MATRIX}", file=sys.stderr)
        return 1

    matrix_text = MATRIX.read_text(encoding="utf-8")
    expected = matrix_service_count(matrix_text)
    if expected is None:
        errors.append("compatibility-matrix.md: could not parse | Services in matrix | N |")
        expected = -1

    if DOCKER_RUNTIME.is_file():
        hub = DOCKER_RUNTIME.read_text(encoding="utf-8")
        if "| EC2 " not in hub and "EC2 (metadata" not in hub:
            errors.append(f"{DOCKER_RUNTIME.name}: missing EC2 row in services table")
        if expected >= 0 and not count_wording(expected).search(hub):
            errors.append(
                f"{DOCKER_RUNTIME.relative_to(ROOT)}: missing service count wording for {expected} areas"
            )
        if "Cost Explorer" not in hub:
            errors.append(f"{DOCKER_RUNTIME.name}: missing Cost Explorer row")
    else:
        errors.append(f"missing {DOCKER_RUNTIME.relative_to(ROOT)}")

    for path in STALE_FILES:
        if not path.is_file():
            continue
        for match in STALE_COUNT_RE.finditer(path.read_text(encoding="utf-8")):
            errors.append(f"{path.relative_to(ROOT)}: stale count {match.group(0)!r}")
            break

    for path in (QUICKSTART, RUNTIME_DOCS_README, USING_SIMULITH, COMPAT_INTRO):
        if not path.is_file():
            errors.append(f"missing {path.relative_to(ROOT)}")
            continue
        rel = path.relative_to(ROOT)
        text = path.read_text(encoding="utf-8")
        for match in STALE_COUNT_RE.finditer(text):
            errors.append(f"{rel}: stale count {match.group(0)!r}")
            break
        if path == QUICKSTART:
            missing = REQUIRED_QUICKSTART_GUIDES - {
                m for m in re.findall(r"\]\(([^)]+)\)", text) if m.endswith(".md")
            }
            if missing:
                errors.append(f"{rel}: missing guide links {sorted(missing)}")
        if path in (USING_SIMULITH, COMPAT_INTRO) and expected >= 0:
            if not count_wording(expected).search(text):
                errors.append(f"{rel}: missing service count wording for {expected} areas")

    if errors:
        print("Public messaging sync FAILED:", file=sys.stderr)
        for e in errors:
            print(f"  - {e}", file=sys.stderr)
        return 1

    print(f"OK: public messaging aligned with matrix ({expected} service areas)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
