#!/usr/bin/env python3
"""Derive verify depth per service from the scenario map and fail on drift.

Tier A says what Simulith ships; verify depth says how much of it a `simulith
verify` scenario actually exercises. Source of truth:
internal/verify/opmap/coverage.json (scenario → operation), checked against the
Verify column of compatibility-matrix.md. The depth block in
aws-parity-overview.md is generated from that map, so a hand-edited number is
a failure, not a variant.

Run from repo root or runtime/:
  python3 runtime/scripts/check-verify-depth.py
  python3 runtime/scripts/check-verify-depth.py --write
"""
from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path

import verify_opmap

ROOT = Path(__file__).resolve().parents[2]
AWS_PARITY = ROOT / "runtime" / "docs" / "aws-parity-overview.md"
MATRIX = ROOT / "runtime" / "docs" / "compatibility-matrix.md"

BEGIN = "<!-- BEGIN generated: verify-depth -->"
END = "<!-- END generated: verify-depth -->"

SECTION_RE = re.compile(r"^## (?P<title>.+)$", re.M)
ROW_RE = re.compile(r"^\|(?P<op>[^|]+)\|(?P<status>[^|]+)\|(?P<verify>[^|]+)\|", re.M)
SUMMARY_ROW_RE = re.compile(
    r"^\| \*\*(?P<name>[^*]+)\*\*[^|]*\|\s*(?P<ops>\d+)\s*\|", re.M
)

VERIFIED_TOKENS = {"yes", "extended"}
KNOWN_TOKENS = VERIFIED_TOKENS | {"no"}

# Bar approximating the study DoD ("verify for the top 5 ops"):
MIN_VERIFIED_OPS = 5
MIN_DEPTH_PCT = 60

# Matrix section heading -> executive summary service name, when they differ.
SECTION_ALIASES = {
    "SSM Parameter Store": "SSM",
    "Cognito (Identity Provider)": "Cognito",
    "SES (Simple Email Service)": "SES",
    "SNS (Simple Notification Service)": "SNS",
    "EventBridge (CloudWatch Events)": "EventBridge",
    "VPC (EC2 networking)": "VPC",
    "RDS (Postgres sidecar)": "RDS",
}
NON_SERVICE_SECTIONS = {"Summary", "Legend", "Verify scenario index"}


def verify_token(cell: str) -> str:
    return cell.strip().split(" ")[0].strip("`*").lower()


def parse_matrix(text: str) -> tuple[dict[str, dict], list[str]]:
    """Map service -> {ops, verified} counting rows whose API status is available."""
    errors: list[str] = []
    services: dict[str, dict] = {}
    sections = list(SECTION_RE.finditer(text))
    for i, section in enumerate(sections):
        title = section.group("title").strip()
        if title in NON_SERVICE_SECTIONS:
            continue
        end = sections[i + 1].start() if i + 1 < len(sections) else len(text)
        body = text[section.end() : end]
        name = SECTION_ALIASES.get(title, title)
        ops = 0
        for row in ROW_RE.finditer(body):
            op = row.group("op").strip()
            if not op or op == "Operation" or set(op) <= set("- :"):
                continue
            if row.group("status").strip().lower() != "available":
                continue
            ops += 1
            token = verify_token(row.group("verify"))
            if token not in KNOWN_TOKENS:
                errors.append(
                    f"compatibility-matrix.md § {title}: {op} has verify {token!r}; "
                    f"use one of {sorted(KNOWN_TOKENS)}"
                )
        if ops:
            services[name] = {"title": title, "ops": ops, "verified": 0}
    return services, errors


def parse_summary(text: str) -> dict[str, int]:
    start = text.index("## Executive summary")
    end = text.index("\n## ", start + 1)
    available: dict[str, int] = {}
    for m in SUMMARY_ROW_RE.finditer(text[start:end]):
        name = m.group("name").strip()
        if name != "Total":
            available[name] = int(m.group("ops"))
    if not available:
        raise SystemExit("executive summary has no service rows")
    return available


def depth_pct(svc: dict) -> int:
    return round(100 * svc["verified"] / svc["ops"])


def at_bar(svc: dict) -> bool:
    return (
        svc["verified"] >= min(MIN_VERIFIED_OPS, svc["ops"])
        and depth_pct(svc) >= MIN_DEPTH_PCT
    )


def render_block(order: list[str], services: dict[str, dict]) -> str:
    ops = sum(services[n]["ops"] for n in order)
    verified = sum(services[n]["verified"] for n in order)
    pct = round(100 * verified / ops)
    passing = sum(1 for n in order if at_bar(services[n]))

    lines = [
        BEGIN,
        "",
        "| Service | Ops | With verify | Depth | Bar |",
        "| --- | ---: | ---: | ---: | --- |",
    ]
    for name in order:
        svc = services[name]
        lines.append(
            f"| {name} | {svc['ops']} | {svc['verified']} | "
            f"**{depth_pct(svc)}%** | {'yes' if at_bar(svc) else '**below**'} |"
        )
    lines.append(
        f"| **Total** | **{ops}** | **{verified}** | **~{pct}%** | "
        f"**{passing} / {len(order)} at bar** |"
    )
    lines += ["", END]
    return "\n".join(lines)


def write_text(path: Path, text: str) -> None:
    with path.open("w", encoding="utf-8", newline="\n") as fh:
        fh.write(text)


def splice(text: str, block: str) -> str:
    start = text.index(BEGIN)
    end = text.index(END) + len(END)
    return text[:start] + block + text[end:]


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--write", action="store_true", help="rewrite the depth block in place")
    args = parser.parse_args()

    parity_text = AWS_PARITY.read_text(encoding="utf-8")
    matrix_text = MATRIX.read_text(encoding="utf-8")

    services, errors = parse_matrix(matrix_text)
    errors.extend(verify_opmap.check(matrix_text))
    if verify_opmap.MAP_PATH.exists():
        covered = verify_opmap.depth_by_title(matrix_text, verify_opmap.go_scenarios())
        for svc in services.values():
            svc["verified"] = covered.get(svc["title"], 0)
    available = parse_summary(parity_text)

    order = [name for name in available if name in services]
    for name, ops in available.items():
        if name not in services:
            errors.append(f"compatibility-matrix.md has no section for {name}")
        elif services[name]["ops"] != ops:
            errors.append(
                f"{name}: matrix publishes {services[name]['ops']} available ops "
                f"vs executive summary {ops}"
            )
    for name in services:
        if name not in available:
            errors.append(f"aws-parity-overview.md executive summary has no row for {name}")

    if BEGIN not in parity_text or END not in parity_text:
        raise SystemExit(f"aws-parity-overview.md is missing the {BEGIN} / {END} markers")

    block = render_block(order, services)
    below = [n for n in order if not at_bar(services[n])]

    total_ops = sum(services[n]["ops"] for n in order)
    total_verified = sum(services[n]["verified"] for n in order)
    print(
        f"Verify depth: ~{round(100 * total_verified / total_ops)}% "
        f"({total_verified} / {total_ops} ops) across {len(order)} services"
    )
    if below:
        print("Below bar: " + ", ".join(f"{n} ({depth_pct(services[n])}%)" for n in below))

    if args.write:
        write_text(AWS_PARITY, splice(parity_text, block))
        print("Wrote the verify depth block. Re-run without --write to verify.")
        return 0

    current = parity_text[parity_text.index(BEGIN) : parity_text.index(END) + len(END)]
    if current != block:
        errors.append(
            "aws-parity-overview.md verify depth block diverges from coverage.json"
        )

    if errors:
        print("\nFAIL:", file=sys.stderr)
        for e in errors:
            print(f"  - {e}", file=sys.stderr)
        print(
            "\nFix the matrix or coverage.json, then run "
            "`python3 runtime/scripts/verify_opmap.py --write` and "
            "`python3 runtime/scripts/check-verify-depth.py --write`.",
            file=sys.stderr,
        )
        return 1

    print("OK: verify depth derives from internal/verify/opmap/coverage.json")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
