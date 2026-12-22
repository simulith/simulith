#!/usr/bin/env python3
"""Derive the Tier A aggregate from the per-service rows and fail on drift.

Source of truth: the **Tier A coverage** column of the executive summary in
aws-parity-overview.md. Every other Tier A total (surfaces line, product vision)
is derived from it, so a hand-edited number is a failure, not a variant.

Run from repo root or runtime/:
  python3 runtime/scripts/check-tier-a-aggregate.py
  python3 runtime/scripts/check-tier-a-aggregate.py --write
"""
from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
AWS_PARITY = ROOT / "runtime" / "docs" / "aws-parity-overview.md"
PRODUCT_VISION = ROOT / "runtime" / "docs" / "product-vision.md"  # optional; skipped when absent

SERVICE_ROW_RE = re.compile(
    r"^\| \*\*(?P<name>[^*]+)\*\*(?P<suffix>[^|]*)\|"
    r"\s*(?P<ops>\d+)\s*\|"
    r"[^|]*\|"
    r"\s*(?P<tier_a>[^|]*?)\s*\|",
    re.M,
)
TIER_A_CELL_RE = re.compile(r"\((?P<available>\d+)\s*/\s*(?P<ref>\d+)")
SCENARIOS_RE = re.compile(r"\d+\s*/\s*\d+")
LOCAL_VERIFY_MARKERS = ("Simulith-only", "metadata-only")


def verify_verify_cell(cell: str) -> str:
    """Classify executive-summary verify column: aws scenario-backed vs Simulith-only."""
    text = cell.strip()
    if not text or text == "—":
        return "local"
    if any(m in text for m in LOCAL_VERIFY_MARKERS):
        return "local"
    if SCENARIOS_RE.search(text):
        return "aws"
    raise SystemExit(f"unclassified verify cell: {text!r}")
TOTAL_ROW_RE = re.compile(
    r"^(?P<prefix>\| \*\*Total\*\* \| \*\*\d+\*\* \| )(?P<verify>[^|]*?)(?P<mid> \| )"
    r"(?P<cell>[^|]*?)(?P<suffix> \|[^|]*\|)$",
    re.M,
)
VISION_ROW_RE = re.compile(
    r"^\| (?P<name>[A-Za-z0-9 ()/.-]+?) \| (?P<ops>\d+) \| \*\*\d+%\*\* "
    r"\((?P<available>\d+) / (?P<ref>\d+)\)",
    re.M,
)
SURFACES_LINE_RE = re.compile(r"^\*\*Tier A aggregate.*$", re.M)
VISION_AGGREGATE_RE = re.compile(r"^\*\*Aggregate:\*\*.*$", re.M)
REFERENCE_SET_RE = re.compile(r"^### Tier A reference set \((?P<ref>\d+) ops\)", re.M)
SECTION_RE = re.compile(r"^## (?P<title>.+)$", re.M)

# Executive summary name -> per-service section heading, when they differ.
SECTION_ALIASES = {
    "SSM": "SSM Parameter Store",
    "VPC": "VPC (EC2 networking)",
    "RDS": "RDS (Postgres sidecar)",
}

# Executive summary name -> product-vision.md services table row, when they differ.
VISION_ALIASES = {
    "SSM": "SSM Parameter Store",
}


def parse_services(text: str) -> list[dict]:
    start = text.index("## Executive summary")
    end = text.index("\n## ", start + 1)
    services: list[dict] = []
    for m in SERVICE_ROW_RE.finditer(text[start:end]):
        name = m.group("name").strip()
        if name == "Total":
            continue
        cell = TIER_A_CELL_RE.search(m.group("tier_a"))
        if not cell:
            raise SystemExit(f"executive summary row without Tier A (available / ref): {name}")
        row = text[start:end][m.start() : m.end()]
        verify_cell = row.split("|")[3].strip()
        services.append(
            {
                "name": name,
                "ops": int(m.group("ops")),
                "available": int(cell.group("available")),
                "ref": int(cell.group("ref")),
                "verify_class": verify_verify_cell(verify_cell),
            }
        )
    if not services:
        raise SystemExit("executive summary has no service rows")
    return services


def parse_reference_sets(text: str) -> dict[str, int]:
    """Map service section title -> ops count in its Tier A reference set heading."""
    sets: dict[str, int] = {}
    sections = list(SECTION_RE.finditer(text))
    for i, section in enumerate(sections):
        end = sections[i + 1].start() if i + 1 < len(sections) else len(text)
        heading = REFERENCE_SET_RE.search(text, section.end(), end)
        if heading:
            sets[section.group("title").strip()] = int(heading.group("ref"))
    return sets


def aggregate(services: list[dict]) -> dict:
    available = sum(s["available"] for s in services)
    ref = sum(s["ref"] for s in services)
    return {
        "available": available,
        "ref": ref,
        "pct": round(100 * available / ref),
        "services": len(services),
        "ops": sum(s["ops"] for s in services),
        "aws_verify": sum(1 for s in services if s["verify_class"] == "aws"),
        "local_verify": sum(1 for s in services if s["verify_class"] == "local"),
    }


def total_cell(agg: dict) -> str:
    return f"**~{agg['pct']}%** Tier A ({agg['available']} / {agg['ref']} ref)"


def total_verify_cell(agg: dict) -> str:
    return (
        f"**{agg['services']}** matrix areas — **{agg['aws_verify']}** AWS scenario-backed · "
        f"**{agg['local_verify']}** Simulith-only"
    )


def surfaces_line(agg: dict) -> str:
    return (
        f"**Tier A aggregate:** **~{agg['pct']}% ({agg['available']} / {agg['ref']} ref)** "
        f"across {agg['services']} services — derived from the executive summary above by "
        "`runtime/scripts/check-tier-a-aggregate.py`; do not edit by hand."
    )


def vision_service_row_re(name: str) -> re.Pattern[str]:
    return re.compile(
        rf"^(\| {re.escape(name)} \| )\d+( \| \*\*)\d+(%\*\* \()\d+( / )\d+(\))",
        re.M,
    )


def rewrite_vision_rows(text: str, services: list[dict]) -> str:
    """Copy API ops and Tier A (available / ref) from the executive summary."""
    for svc in services:
        name = VISION_ALIASES.get(svc["name"], svc["name"])
        pct = round(100 * svc["available"] / svc["ref"]) if svc["ref"] else 0
        text, n = vision_service_row_re(name).subn(
            rf"\g<1>{svc['ops']}\g<2>{pct}\g<3>{svc['available']}\g<4>{svc['ref']}\g<5>",
            text,
            count=1,
        )
        if n != 1:
            raise SystemExit(f"could not update product-vision.md row for {name}")
    return text


def vision_line(agg: dict) -> str:
    return (
        f"**Aggregate:** **~{agg['pct']}%** Tier A ({agg['available']} / {agg['ref']} ref) · "
        f"**{agg['ops']}** API ops · **{agg['services']}** services — source of truth: "
        "[`aws-parity-overview.md`](../runtime/docs/aws-parity-overview.md) "
        "(checked by `runtime/scripts/check-tier-a-aggregate.py`)."
    )


def write_text(path: Path, text: str) -> None:
    with path.open("w", encoding="utf-8", newline="\n") as fh:
        fh.write(text)


def replace_once(text: str, pattern: re.Pattern[str], replacement: str, label: str) -> str:
    new, n = pattern.subn(lambda _m: replacement, text, count=1)
    if n != 1:
        raise SystemExit(f"could not locate {label}")
    return new


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--write", action="store_true", help="rewrite derived aggregates in place")
    args = parser.parse_args()

    parity_text = AWS_PARITY.read_text(encoding="utf-8")
    services = parse_services(parity_text)
    agg = aggregate(services)

    errors: list[str] = []

    reference_sets = parse_reference_sets(parity_text)
    for svc in services:
        section = SECTION_ALIASES.get(svc["name"], svc["name"])
        ref = reference_sets.get(section)
        if ref is not None and ref != svc["ref"]:
            errors.append(
                f"aws-parity-overview.md § {section}: reference set heading says {ref} ops "
                f"vs executive summary {svc['ref']}"
            )

    expected_total = total_cell(agg)
    expected_verify = total_verify_cell(agg)
    total_match = TOTAL_ROW_RE.search(parity_text)
    if not total_match:
        errors.append("aws-parity-overview.md executive summary has no Total row")
    else:
        if total_match.group("cell").strip() != expected_total:
            errors.append(
                f"aws-parity-overview.md Total row Tier A cell is "
                f"{total_match.group('cell').strip()!r}; expected {expected_total!r}"
            )
        if total_match.group("verify").strip() != expected_verify:
            errors.append(
                f"aws-parity-overview.md Total row verify cell is "
                f"{total_match.group('verify').strip()!r}; expected {expected_verify!r}"
            )

    expected_surfaces = surfaces_line(agg)
    surfaces_match = SURFACES_LINE_RE.search(parity_text)
    if not surfaces_match:
        errors.append("aws-parity-overview.md has no Tier A aggregate line in expansion surfaces")
    elif surfaces_match.group(0) != expected_surfaces:
        errors.append("aws-parity-overview.md Tier A aggregate line diverges from the computed one")

    vision_text = PRODUCT_VISION.read_text(encoding="utf-8") if PRODUCT_VISION.is_file() else None
    expected_vision = vision_line(agg)
    vision_match = VISION_AGGREGATE_RE.search(vision_text) if vision_text else None
    if vision_text is not None:
        if not vision_match:
            errors.append("product-vision.md has no Aggregate line")
        elif vision_match.group(0) != expected_vision:
            errors.append("product-vision.md Aggregate line diverges from the computed one")
        vision_rows = {
            m.group("name").strip(): m for m in VISION_ROW_RE.finditer(vision_text)
        }
        for svc in services:
            row_name = VISION_ALIASES.get(svc["name"], svc["name"])
            row = vision_rows.get(row_name)
            if not row:
                errors.append(f"product-vision.md services table missing {row_name}")
                continue
            got = (int(row.group("ops")), int(row.group("available")), int(row.group("ref")))
            want = (svc["ops"], svc["available"], svc["ref"])
            if got != want:
                errors.append(
                    f"product-vision.md {row_name}: {got[0]} ops, Tier A {got[1]} / {got[2]} "
                    f"vs overview {want[0]} ops, Tier A {want[1]} / {want[2]}"
                )

    print(
        f"Tier A: ~{agg['pct']}% ({agg['available']} / {agg['ref']} ref) "
        f"across {agg['services']} services, {agg['ops']} API ops"
    )

    if args.write:
        if not total_match:
            raise SystemExit("cannot write: executive summary has no Total row")
        parity_text = replace_once(
            parity_text,
            TOTAL_ROW_RE,
            f"{total_match.group('prefix')}{expected_verify}{total_match.group('mid')}"
            f"{expected_total}{total_match.group('suffix')}",
            "executive summary Total row",
        )
        parity_text = replace_once(
            parity_text, SURFACES_LINE_RE, expected_surfaces, "Tier A aggregate line"
        )
        write_text(AWS_PARITY, parity_text)
        if vision_text is not None:
            vision_text = replace_once(
                vision_text, VISION_AGGREGATE_RE, expected_vision, "product-vision Aggregate line"
            )
            vision_text = rewrite_vision_rows(vision_text, services)
            write_text(PRODUCT_VISION, vision_text)
        print("Wrote derived aggregates. Re-run without --write to verify.")
        return 0

    if errors:
        print("\nFAIL:", file=sys.stderr)
        for e in errors:
            print(f"  - {e}", file=sys.stderr)
        print(
            "\nRun `python3 runtime/scripts/check-tier-a-aggregate.py --write` "
            "to regenerate the aggregate and the product-vision service rows.",
            file=sys.stderr,
        )
        return 1

    print("OK: Tier A aggregates derive from the executive summary")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
