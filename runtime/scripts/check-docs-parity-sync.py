#!/usr/bin/env python3
"""Ensure parity docs stay aligned with compatibility-matrix.md (source of truth).

Run from repo root or runtime/:
  python3 runtime/scripts/check-docs-parity-sync.py

Fails when summary counts, service lists, or cross-doc totals drift.
"""
from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
DOCS = ROOT / "runtime" / "docs"

MATRIX = DOCS / "compatibility-matrix.md"
LINK_RE = re.compile(r"\[([^\]]*)\]\(([^)]+)\)")
AWS_PARITY = DOCS / "aws-parity-overview.md"
COMPAT = DOCS / "compatibility.md"
CONSOLE_PARITY = DOCS / "console-parity-overview.md"
CONSOLE = DOCS / "console.md"
SDK = DOCS / "sdk-examples.md"

SERVICE_ALIASES = {
    "SSM Parameter Store": "SSM",
    "Cognito (Identity Provider)": "Cognito",
    "SES (Simple Email Service)": "SES",
    "SNS (Simple Notification Service)": "SNS",
    "EventBridge (CloudWatch Events)": "EventBridge",
    "VPC (EC2 networking)": "VPC",
    "RDS (Postgres sidecar)": "RDS",
}

VERIFY_SERVICES = [
    "dynamodb",
    "sqs",
    "ssm",
    "s3",
    "lambda",
    "apigateway",
    "secretsmanager",
    "cognito",
    "ses",
    "sns",
    "eventbridge",
    "cloudwatch",
    "cloudwatch-metrics",
    "cloudwatch-dashboards",
    "rds",
    "vpc",
    "iam",
    "kms",
    "route53",
    "acm",
    "cloudfront",
]

CONSOLE_PANELS = [
    "DynamoDB",
    "SQS",
    "SSM",
    "S3",
    "Lambda",
    "API Gateway",
    "Secrets Manager",
    "EventBridge",
    "Cognito",
    "SES",
    "VPC",
    "RDS",
    "IAM",
    "KMS",
    "Route 53",
    "ACM",
    "CloudFront",
    "CloudWatch Logs",
    "CloudWatch Metrics",
    "Verify",
]


def parse_matrix(path: Path) -> dict[str, int]:
    text = path.read_text(encoding="utf-8")
    counts: dict[str, int] = {}
    for block in re.split(r"^## ", text, flags=re.M)[1:]:
        title = block.split("\n", 1)[0].strip()
        if title in {"Summary", "Legend", "Verify scenario index", "Maintenance", "Related"}:
            continue
        if "| Operation |" not in block:
            continue
        n = len(re.findall(r"^\| [^|]+\| available \|", block, flags=re.M))
        if n:
            key = SERVICE_ALIASES.get(title, title)
            counts[key] = n
    return counts


def parse_matrix_summary_ops(text: str) -> int | None:
    m = re.search(
        r"\| Operations \*\*available\*\* locally \| (\d+) \|",
        text,
    )
    return int(m.group(1)) if m else None


def parse_aws_parity_ops(text: str) -> dict[str, int]:
    rows: dict[str, int] = {}
    for m in re.finditer(
        r"^\| \*\*([^*]+)\*\*(?:[^|]*)? \| (\d+) \|",
        text,
        flags=re.M,
    ):
        name = m.group(1).strip()
        if name == "Total":
            continue
        key = name.replace(" (Parameter Store)", "").strip()
        rows[key] = int(m.group(2))
    return rows


def parse_aws_parity_total(text: str) -> int | None:
    m = re.search(r"^\| \*\*Total\*\* \| \*\*(\d+)\*\* \|", text, flags=re.M)
    return int(m.group(1)) if m else None


VERIFY_INDEX_ALIASES = {
    "api gateway": "apigateway",
    "secrets manager": "secretsmanager",
    "route 53": "route53",
    "cloudwatch logs": "cloudwatch",
    "cloudwatch metrics": "cloudwatch-metrics",
    "cloudwatch dashboards": "cloudwatch-dashboards",
}


def parse_verify_index(text: str) -> set[str]:
    block = re.search(
        r"## Verify scenario index\n(.*?)(?:\n## |\Z)",
        text,
        flags=re.S,
    )
    if not block:
        return set()
    found = set()
    for line in block.group(1).splitlines():
        if line.startswith("| ") and not line.startswith("| Service"):
            svc = line.split("|")[1].strip().lower()
            if svc and svc != "---":
                svc = VERIFY_INDEX_ALIASES.get(svc, svc.replace(" ", ""))
                found.add(svc)
    return found


def intro_lists_all_services(intro: str, services: list[str]) -> bool:
    lower = intro.lower()
    return all(s.lower().split()[0] in lower or s.lower() in lower for s in services)


def check_examples_readme_links() -> list[str]:
    """Catch broken relative links in terraform example docs before docs-mirror CI."""
    broken: list[str] = []
    terraform_examples = ROOT / "runtime" / "examples" / "terraform"
    for md in sorted(terraform_examples.rglob("*.md")):
        if "node_modules" in md.parts:
            continue
        text = md.read_text(encoding="utf-8")
        for match in LINK_RE.finditer(text):
            target = match.group(2).strip()
            if target.startswith(("http://", "https://", "mailto:", "#")):
                continue
            path_part, _, _ = target.partition("#")
            if not path_part or path_part.startswith("/"):
                continue
            resolved = (md.parent / path_part).resolve()
            if resolved.exists():
                continue
            broken.append(f"{md.relative_to(ROOT)} -> {target}")
    return broken


def main() -> int:
    errors: list[str] = []
    warnings: list[str] = []

    if not MATRIX.is_file():
        print(f"missing {MATRIX}", file=sys.stderr)
        return 1

    matrix_text = MATRIX.read_text(encoding="utf-8")
    matrix_counts = parse_matrix(path=MATRIX)
    matrix_total = sum(matrix_counts.values())
    summary_ops = parse_matrix_summary_ops(matrix_text)

    if summary_ops != matrix_total:
        errors.append(
            f"compatibility-matrix.md Summary says {summary_ops} ops; "
            f"matrix tables count {matrix_total} available operations"
        )

    intro_line = matrix_text.split("\n", 5)[2:5]
    intro = "\n".join(intro_line)
    if "twenty" not in intro.lower():
        errors.append(
            "compatibility-matrix.md intro should mention all 20 shipped services"
        )

    verify_index = parse_verify_index(matrix_text)
    for svc in VERIFY_SERVICES:
        if svc not in verify_index:
            errors.append(
                f"compatibility-matrix.md verify index missing service: {svc}"
            )

    if AWS_PARITY.is_file():
        ap_text = AWS_PARITY.read_text(encoding="utf-8")
        ap_counts = parse_aws_parity_ops(ap_text)
        ap_total = parse_aws_parity_total(ap_text)

        for svc, expected in sorted(matrix_counts.items()):
            got = ap_counts.get(svc)
            if got is None:
                errors.append(f"aws-parity-overview.md executive summary missing {svc}")
            elif got != expected:
                errors.append(
                    f"aws-parity-overview.md {svc}: {got} ops vs matrix {expected}"
                )

        if ap_total != matrix_total:
            errors.append(
                f"aws-parity-overview.md Total {ap_total} vs matrix total {matrix_total}"
            )

        if "— (FW-KMS-002)" in ap_text:
            errors.append(
                "aws-parity-overview.md KMS verify row still references FW-KMS-002 defer"
            )

    if COMPAT.is_file():
        compat_text = COMPAT.read_text(encoding="utf-8")
        for svc in VERIFY_SERVICES:
            if f"verify {svc}" not in compat_text:
                errors.append(
                    f"compatibility.md missing verify subcommand: {svc}"
                )

    if CONSOLE.is_file() and CONSOLE_PARITY.is_file():
        console_text = CONSOLE.read_text(encoding="utf-8")
        parity_text = CONSOLE_PARITY.read_text(encoding="utf-8")
        for panel in CONSOLE_PANELS:
            if panel not in console_text:
                warnings.append(f"console.md may be missing panel: {panel}")
            if panel not in parity_text and panel != "Verify":
                errors.append(
                    f"console-parity-overview.md missing Console panel: {panel} "
                    f"(documented in console.md)"
                )

    if SDK.is_file():
        sdk_text = SDK.read_text(encoding="utf-8")
        if "## Scope" not in sdk_text:
            warnings.append("sdk-examples.md should include a Scope section for non-cookbook services")

    if "MVP" in matrix_text or (AWS_PARITY.is_file() and "MVP" in AWS_PARITY.read_text(encoding="utf-8")):
        errors.append("parity docs still contain user-facing 'MVP' label")

    for link_err in check_examples_readme_links():
        errors.append(f"examples readme link: {link_err}")

    print(f"Matrix: {matrix_total} available ops across {len(matrix_counts)} services")
    for svc, n in sorted(matrix_counts.items()):
        print(f"  {svc}: {n}")

    if warnings:
        print("\nWarnings:")
        for w in warnings:
            print(f"  - {w}")

    if errors:
        print("\nFAIL:", file=sys.stderr)
        for e in errors:
            print(f"  - {e}", file=sys.stderr)
        print(
            "\nFix in the same PR as runtime/doc changes. "
            "See runtime/docs/README.md.",
            file=sys.stderr,
        )
        return 1

    tier = subprocess.call(
        [sys.executable, str(ROOT / "runtime" / "scripts" / "check-tier-a-aggregate.py")]
    )
    if tier != 0:
        return tier

    print("\nOK: parity docs aligned with compatibility-matrix.md")
    print("OK: examples readme links resolve")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
