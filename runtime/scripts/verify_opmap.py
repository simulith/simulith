#!/usr/bin/env python3
"""Scenario → operation map for verify depth.

`internal/verify/opmap/coverage.json` lists, per matrix section, the operation
row and the `simulith verify` scenarios that exercise it. `check-verify-depth.py`
counts available rows from that file. Counting `yes` tokens in the markdown is
not the source.

The map is generated from the Verify column (backtick names that exist in
`scenarios.go`) plus EXTRAS for scenarios that have no available row. A scenario
that exists in Go and is missing here fails this check and the Go test in
`internal/verify/opmap`.

Run from repo root or runtime/:
    python3 runtime/scripts/verify_opmap.py
    python3 runtime/scripts/verify_opmap.py --write
"""
from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
MATRIX = ROOT / "runtime" / "docs" / "compatibility-matrix.md"
VERIFY_DIR = ROOT / "runtime" / "internal" / "verify"
MAP_PATH = VERIFY_DIR / "opmap" / "coverage.json"

SECTION_RE = re.compile(r"^## (?P<title>.+)$", re.M)
ROW_RE = re.compile(r"^\|(?P<op>[^|]+)\|(?P<status>[^|]+)\|(?P<verify>[^|]+)\|", re.M)
NAME_RE = re.compile(r'^\s*\{name:\s*"(?P<name>[^"]+)"', re.M)
SLUG_RE = re.compile(r"^[a-z][a-z0-9]*(-[a-z0-9]+)*$")
TICK_RE = re.compile(r"`([^`]+)`")

VERIFIED_TOKENS = {"yes", "extended"}
KNOWN_TOKENS = VERIFIED_TOKENS | {"no"}
NON_SERVICE_SECTIONS = {
    "Summary",
    "Legend",
    "Verify scenario index",
    "Maintenance",
    "Related",
}

# Matrix section -> verify packages allowed to supply its scenarios.
# Cross-package entries are explicit: SSM sessions and VPC compute live in ec2;
# CloudWatch Metrics also covers dashboards and alarms.
SECTION_PACKAGES: dict[str, tuple[str, ...]] = {
    "DynamoDB": ("dynamodb",),
    "SQS": ("sqs",),
    "SSM Parameter Store": ("ssm", "ec2"),
    "S3": ("s3",),
    "Lambda": ("lambda",),
    "API Gateway": ("apigateway",),
    "Secrets Manager": ("secretsmanager",),
    "KMS": ("kms",),
    "Cognito (Identity Provider)": ("cognito",),
    "SES (Simple Email Service)": ("ses",),
    "SNS (Simple Notification Service)": ("sns",),
    "EventBridge (CloudWatch Events)": ("eventbridge",),
    "CloudWatch Logs": ("cloudwatch",),
    "CloudWatch Metrics": ("cloudwatchmetrics", "cloudwatchdashboards", "cloudwatchalarms"),
    "VPC (EC2 networking)": ("vpc", "ec2"),
    "Auto Scaling (EC2 capacity)": ("ec2",),
    "EBS (EC2 API)": ("ec2",),
    "RDS (Postgres sidecar)": ("rds",),
    "IAM": ("iam",),
    "Route 53": ("route53",),
    "ACM": ("acm",),
    "CloudFront": ("cloudfront",),
    "CloudFormation": ("cloudformation",),
    "Cost Explorer (local estimate)": ("cost",),
}

# Scenarios with no available matrix row. ValidateTemplate is verified but not
# an available operation. inventory-refresh calls a Simulith-only HTTP hook.
EXTRAS: dict[str, dict[str, list[str]]] = {
    "EventBridge (CloudWatch Events)": {
        "Schema registry": ["schema-registry-discovery"],
    },
    "CloudFormation": {
        "ValidateTemplate": ["validate-template"],
    },
    "Cost Explorer (local estimate)": {
        "Simulith inventory refresh": ["inventory-refresh"],
    },
}

SOURCE = (
    "Scenario to matrix operation. Depth counts available rows with a non-empty "
    "list. Regenerate with runtime/scripts/verify_opmap.py --write."
)


def go_scenarios() -> dict[str, str]:
    """Scenario name -> package directory."""
    found: dict[str, str] = {}
    for path in sorted(VERIFY_DIR.glob("*/scenarios*.go")):
        pkg = path.parent.name
        for name in NAME_RE.findall(path.read_text(encoding="utf-8")):
            found.setdefault(name, pkg)
    return found


def verify_token(cell: str) -> str:
    return cell.strip().split(" ")[0].strip("`*").lower()


def cell_scenarios(cell: str, known: dict[str, str], title: str, op: str, errors: list[str]) -> list[str]:
    names: list[str] = []
    for tick in TICK_RE.findall(cell):
        if not SLUG_RE.match(tick):
            continue
        if tick not in known:
            errors.append(
                f"compatibility-matrix.md § {title}: {op} names unknown scenario {tick!r}"
            )
            continue
        if tick not in names:
            names.append(tick)
    return names


def parse_rows(text: str, known: dict[str, str], errors: list[str]) -> dict[str, dict[str, dict]]:
    """Section -> op -> {status, token, scenarios} for table rows that name a scenario or are available."""
    sections: dict[str, dict[str, dict]] = {}
    marks = list(SECTION_RE.finditer(text))
    for i, mark in enumerate(marks):
        title = mark.group("title").strip()
        if title in NON_SERVICE_SECTIONS:
            continue
        end = marks[i + 1].start() if i + 1 < len(marks) else len(text)
        body = text[mark.end() : end]
        ops: dict[str, dict] = {}
        for row in ROW_RE.finditer(body):
            op = row.group("op").strip()
            if not op or op == "Operation" or set(op) <= set("- :"):
                continue
            status = row.group("status").strip().lower()
            token = verify_token(row.group("verify"))
            scenarios = cell_scenarios(row.group("verify"), known, title, op, errors)
            if status == "available" and token not in KNOWN_TOKENS:
                errors.append(
                    f"compatibility-matrix.md § {title}: {op} has verify {token!r}; "
                    f"use one of {sorted(KNOWN_TOKENS)}"
                )
            if status == "available" and token in VERIFIED_TOKENS and not scenarios:
                errors.append(
                    f"compatibility-matrix.md § {title}: {op} is {token} but names no scenario"
                )
            if status == "available" and token == "no" and scenarios:
                errors.append(
                    f"compatibility-matrix.md § {title}: {op} is no but names {scenarios}"
                )
            if scenarios or status == "available":
                ops[op] = {"status": status, "token": token, "scenarios": scenarios}
        if ops:
            sections[title] = ops
    return sections


def build_sections(text: str, known: dict[str, str], errors: list[str]) -> dict[str, dict]:
    rows = parse_rows(text, known, errors)
    built: dict[str, dict] = {}
    for title, ops in rows.items():
        operations: dict[str, list[str]] = {}
        for op, info in ops.items():
            if info["scenarios"]:
                operations[op] = list(info["scenarios"])
        for op, names in EXTRAS.get(title, {}).items():
            current = operations.setdefault(op, [])
            for name in names:
                if name not in known:
                    errors.append(f"EXTRAS § {title}: unknown scenario {name!r}")
                    continue
                if name not in current:
                    current.append(name)
        if title not in SECTION_PACKAGES:
            errors.append(f"verify_opmap.py: no SECTION_PACKAGES entry for {title!r}")
            continue
        allowed = SECTION_PACKAGES[title]
        used: list[str] = []
        for names in operations.values():
            for name in names:
                pkg = known.get(name)
                if pkg is None:
                    continue
                if pkg not in allowed:
                    errors.append(
                        f"compatibility-matrix.md § {title}: scenario {name} lives in "
                        f"{pkg}, not in {list(allowed)}"
                    )
                elif pkg not in used:
                    used.append(pkg)
        built[title] = {"packages": list(allowed), "operations": operations}
    for title in EXTRAS:
        if title not in built:
            errors.append(f"EXTRAS section {title!r} is not in the matrix")
    return built


def mapped_names(sections: dict[str, dict]) -> set[str]:
    names: set[str] = set()
    for section in sections.values():
        for ops in section["operations"].values():
            names.update(ops)
    return names


def build_document(text: str, known: dict[str, str], errors: list[str]) -> dict:
    sections = build_sections(text, known, errors)
    missing = sorted(set(known) - mapped_names(sections))
    for name in missing:
        errors.append(
            f"scenario {name} ({known[name]}) is in scenarios.go but missing from the map"
        )
    extra = sorted(mapped_names(sections) - set(known))
    for name in extra:
        errors.append(f"coverage map names {name}, which is not a Go scenario")
    return {"version": 1, "source": SOURCE, "sections": sections}


def canonical(doc: dict) -> str:
    return json.dumps(doc, indent=2, ensure_ascii=False) + "\n"


def load_map() -> dict:
    return json.loads(MAP_PATH.read_text(encoding="utf-8"))


def depth_by_title(text: str, known: dict[str, str]) -> dict[str, int]:
    """Available rows whose map list is non-empty, keyed by matrix section title."""
    doc = load_map()
    sections = doc["sections"]
    counts: dict[str, int] = {}
    marks = list(SECTION_RE.finditer(text))
    for i, mark in enumerate(marks):
        title = mark.group("title").strip()
        if title in NON_SERVICE_SECTIONS or title not in sections:
            continue
        end = marks[i + 1].start() if i + 1 < len(marks) else len(text)
        body = text[mark.end() : end]
        ops = sections[title]["operations"]
        verified = 0
        for row in ROW_RE.finditer(body):
            op = row.group("op").strip()
            if not op or op == "Operation" or set(op) <= set("- :"):
                continue
            if row.group("status").strip().lower() != "available":
                continue
            if ops.get(op):
                verified += 1
        counts[title] = verified
    return counts


def check(text: str | None = None) -> list[str]:
    errors: list[str] = []
    matrix = text if text is not None else MATRIX.read_text(encoding="utf-8")
    known = go_scenarios()
    if not known:
        return ["no scenarios found under runtime/internal/verify"]
    expected = build_document(matrix, known, errors)
    if not MAP_PATH.exists():
        errors.append(f"missing {MAP_PATH.relative_to(ROOT)}; run verify_opmap.py --write")
        return errors
    current = MAP_PATH.read_text(encoding="utf-8")
    want = canonical(expected)
    if current != want:
        errors.append(
            "coverage.json diverges from the matrix and EXTRAS; "
            "run python3 runtime/scripts/verify_opmap.py --write"
        )
    return errors


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--write", action="store_true", help="rewrite coverage.json")
    args = parser.parse_args()

    errors: list[str] = []
    matrix = MATRIX.read_text(encoding="utf-8")
    known = go_scenarios()
    doc = build_document(matrix, known, errors)
    if args.write:
        if errors:
            print("\nFAIL:", file=sys.stderr)
            for e in errors:
                print(f"  - {e}", file=sys.stderr)
            return 1
        MAP_PATH.parent.mkdir(parents=True, exist_ok=True)
        with MAP_PATH.open("w", encoding="utf-8", newline="\n") as fh:
            fh.write(canonical(doc))
        print(f"Wrote {MAP_PATH.relative_to(ROOT)} ({len(mapped_names(doc['sections']))} scenarios)")
        return 0

    errors = check(matrix)
    if errors:
        print("\nFAIL:", file=sys.stderr)
        for e in errors:
            print(f"  - {e}", file=sys.stderr)
        return 1
    print(f"OK: {MAP_PATH.relative_to(ROOT)} matches the matrix ({len(known)} scenarios)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
